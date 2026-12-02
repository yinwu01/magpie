package provider

import (
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// roFolder is what a folder holds: each file's bytes and time. A -shm's
// bytes are left out: a reader of a running app's database writes its read
// marks there, as every reader of it does.
func roFolder(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		i, _ := e.Info()
		out[e.Name()] = string(b) + "\x00" + i.ModTime().String()
		if strings.HasSuffix(e.Name(), "-shm") {
			out[e.Name()] = ""
		}
	}
	return out
}

// roMakeDB writes an app's database at dir/app.db in the journal mode
// given, with a row, and closes it, as an app that quit leaves it.
func roMakeDB(t *testing.T, dir, mode string) string {
	t.Helper()
	p := filepath.Join(dir, "app.db")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, s := range []string{"PRAGMA journal_mode = " + mode, "CREATE TABLE notes (text TEXT)", "INSERT INTO notes VALUES ('first')"} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	return p
}

// roRead reads the notes through OpenReadOnly and closes it.
func roRead(t *testing.T, p string) []string {
	t.Helper()
	db, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT text FROM notes ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func roCopy(t *testing.T, from, to string, names ...string) {
	t.Helper()
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(from, n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(to, n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Reading another app's database leaves its folder as it was: no -wal or
// -shm made beside a WAL database the app closed (#8652), whether its WAL
// is gone, left empty, or left with rows and no index (the app stopped
// mid-write), nor beside one in rollback-journal mode. A running app's
// database is read in place, with what its WAL holds. A copy made to read
// is gone once the handle is closed.
func TestOpenReadOnlyLeavesTheFolderAsItWas(t *testing.T) {
	tmp := t.TempDir()
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, tmp)
	}
	check := func(name, dir string, want ...string) {
		t.Helper()
		before := roFolder(t, dir)
		if got := roRead(t, filepath.Join(dir, "app.db")); !slices.Equal(got, want) {
			t.Errorf("%s: read %q, want %q", name, got, want)
		}
		if after := roFolder(t, dir); !maps.Equal(before, after) {
			t.Errorf("%s: the app's folder changed:\n%v\n%v", name, slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
		}
		if left, _ := os.ReadDir(tmp); len(left) > 0 {
			t.Errorf("%s: %d files left in the temp folder", name, len(left))
		}
	}

	stopped := t.TempDir()
	roMakeDB(t, stopped, "WAL")
	check("WAL, app quit", stopped, "first")

	// an empty WAL another reader left, and no index
	empty := t.TempDir()
	roCopy(t, stopped, empty, "app.db")
	if err := os.WriteFile(filepath.Join(empty, "app.db-wal"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	check("WAL, empty -wal", empty, "first")

	// the app running: its connection open, a row only in the WAL
	running := t.TempDir()
	p := roMakeDB(t, running, "WAL")
	w, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	w.SetMaxOpenConns(1)
	for _, s := range []string{"PRAGMA wal_autocheckpoint = 0", "INSERT INTO notes VALUES ('second')"} {
		if _, err := w.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	check("WAL, app running", running, "first", "second")

	// stopped mid-write: the database and its WAL, no index
	crashed := t.TempDir()
	roCopy(t, running, crashed, "app.db", "app.db-wal")
	check("WAL, app stopped mid-write", crashed, "first", "second")

	journal := t.TempDir()
	roMakeDB(t, journal, "DELETE")
	check("rollback journal", journal, "first")
}

// A database in rollback-journal mode is read under the app's locks: with
// the app part way through rewriting its rows, some of them already
// written into the database file, the read waits its busy_timeout (3s)
// on the app's lock and ends busy, never with a rewritten row. Opened
// immutable, which takes no locks, it would read them.
func TestOpenReadOnlyWaitsOutARollbackJournalWrite(t *testing.T) {
	p := roMakeDB(t, t.TempDir(), "DELETE")
	w, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	w.SetMaxOpenConns(1)
	for _, s := range []string{
		"WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 400) INSERT INTO notes SELECT 'row ' || i || ' ' || hex(zeroblob(1500)) FROM n",
		// a small cache, so the rewrite spills into the database file
		"PRAGMA cache_size = 1",
		"BEGIN IMMEDIATE",
		"UPDATE notes SET text = 'not committed ' || text",
	} {
		if _, err := w.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	defer w.Exec("ROLLBACK")
	locked := func(err error) bool {
		return strings.Contains(err.Error(), "locked") || strings.Contains(err.Error(), "busy")
	}
	db, err := OpenReadOnly(p)
	if err != nil {
		if !locked(err) {
			t.Fatal(err)
		}
		return
	}
	defer db.Close()
	var n int
	err = db.QueryRow(`SELECT count(*) FROM notes WHERE text LIKE 'not committed %'`).Scan(&n)
	switch {
	case err != nil && locked(err):
	case err != nil:
		t.Fatalf("read the app's rows part way through its write: %v", err)
	case n != 0:
		t.Fatalf("read %d rows the app hasn't committed", n)
	}
}
