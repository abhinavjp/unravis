package blackbox

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// flakyDisk is a volume whose free space can be read or not.
type flakyDisk struct {
	mu  sync.Mutex
	pct float64
	err error
}

func (d *flakyDisk) set(p float64, err error) { d.mu.Lock(); d.pct, d.err = p, err; d.mu.Unlock() }
func (d *flakyDisk) Free(string) (DiskInfo, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err != nil {
		return DiskInfo{}, d.err
	}
	return DiskInfo{Free: uint64(d.pct), Total: 100}, nil
}

// BL-1502. A recorder paused for a nearly full drive must stay paused when the free space cannot be read: "I could
// not read it" is not "there is room". It resumed, said "free space 0.0%", and wrote onto the drive it had just
// judged too full, then paused again at the next pass that could read it.
func TestRecorderStaysPausedWhenTheFreeSpaceCannotBeRead(t *testing.T) {
	g := newRig(t, nil)
	disk := &flakyDisk{pct: 80}
	g.r.o.Disk = disk
	g.r.Tick(g.clk.t)
	disk.set(1, nil)
	g.tick(61 * time.Second)
	if st := g.r.Status(g.clk.t); st.State != StateDiskLow {
		t.Fatalf("state %q, want paused for a low disk", st.State)
	}
	n := g.col.n

	disk.set(0, errors.New("the device is not ready"))
	g.tick(61 * time.Second)
	if st := g.r.Status(g.clk.t); st.State != StateDiskLow {
		t.Fatalf("state %q after an unreadable drive, want still %q", st.State, StateDiskLow)
	}
	m := g.s.Manifest()
	if hasEvent(m, EventResumed) {
		t.Fatal("a resumed event was raised though nothing says there is room")
	}
	if !m.PausedDiskLow || g.col.n != n {
		t.Fatalf("pause kept %v, samples %d -> %d: a sample was written onto the full drive", m.PausedDiskLow, n, g.col.n)
	}

	// A reading that says there is room ends the pause, as before.
	disk.set(80, nil)
	g.tick(61 * time.Second)
	if st := g.r.Status(g.clk.t); st.State != StateRunning || !hasEvent(g.s.Manifest(), EventResumed) {
		t.Fatalf("state %q, want running again with a resumed event", st.State)
	}
}
