package gui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/update"
)

// followHooks stands in for the app's follow-ups and counts each call.
type followHooks struct{ fonts, dock, tray, alerts, lang atomic.Int32 }

func stubFollowHooks(t *testing.T) *followHooks {
	t.Helper()
	h := &followHooks{}
	wasFonts, wasDock, wasTray, wasAlerts, wasLang := onFonts, onDock, onTrayUsage, onAlerts, onLang
	onFonts = func() { h.fonts.Add(1) }
	onDock = func(settings.Settings) { h.dock.Add(1) }
	onTrayUsage = func() { h.tray.Add(1) }
	onAlerts = func() { h.alerts.Add(1) }
	onLang = func() { h.lang.Add(1) }
	t.Cleanup(func() {
		onFonts, onDock, onTrayUsage, onAlerts, onLang = wasFonts, wasDock, wasTray, wasAlerts, wasLang
	})
	return h
}

// followHome gives the test a HOME of its own with settings saved, and
// forgets what an earlier test left followed.
func followHome(t *testing.T, s settings.Settings) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	reset := func() {
		followed.Lock()
		followed.sum, followed.s, followed.ok, followed.on = [32]byte{}, settings.Settings{}, false, false
		followed.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

// writeSettingsAsCLI changes settings.json the way another process does:
// its bytes on disk, with nothing in this process told.
func writeSettingsAsCLI(t *testing.T, set map[string]any) {
	t.Helper()
	b, err := os.ReadFile(settings.Path())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range set {
		m[k] = v
	}
	if b, err = json.MarshalIndent(m, "", "  "); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.Path(), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A change made with `magpie settings set` (or another magpie, or by hand)
// reaches the open app's fonts, Dock, menu bar, alerts, tray language and
// update check, as the window's save does; before, they followed only at
// the app's next start (#4752). The window's own save, seen by the
// follower too, runs its follow-ups once.
func TestSettingsChangedOutsideReachTheApp(t *testing.T) {
	followHome(t, settings.Settings{Lang: "en", Proxy: "direct", DockSettled: true})
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}
	var feedHits atomic.Int32
	px := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "feed.magpie.invalid" {
			feedHits.Add(1)
		}
		json.NewEncoder(w).Encode(update.Release{Version: "9.9.9"})
	}))
	defer px.Close()
	t.Setenv("MAGPIE_UPDATE_FEED", "http://feed.magpie.invalid/api/latest")
	old := updates
	updates = &updater{}
	defer func() { updates = old }()
	updates.check()
	if j := updates.json(); j.State != "error" {
		t.Fatalf("direct: %+v", j)
	}
	h := stubFollowHooks(t)

	ctx, cancel := context.WithCancel(context.Background())
	loop := followSettings(ctx, func() time.Duration { return 10 * time.Millisecond })
	done := make(chan struct{})
	go func() { defer close(done); loop() }()
	defer func() { cancel(); <-done }()

	writeSettingsAsCLI(t, map[string]any{
		"uiFont":     map[string]any{"family": "Menlo", "name": "Regular", "weight": 400, "style": "normal", "stretch": 100},
		"dock":       true,
		"trayNoBird": true,
		"usageAlert": 80,
		"lang":       "zh",
		"proxy":      px.URL,
	})
	waitFor(t, "fonts", func() bool { return h.fonts.Load() > 0 })
	waitFor(t, "Dock", func() bool { return h.dock.Load() > 0 })
	waitFor(t, "menu bar", func() bool { return h.tray.Load() > 0 })
	waitFor(t, "alerts", func() bool { return h.alerts.Load() > 0 })
	waitFor(t, "tray language", func() bool { return h.lang.Load() > 0 })
	waitFor(t, "update checked again through the proxy", func() bool {
		j := updates.json()
		return j.State != "error" && j.State != "checking" && j.Latest == "9.9.9"
	})
	if n := feedHits.Load(); n != 1 {
		t.Fatalf("the feed was asked %d times through the proxy, want 1", n)
	}

	// the window's save of the language, then an alert moved from the
	// terminal: the follower, seeing both, relabels the tray once in all
	rec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"lang":"en","proxy":"`+px.URL+`","dock":true,"trayNoBird":true,"usageAlert":80}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if n := h.lang.Load(); n != 2 {
		t.Fatalf("tray relabelled %d times after the window's save, want 2", n)
	}
	writeSettingsAsCLI(t, map[string]any{"usageAlert": 90})
	waitFor(t, "the alert moved", func() bool { return h.alerts.Load() > 1 })
	if f, d, l := h.fonts.Load(), h.dock.Load(), h.lang.Load(); f != 1 || d != 1 || l != 2 {
		t.Fatalf("fonts %d, Dock %d, tray language %d times, want 1, 1, 2", f, d, l)
	}
}

// settings.json caught mid-write (truncated first, as os.WriteFile and
// editors do) says nothing about what changed: read as the defaults, it
// would run every follow-up for a change nobody made (#9094's case).
func TestSettingsCaughtMidWriteFollowNothing(t *testing.T) {
	followHome(t, settings.Settings{Lang: "zh", UsageAlert: 80, DockSettled: true})
	h := stubFollowHooks(t)
	look := func() {
		followed.Lock()
		now, was, changed := followedChangeLocked()
		followed.Unlock()
		if changed {
			settingsFollowUps(now, was)
		}
	}
	followed.Lock()
	followed.on = true
	followed.Unlock()
	look() // the first look takes the file as it is
	whole, err := os.ReadFile(settings.Path())
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range [][]byte{nil, whole[:len(whole)/2]} {
		if err := os.WriteFile(settings.Path(), part, 0o600); err != nil {
			t.Fatal(err)
		}
		look()
	}
	if err := os.WriteFile(settings.Path(), whole, 0o600); err != nil {
		t.Fatal(err)
	}
	look()
	if f, d, tr, a, l := h.fonts.Load(), h.dock.Load(), h.tray.Load(), h.alerts.Load(), h.lang.Load(); f+d+tr+a+l != 0 {
		t.Fatalf("a file caught mid-write ran follow-ups: fonts %d, Dock %d, menu bar %d, alerts %d, tray language %d", f, d, tr, a, l)
	}
}

// A change from the terminal the follower hasn't looked at yet when the
// window saves is followed then too: the save's own diff starts from the
// file with it, so it would be lost.
func TestWindowSaveFollowsAnOutsideChangeFirst(t *testing.T) {
	followHome(t, settings.Settings{Lang: "en", DockSettled: true})
	h := stubFollowHooks(t)
	followed.Lock()
	followed.on = true // as while the app's loop runs, which hasn't looked yet
	followedChangeLocked()
	followed.Unlock()
	writeSettingsAsCLI(t, map[string]any{"dock": true})
	rec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"lang":"zh","dock":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if d, l := h.dock.Load(), h.lang.Load(); d != 1 || l != 1 {
		t.Fatalf("Dock %d, tray language %d times, want 1 and 1", d, l)
	}
}
