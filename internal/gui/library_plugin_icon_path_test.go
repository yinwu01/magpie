package gui

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/provider"
)

// TestLibraryPluginIconFromAPath: a plugin installed from a folder has its
// own picture on its Library row, the one its row in the Installed list
// shows (#8180). The server's plugin field is plugin.Name of the spec,
// which for a path is the path as plugins.json has it, and that leads to
// the folder's package.json as the spec does. Each case has the library
// give the plugin its server itself (plugin.ToolsNoted), so the field is
// what a real library.json holds.
func TestLibraryPluginIconFromAPath(t *testing.T) {
	// "added" is plugin.Add of the folder, which keeps its absolute path;
	// the other two are specs only a plugins.json written by hand or
	// brought from another setup has
	for _, form := range []string{"added", "file://", "relative"} {
		t.Run(form, func(t *testing.T) {
			cfg := pluginsSandbox(t)
			t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
			t.Cleanup(plugin.Settle)
			if err := os.MkdirAll(cfg, 0o700); err != nil {
				t.Fatal(err)
			}
			var imageData bytes.Buffer
			if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "word-tools")
			manifest, err := json.Marshal(map[string]any{
				"name": "word-tools", "main": "index.js",
				"magpie": map[string]string{"icon": "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageData.Bytes())},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for name, body := range map[string][]byte{
				"package.json": manifest,
				"index.js":     []byte(`export default async () => ({ tool: { lookup: { description: "Look a word up", args: {}, execute: async () => "" } } })`),
			} {
				if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write := func(name string, v any) {
				t.Helper()
				b, err := json.Marshal(v)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(cfg, name), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var spec string
			switch form {
			case "added":
				e, err := plugin.Add(t.Context(), dir)
				if err != nil {
					t.Fatal(err)
				}
				spec = e.Spec
			case "file://":
				spec = "file://" + dir
				write("plugins.json", map[string]any{"plugins": []map[string]string{{"spec": spec}}})
			case "relative":
				t.Chdir(filepath.Dir(dir))
				spec = "./word-tools"
				write("plugins.json", map[string]any{"plugins": []map[string]string{{"spec": spec}}})
			}
			// the host's note of the plugin's tools, and the library told of it
			write("plugin-tools.json", map[string][]string{spec: {"lookup"}})
			plugin.ToolsNoted()

			page := pluginsState(t.Context(), nil)
			if len(page.Plugins) != 1 {
				t.Fatalf("installed plugins: %+v", page.Plugins)
			}
			want := page.Plugins[0].Icon
			file, ok := strings.CutPrefix(want, "file:")
			if !ok {
				t.Fatalf("the Installed list's icon for %s = %q, want a cached file icon", spec, want)
			}
			if b, err := os.ReadFile(provider.IconFile(file)); err != nil || !bytes.Equal(b, imageData.Bytes()) {
				t.Fatalf("reading the cached plugin icon: %v, image matches: %v", err, bytes.Equal(b, imageData.Bytes()))
			}
			row := func(servers []library.ServerView) library.ServerView {
				t.Helper()
				var out []library.ServerView
				for _, s := range servers {
					if s.Plugin != "" {
						out = append(out, s)
					}
				}
				if len(out) != 1 {
					t.Fatalf("the library gave %s %d servers, want 1: %+v", spec, len(out), servers)
				}
				return out[0]
			}
			view, err := libraryRead(nil, true)
			if err != nil {
				t.Fatal(err)
			}
			if s := row(view.Servers); s.Icon != want {
				t.Errorf("Library row of %s (plugin %q): icon = %q, the Installed list shows %q", spec, s.Plugin, s.Icon, want)
			}
			partial, err := mcpView(&library.Result{})
			if err != nil {
				t.Fatal(err)
			}
			if partial.MCP == nil {
				t.Fatalf("partial MCP response: %+v", partial)
			}
			if s := row(partial.MCP.Servers); s.Icon != want {
				t.Errorf("MCP-only update of %s (plugin %q): icon = %q, the Installed list shows %q", spec, s.Plugin, s.Icon, want)
			}
		})
	}
}
