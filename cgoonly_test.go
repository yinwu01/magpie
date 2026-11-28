package main

import (
	"errors"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestNoCgoOnlyNamesWithoutCgo fails when a file that builds for the Mac
// with cgo off uses a name its package declares only in files that need
// cgo, as traywindows_darwin_test.go and traycolumns_darwin_test.go did
// for trayImagePNG (#5263). Such a file takes the build line of the files
// it uses (`//go:build darwin && cgo`). go vet catches it when run as
// `GOOS=darwin go vet -tags nogui ./...` from Linux (no cgo there); CI
// runs no such step. The file sets come from go/build, as vet picks them.
// Not seen here: a method declared only in a cgo file, a use through a
// selector in an external test package, and a cgo-only name that shadows
// a builtin (when the use is valid for the builtin too, it compiles
// without cgo).
func TestNoCgoOnlyNamesWithoutCgo(t *testing.T) {
	src := newSources()
	checked := 0
	var lines []string
	err := filepath.WalkDir(".", func(dir string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if dir != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules" || d.Name() == "site") {
			return filepath.SkipDir
		}
		for _, arch := range []string{"arm64", "amd64"} {
			hits, found := cgoOnlyUses(t, src, dir, arch)
			if found {
				checked++
			}
			lines = append(lines, hits...)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no package has a file that builds for the Mac with cgo only; the check found nothing to check")
	}
	slices.Sort(lines)
	for _, l := range slices.Compact(lines) {
		t.Error(l)
	}
}

// TestCgoOnlyUsesSkipBuiltins: a cgo-only package-level max doesn't make
// a use of max in a file without cgo a hit (that use is the builtin), and
// a cgo-only func beside it still is one.
func TestCgoOnlyUsesSkipBuiltins(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"cgo.go":   "//go:build darwin && cgo\n\npackage p\n\nfunc max(a, b int) int { return a }\n\nfunc onlyCgo() {}\n",
		"plain.go": "package p\n\nvar x = max(1, 2)\nvar y = onlyCgo\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hits, found := cgoOnlyUses(t, newSources(), dir, "arm64")
	want := []string{filepath.Join(dir, "plain.go") + ":4:9: onlyCgo is declared only in " + filepath.Join(dir, "cgo.go") + ", which needs cgo; give the file `//go:build darwin && cgo`"}
	if !found || !slices.Equal(hits, want) {
		t.Errorf("found %v, hits:\n%s\nwant:\n%s", found, strings.Join(hits, "\n"), strings.Join(want, "\n"))
	}
}

// sources parses each file once, for both archs.
type sources struct {
	fset   *token.FileSet
	parsed map[string]*ast.File
}

func newSources() *sources {
	return &sources{fset: token.NewFileSet(), parsed: map[string]*ast.File{}}
}

// cgoOnlyUses lists, for the package in dir built for the Mac on arch with
// -tags nogui, each use in a file that builds without cgo of a name the
// package declares only in the files cgo adds. found is false when cgo
// adds no file.
func cgoOnlyUses(t *testing.T, src *sources, dir, arch string) (hits []string, found bool) {
	t.Helper()
	parse := func(path string) *ast.File {
		if f, ok := src.parsed[path]; ok {
			return f
		}
		f, err := parser.ParseFile(src.fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		src.parsed[path] = f
		return f
	}
	files := func(cgo bool) []string {
		c := build.Default
		c.GOOS, c.GOARCH, c.CgoEnabled, c.BuildTags = "darwin", arch, cgo, []string{"nogui"}
		p, err := c.ImportDir(dir, 0)
		var none *build.NoGoError
		if errors.As(err, &none) {
			return nil
		}
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		var out []string
		for _, l := range [][]string{p.GoFiles, p.CgoFiles, p.TestGoFiles} {
			for _, n := range l {
				out = append(out, filepath.Join(dir, n))
			}
		}
		return out
	}
	declared := func(paths []string) map[string]bool {
		names := map[string]bool{}
		for _, p := range paths {
			for _, d := range parse(p).Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if d.Recv == nil {
						names[d.Name.Name] = true
					}
				case *ast.GenDecl:
					for _, s := range d.Specs {
						switch s := s.(type) {
						case *ast.TypeSpec:
							names[s.Name.Name] = true
						case *ast.ValueSpec:
							for _, n := range s.Names {
								names[n.Name] = true
							}
						}
					}
				}
			}
		}
		return names
	}
	on, off := files(true), files(false)
	var cgoOnly []string
	for _, p := range on {
		if !slices.Contains(off, p) {
			cgoOnly = append(cgoOnly, p)
		}
	}
	if len(cgoOnly) == 0 {
		return nil, false
	}
	without := declared(off)
	only := map[string]string{}
	for _, p := range cgoOnly {
		for n := range declared([]string{p}) {
			if !without[n] {
				only[n] = p
			}
		}
	}
	for _, p := range off {
		for _, id := range parse(p).Unresolved {
			if types.Universe.Lookup(id.Name) != nil {
				continue // a builtin, which the file gets without cgo too
			}
			if from, ok := only[id.Name]; ok {
				hits = append(hits, src.fset.Position(id.Pos()).String()+": "+id.Name+" is declared only in "+from+", which needs cgo; give the file `//go:build darwin && cgo`")
			}
		}
	}
	return hits, true
}
