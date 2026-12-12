package library

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/testenv"
)

// #4061: magpie opened from the Dock ran brew with neither the proxy nor
// the Homebrew mirror the user's profile exports. brew info (whether to
// use brew, and the newest rtk it has), brew install rtk and cargo's
// upgrade now get the proxy magpie's requests take and the login shell's
// mirror; a mirror in magpie's own environment is kept as it is.
func TestRTKInstallerGetsTheProxyAndHomebrewMirror(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("winget installs rtk on Windows; the fakes are shell scripts")
	}
	h := sandbox(t)
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy", "HOMEBREW_BOTTLE_DOMAIN", "HOMEBREW_API_DOMAIN"} {
		t.Setenv(k, "")
	}
	s := settings.Load()
	s.Proxy = "http://127.0.0.1:8899"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	// what `export HOMEBREW_BOTTLE_DOMAIN=…` in .zshrc gives a terminal,
	// as Tsinghua's Homebrew mirror page says to set it
	shell := map[string]string{
		"HOMEBREW_BOTTLE_DOMAIN": "https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles",
		"HOMEBREW_API_DOMAIN":    "https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles/api",
	}
	login := func(k string) string { return shell[k] }
	le, lk := rtkLoginEnv, rtkLoginKnown
	rtkLoginEnv, rtkLoginKnown = login, login
	t.Cleanup(func() { rtkLoginEnv, rtkLoginKnown = le, lk })

	fakeBrew(t, h, brewInfoBottled, 0, "")
	seen := filepath.Join(h, "seen")
	log := `echo "$1|$HOMEBREW_BOTTLE_DOMAIN|$HOMEBREW_API_DOMAIN|$HTTPS_PROXY|$https_proxy" >> "` + seen + `"`
	testenv.Program(t, filepath.Join(h, "bin", "brew"), "#!/bin/sh\n"+log+`
case "$*" in
"info rtk") /bin/cat "`+filepath.Join(h, "info.txt")+`"; exit 0 ;;
esac
exit 1
`)
	cargo := filepath.Join(h, "bin", "cargo")
	testenv.Program(t, cargo, "#!/bin/sh\n"+log+"\n")
	if _, err := InstallRTK(); err == nil {
		t.Fatal("the fake brew install failed, and InstallRTK didn't")
	}
	askRTKChannel([]string{"brew"})
	rtk := filepath.Join(h, ".cargo", "bin", "rtk")
	write(t, rtk, "old rtk")
	if err := runCargoRTK([]string{cargo, "install", "rtk"}, rtk, time.Minute); err != nil {
		t.Fatal(err)
	}
	given := "|" + shell["HOMEBREW_BOTTLE_DOMAIN"] + "|" + shell["HOMEBREW_API_DOMAIN"] + "|http://127.0.0.1:8899|http://127.0.0.1:8899"
	want := "info" + given + "\ninstall" + given + "\ninfo" + given + "\ninstall" + given
	if got := strings.TrimSpace(read(t, seen)); got != want {
		t.Fatalf("brew info, brew install, brew info --json, cargo install ran with\n%s\nwant\n%s", got, want)
	}

	// a mirror magpie's own environment has is the one brew gets
	t.Setenv("HOMEBREW_BOTTLE_DOMAIN", "https://mirrors.ustc.edu.cn/homebrew-bottles")
	got := map[string]string{}
	for _, kv := range rtkEnv(login) {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	if v, ok := got["HOMEBREW_BOTTLE_DOMAIN"]; ok {
		t.Fatalf("HOMEBREW_BOTTLE_DOMAIN given over magpie's own: %q", v)
	}
	if got["HOMEBREW_API_DOMAIN"] != shell["HOMEBREW_API_DOMAIN"] {
		t.Fatalf("HOMEBREW_API_DOMAIN = %q, want the login shell's", got["HOMEBREW_API_DOMAIN"])
	}
}
