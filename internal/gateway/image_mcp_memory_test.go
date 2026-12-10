package gateway

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/proc"
)

// Images the image MCP server draws are kept for an hour so a link can
// download them. Kept in memory, five 12 MB drawings were 60 MB of the
// process's heap until an hour later or the next drawing (tnt12231 on X:
// magpie's memory at 1 GB+ while drawing). They are kept on disk, and the
// reply they came in is let go.
//
// HeapAlloc is the whole process's: in a run of the package, heap that
// another test's streams and hosts take or let go while this one draws
// counts as the drawings' (#6890). The drawings are measured in a process
// of their own, this test binary run again for this test alone.
func TestImageMCPKeepsDrawingsOffTheHeap(t *testing.T) {
	const child = "MAGPIE_TEST_DRAWINGS_HEAP"
	if os.Getenv(child) == "" {
		cmd := proc.CommandContext(t.Context(), os.Args[0], "-test.run=^TestImageMCPKeepsDrawingsOffTheHeap$", "-test.count=1", "-test.v", "-test.timeout=4m")
		cmd.Env = append(os.Environ(), child+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("the drawings' own process: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "--- PASS: TestImageMCPKeepsDrawingsOffTheHeap") {
			t.Fatalf("the drawings' own process ran no test:\n%s", out)
		}
		return
	}
	s, _ := easeled(t)
	t.Setenv("MAGPIE_PUBLIC_URL", "")
	heap := func() uint64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	before := heap()
	body := func() []byte {
		img := make([]byte, 12<<20)
		rand.Read(img)
		copy(img, "\x89PNG\r\n\x1a\n")
		b64 := base64.StdEncoding.EncodeToString(img)
		type item struct {
			B64 string `json:"b64_json"`
		}
		b, _ := json.Marshal(map[string]any{"model": "m", "data": []item{{b64}, {b64}}})
		return b
	}()

	var urls []string
	for range 3 {
		rec := &replyRecorder{header: http.Header{}}
		rec.body.Write(body)
		res := s.imageMCPDrawn(rec, "", "http://127.0.0.1:3425", "")
		if res["isError"] == true {
			t.Fatalf("%v", res)
		}
		urls = append(urls, "x")
	}
	after := heap() - uint64(len(body))
	runtime.KeepAlive(body)
	st := &s.imageStore
	st.mu.Lock()
	n, kept := len(st.files), st.bytes
	st.mu.Unlock()
	if n != 6 || kept < 6*(12<<20) {
		t.Fatalf("kept %d files, %d bytes", n, kept)
	}
	// 72 MB of drawings are kept: the heap holds none of them
	if grew := int64(after) - int64(before); grew > 16<<20 {
		t.Fatalf("the heap grew by %d MB with %d MB of drawings kept", grew>>20, kept>>20)
	}
}
