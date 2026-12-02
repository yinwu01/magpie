package gateway

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// A plugin binds a window to its own ids of the models it counts
// (plugin.UsageWindow's models and notModels). A model the user lists by
// an id of their own (SetModelID: the plugin's openrouter-4o listed as
// claude-opus-5.5) is asked for by that id, and routing reads the
// account's windows by the plugin's id behind it (#8661): an account whose
// week is used up for the model goes behind one with room, and a cap the
// user set holds it, and near it too. The account is out for that model
// alone while its five hours have room (pooled), the week is the part of
// it the model draws on (spendsOn), and a week used up that the account
// goes on past on its credits says so (pastWindows). A model the week
// leaves out (notModels), listed by
// an id of the user's too, is held by it no more than by its own id. A
// key's windows count a model as it is listed (a quota group, picked
// from the list), and stay read so.
func TestListedModelReadsThePluginsWindow(t *testing.T) {
	fresh(t)
	forgetRouting()
	s := settings.Load()
	s.ModelIDs = map[string]string{"relay/claude-opus-5.5": "openrouter-4o", "relay/my-free": "openrouter-free", "keys/my-model": "vendor-model", "mini/my-sonnet": "claude/claude-sonnet-5"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	reset := now.Add(3 * 24 * time.Hour).UTC().Format(time.RFC3339)
	weekOf := func(used, bound string) string {
		return `{"name":"Week","used":` + used + `,"span":604800,"resetsAt":"` + reset + `",` + bound + `}`
	}
	usage := func(ws string) provider.Allowance {
		return provider.PluginAllowanceForTest([]byte(`{"windows":[`+ws+`]}`), now)
	}
	week := func(used, bound string) provider.Allowance { return usage(weekOf(used, bound)) }
	bound := `"models":["openrouter-4o","openrouter-max"]`
	al := map[string]provider.Allowance{
		"spent@relay":   week("100", bound),
		"room@relay":    week("10", bound),
		"capped@relay":  week("90", bound),
		"paid@relay":    week("100", `"notModels":["openrouter-free"]`),
		"hours@relay":   usage(`{"name":"5 hours","used":10,"span":18000,"resetsAt":"` + reset + `"},` + weekOf("100", bound)),
		"credits@relay": week("100", bound+`,"credits":true`),
		"turn@relay":    week("78", bound),
	}
	old := allowances
	t.Cleanup(func() { allowances = old })
	allowances = func(agent string) map[string]provider.Allowance {
		if agent != "plugin:relay" {
			return nil
		}
		return al
	}
	acct := func(u string) provider.Provider {
		return provider.Provider{ID: "relay", Account: &provider.Account{Agent: "plugin:relay", User: u}}
	}
	cand := func(u, model string) candidate { return candidate{p: acct(u), model: model, rest: "relay#" + u} }
	if own := acct("room@relay").OwnModelID("claude-opus-5.5"); own != "openrouter-4o" {
		t.Fatalf("OwnModelID(claude-opus-5.5) = %q", own)
	}
	p := provider.Provider{ID: "relay"}
	for _, model := range []string{"claude-opus-5.5", "openrouter-4o"} {
		out, wg := weigh(p, []candidate{cand("spent@relay", model), cand("room@relay", model)}, model, provider.Chat)
		if out[0].p.Account.User != "room@relay" {
			t.Errorf("%s: %s first, want the account with room in its week", model, out[0].p.Account.User)
		}
		if w := weighed(cand("spent@relay", model), p, wg, false, provider.Chat); w.Used != 100 {
			t.Errorf("%s: the spent account is traced %v%% used, want 100", model, w.Used)
		}
	}

	capped := provider.Provider{ID: "relay", AccountCaps: map[string]int{"capped@relay": 80}}
	if h := capHeld(capped, acct("capped@relay"), "claude-opus-5.5", now); h == nil || h.cap != 80 || h.used != 90 {
		t.Errorf("capHeld at 80%% with its week at 90%%: %+v, want held", h)
	}
	if h := capHeld(capped, acct("capped@relay"), "openrouter-mini", now); h != nil {
		t.Errorf("a model its week doesn't count is held: %+v", h)
	}
	near := cand("capped@relay", "claude-opus-5.5")
	near.p.AccountCaps = capped.AccountCaps
	if used, ok := nearCapOf(near, now, 5); !ok || used != 90 {
		t.Errorf("nearCapOf a cap of 80%% with its week at 90%%: %v %v, want 90 true", used, ok)
	}
	// 78% of an 80% cap, a turn there spending 5 points: the turn waits
	srv := New()
	for _, model := range []string{"claude-opus-5.5", "openrouter-4o"} {
		c := cand("turn@relay", model)
		c.p.AccountCaps = map[string]int{"turn@relay": 80}
		srv.turnSpend.mu.Lock()
		srv.turnSpend.m = map[string]turnSpend{c.who(): {used: 78, per: 5, learned: true}}
		srv.turnSpend.mu.Unlock()
		if h := srv.nearCapHeld(c, now); h == nil || h.cap != 80 {
			t.Errorf("%s: 78%% of an 80%% cap with a turn of 5 points: %+v, want held", model, h)
		}
	}
	for _, model := range []string{"claude-opus-5.5", "openrouter-4o"} {
		if !cand("hours@relay", model).pooled(now) {
			t.Errorf("%s: its week used up and its five hours with room, not out for the model alone", model)
		}
		if got := spendsOn(cand("spent@relay", model)); got != "Week" {
			t.Errorf("%s: draws on %q, want the week", model, got)
		}
		if !cand("credits@relay", model).pastWindows(now) {
			t.Errorf("%s: its week used up, not past it on its credits", model)
		}
	}

	// the week counts every model but openrouter-free, listed as my-free
	for _, model := range []string{"my-free", "openrouter-free"} {
		if t0 := cand("paid@relay", model).full(now); !t0.IsZero() {
			t.Errorf("%s: held by a week that leaves it out, till %v", model, t0)
		}
	}
	if t0 := cand("paid@relay", "claude-opus-5.5").full(now); t0.IsZero() {
		t.Error("claude-opus-5.5: not held by the week that counts it")
	}

	// another magpie's model, listed here by an id of the user's, is
	// weighed by the id the other magpie knows it by
	oldSeat := remoteSeat
	t.Cleanup(func() { remoteSeat = oldSeat })
	var asked []string
	remoteSeat = func(_ provider.Provider, model string, _ bool) (provider.Allowance, string, bool, bool) {
		asked = append(asked, model)
		return nil, "", false, false
	}
	mini := provider.Provider{ID: "mini", Preset: provider.RemoteMagpiePreset}
	weigh(mini, []candidate{{p: mini, model: "my-sonnet", rest: "mini"}}, "my-sonnet", provider.Chat)
	if len(asked) != 1 || asked[0] != "claude/claude-sonnet-5" {
		t.Errorf("the other magpie's seat asked for %q, want claude/claude-sonnet-5", asked)
	}

	// a key's quota group, used up, picked as my-model
	oldKey := keyAllowance
	t.Cleanup(func() { keyAllowance = oldKey })
	keyAllowance = func(provider.Provider) (provider.Allowance, bool) {
		return week("100", `"models":["my-model"]`), true
	}
	key := candidate{p: provider.Provider{ID: "keys", Key: "k1"}, model: "my-model", rest: "keys"}
	if t0 := key.full(now); t0.IsZero() {
		t.Error("my-model: not held by the key's used-up quota group that names it")
	}
}
