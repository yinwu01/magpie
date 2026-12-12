package gateway

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/steady"
)

// #9690: a Claude Code request waited for client-shapes.json's synced
// write (provider.SawClient) before it was routed, and on a busy disk
// that one flush held it past unroutedUnknown: a 504. The file is for a
// test asked as Claude Code later, no part of routing, so the vendor is
// reached while its flush is still held.
func TestClaudeCodeRoutedWhileShapesFlush(t *testing.T) {
	fresh(t)
	reached := make(chan struct{})
	var reachOnce sync.Once
	flushed := make(chan struct{})
	var flushOnce sync.Once
	var gaveUp atomic.Bool
	syncFile := steady.Sync
	steady.Sync = func(f *os.File) error {
		if !strings.HasPrefix(filepath.Base(f.Name()), ".client-shapes.json.") {
			return syncFile(f)
		}
		defer flushOnce.Do(func() { close(flushed) })
		select {
		case <-reached:
		case <-time.After(5 * time.Second):
			gaveUp.Store(true)
		}
		return syncFile(f)
	}
	t.Cleanup(func() {
		// the flush reads steady.Sync; it is given back once that ran
		select {
		case <-flushed:
		case <-time.After(time.Minute):
			t.Error("client-shapes.json was never flushed")
		}
		steady.Sync = syncFile
	})
	reply := vendorReply(provider.Anthropic, 200, "x")
	p := provider.Provider{ID: "fake", Name: "Fake", Key: "sk-upstream-0123456789", Models: []string{"sol"}}
	rhVendor(t, p, provider.Anthropic, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			reachOnce.Do(func() { close(reached) })
		}
		reply(w, r)
	}))
	r := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"fake/sol","max_tokens":10,"messages":[{"role":"user","content":"hi"}]}`))
	r.Header.Set("User-Agent", "claude-cli/2.1.336 (external, cli)")
	r.Header.Set("X-App", "cli")
	r.Header.Set("Anthropic-Version", "2023-06-01")
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if gaveUp.Load() {
		t.Fatal("the vendor was reached only after client-shapes.json's flush was let go: the request waited for it")
	}
}
