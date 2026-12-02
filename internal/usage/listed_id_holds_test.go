package usage

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// A plugin binds its week to its own ids of the models it counts, and a
// model the user lists by an id of their own (SetModelID: openrouter-4o
// listed as claude-opus-5.5) is logged by that id. The week's whole
// counts those calls by the plugin's id behind it (#8661), and a call
// answered in a stretch the week had run dry is one that may have been
// paid otherwise. A call to a model the week doesn't count stays out. A
// call of a same-plan account through another provider is read by the
// ids of the provider it went through.
func TestWindowHoldsCountsAModelListedByAnotherID(t *testing.T) {
	sessionHome(t)
	s := settings.Load()
	s.ModelIDs = map[string]string{"relay/claude-opus-5.5": "openrouter-4o", "api/opus": "openrouter-4o"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	reset := now.Add(3 * 24 * time.Hour).Format(time.RFC3339)
	ws := provider.PluginWindowsForTest([]byte(`{"windows":[{"name":"Week","used":50,"span":604800,"resetsAt":"` + reset + `","models":["openrouter-4o","openrouter-max"]}]}`))
	if len(ws) != 1 {
		t.Fatalf("the plugin's windows: %+v", ws)
	}
	qs := []provider.SubscriptionQuota{{Provider: "relay", User: "one@relay", Windows: ws}}
	call := func(ago time.Duration, model string) Record {
		return Record{Time: now.Add(-ago), Provider: "relay", ProviderAccount: "one@relay", Model: model, Input: 1000, Output: 500, Status: 200}
	}
	recs := []Record{call(2*time.Hour, "claude-opus-5.5"), call(3*time.Hour, "claude-opus-5.5"), call(time.Hour, "openrouter-mini")}
	holdsSame := func(same map[string]string, dry map[string][]dryRun) provider.QuotaWindow {
		t.Helper()
		out := windowHolds(qs, now, now.Add(-30*24*time.Hour), func(Record) *catalog.Price { return nil }, provider.Renames{}, same, dry, func(fn func(Record)) {
			for _, r := range recs {
				fn(r)
			}
		})
		return out[0].Windows[0]
	}
	holds := func(dry map[string][]dryRun) provider.QuotaWindow { return holdsSame(nil, dry) }
	if w := holds(nil); w.Holds == nil || w.Holds.Routed.Calls != 2 || w.Holds.Routed.Tokens != 3000 {
		t.Errorf("the week's whole: %+v, why %q; want claude-opus-5.5's 2 calls, 3000 tokens", w.Holds, w.HoldsWhy)
	}
	// the week read none left 4 hours ago and has none since: the calls
	// to claude-opus-5.5 the vendor answered then may have been paid
	// otherwise
	dry := map[string][]dryRun{"relay\x00one@relay": {{lastLeft: now.Add(-5 * time.Hour), firstDry: now.Add(-4 * time.Hour), line: "Week"}}}
	if w := holds(dry); w.Holds != nil || w.HoldsWhy != provider.HoldsCredits {
		t.Errorf("with the week dry: %+v, why %q; want why %q", w.Holds, w.HoldsWhy, provider.HoldsCredits)
	}
	// the same plan, read through the account two of the provider api,
	// which lists openrouter-4o as opus
	recs = append(recs, Record{Time: now.Add(-time.Hour), Provider: "api", ProviderAccount: "two", Model: "opus", Input: 1000, Status: 200})
	if w := holdsSame(map[string]string{"api\x00two": "relay\x00one@relay"}, nil); w.Holds == nil || w.Holds.Routed.Calls != 3 || w.Holds.Routed.Tokens != 4000 {
		t.Errorf("with api's opus on the same plan: %+v, why %q; want 3 calls, 4000 tokens", w.Holds, w.HoldsWhy)
	}
}
