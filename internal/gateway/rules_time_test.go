package gateway

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A rule's hours are looked at as a turn begins, on the clock then: a turn
// begun inside them goes to its member and stays there for its tool
// rounds after they end; a turn begun outside them isn't the rule's (and the
// conversation goes where the group routes it then:
// TestRuleHoursOverGiveTheConversationBack).
func TestRuleTimeWindowAtTurnStart(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.Local) // a Tuesday
	ruleClock = func() time.Time { return now }
	t.Cleanup(func() { ruleClock = time.Now })
	s, a, b := ruled(t, provider.Rule{Use: "b/big", Time: &provider.TimeWindow{From: "09:00", To: "18:00", Days: []string{"mon", "tue", "wed", "thu", "fri"}}})
	post := func(body string, session string) (string, Route) {
		t.Helper()
		code, out := postAs(t, s, session, body)
		if code != 200 {
			t.Fatalf("%d %s", code, out)
		}
		return out, lastRoute(s)
	}
	// turn 1 begins inside the hours: the rule's member, the trace says why
	out, r := post(chat("hello", nil, 0, ""), "sess")
	if !strings.Contains(out, "from kb") || r.Rule == nil || r.Rule.N != 1 || r.Rule.Use != "b/big" || strings.Join(r.Rule.When, " · ") != "time 09:00–18:00 Mon–Fri" {
		t.Fatalf("turn 1: %s %+v", out, r.Rule)
	}
	// its tool rounds after the hours end stay where it began
	now = time.Date(2026, 9, 29, 18, 30, 0, 0, time.Local)
	out, r = post(chat("hello", nil, 1, ""), "sess")
	if !strings.Contains(out, "from kb") || !r.Rule.Held || r.Rule.N != 1 {
		t.Fatalf("turn 1 tool round: %s %+v", out, r.Rule)
	}
	// turn 2 begins after them: no rule, and the group goes in order, so
	// the conversation goes back to its first member
	if out, r = post(chat("hello", []string{"more"}, 0, ""), "sess"); !strings.Contains(out, "from ka") || r.Rule.N != 0 || r.Rule.Held {
		t.Fatalf("turn 2: %s %+v", out, r.Rule)
	}
	// nor another conversation's: the group's order
	if out, r = post(chat("hi", nil, 0, ""), "s2"); !strings.Contains(out, "from ka") || r.Rule.N != 0 {
		t.Fatalf("after hours: %s %+v", out, r.Rule)
	}
	// a turn begun before them stays off the rule when they open mid-turn
	now = time.Date(2026, 9, 30, 8, 59, 0, 0, time.Local)
	if out, r = post(chat("hello", nil, 0, ""), "s3"); !strings.Contains(out, "from ka") || r.Rule.N != 0 {
		t.Fatalf("before hours: %s %+v", out, r.Rule)
	}
	now = time.Date(2026, 9, 30, 9, 1, 0, 0, time.Local)
	if out, r = post(chat("hello", nil, 1, ""), "s3"); !strings.Contains(out, "from ka") || !r.Rule.Held || r.Rule.N != 0 {
		t.Fatalf("before hours, tool round: %s %+v", out, r.Rule)
	}
	// on a Saturday, the hours don't hold
	now = time.Date(2026, 10, 3, 10, 0, 0, 0, time.Local)
	if out, r = post(chat("hello", nil, 0, ""), "s4"); !strings.Contains(out, "from ka") || r.Rule.N != 0 {
		t.Fatalf("saturday: %s %+v", out, r.Rule)
	}
	if a.n() != 5 || b.n() != 2 {
		t.Fatalf("a %d b %d", a.n(), b.n())
	}
}

// A rule's hours set in a zone hold at that zone's hours, on a server
// whose clock reads UTC (gaubeebangeel on X: magpie on a cloud server, its
// user in Beijing, the hours 8 off): the instants here are UTC, as such a
// server has them, and the zone is one hours away from this computer's.
func TestRuleTimeWindowInItsZoneAtTurnStart(t *testing.T) {
	zone, loc := "", (*time.Location)(nil)
	for _, name := range []string{"Asia/Shanghai", "America/New_York"} {
		l, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		_, a := time.Date(2026, 9, 29, 12, 0, 0, 0, l).Zone()
		_, b := time.Date(2026, 9, 29, 12, 0, 0, 0, l).In(time.Local).Zone()
		if d := a - b; d >= 4*3600 || d <= -4*3600 {
			zone, loc = name, l
			break
		}
	}
	if loc == nil {
		t.Fatal("no zone far from this computer's")
	}
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, loc).UTC() // Tuesday 10:00 there
	ruleClock = func() time.Time { return now }
	t.Cleanup(func() { ruleClock = time.Now })
	s, a, b := ruled(t, provider.Rule{Use: "b/big", Time: &provider.TimeWindow{From: "09:00", To: "18:00", Days: []string{"mon", "tue", "wed", "thu", "fri"}, Zone: zone}})
	post := func(session string) (string, Route) {
		t.Helper()
		code, out := postAs(t, s, session, chat("hello", nil, 0, ""))
		if code != 200 {
			t.Fatalf("%d %s", code, out)
		}
		return out, lastRoute(s)
	}
	out, r := post("s1")
	if !strings.Contains(out, "from kb") || r.Rule == nil || r.Rule.N != 1 || strings.Join(r.Rule.When, " · ") != "time 09:00–18:00 Mon–Fri ("+zone+")" {
		t.Fatalf("10:00 in %s: %s %+v", zone, out, r.Rule)
	}
	// 8:30 there is outside, whatever the server's clock says
	now = time.Date(2026, 9, 29, 8, 30, 0, 0, loc).UTC()
	if out, r = post("s2"); !strings.Contains(out, "from ka") || r.Rule.N != 0 {
		t.Fatalf("08:30 in %s: %s %+v", zone, out, r.Rule)
	}
	// 17:30 there is inside
	now = time.Date(2026, 9, 29, 17, 30, 0, 0, loc).UTC()
	if out, r = post("s3"); !strings.Contains(out, "from kb") || r.Rule.N != 1 {
		t.Fatalf("17:30 in %s: %s %+v", zone, out, r.Rule)
	}
	if a.n() != 1 || b.n() != 2 {
		t.Fatalf("a %d b %d", a.n(), b.n())
	}
}

// A conversation a rule's hours sent to its member goes where the group
// routes it once they are over, whatever that member cached (MinglunZhu on
// X: a cheaper provider at night, the usual one by day). Kept by its cache,
// a Claude Code session begun at night stayed on the night's provider all
// day in a group routed Smart. Session, the user's own, keeps it.
func TestRuleHoursOverGiveTheConversationBack(t *testing.T) {
	for _, tc := range []struct {
		routing, mode, day string // where turn 2, by day, goes
		why                string
	}{
		{"", "", "from ka", "hours"},
		{"", provider.AffinitySession, "from kb", "session"},
	} {
		t.Run(tc.routing+"/"+tc.mode, func(t *testing.T) {
			now := time.Date(2026, 9, 29, 23, 0, 0, 0, time.Local) // a Tuesday night
			ruleClock = func() time.Time { return now }
			t.Cleanup(func() { ruleClock = time.Now })
			night := provider.Rule{Use: "b/big", Time: &provider.TimeWindow{From: "22:00", To: "08:00"}}
			s, a, b := ruled(t, night)
			g := provider.Group{Name: "R", Members: []string{"a/small", "b/big"}, Routing: tc.routing, Affinity: tc.mode, Rules: []provider.Rule{night}}
			if err := provider.SaveGroup(g); err != nil {
				t.Fatal(err)
			}
			post := func(body string) (string, Route) {
				t.Helper()
				code, out := postAs(t, s, "sess", body)
				if code != 200 {
					t.Fatalf("%d %s", code, out)
				}
				return out, lastRoute(s)
			}
			// turn 1, at night: the rule's member
			if out, r := post(chat("hello", nil, 0, "")); !strings.Contains(out, "from kb") || r.Rule.N != 1 {
				t.Fatalf("night: %s %+v", out, r.Rule)
			}
			// its tool round past 08:00 stays where the turn began
			now = time.Date(2026, 9, 30, 8, 1, 0, 0, time.Local)
			if out, r := post(chat("hello", nil, 1, "")); !strings.Contains(out, "from kb") || !r.Rule.Held {
				t.Fatalf("tool round: %s %+v", out, r.Rule)
			}
			// turn 2, by day, a minute later: the vendor read 2500 tokens of
			// it from its cache, and the hours are over
			now = time.Date(2026, 9, 30, 8, 2, 0, 0, time.Local)
			out, r := post(chat("hello", []string{"more"}, 0, ""))
			if !strings.Contains(out, tc.day) || r.Rule.N != 0 || r.Affinity == nil || r.Affinity.Why != tc.why {
				t.Fatalf("day: %s rule %+v affinity %+v", out, r.Rule, r.Affinity)
			}
			if tc.why == "hours" && r.Rule.Ended != 1 {
				t.Fatalf("the trace names the rule whose hours ended: %+v", r.Rule)
			}
			// and the day's turns after it keep the day's member by its cache
			out, r = post(chat("hello", []string{"more", "again"}, 0, ""))
			if !strings.Contains(out, tc.day) || r.Rule.Ended != 0 {
				t.Fatalf("turn 3: %s rule %+v affinity %+v", out, r.Rule, r.Affinity)
			}
			if a.n()+b.n() != 4 {
				t.Fatalf("a %d b %d", a.n(), b.n())
			}
		})
	}
}

// The same give-back for a time rule in a group in the group (#5977): the
// rule's hit one level down said its hours were over (RuleHit.Ended), but
// only the outer group's own hit reached affine, and the outer group's
// cache affinity kept the conversation on the night's member all day. An
// outer rule naming the group doesn't change that. A rule of the group's
// that can match by day and names the night's member keeps it there by
// its cache, as before (keepsByDay); one that names another member moves
// it there.
func TestNestedRuleHoursOverGiveTheConversationBack(t *testing.T) {
	night := provider.Rule{Use: "b/big", Time: &provider.TimeWindow{From: "22:00", To: "08:00"}}
	for _, tc := range []struct {
		name         string
		outer, inner []provider.Rule
		day, why     string // where turn 2, by day, goes, and the affinity's why
		n, ended     int    // the nested rule turn 2 matched, and the one whose hours ended
	}{
		{"plain", nil, []provider.Rule{night}, "from ka", "hours", 0, 1},
		{"outer rule", []provider.Rule{{Use: "group/night", Tokens: 1}}, []provider.Rule{night}, "from ka", "hours", 0, 1},
		{"day rule", nil, []provider.Rule{night, {Use: "b/big", Tokens: 1}}, "from kb", "cache", 2, 0},
		{"day rule elsewhere", nil, []provider.Rule{night, {Use: "a/small", Tokens: 1}}, "from ka", "hours", 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 9, 29, 23, 0, 0, 0, time.Local) // a Tuesday night
			ruleClock = func() time.Time { return now }
			t.Cleanup(func() { ruleClock = time.Now })
			s, a, b := ruled(t)
			if err := provider.SaveGroup(provider.Group{Name: "night", Members: []string{"a/small", "b/big"}, Rules: tc.inner}); err != nil {
				t.Fatal(err)
			}
			if err := provider.SaveGroup(provider.Group{Name: "R", Members: []string{"group/night"}, Rules: tc.outer}); err != nil {
				t.Fatal(err)
			}
			post := func(body string) (string, Route) {
				t.Helper()
				code, out := postAs(t, s, "sess", body)
				if code != 200 {
					t.Fatalf("%d %s", code, out)
				}
				return out, lastRoute(s)
			}
			nested := func(r Route) (n, ended int) {
				if len(r.Nested) != 1 || r.Nested[0].Rule == nil {
					return -1, -1
				}
				return r.Nested[0].Rule.N, r.Nested[0].Rule.Ended
			}
			// turn 1, at night: the nested group's rule sends it to its member
			if out, r := post(chat("hello", nil, 0, "")); !strings.Contains(out, "from kb") {
				n, ended := nested(r)
				t.Fatalf("night: %s nested rule %d ended %d", out, n, ended)
			}
			// its tool round past 08:00 stays where the turn began
			now = time.Date(2026, 9, 30, 8, 1, 0, 0, time.Local)
			if out, _ := post(chat("hello", nil, 1, "")); !strings.Contains(out, "from kb") {
				t.Fatalf("tool round: %s", out)
			}
			// turn 2, by day, a minute later: the vendor read 2500 tokens
			// of it from its cache, and the nested rule's hours are over
			now = time.Date(2026, 9, 30, 8, 2, 0, 0, time.Local)
			out, r := post(chat("hello", []string{"more"}, 0, ""))
			if n, ended := nested(r); !strings.Contains(out, tc.day) || r.Affinity == nil || r.Affinity.Why != tc.why || n != tc.n || ended != tc.ended {
				t.Fatalf("day: %s affinity %+v nested rule %d ended %d", out, r.Affinity, n, ended)
			}
			// and the day's turns after it keep the day's member by its cache
			out, r = post(chat("hello", []string{"more", "again"}, 0, ""))
			if n, ended := nested(r); !strings.Contains(out, tc.day) || r.Affinity == nil || r.Affinity.Why != "cache" || ended != 0 {
				t.Fatalf("turn 3: %s affinity %+v nested rule %d ended %d", out, r.Affinity, n, ended)
			}
			if a.n()+b.n() != 4 {
				t.Fatalf("a %d b %d", a.n(), b.n())
			}
		})
	}
}

// Only the record of the group in the group that sent the conversation to
// the one that answered it last gives it back (#5977): a group's record
// stays as it was while the conversation's turns go elsewhere. Nor does a
// group with another rule that can match now and names the same member
// (keepsByDay): the conversation then stays on the key or account it is
// cached on, as it did before.
func TestNestedHoursOverReadsTheAnswerersGroup(t *testing.T) {
	fresh(t)
	now := time.Date(2026, 9, 30, 8, 2, 0, 0, time.Local)
	ruleClock = func() time.Time { return now }
	t.Cleanup(func() { ruleClock = time.Now })
	nightRule := provider.Rule{Use: "b/big", Time: &provider.TimeWindow{From: "22:00", To: "08:00"}}
	night := provider.Group{ID: "group/night", Name: "night", Rules: []provider.Rule{nightRule}}
	ms := []provider.Member{{ID: "b/big", Provider: provider.Provider{ID: "b"}, Model: "big", Path: []string{"group/night", "b/big"}, Via: []provider.Group{night}}}
	with := func(r provider.Rule) []provider.Member {
		g := night
		g.Rules = []provider.Rule{nightRule, r}
		m := ms[0]
		m.Via = []provider.Group{g}
		return []provider.Member{m}
	}
	turnRules.Lock()
	turnRules.m["outer>group/night"] = turnRule{turn: 1, use: "b/big", n: 1, at: now.Add(-3 * time.Minute), by: answeredBy{model: "big", rest: "b"}}
	turnRules.Unlock()
	t.Cleanup(func() {
		turnRules.Lock()
		delete(turnRules.m, "outer>group/night")
		turnRules.Unlock()
	})
	for i, tc := range []struct {
		name        string
		ms          []provider.Member
		rest, model string
		want        bool
	}{
		{"night's member answered last", ms, "b", "big", true},
		{"another did since, outside the group", ms, "a", "small", false},
		{"a day rule names it", with(provider.Rule{Use: "b/big", Tokens: 1}), "b", "big", false},
		{"a day rule names it after another", with(provider.Rule{Use: "a/small", More: []string{"b/big"}, Tokens: 1}), "b", "big", false},
		{"a rule of other hours names it", with(provider.Rule{Use: "b/big", Time: &provider.TimeWindow{From: "12:00", To: "13:00"}}), "b", "big", true},
		{"a paused rule names it", with(provider.Rule{Use: "b/big", Tokens: 1, Pause: true}), "b", "big", true},
		{"a day rule names another", with(provider.Rule{Use: "a/small", Tokens: 1}), "b", "big", true},
	} {
		key := fmt.Sprintf("test-5977-%d", i)
		sticks.Lock()
		sticks.m[key] = stick{rest: tc.rest, who: tc.rest, model: tc.model, turn: 1, at: time.Now()}
		sticks.Unlock()
		t.Cleanup(func() {
			sticks.Lock()
			delete(sticks.m, key)
			sticks.Unlock()
		})
		if got := nestedHoursOver("outer", tc.ms, key); got != tc.want {
			t.Fatalf("%s (answered by %s/%s): %v, want %v", tc.name, tc.rest, tc.model, got, tc.want)
		}
	}
}
