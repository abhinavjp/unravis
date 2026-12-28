package localci

import (
	"os"
	"testing"
	"time"
)

func TestTheMsysAnchorRunsUntilReleased(t *testing.T) {
	needBash(t)
	cmd, release := startMsysAnchor(os.Environ())
	if cmd == nil {
		t.Fatal("the anchor did not start")
	}
	if cmd.ProcessState != nil {
		t.Fatal("the anchor ended before its release")
	}
	start := time.Now()
	release()
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		t.Fatalf("after release: %v", cmd.ProcessState)
	}
	if time.Since(start) > 8*time.Second {
		t.Fatal("release had to kill it")
	}
}
