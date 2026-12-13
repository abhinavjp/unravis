package blackbox

import (
	"encoding/json"
	"runtime"
	"testing"
	"time"
)

// FID-22 enforcing tests (docs/blackbox/FID-22-footprint.md). Each row of the budget table names the test that holds it.

// Drives and paths together never pass 16: the settings refuse more, and the rows never show more.
func TestDiskBudgetCapsDrivesAndSharesAt16(t *testing.T) {
	needWindows(t)
	if n, v := MaxDiskEntries, MaxVolumes; n != 16 || v != 16 {
		t.Fatalf("the cap is one number of 16 shared with BL-802, got %d and %d", n, v)
	}
	var shares []string
	for i := 0; i < 16; i++ {
		shares = append(shares, `\\srv\s`+string(rune('a'+i)))
	}
	// The recording drive counts in mode all too: 15 shares fit, 16 do not.
	if err := diskCfg(&DiskDrivesSettings{Mode: "all", Shares: shares[:15]}).Validate(); err != nil {
		t.Fatalf("15 shares and the recording drive are allowed: %v", err)
	}
	if err := diskCfg(&DiskDrivesSettings{Mode: "all", Shares: shares}).Validate(); err == nil {
		t.Fatal("16 shares and the recording drive must be refused")
	}
	if err := diskCfg(&DiskDrivesSettings{Mode: "selected", Letters: []string{"A", "B"}, Shares: append(shares[:15:15], shares[15])}).Validate(); err == nil {
		t.Fatal("2 letters + 16 shares + the recording drive must be refused")
	}
	// At read time, however many fixed drives there are, the rows stop at 16 and a share watch holds at most 16 shares.
	var local []DiskRow
	for i := 0; i < 26; i++ {
		local = append(local, DiskRow{Letter: string(rune('A' + i)), State: DiskOK})
	}
	if got := composeDiskStatus("all", local, nil); len(got.Rows) != 16 {
		t.Fatalf("%d rows, want 16", len(got.Rows))
	}
	var many []string
	for i := 0; i < 40; i++ {
		many = append(many, `\\srv\s`+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if w := newShareWatch(nil, many, time.Now); len(w.items) != 16 {
		t.Fatalf("a share watch holds %d shares, want 16", len(w.items))
	}
}

// Bytes per sample line: the 16 drives of the worst case (every field at its widest) stay under the BL-802 limit of 1 KB, and
// no share ever enters the line.
func TestDiskBudgetSampleLineUnderBL802Limit(t *testing.T) {
	var l []VolumeRead
	for i := 0; i < MaxDiskEntries; i++ {
		l = append(l, VolumeRead{Letter: string(rune('A' + i)), Fixed: true, Info: DiskInfo{Free: 1<<64 - 1, Total: 1<<64 - 1}})
	}
	c := volumeCache{sel: selFor(&DiskDrivesSettings{Mode: "all"})}
	c.accept(l, time.Now())
	b, err := json.Marshal(Sample{Volumes: c.vols})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) >= 1024 {
		t.Fatalf("16 drives at their widest add %d bytes to a sample line, want under 1024", len(b))
	}
	t.Logf("16 drives, widest values, line: %d bytes", len(b))
}

// Between their reads the sample pays nothing for the shares: no allocation, no goroutine.
func TestDiskBudgetPollBetweenReadsAllocatesNothing(t *testing.T) {
	var paths []string
	for i := 0; i < MaxDiskEntries; i++ {
		paths = append(paths, `\\srv\s`+string(rune('a'+i)))
	}
	w := newShareWatch(nil, paths, time.Now)
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	for _, it := range w.items {
		it.started, it.lastStart = true, now
	}
	if n := testing.AllocsPerRun(100, func() { w.poll(now.Add(15 * time.Second)) }); n != 0 {
		t.Fatalf("poll between reads allocates %.0f, want 0", n)
	}
	// poll starts a goroutine only by marking the share in flight, so that is what is checked. The process-wide
	// goroutine count is not: goroutines of earlier tests exit at any moment, which made this fail on develop (4 -> 2).
	for _, it := range w.items {
		if it.inflight {
			t.Fatalf("poll between reads started a read of %s", it.path)
		}
	}
}

// 16 shares that all hang use 16 goroutines, however long the recorder runs: no pile-up.
func TestDiskBudgetStuckSharesUseOneGoroutineEach(t *testing.T) {
	f := newFakeShares()
	var paths []string
	for i := 0; i < MaxDiskEntries; i++ {
		p := `\\srv\s` + string(rune('a'+i))
		paths = append(paths, p)
		f.set(p, shareAnswer{}, true)
	}
	t.Cleanup(func() { close(f.release); waitShareGuardClear() })
	now, adv := shareClock()
	w := newShareWatch(f, paths, now)
	w.poll(now())
	waitFor(t, "every read to start", func() bool {
		for _, p := range paths {
			if f.counter(p).Load() != 1 {
				return false
			}
		}
		return true
	})
	base := runtime.NumGoroutine()
	for i := 0; i < 60; i++ { // an hour of minutes
		adv(time.Minute)
		w.poll(now())
	}
	time.Sleep(20 * time.Millisecond)
	if n := runtime.NumGoroutine(); n > base {
		t.Fatalf("goroutines grew from %d to %d over an hour of polls", base, n)
	}
	for _, p := range paths {
		if n := f.counter(p).Load(); n != 1 {
			t.Fatalf("%s: %d reads, want 1 outstanding", p, n)
		}
	}
}

// With "recording" or "selected" the lister is told to leave every other letter alone, so the read costs one classification and
// one space call per watched drive. Absent and "all" classify every letter, as BL-802 did.
func TestDiskBudgetSkipLeavesUnwatchedLettersAlone(t *testing.T) {
	needWindows(t)
	skip := diskCfg(&DiskDrivesSettings{Mode: "selected", Letters: []string{"E"}}).DiskLetterSkip()
	if skip == nil || skip("D") || skip("E") || !skip("C") || !skip("Z") {
		t.Fatal("selected E with recording drive D: only D and E are read")
	}
	rec := diskCfg(&DiskDrivesSettings{Mode: "recording"}).DiskLetterSkip()
	if rec == nil || rec("D") || !rec("E") {
		t.Fatal("recording: only D is read")
	}
	if diskCfg(&DiskDrivesSettings{Mode: "all"}).DiskLetterSkip() != nil || diskCfg(nil).DiskLetterSkip() != nil {
		t.Fatal("all and absent classify every letter")
	}
}
