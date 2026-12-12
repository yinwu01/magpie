package sessions

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// ocForkDB makes an OpenCode database as OpenCode 1.2's Session.fork leaves
// it: each copy a row with a new id (made at the fork, so after its
// original's) in the fork's session, the original's time.created in
// time_created and in data, its model, provider and tokens, a parentID of
// the fork's own, and nothing that names the original. As OpenCode writes
// them, the rows' data carry no id.
//
// ses_a ran on 09-20; ses_f, forked from it on 09-25, holds copies of both
// its replies and one reply of its own; ses_g, forked from ses_f on 09-26,
// holds a copy of ses_a's first reply. ses_h and ses_i are two forks of a
// session since deleted, each with a copy of its one reply. ses_b made a
// reply of its own in the very millisecond of ses_a's first, with other
// tokens. It returns the database and its path.
func ocForkDB(t *testing.T, data string) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(data, "opencode", "opencode.db")
	db := ocMakeEmpty(t, path, "")
	at := func(d, h int) int64 { return time.Date(2026, 9, d, h, 0, 0, 0, time.UTC).UnixMilli() }
	for _, s := range []struct {
		id string
		at int64
	}{{"ses_a", at(20, 0)}, {"ses_b", at(20, 0) + 1}, {"ses_f", at(25, 9)}, {"ses_g", at(26, 9)}, {"ses_h", at(27, 9)}, {"ses_i", at(27, 10)}} {
		if _, err := db.Exec("INSERT INTO session (id, project_id, parent_id, slug, directory, title, version, time_created, time_updated) VALUES (?, 'p', NULL, 's', ?, ?, '1.2.0', ?, ?)",
			s.id, "/work/"+s.id, s.id, s.at, s.at); err != nil {
			t.Fatal(err)
		}
	}
	user := func(created int64) string {
		return fmt.Sprintf(`{"role":"user","time":{"created":%d},"agent":"build","model":{"providerID":"anthropic","modelID":"claude-opus-5-5"}}`, created)
	}
	a1, a2, gone := at(20, 1), at(20, 2), at(19, 1)
	for _, m := range []struct {
		sid, id string
		at      int64
		data    string
	}{
		{"ses_a", "msg_a0", a1 - 1000, user(a1 - 1000)},
		{"ses_a", "msg_a1", a1, ocForkReply("msg_a0", a1, 1000, 100, 600)},
		{"ses_a", "msg_a2", a2, ocForkReply("msg_a0", a2, 200, 20, 0)},
		{"ses_b", "msg_b1", a1, ocForkReply("msg_b0", a1, 7, 3, 0)},
		{"ses_f", "msg_f0", a1 - 1000, user(a1 - 1000)},
		{"ses_f", "msg_f1", a1, ocForkReply("msg_f0", a1, 1000, 100, 600)},
		{"ses_f", "msg_f2", a2, ocForkReply("msg_f0", a2, 200, 20, 0)},
		{"ses_f", "msg_f3", at(25, 10), ocForkReply("msg_f0", at(25, 10), 50, 5, 0)},
		{"ses_g", "msg_g1", a1, ocForkReply("msg_g0", a1, 1000, 100, 600)},
		{"ses_h", "msg_h1", gone, ocForkReply("msg_h0", gone, 300, 30, 0)},
		{"ses_i", "msg_i1", gone, ocForkReply("msg_i0", gone, 300, 30, 0)},
	} {
		ocInsert(t, db, m.sid, m.id, m.at, m.at+30000, m.data)
	}
	return db, path
}

func ocForkReply(parent string, created int64, in, out, read int) string {
	return fmt.Sprintf(`{"role":"assistant","parentID":%q,"modelID":"claude-opus-5-5","providerID":"anthropic","mode":"build","path":{"cwd":"/work/oc","root":"/work/oc"},"cost":0,"tokens":{"input":%d,"output":%d,"reasoning":0,"cache":{"read":%d,"write":0}},"time":{"created":%d,"completed":%d}}`,
		parent, in, out, read, created, created+30000)
}

// A reply OpenCode's fork copied made no call: the session it was copied
// from counts it, once, on Usage and on Sessions. A fork's own replies,
// a copy whose original was already gone, and another session's reply in the same
// millisecond are counted (#5072).
func TestOpenCodeForkCopiesCountedOnce(t *testing.T) {
	inZone(t, 0)
	data, _ := setupMore(t)
	db, path := ocForkDB(t, data)

	got := map[string]Tokens{}
	n := map[string]int{}
	for _, c := range Calls(time.Time{}) {
		if c.Agent == "opencode" {
			v := got[c.Session]
			v.add(c.Tokens)
			got[c.Session] = v
			n[c.Session]++
		}
	}
	want := map[string]Tokens{
		"ses_a": {1200, 120, 600, 0, 0},
		"ses_b": {7, 3, 0, 0, 0},
		"ses_f": {50, 5, 0, 0, 0},
		"ses_h": {300, 30, 0, 0, 0},
	}
	wantN := map[string]int{"ses_a": 2, "ses_b": 1, "ses_f": 1, "ses_h": 1}
	for sid, w := range want {
		if got[sid] != w || n[sid] != wantN[sid] {
			t.Errorf("%s's calls: %d, %+v; want %d, %+v", sid, n[sid], got[sid], wantN[sid], w)
		}
	}
	for _, sid := range []string{"ses_g", "ses_i"} {
		if n[sid] != 0 {
			t.Errorf("%s holds only copies, and %d were counted: %+v", sid, n[sid], got[sid])
		}
	}

	s := statsAt(0, statsNow)
	for _, d := range []struct {
		date, sid string
		want      Tokens
	}{
		{"2026-09-20", "ses_a", Tokens{1200, 120, 600, 0, 0}},
		{"2026-09-20", "ses_b", Tokens{7, 3, 0, 0, 0}},
		{"2026-09-20", "ses_f", Tokens{}},
		{"2026-09-20", "ses_g", Tokens{}},
		{"2026-09-25", "ses_f", Tokens{50, 5, 0, 0, 0}},
		{"2026-09-19", "ses_h", Tokens{300, 30, 0, 0, 0}},
		{"2026-09-19", "ses_i", Tokens{}},
	} {
		if got, _ := usageOn(s, d.date, "/work/"+d.sid); got != d.want {
			t.Errorf("the Sessions page's %s for %s: %+v, want %+v", d.date, d.sid, got, d.want)
		}
	}

	// The lookup is read again when a row is added or a session deleted,
	// and not when OpenCode only writes to rows it has (a streamed part).
	key := func(data string) string {
		var m ocMessage
		_ = json.Unmarshal([]byte(data), &m)
		return ocForkKey(m)
	}
	a1 := time.Date(2026, 9, 20, 1, 0, 0, 0, time.UTC).UnixMilli()
	b2 := time.Date(2026, 9, 28, 1, 0, 0, 0, time.UTC).UnixMilli()
	was, stamp := ocForkOwners(path, db), ocStamp(path)
	if _, err := db.Exec("UPDATE message SET time_updated = time_updated + 1 WHERE id = 'msg_f3'"); err != nil {
		t.Fatal(err)
	}
	if ocStamp(path) == stamp {
		t.Fatal("the update did not move the database's stamp")
	}
	if now := ocForkOwners(path, db); reflect.ValueOf(now).Pointer() != reflect.ValueOf(was).Pointer() {
		t.Error("the lookup was read again for a write to a row it has")
	}
	if _, err := db.Exec("INSERT INTO session (id, project_id, slug, directory, title, version, time_created, time_updated) VALUES ('ses_j', 'p', 's', '/work/ses_j', 'ses_j', '1.2.0', ?, ?)", b2+60000, b2+60000); err != nil {
		t.Fatal(err)
	}
	ocInsert(t, db, "ses_b", "msg_b2", b2, b2+30000, ocForkReply("msg_b0", b2, 40, 4, 0))
	ocInsert(t, db, "ses_j", "msg_j1", b2, b2+30000, ocForkReply("msg_j0", b2, 40, 4, 0))
	if o := ocForkOwners(path, db)[key(ocForkReply("", b2, 40, 4, 0))]; o != "ses_b" {
		t.Errorf("a new fork's copy of ses_b's reply: owner %q, want ses_b", o)
	}
	for _, c := range Calls(time.Time{}) {
		if c.Session == "ses_j" {
			t.Errorf("ses_j holds only a copy, and a call was counted: %+v", c.Tokens)
		}
	}
	for _, q := range []string{"DELETE FROM message WHERE session_id = 'ses_a'", "DELETE FROM session WHERE id = 'ses_a'"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if o := ocForkOwners(path, db)[key(ocForkReply("", a1, 1000, 100, 600))]; o != "ses_f" {
		t.Errorf("ses_a's reply after ses_a was deleted: owner %q, want ses_f", o)
	}
}
