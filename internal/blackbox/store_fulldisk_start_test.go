package blackbox

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// BL-1500. A drive with no room left must not stop the recorder from starting: the recorder is the only thing that
// removes its own old recordings and the only thing that says "disk low", so a start that fails on the first manifest
// write leaves a service that Windows restarts every minute into the same failure, with no status page.
func TestOpenStoreStartsOnAFullDriveAndRecoversByItself(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	s, err := OpenStore(dir, StoreOptions{Name: "box", Version: "test", Host: "H", IntervalSeconds: 15, RunID: "r1", Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ { // 30 hours of history: six of them are outside the keep floor
		c.t = t0.Add(time.Duration(i) * time.Hour)
		if err := s.Append(smp("r1", uint64(i+1), c.t), ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close("stopped"); err != nil {
		t.Fatal(err)
	}

	// The drive fills up to the last byte while the service is down: every manifest write is refused.
	full := true
	prev := manifestWriteFn
	manifestWriteFn = func(path string, data []byte, perm os.FileMode, sync bool) error {
		if full {
			return &os.PathError{Op: "write", Path: path, Err: syscall.ENOSPC}
		}
		return prev(path, data, perm, sync)
	}
	t.Cleanup(func() { manifestWriteFn = prev })

	c.t = t0.Add(30 * time.Hour)
	s2, err := OpenStore(dir, StoreOptions{Name: "box", Version: "test", Host: "H", IntervalSeconds: 15, RunID: "r2", Now: c.now})
	if err != nil {
		t.Fatalf("a full drive stopped the recorder from starting: %v", err)
	}
	if s2.ManifestWritable() {
		t.Fatal("the manifest write failed, the store must say so")
	}

	// The recorder runs: its first housekeeping pass sees the short drive and pauses.
	cfg := Default()
	cfg.Name, cfg.Folder = "box", dir
	cfg.Record.LogsCatalogue = false
	disk := &pctDisk{pct: 0}
	col := &fakeCollector{}
	mono := time.Duration(0)
	r := NewRecorder(RecorderOptions{Config: cfg, Store: s2, Collector: col, Disk: disk, RunID: "r2", Now: c.now,
		Mono: func() time.Duration { return mono }})
	r.Tick(c.t)
	if st := r.Status(c.t); st.State != StateDiskLow {
		t.Fatalf("state %q, want %q", st.State, StateDiskLow)
	}

	// Space comes back: recording resumes by itself and the manifest reaches the disk again.
	full = false
	disk.set(80)
	c.t = c.t.Add(2 * time.Minute)
	mono += 2 * time.Minute
	r.Tick(c.t)
	if st := r.Status(c.t); st.State != StateRunning || col.n != 1 {
		t.Fatalf("state %q samples %d, want running and 1", st.State, col.n)
	}
	if !s2.ManifestWritable() {
		t.Fatal("the manifest was not written after space came back")
	}
	m, err := readManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(m.Runs); n == 0 || m.Runs[n-1].ID != "r2" || m.State != ManifestRunning {
		t.Fatalf("the manifest on disk does not show the new run: state %q runs %d", m.State, len(m.Runs))
	}
	if _, err := os.Stat(filepath.Join(dir, FileNameFor(c.t))); err != nil {
		t.Fatalf("no sample file after the resume: %v", err)
	}
	_ = r.stop("stopped")
}

// A start on a folder that cannot be written for another reason still fails: only a full drive is something the
// recorder can cure itself.
func TestOpenStoreStillRefusesAFolderItMayNotWrite(t *testing.T) {
	prev := manifestWriteFn
	manifestWriteFn = func(path string, _ []byte, _ os.FileMode, _ bool) error {
		return &os.PathError{Op: "open", Path: path, Err: os.ErrPermission}
	}
	t.Cleanup(func() { manifestWriteFn = prev })
	if _, err := OpenStore(t.TempDir(), StoreOptions{Name: "box", IntervalSeconds: 15, RunID: "r1"}); err == nil {
		t.Fatal("want an error")
	}
}
