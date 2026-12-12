package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// Two turns of one conversation both send a beta, a shape or thinking
// "enabled" the provider turns away, and both are sent before either
// refusal is read. The first refusal records it; the second, read after,
// finds it recorded already, and is still asked again without it, as
// what that request sent held it (#9853, the siblings of #8664's race
// on refuseBoundThinking).
func TestConcurrentAnthropicRefusalsRetryEachRequest(t *testing.T) {
	cases := []struct {
		name, body, beta, said string
		// sends: the request as the provider got it holds what it refuses
		sends func(r *http.Request, body []byte) bool
		// asks: how often a provider that refuses every try is asked
		asks int
		// own: the provider's own anthropic-beta header
		own string
	}{
		{"beta", `{"model":"relay/claude-opus-5-5","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`, "odd-beta-2026-01-01",
			"Unexpected value(s) `odd-beta-2026-01-01` for the `anthropic-beta` header. Please consult our documentation at docs.claude.com or try again without the header.",
			func(r *http.Request, _ []byte) bool {
				return strings.Contains(r.Header.Get("anthropic-beta"), "odd-beta-2026-01-01")
			}, 2, ""},
		// the same beta in the body, as Bedrock's InvokeModel takes it
		{"body beta", `{"model":"relay/claude-opus-5-5","max_tokens":64,"anthropic_beta":["odd-beta-2026-01-01"],"messages":[{"role":"user","content":"hi"}]}`, "",
			"Unexpected value(s) `odd-beta-2026-01-01` for the `anthropic_beta`",
			func(_ *http.Request, body []byte) bool { return strings.Contains(string(body), "odd-beta-2026-01-01") }, 2, ""},
		// a beta of the provider's own header (fitUserBetas)
		{"own beta", `{"model":"relay/claude-opus-5-5","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`, "",
			"unsupported beta header(s): own-beta-2026-01-01",
			func(r *http.Request, _ []byte) bool {
				return strings.Contains(r.Header.Get("anthropic-beta"), "own-beta-2026-01-01")
			}, 2, "own-beta-2026-01-01"},
		{"shape", `{"model":"relay/claude-opus-5-5","max_tokens":64,"safeguards":{"mode":"auto"},"messages":[{"role":"user","content":"hi"}]}`, "",
			"safeguards: Extra inputs are not permitted",
			func(_ *http.Request, body []byte) bool { return topGet(body, "safeguards").Exists() }, 2, ""},
		// a display it doesn't know goes, the thinking stays (a request
		// without it is refused too)
		{"thinking display", `{"model":"relay/claude-opus-5-5","max_tokens":4096,"thinking":{"type":"adaptive","display":"updates"},"messages":[{"role":"user","content":"hi"}]}`, "",
			"Invalid input at thinking",
			func(_ *http.Request, body []byte) bool {
				th := topGet(body, "thinking")
				return !th.Exists() || th.Get("display").String() == "updates"
			}, 3, ""},
		// the index is read against the messages as that request sent them
		{"system message", `{"model":"relay/claude-opus-5-5","max_tokens":64,"messages":[{"role":"user","content":"hi"},{"role":"system","content":[{"type":"text","text":"env"}]},{"role":"user","content":"go"}]}`, "",
			"Invalid input at messages.1.role",
			func(_ *http.Request, body []byte) bool { return strings.Contains(string(body), `"role":"system"`) }, 2, ""},
		{"enabled thinking", `{"model":"relay/think-x1","max_tokens":4096,"thinking":{"type":"enabled","budget_tokens":2048},"messages":[{"role":"user","content":"hi"}]}`, "",
			`"thinking.type.enabled" is not supported for this model. Use "thinking.type.adaptive" and "output_config.effort" to control thinking behavior.`,
			func(_ *http.Request, body []byte) bool {
				return topGet(body, "thinking").Get("type").String() == "enabled"
			}, 2, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fresh(t)
			arrived := make(chan int, 2)
			release := []chan struct{}{make(chan struct{}), make(chan struct{})}
			var mu sync.Mutex
			var n int
			var asks []bool // per ask: whether it sent the refused thing
			up := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				sent := c.sends(r, body)
				mu.Lock()
				asks = append(asks, sent)
				i := n
				if sent {
					n++
				}
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				if !sent {
					io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
					return
				}
				if i < len(release) {
					arrived <- i
					select {
					case <-release[i]:
					case <-r.Context().Done():
						return
					}
				}
				w.WriteHeader(http.StatusBadRequest)
				e, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": c.said}})
				w.Write(e)
			})
			srv := httptest.NewServer(up)
			t.Cleanup(srv.Close)
			if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Anthropic: srv.URL, Models: []string{"claude-opus-5-5", "think-x1"}, Headers: ownBeta(c.own)}); err != nil {
				t.Fatal(err)
			}
			s := New()
			ask := func() *httptest.ResponseRecorder {
				r := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(c.body))
				r.Header.Set("anthropic-version", "2023-06-01")
				if c.beta != "" {
					r.Header.Set("anthropic-beta", c.beta)
				}
				rec := httptest.NewRecorder()
				s.Handler().ServeHTTP(rec, r)
				return rec
			}
			results := make(chan *httptest.ResponseRecorder, 2)
			for range 2 {
				go func() { results <- ask() }()
			}
			// a held request is let go even if an assertion fails
			t.Cleanup(func() {
				for _, gate := range release {
					select {
					case <-gate:
					default:
						close(gate)
					}
				}
			})
			for range 2 {
				select {
				case <-arrived:
				case <-time.After(30 * time.Second):
					t.Fatal("both requests must send what is refused before either refusal")
				}
			}
			for i := range 2 {
				close(release[i])
				select {
				case result := <-results:
					if result.Code != http.StatusOK {
						t.Fatalf("concurrent request %d: %d %s", i+1, result.Code, result.Body)
					}
				case <-time.After(30 * time.Second):
					t.Fatalf("concurrent request %d did not finish", i+1)
				}
			}
			mu.Lock()
			got := append([]bool(nil), asks...)
			mu.Unlock()
			// each request: refused once, then asked again without it
			if want := []bool{true, true, false, false}; !slices.Equal(got, want) {
				t.Fatalf("asks sent the refused thing %v, want %v", got, want)
			}
			// the next turn goes without it at once
			if rec := ask(); rec.Code != http.StatusOK {
				t.Fatalf("next turn: %d %s", rec.Code, rec.Body)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(asks) != 5 || asks[4] {
				t.Fatalf("next turn's asks %v, want one without it", asks[4:])
			}
		})
	}
	// a refusal that stands is asked again only while a try sent what it
	// names, and then goes to the client: no try repeats the one before
	for _, c := range cases {
		t.Run(c.name+" standing", func(t *testing.T) {
			fresh(t)
			var mu sync.Mutex
			var asks int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				asks++
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				e, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": c.said}})
				w.Write(e)
			}))
			t.Cleanup(srv.Close)
			if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Anthropic: srv.URL, Models: []string{"claude-opus-5-5", "think-x1"}, Headers: ownBeta(c.own)}); err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(c.body))
			r.Header.Set("anthropic-version", "2023-06-01")
			if c.beta != "" {
				r.Header.Set("anthropic-beta", c.beta)
			}
			rec := httptest.NewRecorder()
			New().Handler().ServeHTTP(rec, r)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("standing refusal: %d %s", rec.Code, rec.Body)
			}
			mu.Lock()
			defer mu.Unlock()
			if asks != c.asks {
				t.Fatalf("asked %d times, want %d", asks, c.asks)
			}
		})
	}
}

// ownBeta is a provider's own anthropic-beta header holding b; none
// for "".
func ownBeta(b string) map[string]string {
	if b == "" {
		return nil
	}
	return map[string]string{"anthropic-beta": b}
}
