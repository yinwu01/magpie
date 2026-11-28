package sessions

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// claudeFile writes a Claude Code session of the given lines and returns it
// as a session to read.
func claudeFile(t *testing.T, lines ...string) Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "11111111-2222-3333-4444-555555555555.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Session{Agent: "claude", ID: "11111111-2222-3333-4444-555555555555", Path: path}
}

const (
	claudeAsked = `{"type":"user","message":{"role":"user","content":"Fix the   login\nbug in Auth.go please"},"uuid":"u1"}`
	claudeTool  = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"grep -r rainbow ."}}]},"uuid":"a1"}`
	claudeSaid  = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"The rainbow table lookup in auth.go skips the salt."}]},"uuid":"a2"}`
)

func TestSearchSessionFindsWhatWasSaid(t *testing.T) {
	s := claudeFile(t, claudeAsked, claudeTool, claudeSaid)
	ctx := context.Background()

	// case and the spaces of a line break don't matter
	h, ok, err := SearchSession(ctx, s, NeedleOf("LOGIN  bug"))
	if err != nil || !ok {
		t.Fatalf("not found: %v %v", ok, err)
	}
	if h.Role != "user" || h.Before != "Fix the " || h.Match != "login bug" || h.After != " in Auth.go please" {
		t.Fatalf("hit: %+v", h)
	}

	// a word in a tool's call and in what the model said: the said one is shown
	h, ok, err = SearchSession(ctx, s, NeedleOf("rainbow"))
	if err != nil || !ok || h.Role != "assistant" || h.Kind != "text" || h.Match != "rainbow" {
		t.Fatalf("said hit: %+v %v %v", h, ok, err)
	}

	if _, ok, err := SearchSession(ctx, s, NeedleOf("kubernetes")); ok || err != nil {
		t.Fatalf("found what wasn't said: %v %v", ok, err)
	}
}

func TestSearchSessionCutsALongPart(t *testing.T) {
	long := strings.Repeat("alpha ", 40) + "needle" + strings.Repeat(" omega", 60)
	s := claudeFile(t, `{"type":"user","message":{"role":"user","content":"`+long+`"},"uuid":"u1"}`)
	h, ok, err := SearchSession(context.Background(), s, NeedleOf("needle"))
	if err != nil || !ok {
		t.Fatalf("not found: %v %v", ok, err)
	}
	if !strings.HasPrefix(h.Before, "…") || !strings.HasSuffix(h.After, "…") {
		t.Fatalf("a long part's snippet should show it was cut: %+v", h)
	}
	if n := len([]rune(h.Before)); n > hitBefore+1 {
		t.Fatalf("before is %d runes", n)
	}
	if n := len([]rune(h.After)); n > hitAfter+1 {
		t.Fatalf("after is %d runes", n)
	}
}

func TestSearchSessionWithoutATranscript(t *testing.T) {
	if _, _, err := SearchSession(context.Background(), Session{Agent: "gemini", Path: "x"}, "a"); err != ErrNoTranscript {
		t.Fatalf("err = %v", err)
	}
}

func TestMayHoldSkipsAFileWithoutTheWords(t *testing.T) {
	ctx := context.Background()
	s := claudeFile(t, claudeAsked, claudeSaid)
	if !mayHold(ctx, s.Path, rawNeedle(NeedleOf("AUTH.GO"))) {
		t.Fatal("a file holding the words, in another case, said no")
	}
	if mayHold(ctx, s.Path, rawNeedle(NeedleOf("kubernetes"))) {
		t.Fatal("a file without the words said yes")
	}
	// a needle the file may hold escaped reads it
	for _, q := range []string{`say "hi"`, "café"} {
		if rawNeedle(NeedleOf(q)) != "" {
			t.Fatalf("%q is matched as raw bytes", q)
		}
	}
	// words a line break may part in the file are looked for by the longest
	if got := rawNeedle(NeedleOf("the Login bug")); got != "login" {
		t.Fatalf("raw of words = %q", got)
	}
	if !mayHold(ctx, s.Path, rawNeedle(NeedleOf("login bug"))) {
		t.Fatal("words parted by a line break in the file said no")
	}
	if rawNeedle(NeedleOf("登录")) == "" {
		t.Fatal("Han is written as itself")
	}
	// a match across the edge of two chunks is still seen
	path := filepath.Join(t.TempDir(), "big.jsonl")
	body := make([]byte, 1<<20+10)
	for i := range body {
		body[i] = 'x'
	}
	copy(body[1<<20-3:], "NEEDLE")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if !mayHold(ctx, path, "needle") {
		t.Fatal("a match across two chunks was missed")
	}
}

func TestSearchSessionStopsWhenCancelled(t *testing.T) {
	s := claudeFile(t, claudeAsked, claudeSaid)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok, err := SearchSession(ctx, s, NeedleOf("login")); ok || err == nil {
		t.Fatalf("a cancelled search went on: %v %v", ok, err)
	}
}

func TestGatewayTitleAndSearch(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	if got := GatewayTitle("pi", "ses_1"); got != "" {
		t.Fatalf("a session never recorded has title %q", got)
	}
	at := time.Now().UTC()
	turn := GatewayTurn{Agent: "pi", Session: "ses_1", Time: at,
		Input: []Part{
			{Role: "system", Kind: "context", Text: "You are a helpful assistant. Deploy carefully."},
			{Role: "user", Kind: "text", Text: "<system-reminder>today is Monday</system-reminder>"},
			{Role: "user", Kind: "text", Text: "  Deploy the   staging\nserver tonight  "},
		},
		Output: []Part{{Role: "assistant", Kind: "text", Text: "Deploying staging now."}},
	}
	if err := SaveGatewayTurn(turn); err != nil {
		t.Fatal(err)
	}
	later := GatewayTurn{Agent: "pi", Session: "ses_1", Time: at.Add(time.Second),
		Input: []Part{{Role: "user", Kind: "text", Text: "and what about prod?"}}}
	if err := SaveGatewayTurn(later); err != nil {
		t.Fatal(err)
	}
	if got := GatewayTitle("pi", "ses_1"); got != "Deploy the staging server tonight" {
		t.Fatalf("title = %q", got)
	}
	if got := GatewayTitle("pi", "ses_other"); got != "" {
		t.Fatalf("another session's title = %q", got)
	}

	ctx := context.Background()
	h, ok, err := SearchGateway(ctx, "pi", "ses_1", NeedleOf("staging server"))
	if err != nil || !ok || h.Role != "user" || h.Match != "staging server" {
		t.Fatalf("hit: %+v %v %v", h, ok, err)
	}
	// the system prompt an agent sends every time isn't what was said
	if _, ok, _ := SearchGateway(ctx, "pi", "ses_1", NeedleOf("helpful assistant")); ok {
		t.Fatal("matched the system prompt")
	}
	if _, ok, _ := SearchGateway(ctx, "pi", "ses_1", NeedleOf("prod?")); !ok {
		t.Fatal("a later turn wasn't searched")
	}
}

// codexMemoryTurn is Codex's memory pass asking about an older rollout,
// recorded under the session id of the thread that just started: the
// first lines of codex-rs memories/write/templates/memories/
// stage_one_input.md (v1) or stage_one_input_v2.md (v2) as Codex fills
// them. v2 splits the filled template into 8,900-byte user messages
// (rollout_input.rs extraction_messages), the rollout going on in the
// next one.
func codexMemoryTurn(id, slug string, v2 bool, at time.Time) GatewayTurn {
	text := "Analyze this rollout and produce JSON with `raw_memory`, `rollout_summary`, and `rollout_slug` (use empty string when unknown).\n\nrollout_context:\n- rollout_path: /home/u/.codex/sessions/2026/11/20/rollout-" + slug + ".jsonl\n- rollout_cwd: /home/u/proj\n\nrendered conversation (pre-rendered from rollout `.jsonl`; filtered response items):\n[user] Fix the flaky login test\n"
	if v2 {
		text = "Analyze this rollout and produce JSON with `rollout_summary` and `rollout_slug`.\n\nrollout_context:\n\n- rollout_path: /home/u/.codex/sessions/2026/11/21/rollout-" + slug + ".jsonl\n"
	}
	turn := GatewayTurn{Agent: "t3code", Session: id, Time: at, Model: "gpt-5.5",
		Input: []Part{
			{Role: "system", Kind: "context", Text: "## Memory Writing Agent: Phase 1 (Single Rollout)"},
			{Role: "user", Kind: "text", Text: text},
		}}
	if v2 {
		turn.Input = append(turn.Input, Part{Role: "user", Kind: "text", Text: "continued: [user] Fix the flaky login test"})
	}
	return turn
}

// codexUserTurn is the user's own first turn of that thread.
func codexUserTurn(id string, at time.Time) GatewayTurn {
	return GatewayTurn{Agent: "t3code", Session: id, Time: at, Model: "gpt-5.5",
		Input: []Part{
			{Role: "user", Kind: "text", Text: "# AGENTS.md instructions for /home/u/proj"},
			{Role: "user", Kind: "text", Text: "Investigate the example project's build"},
		}}
}

// Codex's memory pass is recorded before what the user typed, and is not
// what the session was asked (#8070: T3 Code's rows read "Analyze this
// rollout…"). The agent's name doesn't matter: a title is found by agent
// and id.
func TestGatewayTitleSkipsCodexMemoryPass(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const id = "019a2b3c-4d5e-7f60-8a9b-0c1d2e3f4a5b"
	at := time.Now().UTC()
	for _, turn := range []GatewayTurn{codexMemoryTurn(id, "a", false, at), codexMemoryTurn(id, "b", true, at)} {
		if err := SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
	}
	if got := GatewayTitle("t3code", id); got != "" {
		t.Errorf("a session with only Codex's memory pass recorded has title %q", got)
	}
	if err := SaveGatewayTurn(codexUserTurn(id, at.Add(time.Second))); err != nil {
		t.Fatal(err)
	}
	if got := GatewayTitle("t3code", id); got != "Investigate the example project's build" {
		t.Fatalf("title = %q, want what the user typed after Codex's memory pass", got)
	}
}

// A title is looked for in a file's first gatewayTitleLines turns; Codex's
// memory asks aren't among them, however many Codex sent first
// (max_rollouts_per_startup goes to 128). Counted, they used those turns
// up, and a turn after them with no words of the user's (only tags) ended
// the search with no title; the tags-only turn is there because a turn
// with the user's words is taken whatever the count.
func TestGatewayTitlePastManyCodexMemoryAsks(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const id = "019a2b3c-4d5e-7f60-8a9b-0c1d2e3f4a5c"
	at := time.Now().UTC()
	for i := range gatewayTitleLines + 1 {
		if err := SaveGatewayTurn(codexMemoryTurn(id, fmt.Sprint(i), i%2 == 1, at)); err != nil {
			t.Fatal(err)
		}
	}
	tags := GatewayTurn{Agent: "t3code", Session: id, Time: at.Add(time.Second), Model: "gpt-5.5",
		Input: []Part{{Role: "user", Kind: "text", Text: "<environment_context>\n  <cwd>/home/u/proj</cwd>\n</environment_context>"}}}
	for _, turn := range []GatewayTurn{tags, codexUserTurn(id, at.Add(2*time.Second))} {
		if err := SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
	}
	if got := GatewayTitle("t3code", id); got != "Investigate the example project's build" {
		t.Fatalf("title past %d memory asks = %q, want what the user typed", gatewayTitleLines+1, got)
	}
}

// Memory asks are read past, but not without end: a file of nothing else
// is read 2*gatewayTitleLines lines at most (gatewayTitleRead), and then
// kept as titled "" for good, as a file whose first gatewayTitleLines
// turns hold nothing the user wrote is, not parsed again from its start
// each time it grows.
func TestGatewayTitleReadsMemoryAsksToALimit(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const id = "019a2b3c-4d5e-7f60-8a9b-0c1d2e3f4a5d"
	at := time.Now().UTC()
	for i := range 2 * gatewayTitleLines {
		if err := SaveGatewayTurn(codexMemoryTurn(id, fmt.Sprint(i), i%2 == 1, at)); err != nil {
			t.Fatal(err)
		}
	}
	if got := GatewayTitle("t3code", id); got != "" {
		t.Fatalf("title of only memory asks = %q", got)
	}
	path := filepath.Join(gatewayDir(), at.Format(time.DateOnly), gatewayIdentity("t3code", id), "turns.jsonl")
	if kept, ok := gatewayTitles.Load(path); !ok || kept != "" {
		t.Fatalf("a file of %d memory asks wasn't kept as titled \"\" (%v %v): it is parsed again each time it grows", 2*gatewayTitleLines, ok, kept)
	}
}

// A day's file of fewer memory asks than that (two by default, four with
// Codex's dual_write) has no title yet and isn't kept as titled; it is
// parsed again only once it grows, not on each poll, each ask holding a
// whole rollout. The file is rewritten here at the same size, as magpie
// never does (it only appends): a parse would see the change.
func TestGatewayTitleUntitledFileParsedOnce(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const id = "019a2b3c-4d5e-7f60-8a9b-0c1d2e3f4a60"
	at := time.Now().UTC()
	for i, v2 := range []bool{false, true} {
		if err := SaveGatewayTurn(codexMemoryTurn(id, fmt.Sprint(i), v2, at)); err != nil {
			t.Fatal(err)
		}
	}
	if got := GatewayTitle("t3code", id); got != "" {
		t.Fatalf("title of two memory asks = %q", got)
	}
	path := filepath.Join(gatewayDir(), at.Format(time.DateOnly), gatewayIdentity("t3code", id), "turns.jsonl")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.ReplaceAll(b, []byte("Analyze this rollout"), []byte("Analyse this rollout")), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := GatewayTitle("t3code", id); got != "" {
		t.Fatalf("a file that didn't grow was parsed again: title %q", got)
	}
}

// A file deleted (moved to the trash), cleared or pruned and recorded
// again at the same path is another file, even at the same size: it is
// parsed, not taken for the one read before.
func TestGatewayTitleUntitledFileRecreated(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const id = "019a2b3c-4d5e-7f60-8a9b-0c1d2e3f4a61"
	at := time.Now().UTC()
	for i, v2 := range []bool{false, true} {
		if err := SaveGatewayTurn(codexMemoryTurn(id, fmt.Sprint(i), v2, at)); err != nil {
			t.Fatal(err)
		}
	}
	if got := GatewayTitle("t3code", id); got != "" {
		t.Fatalf("title of two memory asks = %q", got)
	}
	path := filepath.Join(gatewayDir(), at.Format(time.DateOnly), gatewayIdentity("t3code", id), "turns.jsonl")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// moved away as DeleteGateway moves it to the trash, so the old file
	// lives on; then a file of the same size at the same path
	if err := os.Rename(path, filepath.Join(t.TempDir(), "trashed.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.ReplaceAll(b, []byte("Analyze this rollout"), []byte("Analyse this rollout")), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := GatewayTitle("t3code", id); !strings.HasPrefix(got, "Analyse this rollout") {
		t.Fatalf("a new file at the old path, of the old size, was taken for the old one: title %q", got)
	}
}

// The Sessions page shows every request magpie recorded of a session,
// Codex's memory pass among them; GatewayOwnTranscript, which memory
// reads, leaves the memory pass out, its answer too (#8070).
func TestGatewayOwnTranscriptLeavesOutCodexMemoryPass(t *testing.T) {
	gatewayHome(t)
	if err := SetGatewayRecording(true, false); err != nil {
		t.Fatal(err)
	}
	const id = "019a2b3c-4d5e-7f60-8a9b-0c1d2e3f4a5f"
	at := time.Now().UTC()
	ask := codexMemoryTurn(id, "a", false, at)
	ask.Output = []Part{{Role: "assistant", Kind: "text", Text: `{"raw_memory":"uses pnpm"}`}}
	v2 := codexMemoryTurn(id, "b", true, at.Add(time.Second))
	for _, turn := range []GatewayTurn{ask, v2, codexUserTurn(id, at.Add(2*time.Second))} {
		if err := SaveGatewayTurn(turn); err != nil {
			t.Fatal(err)
		}
	}
	text := func(tr Transcript) string {
		var b strings.Builder
		for _, p := range tr.Parts {
			b.WriteString(p.Role + ": " + p.Text + "\n")
		}
		return b.String()
	}
	all, err := GatewayTranscript("t3code", id)
	if err != nil || all.Captured != 3 || !strings.Contains(text(all), "Analyze this rollout") {
		t.Fatalf("the Sessions page's transcript left out the memory pass: %v %d %.300q", err, all.Captured, text(all))
	}
	own, err := GatewayOwnTranscript("t3code", id)
	got := text(own)
	if err != nil || own.Captured != 1 || strings.Contains(got, "Analyze this rollout") || strings.Contains(got, "raw_memory") || strings.Contains(got, "continued:") || !strings.Contains(got, "user: Investigate the example project's build") {
		t.Fatalf("own transcript: %v %d %.400q", err, own.Captured, got)
	}
}

func TestContainsFold(t *testing.T) {
	for _, c := range []struct {
		b, needle string
		want      bool
	}{
		{"The Redis cache", "redis", true},
		{"THE REDIS CACHE", "redis", true},
		{"rRedis", "redis", true},
		{"rediS", "redis", true},
		{"redi", "redis", false},
		{"Rxdis redix", "redis", false},
		{"登录失败", "登录", true},
		{"登", "登录", false},
		{"", "a", false},
		{"abc", "", true},
	} {
		if got := containsFold([]byte(c.b), []byte(c.needle)); got != c.want {
			t.Errorf("containsFold(%q, %q) = %v", c.b, c.needle, got)
		}
	}
}

// A search decodes only the lines holding the words, in either case, and
// still finds them in a Codex file as in a Claude one.
func TestSearchSessionReadsOnlyLinesWithTheWords(t *testing.T) {
	item := func(payload string) string {
		return `{"timestamp":"2026-09-20T10:00:00.000Z","type":"response_item","payload":` + payload + `}`
	}
	path := filepath.Join(t.TempDir(), "rollout-2026-09-20T10-00-00-0190aaaa-1111-7222-8333-444455556666.jsonl")
	lines := []string{
		item(`{"type":"message","role":"user","content":[{"type":"input_text","text":"List the files"}]}`),
		item(`{"type":"function_call_output","call_id":"c1","output":"` + strings.Repeat("noise ", 2000) + `"}`),
		item(`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"The ZEBRA crossing file is b.go."}]}`),
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Session{Agent: "codex", ID: "0190aaaa-1111-7222-8333-444455556666", Path: path}
	h, ok, err := SearchSession(context.Background(), s, NeedleOf("zebra"))
	if err != nil || !ok || h.Role != "assistant" || h.Match != "ZEBRA" || h.Before != "The " {
		t.Fatalf("codex hit: %+v %v %v", h, ok, err)
	}

	// read whole, every line's part is decoded; with the filter, only the
	// part of the line holding the words
	count := func(keep func([]byte) bool) int {
		n := 0
		if err := readTranscriptOf(s, keep, func(bool, Part) bool { n++; return true }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(nil); n != 3 {
		t.Fatalf("read whole: %d parts", n)
	}
	if n := count(func(b []byte) bool { return containsFold(b, []byte("zebra")) }); n != 1 {
		t.Fatalf("filtered: %d parts", n)
	}

	// a Claude line whose only match is in capitals is kept
	c := claudeFile(t, claudeTool, `{"type":"user","message":{"role":"user","content":"Use KUBERNETES now"},"uuid":"u2"}`)
	if h, ok, err := SearchSession(context.Background(), c, NeedleOf("kubernetes")); err != nil || !ok || h.Match != "KUBERNETES" {
		t.Fatalf("claude hit: %+v %v %v", h, ok, err)
	}
}
