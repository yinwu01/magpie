package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// agy's executor keeps a conversation within maxTokens less 40000,
// lowered to maxTokens less maxOutputTokens for an output within the
// window, and refuses to start when maxOutputTokens is the whole window
// (#8079: a routing group whose reply limit was its 256000 window,
// "config.MaxTokenLimit (216000) cannot exceed ... (256000) minus the
// planner model's MaxOutputTokens (256000)"). A reply limit at or above
// the window is listed at a quarter of it, and so is a vendor's figure
// that leaves the conversation less than 40000 tokens, a group's
// included; a model's Max output the user set below the window, or a
// vendor's that leaves 40000 or more, is listed as it is.
func TestAntigravityCatalogLeavesThePromptRoom(t *testing.T) {
	setup(t, provider.Anthropic, &fake{})
	ids := []string{"whole", "over", "near", "roomy", "below", "typed", "typednear", "typedwhole", "unknown"}
	if err := provider.Save(provider.Provider{ID: "ds", Name: "DS", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: ids}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("ds", "http://127.0.0.1:1/v1", []catalog.Model{
		{ID: "whole", Context: 256000, Output: 256000, Efforts: []string{"low", "high"}},
		{ID: "over", Context: 256000, Output: 500000}, // models.dev above the vendor's window (#1438)
		{ID: "near", Context: 256000, Output: 255999},
		{ID: "roomy", Context: 256000, Output: 200000},
		{ID: "below", Context: 1048576, Output: 65536},
		{ID: "typed", Context: 256000, Output: 256000},
		{ID: "typednear", Context: 256000, Output: 32000},
		{ID: "typedwhole", Context: 256000, Output: 32000},
		{ID: "unknown", Output: 300000},
	}); err != nil {
		t.Fatal(err)
	}
	// the user's own Max output: below the window it stands, and at the
	// window agy can't start on it either
	for id, n := range map[string]int{"ds/typed": 100000, "ds/typednear": 250000, "ds/typedwhole": 256000} {
		if err := provider.SetModelOutput(id, n); err != nil {
			t.Fatal(err)
		}
	}
	// the report's case: a routing group, at its levels, of a member
	// whose reply limit is its window; and a group whose reply limit is
	// its member's typed Max output, which a group's entry doesn't mark
	// as the user's
	if err := provider.SaveGroup(provider.Group{Name: "Flash Mix", Members: []string{"ds/whole"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{Name: "Typed Mix", Members: []string{"ds/typednear"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/v1/models?format="+AntigravityFormat, nil)
	req.Header.Set("Authorization", "Bearer "+TokenFor("antigravity"))
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, req)
	var got struct {
		List []map[string]any `json:"list"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != 200 || err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	by := map[string]map[string]any{}
	for _, m := range got.List {
		id, _ := m["modelId"].(string)
		by[id] = m
	}
	for id, want := range map[string]float64{
		"group/flash-mix:low":  64000,
		"group/flash-mix:high": 64000,
		"group/typed-mix":      64000,
		"ds/whole:low":         64000,
		"ds/whole:high":        64000,
		"ds/over":              64000,
		"ds/near":              64000,
		"ds/roomy":             200000,
		"ds/below":             65536,
		"ds/typed":             100000,
		"ds/typednear":         250000,
		"ds/typedwhole":        64000,
		"ds/unknown":           300000,
	} {
		m := by[id]
		if m == nil {
			t.Errorf("%s not listed: %s", id, rec.Body)
			continue
		}
		window, _ := m["maxTokens"].(float64)
		out, _ := m["maxOutputTokens"].(float64)
		if out != want {
			t.Errorf("%s listed with maxOutputTokens %v, want %v (maxTokens %v)", id, m["maxOutputTokens"], want, m["maxTokens"])
		}
		if window == 0 {
			// a window magpie doesn't know is left to the app's default
			if _, ok := m["maxTokens"]; ok {
				t.Errorf("%s given a window: %v", id, m)
			}
			continue
		}
		// agy's own check, as its 1.4.7 binary makes it for an output
		// within the window: the default conversation limit, lowered to
		// the room the output leaves, is within that room
		limit := max(window-40000, 0)
		if out < window {
			limit = min(limit, window-out)
		}
		if limit > window-out {
			t.Errorf("%s: agy refuses maxTokens %v with maxOutputTokens %v", id, window, out)
		}
	}
}
