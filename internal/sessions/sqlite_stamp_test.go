package sessions

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// writtenWithinATick has read see each value written over in place in
// the SQLite database at path, as another app writes it (values of one
// length, with no spaces): a write and a read, a second write of the same
// size and a read 1s later, then a third and a read 3s later. The files'
// times are put back after each write to what the first read saw, as
// writes within one tick leave them (Linux stamps files from a clock a few
// milliseconds coarse), and sqliteStamp's clock (stampNow) is set for each
// read: at the stamp, 1s past it (still fresh), and 3s past it (settled).
// The third read must see the third write though its stamp is settled
// and the same as the second read's: that read was made fresh. In WAL mode
// (wal) the writes go to the -wal alone: the log is grown first and
// started again from its top (a checkpoint), so the writes fall inside the
// extent it had and keep its size, and the database is stamped an hour
// old, so only the -wal tells them. Nothing here waits on the real clock.
func writtenWithinATick(t *testing.T, path string, wal bool, write func(db *sql.DB, v string) error, read func() string) {
	t.Helper()
	mode := ""
	if wal {
		mode = "?_pragma=journal_mode(WAL)"
	}
	db, err := sql.Open("sqlite", path+mode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	put := func(v string) {
		t.Helper()
		if err := write(db, v); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{path}
	if wal {
		for _, v := range []string{"grown-1", "grown-2", "grown-3"} {
			put(v)
		}
		if _, err := db.Exec(`PRAGMA wal_checkpoint(RESTART)`); err != nil {
			t.Fatal(err)
		}
		files = append(files, path+"-wal")
	}
	now := time.Now()
	t.Cleanup(func() { stampNow = time.Now })
	stamp := func() {
		t.Helper()
		for _, p := range files {
			at := now
			if wal && p == path {
				at = now.Add(-time.Hour)
			}
			if err := os.Chtimes(p, at, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	sizes := func() (n []int64) {
		for _, p := range files {
			fi, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			n = append(n, fi.Size())
		}
		return n
	}
	var was []int64
	for i, step := range []struct {
		v     string
		after time.Duration
	}{{"first-written", 0}, {"again-written", time.Second}, {"third-written", 3 * time.Second}} {
		put(step.v)
		stamp()
		if i == 0 {
			was = sizes()
		} else if got := sizes(); !slices.Equal(got, was) {
			t.Fatalf("%s: sizes %v, were %v", step.v, got, was)
		}
		at := now.Add(step.after)
		stampNow = func() time.Time { return at }
		if got := read(); got != step.v {
			t.Fatalf("read %s after the stamp: %q, want %q", step.after, got, step.v)
		}
	}
}

// #8088: what other readers keep of another app's SQLite database by its
// stamp is read again when a value is written over in place within a
// clock tick of a read: Codex's paginated threads' providers, ZCode's task
// titles and PI-Desktop's chat titles.
func TestStampedReadersWrittenWithinATick(t *testing.T) {
	exec := func(t *testing.T, path string, qs ...string) {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, q := range qs {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name string
		// put makes the database with a row whose value is "none", and
		// says where it is, the update that writes it over, and how it is
		// read back
		put func(t *testing.T) (path, update string, read func() string)
	}{
		{"codex paged threads", func(t *testing.T) (string, string, func() string) {
			home := t.TempDir()
			p := filepath.Join(home, "state_5.sqlite")
			exec(t, p, `CREATE TABLE threads (id TEXT PRIMARY KEY, model_provider TEXT NOT NULL, history_mode TEXT)`,
				`INSERT INTO threads VALUES ('paged', 'none', 'paginated')`)
			return p, `UPDATE threads SET model_provider = ? WHERE id = 'paged'`, func() string { return codexPagedProviders(home)["paged"] }
		}},
		{"zcode task titles", func(t *testing.T) (string, string, func() string) {
			setupAgents(t)
			p := zcodeTasksPath()
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			exec(t, p, `CREATE TABLE tasks (workspace_key TEXT NOT NULL, task_id TEXT NOT NULL, title TEXT NOT NULL DEFAULT '', updated_at INTEGER NOT NULL, deleted INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (workspace_key, task_id))`,
				`INSERT INTO tasks VALUES ('w', 'sess_zc', 'none', 1790496000000, 0)`)
			return p, `UPDATE tasks SET title = ? WHERE task_id = 'sess_zc'`, func() string { task, _ := zcodeTaskOf("sess_zc"); return task.title }
		}},
		{"pi-desktop chat titles", func(t *testing.T) (string, string, func() string) {
			dir := t.TempDir()
			t.Setenv("PI_DESKTOP_DATA_DIR", dir)
			held := piDesktopTitlesHeld
			piDesktopTitlesHeld = 0
			t.Cleanup(func() { piDesktopTitlesHeld = held; piDesktopTitles.names, piDesktopTitles.stamp = nil, "" })
			p := filepath.Join(dir, "pi.sqlite")
			exec(t, p, piDesktopSchema, `INSERT INTO sessions (id, title, created_at, updated_at) VALUES ('chat_pi', 'none', 1, 1)`)
			return p, `UPDATE sessions SET title = ? WHERE id = 'chat_pi'`, func() string { return PIDesktopTitles([]string{"chat_pi"})["chat_pi"] }
		}},
	} {
		for _, wal := range []bool{false, true} {
			t.Run(c.name+map[bool]string{false: "/rollback", true: "/wal"}[wal], func(t *testing.T) {
				path, update, read := c.put(t)
				writtenWithinATick(t, path, wal, func(db *sql.DB, v string) error {
					_, err := db.Exec(update, v)
					return err
				}, read)
			})
		}
	}
}
