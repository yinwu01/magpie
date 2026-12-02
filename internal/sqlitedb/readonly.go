package sqlitedb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sync"
)

// OpenReadOnly opens another app's SQLite database at path to read it,
// adding no file to that app's folder. A read-only connection to a WAL
// database still makes its -wal and -shm files when they aren't there
// (#8652), so a WAL database is opened by what is beside it (How):
//
//   - no WAL, or an empty one with no index: the app has no connection
//     open and everything is in the database file. It is opened
//     immutable, which takes no locks and makes no file.
//   - a WAL and its index: the app is running. It is opened read-only in
//     place and reads what the app wrote last, through the index, as any
//     reader of the app's does.
//   - a WAL with rows and no index (the app stopped mid-write): the
//     database and its WAL are copied to a temp folder and the copy is
//     read. Closing the handle removes the copy.
//
// A database in rollback-journal mode makes no file when read, and is
// opened read-only in place, waiting out the app's own writes. The handle
// is pinged, so a database that can't be read is an error here.
func OpenReadOnly(path string) (*sql.DB, error) {
	const wait = "_pragma=busy_timeout(3000)"
	switch How(path) {
	case InPlace:
		return ping(sql.Open("sqlite", fileURL(path, "mode=ro&"+wait)))
	case Immutable:
		return ping(sql.Open("sqlite", fileURL(path, "mode=ro&immutable=1")))
	}
	dir, err := os.MkdirTemp("", "magpie-sqlite-")
	if err != nil {
		return nil, err
	}
	src := filepath.Join(dir, filepath.Base(path))
	if err = copyFile(path, src); err == nil {
		err = copyFile(path+"-wal", src+"-wal")
	}
	if err != nil {
		os.RemoveAll(dir)
		return nil, fmt.Errorf("can't copy %s to read it: %w", path, err)
	}
	return ping(sql.OpenDB(copyConnector{fileURL(src, wait), dir}), nil)
}

// How OpenReadOnly opens a database.
const (
	InPlace   = "in place"
	Immutable = "immutable"
	Copied    = "copied"
)

// How is how OpenReadOnly would open path now. A handle opened Immutable
// doesn't see what the app writes after the open, and one opened Copied
// reads the copy, so a reader that keeps a handle open opens it again
// once How says something else: the app started, or stopped.
func How(path string) string {
	if !isWAL(path) {
		return InPlace
	}
	wal, werr := os.Stat(path + "-wal")
	_, serr := os.Stat(path + "-shm")
	switch {
	case werr == nil && serr == nil:
		return InPlace
	case werr != nil || wal.Size() == 0:
		return Immutable
	}
	return Copied
}

// isWAL is whether the database file's header says WAL mode: its read
// and write versions are 2 (1 is rollback journal). A file whose header
// can't be read is not taken for one.
func isWAL(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var h [20]byte
	if _, err := io.ReadFull(f, h[:]); err != nil {
		return false
	}
	return string(h[:16]) == "SQLite format 3\x00" && h[18] == 2 && h[19] == 2
}

// fileURL is path's file: URL with query q: slashed, and on Windows with
// a slash before the drive (file:///C:/…), which SQLite would otherwise
// read as a host.
func fileURL(path, q string) string {
	p := filepath.ToSlash(path)
	if len(p) >= 2 && p[1] == ':' {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: q}).String()
}

func ping(db *sql.DB, err error) (*sql.DB, error) {
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// copyConnector opens a copy made to read, and removes it when the
// handle is closed (sql.DB.Close closes its connector).
type copyConnector struct{ dsn, dir string }

var sqliteDriver = sync.OnceValue(func() driver.Driver {
	db, _ := sql.Open("sqlite", "")
	defer db.Close()
	return db.Driver()
})

func (c copyConnector) Connect(context.Context) (driver.Conn, error) {
	return sqliteDriver().Open(c.dsn)
}

func (c copyConnector) Driver() driver.Driver { return sqliteDriver() }

func (c copyConnector) Close() error { return os.RemoveAll(c.dir) }

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
