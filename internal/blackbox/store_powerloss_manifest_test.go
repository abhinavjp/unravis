package blackbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// BL-1503. After a power loss the manifest can come back as a file of the right length that holds nothing: it was
// renamed into place before its bytes reached the disk. Two things must hold.

// One: every manifest that replaces the old one is flushed before the rename, so the file named manifest.json is
// never one whose bytes are still only in memory.
func TestManifestIsFlushedBeforeItReplacesTheOldOne(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s := openT(t, dir, "r1", c)
	prev := manifestWriteFn
	var unsynced int
	manifestWriteFn = func(path string, data []byte, perm os.FileMode, sync bool) error {
		if !sync {
			unsynced++
		}
		return prev(path, data, perm, sync)
	}
	t.Cleanup(func() { manifestWriteFn = prev })
	_ = s.Append(smp("r1", 1, t0), "")                    // first sample of a file: a manifest write
	s.Event(EventPausedDiskLow, "free space 1.0% is low") // an event: a manifest write
	c.t = t0.Add(time.Hour)
	_ = s.Append(smp("r1", 2, c.t), "") // an hour roll: a manifest write
	if unsynced != 0 {
		t.Fatalf("%d manifest writes replaced the file without flushing it first", unsynced)
	}
}

// Two: when it happened anyway, the start that finds the empty manifest must not call it a clean stop. The recorder
// writes "stopped" with a flush, so a manifest that cannot be read is what a crash or a power loss leaves.
func TestUnreadableManifestIsACrashNotACleanStop(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s, err := OpenStore(dir, StoreOptions{Name: "box", Version: "test", Host: "H", IntervalSeconds: 15, RunID: "r1", Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close("done") }) // only so Windows can remove the folder: runs after the checks
	for i := 0; i < 4; i++ {
		c.t = t0.Add(time.Duration(i) * 15 * time.Second)
		_ = s.Append(smp("r1", uint64(i+1), c.t), "")
	}
	// Power loss: no Close, and the manifest is a block of zero bytes.
	if err := os.WriteFile(filepath.Join(dir, ManifestName), make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}
	c.t = t0.Add(10 * time.Minute)
	s2 := openT(t, dir, "r2", c)
	if err := s2.Append(smp("r2", 1, c.t), ""); err != nil {
		t.Fatal(err)
	}
	m := s2.Manifest()
	if m.SampleCount() != 5 {
		t.Fatalf("samples %d, want the 4 from before and the new one", m.SampleCount())
	}
	if len(m.Gaps) != 1 || m.Gaps[0].Cause != CauseCrash {
		t.Fatalf("gaps %+v, want one with cause %q", m.Gaps, CauseCrash)
	}
	var restart string
	for _, e := range m.Events {
		if e.Kind == EventRestart {
			restart = e.Detail
		}
	}
	if restart != RestartAfterCrash {
		t.Fatalf("restart event %q, want %q", restart, RestartAfterCrash)
	}
}
