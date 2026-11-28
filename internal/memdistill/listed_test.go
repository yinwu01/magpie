package memdistill

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/usage"
)

// A conversation the Sessions page lists only from magpie's gateway (an
// agent such as WorkBuddy, whose own files magpie doesn't read) is read
// from what the gateway recorded of it, as the agents' own files are
// (bxgz233 on X: 1000+ WorkBuddy sessions listed, none read). One the
// gateway counted but recorded nothing of is passed over.
func TestGatewayOnlySessionsRead(t *testing.T) {
	sb := newSandbox(t)
	list, read = listed, transcriptOf
	sb.at = time.Now()
	on(t, "")
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sessions.SetGatewayRecording(false, true) })
	at := sb.at.Add(-2 * time.Hour)
	first := []sessions.Part{{Role: "user", Kind: "text", Text: "wb: we release with make ship"}}
	answer := []sessions.Part{{Role: "assistant", Kind: "text", Text: "Done."}}
	second := append(slices.Concat(first, answer), sessions.Part{Role: "user", Kind: "text", Text: "never use npm here, pnpm only"})
	for i, in := range [][]sessions.Part{first, second} {
		turn := sessions.GatewayTurn{Agent: "workbuddy", Session: "wb-1", Time: at.Add(time.Duration(i) * time.Minute), Status: 200,
			Input: append([]sessions.Part{{Role: "system", Kind: "text", Text: "You are WorkBuddy."}}, in...), Output: answer}
		if err := sessions.SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range []string{"wb-1", "wb-1", "unrecorded"} {
		usage.Append(usage.Record{Time: at.Add(time.Duration(i) * time.Minute), Agent: "workbuddy", Session: id, Provider: "p", Model: "m", Input: 10, Output: 2, Status: 200})
	}
	ss, _ := due(State{Since: sb.at.Add(-Back)}, sb.at)
	if len(ss) != 2 || !ss[0].Gateway || !ss[1].Gateway {
		t.Fatalf("due: %+v", ss)
	}
	res, err := Run(context.Background(), "auto/m", sb.complete)
	if err != nil || res.Read != 1 || len(sb.asked) != 1 || sb.asked[0] != "auto/m User: wb: we release with make ship" {
		t.Fatalf("%+v %v %q", res, err, sb.asked)
	}
	st, _ := Load()
	if _, ok := st.Done["workbuddy/wb-1"]; !ok {
		t.Fatalf("not marked read: %+v", st.Done)
	}
	if _, ok := st.Done["workbuddy/unrecorded"]; !ok {
		t.Fatalf("an unrecorded one is passed over and marked: %+v", st.Done)
	}
}

// A conversation magpie lists but can't resume or delete (the Antigravity
// app's, Cursor's editor's, Hermes') is the user's conversation all the
// same, and read.
func TestReadOnlySessionsRead(t *testing.T) {
	sb := newSandbox(t)
	on(t, "")
	sb.session("ro", time.Hour, "ro: one", "two").ReadOnly = true
	res, err := Run(context.Background(), "auto/m", sb.complete)
	if err != nil || res.Read != 1 || len(sb.asked) != 1 || sb.asked[0] != "auto/m User: ro: one" {
		t.Fatalf("%+v %v %q", res, err, sb.asked)
	}
}

// A WorkBuddy session as WorkBuddy writes it, each turn its context and
// the user's words in one block, is read with those words (bxgz233 on X:
// nothing of WorkBuddy's was read). The fixture is a real session's
// lines, sessions' testdata/workbuddy-one-block.
func TestWorkBuddySessionsRead(t *testing.T) {
	sb := newSandbox(t)
	list, read = listed, transcriptOf
	dir := t.TempDir()
	copyDir(t, filepath.Join("..", "sessions", "testdata", "workbuddy-one-block"), dir)
	t.Setenv("WORKBUDDY_CONFIG_DIR", dir)
	sb.at = time.UnixMilli(1791056357921).Add(2 * time.Hour)
	on(t, "")
	// a run before read it as having no turns and marked it done; that
	// mark is dropped, another agent's kept
	last := time.UnixMilli(1791056357921).Add(time.Hour)
	if _, err := change(func(s *State) {
		s.Done = map[string]time.Time{"workbuddy/ac189729-58d4-45b8-b973-667a852aa5cc": last, "claude/kept": last}
	}); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), "auto/m", sb.complete)
	if err != nil || res.Read != 1 || len(sb.asked) != 1 || sb.asked[0] != "auto/m User: 你好" {
		t.Fatalf("%+v %v %q", res, err, sb.asked)
	}
	st, _ := Load()
	if _, ok := st.Done["claude/kept"]; !ok || st.Reads != reads || len(st.Done) != 2 {
		t.Fatalf("state %+v", st)
	}
	// read again only once
	res, _ = Run(context.Background(), "auto/m", sb.complete)
	if res.Read != 0 || len(sb.asked) != 1 {
		t.Fatalf("read twice: %+v %q", res, sb.asked)
	}
}

// A WorkBuddy turn the gateway recorded is read by its words, not
// WorkBuddy's context in front of them, which took the whole of what one
// turn may send.
func TestGatewayWorkBuddyTurnsRead(t *testing.T) {
	sb := newSandbox(t)
	list, read = listed, transcriptOf
	sb.at = time.Now()
	on(t, "")
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sessions.SetGatewayRecording(false, true) })
	block := func(q string) string {
		return "<system-reminder data-role=\"user-context\">\n<user_info>\nOS Version: darwin\n</user_info>\n" +
			strings.Repeat("<identity_context>\nBe direct.\n</identity_context>\n", 200) + "</system-reminder>\n<user_query>" + q + "</user_query>"
	}
	at := sb.at.Add(-2 * time.Hour)
	first := []sessions.Part{{Role: "user", Kind: "text", Text: block("we release with make ship")}}
	answer := []sessions.Part{{Role: "assistant", Kind: "text", Text: "Done."}}
	second := append(slices.Concat(first, answer), sessions.Part{Role: "user", Kind: "text", Text: block("never use npm here, pnpm only")})
	for i, in := range [][]sessions.Part{first, second} {
		turn := sessions.GatewayTurn{Agent: "workbuddy", Session: "wb-blocks", Time: at.Add(time.Duration(i) * time.Minute), Status: 200, Input: in, Output: answer}
		if err := sessions.SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
		usage.Append(usage.Record{Time: at.Add(time.Duration(i) * time.Minute), Agent: "workbuddy", Session: "wb-blocks", Provider: "p", Model: "m", Input: 10, Output: 2, Status: 200})
	}
	var user string
	sb.reply = func(u string) (string, error) { user = u; return "[]", nil }
	res, err := Run(context.Background(), "auto/m", sb.complete)
	if err != nil || res.Read != 1 || len(sb.asked) != 1 || sb.asked[0] != "auto/m User: we release with make ship" {
		t.Fatalf("%+v %v %q", res, err, sb.asked)
	}
	if !strings.Contains(user, "User: never use npm here, pnpm only") || strings.Contains(user, "identity_context") {
		t.Fatalf("asked: %.400q", user)
	}
}

// Codex's memory pass sends its asks about older rollouts under the
// session id of the thread that just started, so the gateway records them
// in that thread's conversation (#8070). An ask holds another rollout's
// conversation as user text: memory reads the session's own turns, and a
// quote from that other conversation isn't the user's in this one.
func TestGatewayCodexMemoryPassNotRead(t *testing.T) {
	sb := newSandbox(t)
	list, read = listed, transcriptOf
	sb.at = time.Now()
	on(t, "")
	if err := sessions.SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sessions.SetGatewayRecording(false, true) })
	const id = "019a2b3c-4d5e-7f60-8a9b-0c1d2e3f4a5e"
	at := sb.at.Add(-2 * time.Hour)
	// the first lines of codex-rs memories/write/templates/memories/
	// stage_one_input.md as Codex fills them, and its answer
	ask := sessions.GatewayTurn{Agent: "t3code", Session: id, Time: at, Status: 200,
		Input: []sessions.Part{
			{Role: "system", Kind: "context", Text: "## Memory Writing Agent: Phase 1 (Single Rollout)"},
			{Role: "user", Kind: "text", Text: "Analyze this rollout and produce JSON with `raw_memory`, `rollout_summary`, and `rollout_slug` (use empty string when unknown).\n\nrollout_context:\n- rollout_path: /home/u/.codex/sessions/2026/11/20/rollout-a.jsonl\n- rollout_cwd: /home/u/other\n\nrendered conversation (pre-rendered from rollout `.jsonl`; filtered response items):\n[user] never use npm here, pnpm only\n"},
		},
		Output: []sessions.Part{{Role: "assistant", Kind: "text", Text: `{"raw_memory":"uses pnpm","rollout_summary":"","rollout_slug":"pnpm"}`}}}
	first := []sessions.Part{{Role: "user", Kind: "text", Text: "we release with make ship"}}
	answer := []sessions.Part{{Role: "assistant", Kind: "text", Text: "Done."}}
	second := append(slices.Concat(first, answer), sessions.Part{Role: "user", Kind: "text", Text: "deploy from main only"})
	turns := []sessions.GatewayTurn{ask}
	for _, in := range [][]sessions.Part{first, second} {
		turns = append(turns, sessions.GatewayTurn{Agent: "t3code", Session: id, Status: 200, Input: in, Output: answer})
	}
	for i, turn := range turns {
		turn.Time = at.Add(time.Duration(i) * time.Minute)
		if err := sessions.SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
		usage.Append(usage.Record{Time: turn.Time, Agent: "t3code", Session: id, Provider: "p", Model: "m", Input: 10, Output: 2, Status: 200})
	}
	var user string
	sb.reply = func(u string) (string, error) {
		user = u
		return `[{"text":"Use pnpm, never npm","kind":"rule","scope":"project","why":"said so","quote":"never use npm here, pnpm only"}]`, nil
	}
	res, err := Run(context.Background(), "auto/m", sb.complete)
	if err != nil || res.Read != 1 || len(sb.asked) != 1 || sb.asked[0] != "auto/m User: we release with make ship" {
		t.Errorf("%+v %v %q", res, err, sb.asked)
	}
	if strings.Contains(user, "Analyze this rollout") || strings.Contains(user, "raw_memory") {
		t.Errorf("memory was asked about Codex's memory pass: %.300q", user)
	}
	if res.Added != 0 {
		t.Errorf("a quote from another rollout, inside Codex's memory pass, was kept as the user's: %+v", res)
	}
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
