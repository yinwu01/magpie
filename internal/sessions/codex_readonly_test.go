package sessions

import (
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// cxFiles is what the files in a folder hold: each one's bytes and time.
func cxFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if !e.Type().IsRegular() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		i, _ := e.Info()
		out[e.Name()] = string(b) + "\x00" + i.ModTime().String()
	}
	return out
}

// Reading a Codex folder's state database with Codex closed leaves the
// folder as it was: no state_5.sqlite-wal or -shm made beside it (#8652).
// Codex keeps it in WAL mode, and a read-only open of a WAL database
// whose WAL is gone makes both. Each reader of it is checked.
func TestCodexStateReadsLeaveTheFolderAsItWas(t *testing.T) {
	codex := filepath.Join(t.TempDir(), ".codex")
	p := filepath.Join(codex, "state_5.sqlite")
	os.MkdirAll(codex, 0o755)
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
		t.Fatal(err)
	}
	cxExecFile(t, db, "state_5.sql")
	first := filepath.Join(codex, "sessions", "2026", "09", "20", "rollout-2026-09-20T15-48-28-"+mgCX+".jsonl")
	other := filepath.Join(codex, "sessions", "2026", "09", "21", "rollout-2026-09-21T10-00-00-"+cxOther+".jsonl")
	os.MkdirAll(filepath.Dir(other), 0o755)
	if err := os.WriteFile(other, []byte(`{"timestamp":"2026-09-21T10:00:00.000Z","type":"session_meta","payload":{"id":"`+cxOther+`","cwd":"/work/other"}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ id, path, history string }{{mgCX, first, "legacy"}, {cxOther, other, "paginated"}} {
		if _, err := db.Exec(`INSERT INTO threads (id, rollout_path, created_at, updated_at, source, model_provider, cwd, title, sandbox_policy, approval_mode, cli_version, first_user_message, preview, history_mode) VALUES (?, ?, 1790524108, 1790524300, 'vscode', 'openai', '/work/app', 'Fix the parser', '{"type":"workspace-write"}', 'on-request', '0.165.0-alpha.1.2', 'Fix the parser', 'Fix the parser', ?)`, r.id, r.path, r.history); err != nil {
			t.Fatal(err)
		}
	}
	// Codex quits: its last connection checkpoints and removes the WAL
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	before := cxFiles(t, codex)
	if _, ok := before["state_5.sqlite-wal"]; ok {
		t.Fatal("the WAL is still there after Codex closed it")
	}
	for _, r := range []struct {
		name string
		read func() bool // whether it read what is there; true for those that find nothing to do
	}{
		{"codexGoneThreads", func() bool { return codexGoneThreads(codex)[mgCX] }},
		{"CodexThreadProviders", func() bool { return slices.Contains(CodexThreadProviders(codex), "openai") }},
		{"codexThreadsOn", func() bool { return len(codexThreadsOn(codex, "openai")) == 2 }},
		{"CodexThreadsBy", func() bool { ts, _ := CodexThreadsBy(codex, "openai"); return len(ts) == 2 }},
		{"CodexThreadsBusyOnBut", func() bool { CodexThreadsBusyOnBut(codex, "openai", nil); return true }},
		{"codexSavedProvider", func() bool { return codexSavedProvider(codex, cxOther, other) == "openai" }},
		{"readPagedProviders", func() bool { return readPagedProviders(p)[cxOther] == "openai" }},
		{"RelabelCodexThreads", func() bool {
			ids, err := RelabelCodexThreads(codex, "nobody", "nobodx")
			return ids == nil && err == nil
		}},
		{"MoveRecentCodexThreads", func() bool {
			moved, _, err := MoveRecentCodexThreads(codex, "nobody", "magpie", time.Time{}, 1<<20)
			return moved == nil && err == nil
		}},
	} {
		if !r.read() {
			t.Errorf("%s didn't read the state database", r.name)
		}
		if after := cxFiles(t, codex); !maps.Equal(before, after) {
			t.Errorf("%s changed Codex's folder:\n%v\n%v", r.name, slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
			// as Codex closed it again, for the next reader
			os.Remove(p + "-wal")
			os.Remove(p + "-shm")
		}
	}
}
