package agent

import (
	"fmt"
	"log"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
)

// Finding an agent stats, opens and lists its files and folders, and an
// open that never returns held whoever asked: on a Mac whose approval of
// access to another app's data is stuck, an open of a folder under
// Application Support/Google never returned, and the Library tab, `magpie
// library` and the app's shutdown waited on it for good (tburman, #8245).
// A look is now made on a goroutine of its own, and one that hasn't
// answered in detectWait gives what the last look of the same agent and
// files answered: a look that hangs is no answer, so it never turns an
// agent found before into one not installed. With no look answered yet the
// answer is unknown: Detected says not found, which hides a row for the
// pass, and DetectedKnown says which agents it couldn't tell, so what
// writes every agent's settings (a backup, a sync, a profile) stops rather
// than writing them as missing. A look still out isn't started again:
// every later pass waits out what is left of its detectWait, then answers
// at once, until it returns. A look never asks for another in a look of
// its own (SharedHere's checks SharedRead's with sharedRead, and Copilot
// CLI's sharedApp VS Code's with detected): bounded apart, the inner one
// would answer "no" for want of time first, and the outer would keep that
// "no" as its answer. proc's reach does the same for PATH folders, but
// asks a folder named beforehand, where an agent's look opens what it
// finds (a glob's matches, a config's links).

// detectWait is how long a look has to answer. A var for the tests,
// which set it under detects' lock (waitFor).
var detectWait = 3 * time.Second

var detects = struct {
	sync.Mutex
	out  map[string]*detectRun // a look not returned yet, by key
	last map[string]bool       // what the last look that returned answered
}{out: map[string]*detectRun{}, last: map[string]bool{}}

type detectRun struct {
	done     chan struct{}
	deadline time.Time
	ok       bool   // set before done closes
	panicked any    // what the look panicked with, given to whoever waits
	stack    []byte // where it panicked
}

// answer is f, a look at whether the agent is here (what names it), on a
// goroutine of its own bounded by detectWait; known is false when it
// hasn't answered in time and no look of it has before. Agents are built
// again for every list, so a look is known by the agent's id and the
// files it looks at, not by the *Agent.
func (a *Agent) answer(what string, f func() bool) (ok, known bool) {
	return waitLook(a.startLook(what, f))
}

// startLook starts f unless a look of the same key is out, and gives the
// look to wait on. Its detectWait runs from its start, so a pass that
// starts every agent's look before it waits on any (detectedAll) waits
// one detectWait in all, not one for each look that hangs.
func (a *Agent) startLook(what string, f func() bool) (string, *detectRun) {
	key := strings.Join([]string{what, a.ID, a.WSL, a.Path, a.Dir, a.Bin}, "\x00")
	detects.Lock()
	defer detects.Unlock()
	l := detects.out[key]
	if l == nil {
		l = &detectRun{done: make(chan struct{}), deadline: time.Now().Add(detectWait)}
		detects.out[key] = l
		go l.run(key, f)
	}
	return key, l
}

// waitLook waits for l until its deadline, then gives the last answer of
// its key, as answer says.
func waitLook(key string, l *detectRun) (ok, known bool) {
	t := time.NewTimer(time.Until(l.deadline))
	defer t.Stop()
	select {
	case <-l.done:
		return l.result(), true
	case <-t.C:
	}
	select {
	case <-l.done:
		return l.result(), true
	default:
	}
	detects.Lock()
	defer detects.Unlock()
	ok, known = detects.last[key]
	return ok, known
}

// detectAnswer is what DetectedAnswer gave for one agent.
type detectAnswer struct{ ok, known bool }

// detectedAll is DetectedAnswer of each of all, in order, with every look
// started before any is waited on: with several looks hung at once
// (approval of another app's data stuck on a Mac, under a folder they
// share), a pass waits about one detectWait, not one for each (#9662).
func detectedAll(all []*Agent) []detectAnswer {
	type started struct {
		key string
		l   *detectRun
	}
	looks := make([]started, len(all))
	for i, a := range all {
		looks[i].key, looks[i].l = a.startLook("detected", a.detected)
	}
	out := make([]detectAnswer, len(all))
	for i, s := range looks {
		out[i].ok, out[i].known = waitLook(s.key, s.l)
	}
	return out
}

func (l *detectRun) run(key string, f func() bool) {
	defer close(l.done)
	defer func() {
		p := recover()
		detects.Lock()
		if p != nil {
			l.panicked, l.stack = p, debug.Stack()
		} else {
			detects.last[key] = l.ok
		}
		if detects.out[key] == l {
			delete(detects.out, key)
		}
		detects.Unlock()
	}()
	l.ok = f()
}

// result is what the look answered; a panic in it is the asker's, as it
// was when the look ran on the asker's own goroutine, with where it was
// raised logged first, since the asker's stack doesn't show it.
func (l *detectRun) result() bool {
	if l.panicked != nil {
		log.Printf("agent: a look at whether an agent is here panicked: %v\n%s", l.panicked, l.stack)
		panic(l.panicked)
	}
	return l.ok
}

// DetectedKnown is Detected, or an error naming the agents whose look
// hasn't answered with none answered before: unknown, not missing. What
// writes down every agent's settings (backup.Collect, profile.Snapshot)
// stops on it, rather than writing such an agent as not here.
func DetectedKnown() ([]*Agent, error) { return detectedKnownIn(All()) }

func detectedKnownIn(all []*Agent) ([]*Agent, error) {
	var out []*Agent
	var unknown []string
	for i, ans := range detectedAll(all) {
		a := all[i]
		if !ans.known {
			unknown = append(unknown, a.Name)
			continue
		}
		if ans.ok && !a.Nested {
			out = append(out, a)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return out, fmt.Errorf("can't tell whether these agents are here (no answer in %s): %s", detectWait, strings.Join(unknown, ", "))
	}
	return out, nil
}
