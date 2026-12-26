package bbsql

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// holdSample makes the removal of one file fail, as Windows does while another program (a reader, a backup, a virus scan) has it open.
func holdSample(t *testing.T, held func(name string) bool) {
	t.Helper()
	removeSampleFile = func(p string) error {
		if held(filepath.Base(p)) {
			return &os.PathError{Op: "remove", Path: p, Err: errors.New("the process cannot access the file because it is being used by another process")}
		}
		return os.Remove(p)
	}
	t.Cleanup(func() { removeSampleFile = os.Remove })
}

// BL-1565: one old SQL file that cannot be removed now must not stop the SQL recording. The other files still go, and the held one
// goes in a later sweep.
func TestBL1565AHeldOldFileDoesNotStopTheRecording(t *testing.T) {
	now := time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
	r.KeepHours, r.MaxBytes = 1, 1<<20
	held := writeSample(t, r.Dir, now.Add(-9*time.Hour), "{}\n")
	other := writeSample(t, r.Dir, now.Add(-8*time.Hour), "{}\n")
	holdSample(t, func(name string) bool { return name == filepath.Base(held) })

	if err := r.Tick(now); err != nil {
		t.Fatalf("one held file stopped the recording: %v", err)
	}
	if n := sampleCount(t, r.Dir, "waits"); n != 1 {
		t.Fatalf("samples = %d, want 1", n)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Errorf("the other expired file was not removed: %v", err)
	}

	removeSampleFile = os.Remove
	r.Mono = func() time.Duration { return r.lastRotateMono + time.Hour } // the steady clock agrees: no clock jump
	if err := r.rotate(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(held); !os.IsNotExist(err) {
		t.Errorf("the file was not removed once it was free: %v", err)
	}
}

// The size limit stays a limit: a held file is made up for by the next oldest hour, and a folder that cannot be brought under the
// limit because nothing can be removed still refuses new samples.
func TestBL1565TheSizeLimitHoldsWithHeldFiles(t *testing.T) {
	now := time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)
	r := NewRunner(t.TempDir(), ConnConfig{})
	r.KeepHours, r.MaxBytes = 24, 250
	line := strings.Repeat("x", 99) + "\n"
	held := writeSample(t, r.Dir, now.Add(-3*time.Hour), line)
	next := writeSample(t, r.Dir, now.Add(-2*time.Hour), line)
	newest := writeSample(t, r.Dir, now.Add(-time.Hour), line)
	holdSample(t, func(name string) bool { return name == filepath.Base(held) })
	if err := r.rotate(now); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if _, err := os.Stat(next); !os.IsNotExist(err) {
		t.Errorf("the next oldest hour was not removed: %v", err)
	}
	if _, err := os.Stat(newest); err != nil {
		t.Errorf("more was removed than the limit needs: %v", err)
	}

	r.MaxBytes = 150
	holdSample(t, func(string) bool { return true })
	if err := r.checkDisk(now); !errors.Is(err, errDiskSweep) {
		t.Errorf("a folder over its limit that cannot be swept gave %v, want the sweep refusal", err)
	}
}
