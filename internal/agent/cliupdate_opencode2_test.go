package agent

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// opencodeRegistry serves the newest of npm's two OpenCode packages as
// npm did on 2026-11-05: @opencode/cli is OpenCode 2, opencode-ai
// OpenCode 1 only.
func opencodeRegistry(t *testing.T) {
	t.Helper()
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/@opencode/cli/latest":
			w.Write([]byte(`{"name":"@opencode/cli","version":"2.2.5"}`))
		case "/opencode-ai/latest":
			w.Write([]byte(`{"name":"opencode-ai","version":"1.19.5"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	useRegistry(t, reg.URL)
	versions, latests = memo{}, memo{}
	t.Cleanup(func() { reg.Close(); versions, latests = memo{}, memo{} })
}

// An OpenCode from its installer, in ~/.opencode/bin (OpenCode 2's
// opencode.ai/v2/install puts it there as OpenCode 1's did), is offered
// the newest of its own line and upgraded to it: OpenCode 2 to
// @opencode/cli's 2.2.5, OpenCode 1 to opencode-ai's 1.19.5, never to a
// 2.x, which OpenCode 1's installer refuses ("is not an OpenCode 1
// release, so this installer can't install it").
func TestUpdateCLIOpenCodeKeepsItsLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script as the CLI")
	}
	for _, c := range []struct{ has, latest string }{
		{"2.2.4", "2.2.5"},
		{"1.19.4", "1.19.5"},
	} {
		t.Run(c.has, func(t *testing.T) {
			tmp, _ := filepath.EvalSymlinks(t.TempDir())
			verFile := filepath.Join(tmp, "version")
			os.WriteFile(verFile, []byte("opencode v"+c.has+"\n"), 0o644)
			oc := file(t, filepath.Join(tmp, "home/.opencode/bin/opencode"), "#!/bin/sh\n/bin/cat "+verFile+"\n")
			bin := link(t, oc, filepath.Join(tmp, "bin/opencode"))
			t.Setenv("PATH", filepath.Dir(bin))
			opencodeRegistry(t)
			oldRun := runUpdate
			var ran [][]string
			runUpdate = func(_ context.Context, u *updater) ([]byte, error) {
				ran = append(ran, u.cmd)
				os.WriteFile(verFile, []byte("opencode v"+c.latest+"\n"), 0o644)
				return nil, nil
			}
			t.Cleanup(func() { runUpdate = oldRun })

			a := &Agent{ID: "opencode", Name: "OpenCode", Bin: "opencode"}
			if got, ok := a.CLI(); !ok || got.Via != "self" || got.Version != c.has || got.Latest != c.latest || !got.Update {
				t.Fatalf("before: %+v", got)
			}
			if got, err := a.UpdateCLI(); err != nil || got.Version != c.latest || got.Update {
				t.Fatalf("after: %+v, %v", got, err)
			}
			if len(ran) != 1 || !reflect.DeepEqual(ran[0], []string{bin, "upgrade", c.latest}) {
				t.Errorf("ran %q", ran)
			}
		})
	}
}

// OpenCode 2 from npm (@opencode/cli), from bun and from anomalyco/tap's
// opencode-v2 formula is updated the way it was installed, its
// postinstall let run; an OpenCode 1 from npm stays opencode-ai's.
func TestHowInstalledOpenCode2(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	spec := cliSpecs["opencode"]

	prefix := filepath.Join(tmp, "node")
	npm := file(t, filepath.Join(prefix, "bin/npm"), "#!/bin/sh\n")
	file(t, filepath.Join(prefix, "lib/node_modules/@opencode/cli/bin/opencode.exe"), "#!/bin/sh\n")
	oc := link(t, "../lib/node_modules/@opencode/cli/bin/opencode.exe", filepath.Join(prefix, "bin/opencode"))
	if u := howInstalled(spec, oc); u == nil || u.via != "npm" || !reflect.DeepEqual(u.cmd, []string{npm, "install", "-g", "--prefix", prefix, "--allow-scripts=@opencode/cli", "@opencode/cli@latest"}) {
		t.Errorf("npm's @opencode/cli: %+v", u)
	}
	// its second command, opencode2, is the same program
	oc2 := link(t, "../lib/node_modules/@opencode/cli/bin/opencode.exe", filepath.Join(prefix, "bin/opencode2"))
	if u := howInstalled(spec, oc2); u == nil || u.pkg != "@opencode/cli" {
		t.Errorf("opencode2: %+v", u)
	}

	old := filepath.Join(tmp, "old")
	oldNpm := file(t, filepath.Join(old, "bin/npm"), "#!/bin/sh\n")
	file(t, filepath.Join(old, "lib/node_modules/opencode-ai/bin/opencode.exe"), "#!/bin/sh\n")
	oc1 := link(t, "../lib/node_modules/opencode-ai/bin/opencode.exe", filepath.Join(old, "bin/opencode"))
	if u := howInstalled(spec, oc1); u == nil || !reflect.DeepEqual(u.cmd, []string{oldNpm, "install", "-g", "--prefix", old, "--allow-scripts=opencode-ai", "opencode-ai@latest"}) {
		t.Errorf("npm's opencode-ai: %+v", u)
	}

	home := filepath.Join(tmp, "home")
	bun := file(t, filepath.Join(home, ".bun/bin/bun"), "")
	file(t, filepath.Join(home, ".bun/install/global/node_modules/@opencode/cli/bin/opencode.exe"), "")
	ocBun := link(t, "../install/global/node_modules/@opencode/cli/bin/opencode.exe", filepath.Join(home, ".bun/bin/opencode"))
	if u := howInstalled(spec, ocBun); u == nil || !reflect.DeepEqual(u.cmd, []string{bun, "add", "-g", "--trust", "@opencode/cli@latest"}) {
		t.Errorf("bun's @opencode/cli: %+v", u)
	}

	brewDir := filepath.Join(tmp, "homebrew")
	brew := file(t, filepath.Join(brewDir, "bin/brew"), "#!/bin/sh\n")
	file(t, filepath.Join(brewDir, "Cellar/opencode-v2/2.2.5/bin/opencode"), "")
	ocTap := link(t, "../Cellar/opencode-v2/2.2.5/bin/opencode", filepath.Join(brewDir, "bin/opencode"))
	if u := howInstalled(spec, ocTap); u == nil || !reflect.DeepEqual(u.cmd, []string{brew, "upgrade", "opencode-v2"}) {
		t.Errorf("anomalyco/tap's opencode-v2: %+v", u)
	}
}

// A build off one of @opencode/cli's channels (OpenCodeChannelBuild) is
// offered and given the newest build of its own channel, that channel's
// dist-tag, as OpenCode 2's own updater asks the update service of its
// channel: never the stable 2.x on latest, which Newer puts after every
// 0.0.0 build (#9778). A stable 2.x stays on latest, and a registry with
// no such tag promises nothing.
func TestOpenCodeChannelBuildKeepsItsChannel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script as the CLI")
	}
	tags := map[string]string{"latest": "2.5.1", "dev": "0.0.0-dev-1438", "beta": "0.0.0-beta-19507"}
	for _, c := range []struct {
		// moved: the dev tag moved on while the newest was kept, and the
		// update installed this one
		name, has, latest, last, moved string
		self, noTags                   bool
	}{
		{name: "npm dev", has: "0.0.0-dev-1431", latest: "0.0.0-dev-1438", last: "@opencode/cli@dev"},
		// dev builds went 999 to 1000 on 11-08, and from 21922 back to 44
		// on 10-26: the channel's newest is offered whatever the number
		{name: "npm dev 461", has: "0.0.0-dev-461", latest: "0.0.0-dev-1438", last: "@opencode/cli@dev"},
		{name: "npm dev pre-reset 21922", has: "0.0.0-dev-21922", latest: "0.0.0-dev-1438", last: "@opencode/cli@dev"},
		{name: "npm dev, the tag moved", has: "0.0.0-dev-1431", latest: "0.0.0-dev-1438", last: "@opencode/cli@dev", moved: "0.0.0-dev-1439"},
		{name: "npm beta", has: "0.0.0-beta-19500", latest: "0.0.0-beta-19507", last: "@opencode/cli@beta"},
		{name: "npm stable", has: "2.5.0", latest: "2.5.1", last: "@opencode/cli@latest"},
		{name: "installer dev", has: "0.0.0-dev-1431", latest: "0.0.0-dev-1438", last: "0.0.0-dev-1438", self: true},
		{name: "installer dev 461", has: "0.0.0-dev-461", latest: "0.0.0-dev-1438", last: "0.0.0-dev-1438", self: true},
		{name: "registry without the tag", has: "0.0.0-dev-1431", noTags: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			tmp, _ := filepath.EvalSymlinks(t.TempDir())
			verFile := filepath.Join(tmp, "version")
			os.WriteFile(verFile, []byte(c.has+"\n"), 0o644)
			script := "#!/bin/sh\n/bin/cat " + verFile + "\n"
			var bin string
			if c.self {
				oc := file(t, filepath.Join(tmp, "home/.opencode/bin/opencode"), script)
				bin = link(t, oc, filepath.Join(tmp, "bin/opencode"))
			} else {
				prefix := filepath.Join(tmp, "node")
				file(t, filepath.Join(prefix, "bin/npm"), "#!/bin/sh\nexit 1\n")
				file(t, filepath.Join(prefix, "lib/node_modules/@opencode/cli/bin/opencode.exe"), script)
				bin = link(t, "../lib/node_modules/@opencode/cli/bin/opencode.exe", filepath.Join(prefix, "bin/opencode"))
			}
			t.Setenv("PATH", filepath.Dir(bin))
			var mu sync.Mutex
			tags := maps.Clone(tags)
			reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				tag, ok := strings.CutPrefix(r.URL.Path, "/@opencode/cli/")
				mu.Lock()
				v := tags[tag]
				mu.Unlock()
				if !ok || v == "" || c.noTags && tag != "latest" {
					http.NotFound(w, r)
					return
				}
				w.Write([]byte(`{"name":"@opencode/cli","version":"` + v + `"}`))
			}))
			useRegistry(t, reg.URL)
			versions, latests = memo{}, memo{}
			oldRun := runUpdate
			var ran [][]string
			now := cmp.Or(c.moved, c.latest)
			runUpdate = func(_ context.Context, u *updater) ([]byte, error) {
				ran = append(ran, u.cmd)
				mu.Lock()
				tags["dev"] = now
				mu.Unlock()
				os.WriteFile(verFile, []byte(now+"\n"), 0o644)
				return nil, nil
			}
			t.Cleanup(func() { reg.Close(); runUpdate = oldRun; versions, latests = memo{}, memo{} })

			a := &Agent{ID: "opencode", Name: "OpenCode", Bin: "opencode"}
			got, ok := a.CLI()
			if c.noTags {
				if !ok || got.Latest != "" || got.Update {
					t.Fatalf("with no dev tag: %+v, want no newest and no update, never latest's 2.5.1", got)
				}
				return
			}
			if !ok || got.Version != c.has || got.Latest != c.latest || !got.Update {
				t.Fatalf("before: %+v, want newest %s", got, c.latest)
			}
			if !strings.HasSuffix(got.Command, " "+c.last) && !c.self {
				t.Errorf("command %q, want it to end in %s", got.Command, c.last)
			}
			if got, err := a.UpdateCLI(); err != nil || got.Version != now || got.Update {
				t.Fatalf("after: %+v, %v", got, err)
			}
			if len(ran) != 1 || ran[0][len(ran[0])-1] != c.last {
				t.Errorf("ran %q, want it to end in %s", ran, c.last)
			}
		})
	}
	// a broken install's hint, its version unknown, names the channel too
	u := &updater{via: "npm", pkg: "@opencode/cli", tag: "dev", prefix: "/p"}
	if h := mendHint(u, ""); !strings.Contains(h, " @opencode/cli@dev --include=optional") {
		t.Errorf("hint %q, want @opencode/cli@dev", h)
	}
}
