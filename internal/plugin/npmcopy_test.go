package plugin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

const npmCopyPkg = "@acme/opencode-cachecut-auth"

// npmCopyAdd serves npmCopyPkg 1.0.0, with index.js when whole, adds it
// through real Bun, and gives the count of its tarball's downloads.
func npmCopyAdd(t *testing.T, whole bool) (context.Context, *atomic.Int32) {
	sandbox(t)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	files := []string{"package.json", `{"name":"` + npmCopyPkg + `","version":"1.0.0","main":"index.js","type":"module"}`}
	if whole {
		files = append(files, "index.js", "export default async () => ({})\n")
	}
	for i := 0; i < len(files); i += 2 {
		tw.WriteHeader(&tar.Header{Name: "package/" + files[i], Mode: 0o644, Size: int64(len(files[i+1])), ModTime: time.Unix(1700000000, 0)})
		tw.Write([]byte(files[i+1]))
	}
	tw.Close()
	gz.Close()
	sum := sha512.Sum512(buf.Bytes())
	var gets atomic.Int32
	fakeNPM(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tarball.tgz":
			gets.Add(1)
			w.Write(buf.Bytes())
		case "/" + npmCopyPkg:
			at := time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
			json.NewEncoder(w).Encode(map[string]any{"name": npmCopyPkg, "dist-tags": map[string]string{"latest": "1.0.0"},
				"time": map[string]string{"1.0.0": at, "modified": at},
				"versions": map[string]any{"1.0.0": map[string]any{"name": npmCopyPkg, "version": "1.0.0", "main": "index.js",
					"dist": map[string]string{"tarball": npmRegistry + "/tarball.tgz", "integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}}}})
		default:
			http.NotFound(w, r)
		}
	})
	t.Setenv("BUN_CONFIG_REGISTRY", npmRegistry+"/")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	if _, err := Add(ctx, npmCopyPkg+"@1.0.0"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	return ctx, &gets
}

// An npm add over a cache entry of Bun's missing a file: Bun 1.4.4 copies
// what the entry holds, says "1 package installed" and exits 0, and the
// plugin was listed installed with no index.js (#6736).
func TestNPMAddOverABrokenCacheEntry(t *testing.T) {
	ctx, gets := npmCopyAdd(t, true)
	entries, _ := filepath.Glob(filepath.Join(installCacheDir(), npmCopyPkg+"@1.0.0@@*@@@1"))
	if len(entries) != 1 {
		t.Fatalf("Bun's cache entries for %s 1.0.0: %v", npmCopyPkg, entries)
	}
	// the entry loses a file, and the next add copies what it holds
	at := filepath.Join(Dir(), "node_modules", filepath.FromSlash(npmCopyPkg))
	if err := os.Remove(filepath.Join(entries[0], "index.js")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(at); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(ctx, npmCopyPkg+"@1.0.0"); err != nil {
		t.Fatalf("Add over the broken cache entry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(at, "index.js")); err != nil {
		t.Fatalf("Add over a cache entry missing index.js returned nil, and the copy has no index.js: %v", err)
	}
	if n := gets.Load(); n != 2 {
		t.Errorf("the tarball was downloaded %d times, want 2 (the first add, then once past the broken entry)", n)
	}
}

// A package published without the file its main names is downloaded once
// more and no further, and its add goes on as before.
func TestNPMAddOfAPackageMissingItsMainTriesOnce(t *testing.T) {
	if _, gets := npmCopyAdd(t, false); gets.Load() != 2 {
		t.Errorf("the tarball was downloaded %d times, want 2 (the add, then once again)", gets.Load())
	}
}
