package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// npmCopyMissing says which file node_modules/<name> lacks of those its
// package.json names for importing it, as host.js's entries reads them
// (exports' "./server", main, exports' "."), or "". A missing
// package.json is a file missing; one that can't be read isn't judged.
func npmCopyMissing(name string) string {
	at := filepath.Join(Dir(), "node_modules", filepath.FromSlash(name))
	b, err := os.ReadFile(filepath.Join(at, "package.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return "package.json is missing"
	}
	var pkg struct {
		Main    string `json:"main"`
		Exports any    `json:"exports"`
	}
	if err != nil || json.Unmarshal(b, &pkg) != nil {
		return ""
	}
	// host.js's pick: a string, else import, else default
	pick := func(v any) string {
		if m, ok := v.(map[string]any); ok {
			if v = m["import"]; v == nil {
				v = m["default"]
			}
		}
		s, _ := v.(string)
		return s
	}
	named := []string{pkg.Main}
	if m, ok := pkg.Exports.(map[string]any); ok {
		named = append(named, pick(m["./server"]), pick(m["."]))
	} else if s, ok := pkg.Exports.(string); ok {
		named = append(named, s)
	}
	for _, f := range named {
		if f = strings.TrimSpace(f); f != "" && !npmFileThere(filepath.Join(at, filepath.FromSlash(f))) {
			return f + " is missing"
		}
	}
	return ""
}

// npmFileThere is whether p resolves to a file: as named, with a script
// extension, or as a folder with an index file. Lenient on purpose.
func npmFileThere(p string) bool {
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return true
	}
	for _, ext := range []string{".js", ".mjs", ".cjs", ".ts", ".tsx", ".json"} {
		if _, err := os.Stat(p + ext); err == nil {
			return true
		}
	}
	for _, f := range indexFiles {
		if _, err := os.Stat(filepath.Join(p, f)); err == nil {
			return true
		}
	}
	return false
}

// npmCopyWhole checks the copy an npm add of spec left. Bun 1.4.4 copies
// a registry package from its install-cache entry
// ([scope/]name@version@@registry@@@1) and trusts it whole, so an entry
// missing a file gives a copy missing it and exit 0 (#6736). Such a copy
// is taken out with the package's cache entries, and the add tried once
// more from a fresh download. One still missing the file is the package
// as published, and its load says so as before. installMu held.
func npmCopyWhole(ctx context.Context, bun, spec string) error {
	name := Name(spec)
	if !pkgName.MatchString(name) { // an alias or URL names no folder
		return nil
	}
	bad := npmCopyMissing(name)
	if bad == "" {
		return nil
	}
	log.Printf("plugins: %s: in Bun's copy %s; adding it again past its cache entry", spec, bad)
	removeTree(filepath.Join(Dir(), "node_modules", filepath.FromSlash(name)))
	root := installCacheDir()
	scope, bare, ok := strings.Cut(name, "/")
	if !ok {
		scope, bare = "", name
	}
	ents, _ := os.ReadDir(filepath.Join(root, scope))
	for _, e := range ents {
		if v, ok := strings.CutPrefix(e.Name(), bare+"@"); ok && strings.Contains(v, "@@") {
			removeTree(filepath.Join(root, scope, e.Name()))
		}
	}
	removeTree(filepath.Join(root, filepath.FromSlash(name))) // its links
	return bunAdd(ctx, bun, spec)
}
