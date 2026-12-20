package localci

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailedStepLineReadsOnlyTheEndOfABigLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "01-step.log")
	if err := os.WriteFile(p, []byte(strings.Repeat("noise line\n", 200000)+"the real failure\r\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := logTail(p)
	if err != nil || len(b) != logTailBytes {
		t.Fatalf("tail: %d bytes, %v", len(b), err)
	}
	if got := failedStepLine(StepResult{LogFile: p}); got != ": the real failure" {
		t.Fatalf("got %q", got)
	}
}
