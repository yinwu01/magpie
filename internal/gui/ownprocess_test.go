package gui

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// ownProcessEnv names the test a child of this binary runs alone.
const ownProcessEnv = "MAGPIE_TEST_OWN_PROCESS"

// inOwnProcess runs the calling test again, alone, in a child process of
// this test binary, and says whether this is that child: the test makes
// its count when it is, and returns when it isn't. runtime.MemStats
// counts every goroutine in the process, so one an earlier test left
// running, or a GC it starts, can push a bound on bytes over; the child
// runs no other test. TestProvidersWriteGrowsNoBufferItsSize was red
// once in a full run and green alone (#8089).
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv(ownProcessEnv) == t.Name() {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// a child that hangs prints its stacks before this run's own deadline
	timeout := "0"
	if d, ok := t.Deadline(); ok {
		timeout = max(time.Until(d)*9/10, time.Second).Round(time.Second).String()
	}
	cmd := exec.Command(exe, "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v", "-test.timeout="+timeout)
	// -cpu sets GOMAXPROCS for this run; the child takes it too
	cmd.Env = append(os.Environ(), ownProcessEnv+"="+t.Name(), "GOMAXPROCS="+strconv.Itoa(runtime.GOMAXPROCS(0)))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s in its own process: %v\n%s", t.Name(), err, out)
	}
	if bytes.Contains(out, []byte("--- SKIP: "+t.Name()+" ")) {
		t.Skipf("%s skipped in its own process:\n%s", t.Name(), out)
	}
	if !bytes.Contains(out, []byte("--- PASS: "+t.Name()+" ")) {
		t.Fatalf("%s didn't pass in its own process:\n%s", t.Name(), out)
	}
	if testing.Verbose() {
		t.Logf("in its own process:\n%s", out)
	}
	return false
}
