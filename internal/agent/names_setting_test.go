package agent

import (
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Craft Agents and QwenPaw write each model's name in agents' lists into
// their own (Craft's models[].name, QwenPaw's extra_models[].name), so
// Provider in model names reaches them, set for every agent or for that
// one, and neither is NoNames: Settings doesn't list them among the
// agents it can't change, and their rows have the pick (#9615).
func TestCraftAndQwenPawNamesFollowTheSetting(t *testing.T) {
	home, path := craftHome(t)
	craftFixture(t, home)
	craft := craftAgents(home)
	if err := craft.Field("model").Set("magpie/deepseek/pro"); err != nil {
		t.Fatal(err)
	}
	craftName := func() string {
		ms, _ := craftOurs(craftRead(t, path))["models"].([]any)
		for _, m := range ms {
			if m, _ := m.(map[string]any); m["id"] == "deepseek/pro" {
				s, _ := m["name"].(string)
				return s
			}
		}
		return ""
	}
	for _, c := range []struct{ every, own, want string }{
		{provider.SuffixOn, "", "pro · DeepSeek"},
		{provider.SuffixOff, "", "pro"},
		{provider.SuffixOff, provider.SuffixOn, "pro · DeepSeek"},
	} {
		if err := provider.SetSuffixMode(c.every); err != nil {
			t.Fatal(err)
		}
		if err := provider.SetAgentSuffix("craft-agents", c.own); err != nil {
			t.Fatal(err)
		}
		if err := craft.Sync(); err != nil {
			t.Fatal(err)
		}
		if got := craftName(); got != c.want {
			t.Fatalf("craft, every %s, its own %q: %q, want %q", c.every, c.own, got, c.want)
		}
	}
	if craft.NoNames {
		t.Error("Craft Agents is NoNames, though its list follows Provider in model names")
	}

	_, work := qwenpawHome(t)
	prov := filepath.Join(work+".secret", "providers", "custom", "magpie.json")
	qp := qwenpawFind(t, "qwenpaw")
	if err := qp.Apply("model", "magpie/kimi/k2"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ every, own, want string }{
		{provider.SuffixOn, "", "k2 · Kimi"},
		{provider.SuffixOff, "", "k2"},
		{provider.SuffixOff, provider.SuffixOn, "k2 · Kimi"},
	} {
		if err := provider.SetSuffixMode(c.every); err != nil {
			t.Fatal(err)
		}
		if err := provider.SetAgentSuffix("qwenpaw", c.own); err != nil {
			t.Fatal(err)
		}
		if err := qp.Sync(); err != nil {
			t.Fatal(err)
		}
		if got := qwenpawJSON(t, prov).Get(`extra_models.#(id=="kimi/k2").name`).String(); got != c.want {
			t.Fatalf("qwenpaw, every %s, its own %q: %q, want %q", c.every, c.own, got, c.want)
		}
	}
	if qp.NoNames {
		t.Error("QwenPaw is NoNames, though its list follows Provider in model names")
	}
}
