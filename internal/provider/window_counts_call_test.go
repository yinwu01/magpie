package provider

import "testing"

// A call is logged by the id the provider lists its model by. A window a
// plugin binds to models names the plugin's own ids, those it counts or
// those it leaves out, and counts the call by the own id behind the
// listed one (#8661); a quota group, picked from the list, counts it as
// listed. Read by the listed id alone, the plugin's week counted none of
// claude-opus-5.5's calls and its notModels week counted my-free's.
func TestCountsCallByTheIDTheWindowNames(t *testing.T) {
	ids := idsIn(map[string]string{"relay/claude-opus-5.5": "openrouter-4o", "relay/my-free": "openrouter-free"}, "relay")
	week := QuotaWindow{Name: "Week"}
	week.matches, week.models, week.notModels = windowMatches([]string{"openrouter-4o", "openrouter-max"}, nil)
	paid := QuotaWindow{Name: "Paid"}
	paid.matches, paid.models, paid.notModels = windowMatches(nil, []string{"openrouter-free"})
	group := QuotaWindow{Name: "Opus", Group: true}
	group.matches, group.models, group.notModels = windowMatches([]string{"claude-opus-5.5"}, nil)
	whole := QuotaWindow{Name: "5 hours"}
	ws := []QuotaWindow{whole, week, paid, group}
	for _, c := range []struct {
		w     QuotaWindow
		model string
		want  bool
	}{
		{week, "claude-opus-5.5", true},
		{week, "openrouter-4o", true}, // logged before the id was given
		{week, "openrouter-max", true},
		{week, "openrouter-mini", false},
		{paid, "my-free", false},
		{paid, "openrouter-free", false},
		{paid, "claude-opus-5.5", true},
		{group, "claude-opus-5.5", true},
		{group, "openrouter-max", false},
		{whole, "my-free", true},
	} {
		if got := c.w.CountsCall(ws, c.model, ids.ownOf); got != c.want {
			t.Errorf("%s counts a call to %s: %v, want %v", c.w.Name, c.model, got, c.want)
		}
	}
}
