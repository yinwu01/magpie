package sessions

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// A database the call readers keep open (withOCCallDB) follows its app:
// opened while the app was closed, it is read as it was then (immutable,
// so nothing is made beside it), and once the app has started and
// written, the next read sees what the app wrote, even with the first
// handle still in use by another read.
func TestCallHandleFollowsTheAppStarting(t *testing.T) {
	dir := t.TempDir()
	// before the folder is removed: the handle keeps the database open
	t.Cleanup(resetOCCalls)
	p := filepath.Join(dir, "opencode.db")
	app, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	app.SetMaxOpenConns(1)
	for _, s := range []string{"PRAGMA journal_mode = WAL", "CREATE TABLE message (id TEXT)", "INSERT INTO message VALUES ('m1')"} {
		if _, err := app.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	app.Close() // the app quits
	count := func() int {
		t.Helper()
		n := -1
		if !withOCCallDB(p, func(db *sql.DB) {
			if err := db.QueryRow(`SELECT count(*) FROM message`).Scan(&n); err != nil {
				t.Fatal(err)
			}
		}) {
			t.Fatal("couldn't open the database")
		}
		return n
	}
	if n := count(); n != 1 {
		t.Fatalf("read %d messages with the app closed, want 1", n)
	}
	if _, err := os.Stat(p + "-wal"); err == nil {
		t.Fatal("reading the closed database made a -wal beside it")
	}

	// a read under way from before the app starts to after it wrote
	// keeps the first handle in use
	held, done, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		withOCCallDB(p, func(*sql.DB) { close(held); <-done })
	}()
	<-held

	// the app starts again and writes a message, which stays in its WAL
	app, err = sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	app.SetMaxOpenConns(1)
	for _, s := range []string{"PRAGMA wal_autocheckpoint = 0", "INSERT INTO message VALUES ('m2')"} {
		if _, err := app.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	n := count()
	close(done)
	<-finished
	if n != 2 {
		t.Fatalf("read %d messages after the app wrote its second, want 2", n)
	}
}
