package gui

import (
	"net/http"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
)

// webPageHandler is Handler for a test that serves magpie web's own page.
// Handler marks the process as magpie web (webPage) for good, which is
// right for the one page a real process serves but would carry into every
// later test of the package: one with a sandbox HOME and no agents would
// then be in gateway mode by itself, and read none of its own sessions
// (TestUsageRequestContent went red so). The mark ends with the test.
// TestMain fails the run when a test left it set: Handler with a webHost
// held in a variable or a map gets past any search of the test files
// (#6777).
func webPageHandler(t *testing.T, w Windows, gw *gateway.Server) http.Handler {
	t.Helper()
	was := webPage.Load()
	t.Cleanup(func() {
		webPage.Store(was)
		ownWas.Store(0)
	})
	return Handler(w, gw)
}
