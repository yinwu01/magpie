package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/davsync"
)

// #6542: Settings › Sync's Save and sync from the form's preview posts
// davsync/save with the preview's token. A token the form's plan no
// longer has saves nothing and is said in the form; the preview's own
// token saves the setup.
func TestDavsyncSaveWithThePreviewsToken(t *testing.T) {
	sandboxHome(t)
	// a WebDAV server with nothing on it yet
	dav := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET", "HEAD", "PROPFIND":
			http.NotFound(rw, r)
		default:
			rw.WriteHeader(http.StatusCreated)
		}
	}))
	t.Cleanup(dav.Close)
	mux := http.NewServeMux()
	backupRoutes(mux, folderOnly{})
	post := func(action string, body any) (int, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/davsync/"+action, strings.NewReader(string(b))))
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	form := map[string]any{"url": dav.URL + "/dav/", "user": "me", "password": "app-password-9z", "passphrase": "correct horse", "keys": true}
	code, plan := post("preview", map[string]any{"form": form})
	token, _ := plan["token"].(string)
	if code != 200 || token == "" {
		t.Fatalf("preview: %d %v", code, plan)
	}
	stale := map[string]any{"previewToken": "0123456789abcdef"}
	for k, v := range form {
		stale[k] = v
	}
	if code, v := post("save", stale); code != 400 || v["error"] != davsync.ErrPlanChanged.Error() {
		t.Fatalf("a stale preview's Save and sync: %d %v", code, v)
	}
	if _, on := davsync.Load(); on {
		t.Fatal("a stale preview's setup was saved")
	}
	stale["previewToken"] = token
	if code, v := post("save", stale); code != 200 {
		t.Fatalf("the preview's Save and sync: %d %v", code, v)
	}
	if _, on := davsync.Load(); !on {
		t.Fatal("the preview's setup wasn't saved")
	}
}
