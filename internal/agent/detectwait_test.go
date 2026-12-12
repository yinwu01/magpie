package agent

import (
	"path/filepath"
	syncatomic "sync/atomic"
	"testing"
	"time"
)

// hungLook is a look at an agent that hangs while hang is set, until the
// test ends; starts counts the looks begun. The test's cleanup lets every
// look go and waits for each to return.
type hungLook struct {
	hang    syncatomic.Bool
	starts  syncatomic.Int32
	release chan struct{}
}

func newHungLook(t *testing.T) *hungLook {
	t.Helper()
	was := waitFor(detectWait)
	h := &hungLook{release: make(chan struct{})}
	t.Cleanup(func() {
		h.letGo()
		detectsDone(t)
		waitFor(was)
	})
	return h
}

// waitFor sets detectWait, under the lock a look is started with, and
// gives what it was. Passes over a look that hangs wait 100ms; one that
// answers keeps the 3s, so a loaded runner's pause doesn't turn it into
// one not answered. detectWait is the package's: a test that sets it
// never runs in parallel (t.Parallel), or another test's looks would wait
// 100ms too.
func waitFor(d time.Duration) time.Duration {
	detects.Lock()
	defer detects.Unlock()
	was := detectWait
	detectWait = d
	return was
}

func (h *hungLook) look() bool {
	h.starts.Add(1)
	if h.hang.Load() {
		<-h.release
	}
	return true
}

func (h *hungLook) letGo() {
	select {
	case <-h.release:
	default:
		close(h.release)
	}
}

// detectsDone waits for every look out to return.
func detectsDone(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		detects.Lock()
		n := len(detects.out)
		detects.Unlock()
		if n == 0 {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%d looks still out", n)
		}
	}
}

// A look that hangs is no answer: an agent found before stays found while
// its look hangs, rather than turning into one not installed (#8245).
func TestHungDetectionKeepsTheLastAnswer(t *testing.T) {
	h := newHungLook(t)
	dir := filepath.Join(t.TempDir(), "agent")
	agent := func() *Agent { return &Agent{ID: "magpie-test-hung", Dir: dir, detect: h.look} }
	if !agent().Detected() {
		t.Fatal("not found by a look that answered at once")
	}
	was := waitFor(100 * time.Millisecond)
	h.hang.Store(true)
	for pass := range 3 {
		if !agent().Detected() {
			t.Fatalf("pass %d: found before, not found while its look hangs", pass)
		}
	}
	waitFor(was)
}

// Every pass over the agents asks again, and a look that hangs is never
// started again while it is out: each pass after the first answers at
// once. Once it returns, the next pass looks again.
func TestHungDetectionStartsOneLook(t *testing.T) {
	h := newHungLook(t)
	was := waitFor(100 * time.Millisecond)
	h.hang.Store(true)
	dir := filepath.Join(t.TempDir(), "agent")
	agent := func() *Agent { return &Agent{ID: "magpie-test-hung", Dir: dir, detect: h.look} }
	for pass := range 5 {
		if agent().Detected() {
			t.Fatalf("pass %d: found with no look answered", pass)
		}
	}
	if n := h.starts.Load(); n != 1 {
		t.Fatalf("%d looks started over 5 passes, the first still out", n)
	}
	h.hang.Store(false)
	h.letGo()
	detectsDone(t)
	waitFor(was)
	if !agent().Detected() {
		t.Fatal("not found once its look answered")
	}
	if n := h.starts.Load(); n != 2 {
		t.Fatalf("%d looks started, want a second once the first returned", n)
	}
}

// The Library asks SharedHere of Copilot CLI, which looks for Copilot's
// JetBrains plugin with the same glob (sharedApp): it is held to the same
// wait as Detected.
func TestHungSharedAppHoldsNoOne(t *testing.T) {
	h := newHungLook(t)
	waitFor(100 * time.Millisecond)
	h.hang.Store(true)
	dir := filepath.Join(t.TempDir(), "agent")
	a := &Agent{ID: "magpie-test-hung", Dir: dir, shared: "Test", sharedApp: h.look}
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.SharedHere()
		a.SharedRead()
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		h.letGo()
		t.Fatal("SharedHere and SharedRead still waiting after 20s on a look that hangs")
	}
}

// A look that panics panics in whoever asked, as it did when the look ran
// on the asker's goroutine: net/http's recover then ends that request
// alone, where a panic on the look's own goroutine would end magpie.
func TestDetectionPanicIsTheAskers(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "agent")
	a := &Agent{ID: "magpie-test-panics", Dir: dir, detect: func() bool { panic("the look's own") }}
	defer func() {
		if p := recover(); p != "the look's own" {
			t.Fatalf("recovered %v, want the look's panic", p)
		}
		detectsDone(t)
	}()
	a.Detected()
	t.Fatal("Detected returned from a look that panicked")
}

// SharedHere's look checks what SharedRead does, in the same look.
// Bounded on its own, SharedRead would give up first and answer "no" for
// want of time, and SharedHere's look would keep that "no" as an answer;
// here SharedHere's look stays out and unanswered for as long as the
// sharedApp hangs.
func TestHungSharedReadLeavesSharedHereUnknown(t *testing.T) {
	h := newHungLook(t)
	waitFor(100 * time.Millisecond)
	h.hang.Store(true)
	dir := filepath.Join(t.TempDir(), "agent")
	a := &Agent{ID: "magpie-test-hung", Dir: dir, shared: "Test", sharedApp: h.look}
	if a.SharedHere() {
		t.Fatal("shared here by a look that hasn't answered")
	}
	// past what SharedRead's own wait would have been
	time.Sleep(300 * time.Millisecond)
	if _, known := a.answer("shared here", func() bool { return true }); known {
		t.Fatal("SharedHere's look answered while the SharedRead it asked still hangs")
	}
	if n := h.starts.Load(); n != 1 {
		t.Fatalf("%d looks at the sharedApp started, want the one SharedHere's look made", n)
	}
}

// lookPair is two agents whose looks answer at once, but the first's only
// once the second's has started: asked one after another, the first waits
// out its detectWait unanswered, and only then is the second started.
func lookPair(t *testing.T, id string) []*Agent {
	t.Helper()
	release := make(chan struct{})
	t.Cleanup(func() {
		close(release)
		detectsDone(t)
	})
	second := make(chan struct{})
	dir := t.TempDir()
	return []*Agent{
		{ID: id + "-first", Name: "First", Dir: filepath.Join(dir, "first"), detect: func() bool {
			select {
			case <-second:
			case <-release:
			}
			return true
		}},
		{ID: id + "-second", Name: "Second", Dir: filepath.Join(dir, "second"), detect: func() bool {
			close(second)
			return true
		}},
	}
}

// A pass over the agents starts every look before it waits on any, so
// looks that hang together cost one detectWait between them, not one
// each in turn (#9662).
func TestDetectedInStartsEveryLookFirst(t *testing.T) {
	if got := DetectedIn(lookPair(t, "magpie-test-pair-in")); len(got) != 2 {
		t.Fatalf("DetectedIn found %d of 2 agents: the second's look started only after the first's wait ran out", len(got))
	}
}

// DetectedKnown, what a backup, a sync or a saved profile asks, is held
// to the same one wait: neither look is left unknown.
func TestDetectedKnownStartsEveryLookFirst(t *testing.T) {
	got, err := detectedKnownIn(lookPair(t, "magpie-test-pair-known"))
	if err != nil || len(got) != 2 {
		t.Fatalf("DetectedKnown found %d of 2 agents (%v): the second's look started only after the first's wait ran out", len(got), err)
	}
}
