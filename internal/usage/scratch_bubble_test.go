package usage

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// shortScratchLinger sets scratchLinger to d for the test.
func shortScratchLinger(t *testing.T, d time.Duration) {
	was := scratchLinger
	scratchLinger = d
	t.Cleanup(func() {
		scratchLinger = was
		ReleaseScratch()
		keptMessagePicks.Store(nil)
	})
}

// keptScratch names the scratch a pairing put back that is still kept:
// the matcher's (lingerScratch) and withMessagePairs' (messagePicksSweep).
func keptScratch() string {
	var kept []string
	if keptMatch.Load() != nil || keptPicks.Load() != nil {
		kept = append(kept, "the matcher's")
	}
	if keptMessagePicks.Load() != nil {
		kept = append(kept, "the message picks'")
	}
	return strings.Join(kept, " and ")
}

// scratchGoesWithin fails t unless every kept scratch goes within d.
func scratchGoesWithin(t *testing.T, d time.Duration, why string) {
	t.Helper()
	for deadline := time.Now().Add(d); keptScratch() != ""; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s kept %s", keptScratch(), why)
		}
	}
}

// keptBoth fails t unless both scratches are kept for the next call.
func keptBoth(t *testing.T, why string) {
	t.Helper()
	if keptMatch.Load() == nil || keptMessagePicks.Load() == nil {
		k := "nothing"
		if kept := keptScratch(); kept != "" {
			k = "only " + kept
		}
		t.Fatalf("let go %s: %s kept", why, k)
	}
}

// When the first pairing of a test process is inside a test's synctest
// bubble, it armed each scratch sweep with a timer of the bubble's, and
// the next pairing outside it reset that timer: "fatal error: reset of
// synctest timer from outside bubble" (#8656). Only test binaries make
// bubbles. That timer never runs once the bubble ends, so the pairing
// after it arms a sweep that does.
func TestScratchSweepArmedInABubble(t *testing.T) {
	shortScratchLinger(t, 2*time.Second)
	now := time.Date(2026, 10, 1, 13, 0, 0, 0, time.UTC)
	g, l := pairFixture(12, 9)
	ReleaseScratch()
	synctest.Test(t, func(t *testing.T) {
		pairRows(All, now, g, l, nil, nil)
	})
	pairRows(All, now, g, l, nil, nil)
	keptBoth(t, "before the next call")
	scratchGoesWithin(t, 30*time.Second, "30s after the last pairing, with scratchLinger 2s: no sweep ran after the bubble's")
}

// A pairing inside a bubble after one outside it left the scratch kept
// for the rest of the test process: its Reset of the sweep's timer read
// the bubble's clock (from 2000-01-01) as the runtime's, and the timer
// came due decades on. A sweep armed outside a bubble now runs as armed.
func TestScratchSweepArmedOutsideABubble(t *testing.T) {
	shortScratchLinger(t, 2*time.Second)
	now := time.Date(2026, 10, 1, 13, 0, 0, 0, time.UTC)
	g, l := pairFixture(12, 9)
	ReleaseScratch()
	pairRows(All, now, g, l, nil, nil)
	synctest.Test(t, func(t *testing.T) {
		pairRows(All, now, g, l, nil, nil)
	})
	keptBoth(t, "before the next call")
	scratchGoesWithin(t, 30*time.Second, "30s after the last pairing, with scratchLinger 2s: the pairing in the bubble kept the sweep from letting it go")
}

// A pairing within scratchLinger of the last keeps the scratch past the
// sweep the first one armed, until scratchLinger after it (#2278). Run on
// a bubble's clock, so no wall-clock time is measured. The pairing outside
// the bubble first leaves the latest sweep on the real clock, so the
// first pairing in the bubble arms one of its own whatever ran before.
func TestPairScratchKeptUntilLingerAfterLastPairing(t *testing.T) {
	shortScratchLinger(t, 30*time.Second)
	now := time.Date(2026, 10, 1, 13, 0, 0, 0, time.UTC)
	g, l := pairFixture(12, 9)
	ReleaseScratch()
	pairRows(All, now, g, l, nil, nil)
	synctest.Test(t, func(t *testing.T) {
		pairRows(All, now, g, l, nil, nil)
		time.Sleep(20 * time.Second)
		pairRows(All, now, g, l, nil, nil)
		time.Sleep(20 * time.Second) // past the first sweep, 20s after the last pairing
		synctest.Wait()
		keptBoth(t, "20s after a pairing, with scratchLinger 30s")
		time.Sleep(15 * time.Second)
		synctest.Wait()
		if k := keptScratch(); k != "" {
			t.Fatalf("%s kept 35s after the last pairing, with scratchLinger 30s", k)
		}
	})
}
