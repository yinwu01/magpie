package sessions

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// OpenCode's fork (Session.fork, packages/opencode/src/session/index.ts at
// v1.2.0) copies every message before the fork point into a new session:
// a new id and session, the original's time, model, provider and tokens,
// and nothing that names the original. updateMessage writes time.created
// to the row's time_created, so a copy shares its original's. The copy
// made no call, and counting it counted the forked session's usage again
// on the day it ran, on Usage and on Sessions (#5072).
//
// A reply is keyed by what a copy keeps of it (ocForkKey). Of the rows
// with one key, the smallest id is the original: a copy's id is made at
// the fork, after its original's (Identifier.ascending). So a copy of a
// copy counts once, and a copy whose original's session was already
// gone counts.

// ocForkKey is what a fork's copy of a reply keeps of it; "" for a
// message no call is made of.
func ocForkKey(m ocMessage) string {
	t := m.Tokens
	if m.Role != "assistant" || t == nil || m.ModelID == "" || m.Time.Created == 0 {
		return ""
	}
	return fmt.Sprintf("%d:%d:%s:%s:%d/%d/%d/%d/%d", m.Time.Created, m.Time.Completed, m.ProviderID, m.ModelID,
		t.Input, t.Output, t.Reasoning, t.Cache.Read, t.Cache.Write)
}

// ocForks is the last reading of a database's copies: the session of each
// copied reply's original, by its key. It is kept while the database and
// its WAL are as they were (ocStamp), and after that while the largest
// message id and the count of sessions are (mark): OpenCode writes its
// WAL on every streamed part, but a copy is a new row with the largest
// id, and an original goes away with its session.
var ocForks struct {
	sync.Mutex
	stamp, mark string
	owner       map[string]string
}

// ocForkOwners are the sessions of the originals of copied replies in an
// OpenCode database, by key. Only rows whose time_created is in more than
// one session are read: one scan of the column, as time_created has no
// index, made only when a message or a session was added or a session
// deleted since the last.
func ocForkOwners(path string, db *sql.DB) map[string]string {
	stamp := ocStamp(path)
	ocForks.Lock()
	defer ocForks.Unlock()
	if stamp == ocForks.stamp && ocForks.owner != nil {
		return ocForks.owner
	}
	var top string
	var n int
	mark := ""
	if db.QueryRow(`SELECT COALESCE((SELECT MAX(id) FROM message), ''), (SELECT COUNT(*) FROM session)`).Scan(&top, &n) == nil {
		mark = fmt.Sprintf("%s|%s|%d", path, top, n)
	}
	if mark != "" && mark == ocForks.mark && ocForks.owner != nil {
		ocForks.stamp = stamp
		return ocForks.owner
	}
	owner := map[string]string{}
	rows, err := db.Query(`SELECT session_id, data FROM message WHERE time_created IN
		(SELECT time_created FROM message GROUP BY time_created HAVING COUNT(DISTINCT session_id) > 1)
		ORDER BY id`)
	if err != nil {
		return owner
	}
	defer rows.Close()
	for rows.Next() {
		var sid string
		var b []byte
		var m ocMessage
		if rows.Scan(&sid, &b) != nil || json.Unmarshal(b, &m) != nil {
			continue
		}
		if k := ocForkKey(m); k != "" && owner[k] == "" {
			owner[k] = sid
		}
	}
	if rows.Err() != nil {
		return owner
	}
	ocForks.stamp, ocForks.mark, ocForks.owner = stamp, mark, owner
	return owner
}

// ocForkCopied says whether a reply of session sid is a fork's copy of
// another session's.
func ocForkCopied(owner map[string]string, sid string, m ocMessage) bool {
	k := ocForkKey(m)
	return k != "" && owner[k] != "" && owner[k] != sid
}

// ocDBPath is the database of an OpenCode session's path, <db>#<session>.
func ocDBPath(p string) string {
	if i := strings.LastIndex(p, "#"); i >= 0 {
		return p[:i]
	}
	return p
}

func resetOCForks() {
	ocForks.Lock()
	ocForks.stamp, ocForks.mark, ocForks.owner = "", "", nil
	ocForks.Unlock()
}
