package blackbox

import (
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// waitShareGuardClear waits until no share read is outstanding in the package-level guard (reads end on other goroutines).
func waitShareGuardClear() {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		shareReadsMu.Lock()
		n := len(shareReads)
		shareReadsMu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// Fix 1: mode all counts the recording drive, so 16 shares are refused, and 15 are fine.
func TestDiskDrivesAllCountsRecordingDrive(t *testing.T) {
	needWindows(t)
	var shares []string
	for i := 0; i < 16; i++ {
		shares = append(shares, `\\srv\s`+string(rune('a'+i)))
	}
	err := diskCfg(&DiskDrivesSettings{Mode: "all", Shares: shares}).Validate()
	if err == nil || !strings.Contains(err.Error(), "counting the recording drive") {
		t.Fatalf("16 shares in mode all: %v", err)
	}
	if err := diskCfg(&DiskDrivesSettings{Mode: "all", Shares: shares[:15]}).Validate(); err != nil {
		t.Fatalf("15 shares in mode all: %v", err)
	}
}

// Fix 1: composeDiskStatus never drops a share, even when the caller gives it too many rows.
func TestComposeDiskStatusNeverDropsAShare(t *testing.T) {
	local := []DiskRow{{Letter: "D", Type: DiskTypeFixed, State: DiskOK, Recording: true}}
	var shares []DiskRow
	for i := 0; i < 16; i++ {
		shares = append(shares, DiskRow{Path: `\\s\x` + string(rune('a'+i)), Type: DiskTypeShare, State: DiskWaiting})
	}
	st := composeDiskStatus("all", local, shares)
	n, rec := 0, 0
	for _, r := range st.Rows {
		if r.Path != "" {
			n++
		}
		if r.Recording {
			rec++
		}
	}
	if n != 16 { // 16 shares plus the recording drive cannot be saved (Validate refuses it), but no share may be lost if it ever arrives
		t.Fatalf("%d rows, %d shares kept: %+v", len(st.Rows), n, st.Rows)
	}
	// Even with the recording drive present, no share is lost and the other local rows go first.
	local = []DiskRow{{Letter: "C", Type: DiskTypeFixed, State: DiskOK}, {Letter: "D", Type: DiskTypeFixed, State: DiskOK, Recording: true}}
	st = composeDiskStatus("all", local, shares[:15])
	if len(st.Rows) != 16 || st.More != 1 || st.Rows[0].Letter != "D" {
		t.Fatalf("rows %+v more %d", st.Rows, st.More)
	}
}

// Fix 2: a server name of dots is refused, not rewritten to another server.
func TestNormalizeDiskPathRefusesDotServer(t *testing.T) {
	for _, p := range []string{`\\.\pipe\foo`, `\\.\x`, `\\..\share`, `\\...\share`, `\\\server\share`} {
		got, err := NormalizeDiskPath(p)
		if err == nil {
			t.Errorf("%q accepted as %q", p, got)
			continue
		}
		if _, ok := err.(diskPathErr); !ok {
			t.Errorf("%q: error %T is not a diskPathErr", p, err)
		}
	}
	if _, err := NormalizeDiskPath(`\\.\pipe\foo`); err == nil || !strings.Contains(err.Error(), "A server name cannot be . or ..") {
		t.Errorf("message: %v", err)
	}
	// Repeated backslashes elsewhere are still normalised.
	if got, err := NormalizeDiskPath(`\\srv\share\\dir\.\x`); err != nil || got != `\\srv\share\dir\x` {
		t.Errorf("elsewhere: %q %v", got, err)
	}
}

// Fix 3: more Windows answers that mean "no".
func TestClassifyDiskErrMoreDefiniteAnswers(t *testing.T) {
	for no, want := range map[syscall.Errno]string{
		1219: ReasonAccessDenied, 1260: ReasonAccessDenied, 1909: ReasonAccessDenied,
		123: ReasonNotFound, 161: ReasonNotFound, 206: ReasonNotFound,
	} {
		if got, ok := classifyDiskErr(no); !ok || got != want {
			t.Errorf("errno %d: %q %v, want %q definite", no, got, ok, want)
		}
	}
	for _, no := range []syscall.Errno{121, 995, 1, 1000} {
		if _, ok := classifyDiskErr(no); ok {
			t.Errorf("errno %d must stay soft", no)
		}
	}
}

// Fix 4: two watchers on the same path start one read; a different path is not blocked.
func TestShareGuardOneReadPerPath(t *testing.T) {
	waitShareGuardClear()
	f := newFakeShares()
	const other = `\\fileserver\other`
	f.set(shareA, shareAnswer{info: DiskInfo{Free: 10, Total: 100}}, true)
	f.set(other, shareAnswer{info: DiskInfo{Free: 20, Total: 100}}, false)
	now, adv := shareClock()
	w1 := newShareWatch(f, []string{shareA}, now)
	w1.poll(now())
	waitFor(t, "first read", func() bool { return f.counter(shareA).Load() == 1 })

	w2 := newShareWatch(f, []string{strings.ToUpper(shareA), other}, now) // a restart: same path, other case
	w2.poll(now())
	waitFor(t, "other path read", func() bool { return rowOf(t, w2, now(), 1).State == DiskOK })
	time.Sleep(50 * time.Millisecond)
	if n := f.counter(shareA).Load() + f.counter(strings.ToUpper(shareA)).Load(); n != 1 {
		t.Fatalf("%d reads of one path outstanding, want 1", n)
	}
	if r := rowOf(t, w2, now(), 0); r.State != DiskWaiting {
		t.Fatalf("new watcher row %+v, want waiting", r)
	}
	// The old read ends: the guard is freed and the next poll of the new watcher reads again.
	f.set(strings.ToUpper(shareA), shareAnswer{info: DiskInfo{Free: 30, Total: 100}}, false)
	close(f.release)
	waitShareGuardClear()
	adv(time.Second)
	w2.poll(now())
	waitFor(t, "new watcher read", func() bool { return rowOf(t, w2, now(), 0).State == DiskOK })
	waitShareGuardClear()
}

type panicShares struct{ n atomic.Int32 }

func (p *panicShares) Read(string) (DiskInfo, error) {
	p.n.Add(1)
	panic("boom")
}

// Fix 4: a panicking reader does not crash; the share is waiting and the guard is freed.
func TestShareReaderPanicIsSoft(t *testing.T) {
	waitShareGuardClear()
	p := &panicShares{}
	now, _ := shareClock()
	w := newShareWatch(p, []string{shareA}, now)
	w.poll(now())
	waitFor(t, "the panicking read", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return p.n.Load() == 1 && !w.items[0].inflight
	})
	if r := rowOf(t, w, now(), 0); r.State != DiskWaiting || r.Reason != "" {
		t.Fatalf("row %+v, want waiting", r)
	}
	waitShareGuardClear()
}

// Fix 5: a path with credentials is never echoed.
func TestDiskDrivesDoesNotEchoCredentials(t *testing.T) {
	needWindows(t)
	for _, p := range []string{`\\user:pw@host\share`, `\\host\share@x\`} {
		err := diskCfg(&DiskDrivesSettings{Mode: "selected", Shares: []string{p}}).Validate()
		if err == nil {
			t.Fatalf("%q accepted", p)
		}
		if strings.Contains(err.Error(), "pw") || strings.Contains(err.Error(), "host") || !strings.Contains(err.Error(), "that path") {
			t.Errorf("%q: error echoes the path: %v", p, err)
		}
	}
}
