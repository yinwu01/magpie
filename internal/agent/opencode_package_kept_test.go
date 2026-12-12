package agent

import (
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/edit"
)

// #9777: an AI SDK package the user typed into magpie's provider in
// OpenCode's config stays through a sync and a model pick, and the
// protocol row reads the API it asks on. magpie keeps what it last wrote
// there, and a package other than that is the user's. A protocol pick
// made after it replaces it, as Pi's api (piAPIWanted). Under providers
// (OpenCode 2) it is package, aisdk:<npm>; under provider (OpenCode 1)
// npm.
func TestOpenCodeTypedPackageKept(t *testing.T) {
	// the list in the file, and found by magpie's plugin (2.0.5 on;
	// OpenCode (Rune)'s dev build, the report's)
	for _, version := range []string{"2.0.4", "2.4.5", "0.0.0-dev-1431"} {
		t.Run(version, func(t *testing.T) { openCodeTypedPackageKept(t, version) })
	}
}

func openCodeTypedPackageKept(t *testing.T, version string) {
	home, _ := codexHome(t, "", "")
	protoCatalog(t)
	openCodeAt(t, version)
	oc := opencode(home, filepath.Join(home, ".config"))
	pkg := func() string { v, _ := edit.GetJSON(oc.Path, openCodeNativeKey+".package"); return v }
	row := func() string { return oc.Field("protocol").Get() }
	typed := func(v string) {
		t.Helper()
		if err := edit.SetJSON(oc.Path, edit.KV{Path: openCodeNativeKey + ".package", Value: v}); err != nil {
			t.Fatal(err)
		}
	}
	if err := oc.Apply("model", "magpie/pr/claude-opus-5"); err != nil {
		t.Fatal(err)
	}
	// a pick with nothing typed moves magpie's own
	if err := oc.Apply("protocol", "openai-responses"); err != nil {
		t.Fatal(err)
	}
	if pkg() != "aisdk:@ai-sdk/openai" || row() != "openai-responses" {
		t.Fatalf("on Responses: %s, row %q\n%s", pkg(), row(), readFile(oc.Path))
	}
	// an empty package asks on nothing: the next sync writes the pick's
	typed("")
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	if pkg() != "aisdk:@ai-sdk/openai" || row() != "openai-responses" {
		t.Fatalf("an empty package stayed: %q, row %q\n%s", pkg(), row(), readFile(oc.Path))
	}

	// typed by hand: one of the AI SDK's that magpie writes too, and one
	// it never writes; each stays and the row reads it
	for _, c := range []struct{ typed, row string }{
		{"aisdk:@ai-sdk/anthropic", "anthropic-messages"},
		{"aisdk:@acme/openai-sdk", "@acme/openai-sdk"},
	} {
		typed(c.typed)
		for _, step := range []func() error{
			oc.Sync,
			func() error { return oc.Apply("model", "magpie/pr/gpt-6.1") },
		} {
			if err := step(); err != nil {
				t.Fatal(err)
			}
			if pkg() != c.typed || row() != c.row {
				t.Fatalf("the typed package went: %s, row %q\n%s", pkg(), row(), readFile(oc.Path))
			}
		}
	}

	// a pick made after it replaces it, the one picked before included
	typed("aisdk:@ai-sdk/anthropic")
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct{ pick, pkg string }{
		{"openai-responses", "aisdk:@ai-sdk/openai"},
		{"anthropic-messages", "aisdk:@ai-sdk/anthropic"},
	} {
		if err := oc.Apply("protocol", p.pick); err != nil {
			t.Fatal(err)
		}
		if pkg() != p.pkg || row() != p.pick {
			t.Fatalf("picked %s after a typed package: %s, row %q\n%s", p.pick, pkg(), row(), readFile(oc.Path))
		}
		if err := oc.Sync(); err != nil {
			t.Fatal(err)
		}
		if pkg() != p.pkg {
			t.Fatalf("picked %s, the next sync wrote %s\n%s", p.pick, pkg(), readFile(oc.Path))
		}
		typed("aisdk:@ai-sdk/openai-compatible")
	}

	// the Chat package typed after Messages was picked stays
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	if pkg() != "aisdk:@ai-sdk/openai-compatible" || row() != "openai-completions" {
		t.Fatalf("typed Chat's package went: %s, row %q\n%s", pkg(), row(), readFile(oc.Path))
	}
	// typed back to the one magpie writes now, it is magpie's and follows
	// the pick again
	typed("aisdk:@ai-sdk/anthropic")
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := oc.Apply("protocol", "openai-responses"); err != nil {
		t.Fatal(err)
	}
	if pkg() != "aisdk:@ai-sdk/openai" || row() != "openai-responses" {
		t.Fatalf("magpie's own again, the pick didn't move it: %s, row %q\n%s", pkg(), row(), readFile(oc.Path))
	}
}

// The same under provider, for OpenCode 1. A file magpie kept no record
// of, from a magpie before the record, holds magpie's when its npm is one
// of the packages magpie writes, and the user's otherwise.
func TestOpenCode1TypedPackageKept(t *testing.T) {
	home, _ := codexHome(t, "", "")
	protoCatalog(t)
	openCodeAt(t, "1.18.0")
	oc := opencode(home, filepath.Join(home, ".config"))
	npm := func() string { v, _ := edit.GetJSON(oc.Path, "provider.magpie.npm"); return v }
	file := func(npm string) string {
		return `{"model":"magpie/pr/claude-opus-5","provider":{"magpie":{"name":"magpie","npm":"` + npm + `",` +
			`"options":{"baseURL":"http://127.0.0.1:3425/v1","apiKey":"magpie"},"models":{}}}}`
	}
	// no record: a package magpie writes is magpie's
	writeFile(t, oc.Path, file("@ai-sdk/openai"))
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	if npm() != "@ai-sdk/openai-compatible" {
		t.Fatalf("no record, magpie's @ai-sdk/openai: %s\n%s", npm(), readFile(oc.Path))
	}
	// with the record, the same package typed by hand is the user's, and
	// one magpie never writes is too
	for _, typed := range []string{"@ai-sdk/openai", "@acme/openai-sdk"} {
		if err := edit.SetJSON(oc.Path, edit.KV{Path: "provider.magpie.npm", Value: typed}); err != nil {
			t.Fatal(err)
		}
		for _, step := range []func() error{oc.Sync, func() error { return oc.Apply("model", "magpie/pr/gpt-6.1") }} {
			if err := step(); err != nil {
				t.Fatal(err)
			}
			if npm() != typed {
				t.Fatalf("the typed npm %s went: %s\n%s", typed, npm(), readFile(oc.Path))
			}
		}
	}
	// an empty npm is not the user's: the next sync writes magpie's
	if err := edit.SetJSON(oc.Path, edit.KV{Path: "provider.magpie.npm", Value: ""}); err != nil {
		t.Fatal(err)
	}
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	if npm() != "@ai-sdk/openai-compatible" {
		t.Fatalf("an empty npm stayed: %q\n%s", npm(), readFile(oc.Path))
	}

	// no record, one magpie never writes: the user's
	home, _ = codexHome(t, "", "")
	protoCatalog(t)
	oc = opencode(home, filepath.Join(home, ".config"))
	writeFile(t, oc.Path, file("@acme/openai-sdk"))
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	if npm() != "@acme/openai-sdk" {
		t.Fatalf("no record, the user's @acme/openai-sdk: %s\n%s", npm(), readFile(oc.Path))
	}
	// and from then on one magpie writes, typed, is the user's too
	if err := edit.SetJSON(oc.Path, edit.KV{Path: "provider.magpie.npm", Value: "@ai-sdk/anthropic"}); err != nil {
		t.Fatal(err)
	}
	if err := oc.Sync(); err != nil {
		t.Fatal(err)
	}
	if npm() != "@ai-sdk/anthropic" {
		t.Fatalf("typed after the user's own: %s\n%s", npm(), readFile(oc.Path))
	}
}
