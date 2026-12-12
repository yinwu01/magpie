package gui

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestGUITestsSayWhenTheStatusLineNeverCame reads every GUI test file for a
// wait on #status whose timeout is swallowed by an empty catch. The test
// then reads the line later and fails with an empty text that reads the same
// whether the line went by or was never said (#8784, #9679). reader.cjs's
// statusReads waits for the text itself and fails with the line's text and
// title. This runs in the Go package CI runs, as nav_timeout_twin_test.go
// does, since CI runs only three of the GUI test files.
func TestGUITestsSayWhenTheStatusLineNeverCame(t *testing.T) {
	swallowed := regexp.MustCompile(`#status.*\.catch\(\(\) => \{\}\)`)
	dir := "tests"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	read := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".cjs") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		read++
		for i, line := range strings.Split(string(b), "\n") {
			if swallowed.MatchString(line) {
				bad = append(bad, e.Name()+":"+strconv.Itoa(i+1))
			}
		}
	}
	if read < 100 {
		t.Fatalf("read %d GUI test files; the folder has far more, so the walk missed them", read)
	}
	if len(bad) > 0 {
		t.Errorf("a #status wait swallows its timeout; use reader.cjs's statusReads:\n  %s", strings.Join(bad, "\n  "))
	}
}
