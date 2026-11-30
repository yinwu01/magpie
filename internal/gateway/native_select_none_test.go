package gateway

import (
	"net/http"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
)

// A provider set to Select none (Usage only, #1818) serves no chat model
// by any id, and the native route still passed a chat on to it at
// /v1/magpie/native/<id>/v1/chat/completions, as it passed every other
// path of the vendor's (#8323). It is refused there, every method and
// path, before the vendor is asked. Ark's images and video tasks at
// their short paths go on, as a key kept for its media serves them on
// /v1/images/generations and /v1/videos, and a provider with a pick is
// served as before.
func TestNativeHoldsSelectNone(t *testing.T) {
	fresh(t)
	up := newVendorAPI(t)
	was := isArk
	isArk = func(p provider.Provider) bool { return p.ID == "ark-none" }
	t.Cleanup(func() { isArk = was })
	saveVendor(t, provider.Provider{ID: "none", Name: "Kept For Usage", Chat: up.URL + "/v1", Key: "vk", NoModels: true})
	saveVendor(t, provider.Provider{ID: "ark-none", Name: "Volcengine Ark", Chat: up.URL + "/api/v3", Key: "ak", NoModels: true})
	saveVendor(t, provider.Provider{ID: "picked", Name: "Picked", Chat: up.URL + "/v1", Key: "pk", Models: []string{"m"}})
	for id, none := range map[string]bool{"none": true, "ark-none": true, "picked": false} {
		if p, err := provider.Find(id); err != nil || !p.On() || p.ServesNone() != none {
			t.Fatalf("%s as saved: %+v %v", id, p, err)
		}
	}
	chat := `{"model":"m","messages":[{"role":"user","content":"hi"}]}`

	// the OpenAI route, for the same provider and model: refused, unasked
	if code, body := post(t, "/v1/chat/completions", `{"model":"none/m","messages":[{"role":"user","content":"hi"}]}`); code != http.StatusNotFound || len(up.asked()) != 0 {
		t.Fatalf("/v1/chat/completions for none/m: %d (vendor asked %d times) %s", code, len(up.asked()), body)
	}

	h := arkNativeMux(New())
	free := access.Identity{KeyID: "desk", KeyName: "Desk"}
	for _, c := range []struct{ method, path, body string }{
		{"POST", "none/v1/chat/completions", chat},
		{"POST", "none/v1/responses", `{"model":"m","input":"hi"}`},
		{"POST", "none/v1/messages", chat},
		{"POST", "none/v1/embeddings", `{"model":"m","input":"hi"}`},
		{"POST", "none/v1/x", `{"prompt":"no model named"}`},
		{"GET", "none/v1/models", ""},
		{"PUT", "none/v1/files/f", "bytes"},
		{"PATCH", "none/v1/x", `{}`},
		{"DELETE", "none/v1/files/f", ""},
		// Ark's chat, and its other paths, are the generic route's
		{"POST", "ark-none/api/v3/chat/completions", chat},
		{"POST", "ark-none/chat/completions", chat},
		{"GET", "ark-none/api/v3/models", ""},
		// a media path with a method it doesn't take
		{"DELETE", "ark-none/images/generations", ""},
	} {
		before := len(up.asked())
		rec := arkNativeAsk(t, h, free, c.method, NativePath+c.path, c.body)
		if rec.Code != http.StatusForbidden || len(up.asked()) > before || !strings.Contains(rec.Body.String(), "Usage only") {
			t.Errorf("%s %s: %d (vendor asked: %v) %s", c.method, c.path, rec.Code, len(up.asked()) > before, rec.Body)
		}
	}

	// behind every guard the gateway puts before the route, too
	before := len(up.asked())
	if rec := nativeDo(nativeServe(t), "POST", "http://127.0.0.1:3425"+NativePath+"none/v1/chat/completions", "127.0.0.1:50000", chat, "Content-Type", "application/json"); rec.Code != http.StatusForbidden || len(up.asked()) > before || !strings.Contains(rec.Body.String(), "Usage only") {
		t.Errorf("through the gateway's handler: %d (vendor asked: %v) %s", rec.Code, len(up.asked()) > before, rec.Body)
	}

	// Ark's images and video tasks, by the key kept for them
	for _, c := range []struct{ method, path, body, want string }{
		{"POST", "ark-none/images/generations", `{"model":"doubao-seedream-4-5-251128","prompt":"x"}`, "POST /api/v3/images/generations"},
		{"POST", "ark-none/contents/generations/tasks", `{"model":"doubao-seedance-1-0-pro-250528","content":[]}`, "POST /api/v3/contents/generations/tasks"},
		{"GET", "ark-none/contents/generations/tasks?page_size=3", "", "GET /api/v3/contents/generations/tasks?page_size=3"},
		{"GET", "ark-none/contents/generations/tasks/cgt-1", "", "GET /api/v3/contents/generations/tasks/cgt-1"},
		{"DELETE", "ark-none/contents/generations/tasks/cgt-1", "", "DELETE /api/v3/contents/generations/tasks/cgt-1"},
	} {
		before := len(up.asked())
		rec := arkNativeAsk(t, h, free, c.method, NativePath+c.path, c.body)
		seen := up.asked()
		if rec.Code != 201 || len(seen) != before+1 || seen[before].method+" "+seen[before].uri != c.want || seen[before].header.Get("Authorization") != "Bearer ak" {
			t.Errorf("%s %s: %d, Ark asked %+v, want %s: %s", c.method, c.path, rec.Code, seen[before:], c.want, rec.Body)
		}
	}

	// a provider with a pick is served as it was
	before = len(up.asked())
	rec := arkNativeAsk(t, h, free, "POST", NativePath+"picked/v1/chat/completions", chat)
	if seen := up.asked(); rec.Code != 201 || len(seen) != before+1 || seen[before].uri != "/v1/chat/completions" || seen[before].body != chat {
		t.Errorf("a provider with a pick: %d, vendor asked %+v: %s", rec.Code, seen[before:], rec.Body)
	}
}
