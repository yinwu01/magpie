package plugin

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// waitLines waits for path to hold n lines, and fails past ten seconds.
func waitLines(t *testing.T, path string, n int) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, _ := os.ReadFile(path)
		if strings.Count(string(b), "\n") >= n {
			return string(b)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d lines not written: %q", n, b)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A request hook's onSignIn hears of an account to sign in again
// (shannnnnks on X): a hook that exports only onSignIn loads, gets the
// event with its own options, and one that throws holds up none after it.
// A hook with onRequest only is untouched, and requests still pass the
// sign-in-only hook by.
func TestGatewaySignInHook(t *testing.T) {
	sandbox(t)
	out := filepath.Join(t.TempDir(), "signins.jsonl")
	gatewayFixture(t, `export function onSignIn(){ throw new Error("first fails") }`)
	only := gatewayFixture(t, `import fs from "node:fs";
export function onSignIn(ev, ctx) {
  fs.appendFileSync(ctx.options.out, JSON.stringify({ev, keys: Object.keys(ctx).sort(), aborted: ctx.signal.aborted}) + "\n");
}`)
	if err := SetOptions(only, map[string]any{"out": out}); err != nil {
		t.Fatal(err)
	}
	gatewayFixture(t, `export function onRequest(body){ return {...body, note: "kept"} }`)
	loaded, err := Plugins(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range loaded {
		if p.Error != "" {
			t.Fatalf("a hook failed to load: %+v", p)
		}
	}
	GatewaySignIn(t.Context(), SignInEvent{Provider: "codex", ProviderName: "Codex", Account: "me@example.com", State: "signed-out"})
	got := waitLines(t, out, 1)
	want := `{"ev":{"provider":"codex","providerName":"Codex","account":"me@example.com","state":"signed-out"},"keys":["options","signal"],"aborted":false}`
	if strings.TrimSpace(got) != want {
		t.Fatalf("onSignIn got\n%s\nnot\n%s", got, want)
	}
	body := gatewayRequest(t.Context(), []byte(`{"note":"original"}`), GatewayContext{})
	if !strings.Contains(string(body), `"kept"`) {
		t.Fatalf("a sign-in-only hook stopped the request hooks: %s", body)
	}
}

// An onSignIn that runs after the host's start has its whole budget, as a
// request hook has (#7379): the host's start, held here by the hook's
// module until the test opens a gate 6s after the event, eats none of it.
// When the RPC's 11s counted the start too, a hook of 10000 that took 7s
// was aborted at 5s. The module waits for the gate rather than a fixed 6s,
// so a start a busy machine makes slow overlaps the hold instead of adding
// to it: 6s plus a Bun start over 5s passed the start's own 11s, and the
// event was dropped with no hook run (#9475).
func TestGatewaySignInHookAfterSlowStart(t *testing.T) {
	sandbox(t)
	out := filepath.Join(t.TempDir(), "signins.jsonl")
	gate := filepath.Join(t.TempDir(), "gate")
	spec := gatewayFixture(t, `import fs from "node:fs";
while (!fs.existsSync(`+strconv.Quote(gate)+`)) await new Promise(resolve => setTimeout(resolve, 20));
export async function onSignIn(ev, ctx) {
  await new Promise(resolve => setTimeout(resolve, 7000));
  fs.appendFileSync(ctx.options.out, JSON.stringify({aborted: ctx.signal.aborted}) + "\n");
}`)
	if err := SetOptions(spec, map[string]any{"out": out, "gatewayTimeoutMs": 10000}); err != nil {
		t.Fatal(err)
	}
	GatewaySignIn(t.Context(), SignInEvent{Provider: "codex", ProviderName: "Codex", Account: "me@example.com", State: "signed-out"})
	time.Sleep(6 * time.Second)
	if err := os.WriteFile(gate, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(40 * time.Second)
	for {
		b, _ := os.ReadFile(out)
		if strings.Contains(string(b), "\n") {
			if got := strings.TrimSpace(string(b)); got != `{"aborted":false}` {
				t.Fatalf("onSignIn was cut inside its budget: %s", got)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("onSignIn never ran")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
