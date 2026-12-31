package blackbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// RV-BB-2 / PLAN O-1: the free-space rule keeps the newest 24 hours of
// recordings. 30 hourly files of 1000 bytes: hours 00-04 are older than the
// floor, hours 05-29 are the floor (25 files: back to newest-24h), hour 29 is the open file.
func TestHousekeepKeepFloor(t *testing.T) {
	from := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name        string
		other       uint64 // bytes on the volume that are not recordings (total is 100000)
		minFree     float64
		wantRemoved int
		wantLow     bool
		wantHeld    bool
		wantLeft    int // recording files left
	}{
		// Plenty of space: nothing changes.
		{"plenty of space", 10000, 10, 0, false, false, 30},
		// Short of space, and the oldest files are enough: nothing to hold back.
		{"older files are enough", 62500, 10, 3, false, false, 27},
		// Short of space and even all older files would not be enough: nothing is deleted, the recorder pauses
		// (owner, 25 Dec 2026).
		{"older files not enough", 70000, 10, 0, true, false, 30},
		{"wants everything", 70000, 90, 0, true, false, 30},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, dir, _ := filled(t, 30, from, 1000)
			disk := &fakeDisk{dir: dir, total: 100000, other: tc.other}
			res, err := s.Housekeep(Limits{MinFreePercent: tc.minFree}, disk, from.Add(29*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			if res.Kept != (tc.wantLow && tc.wantRemoved == 0) {
				t.Fatalf("kept %v for %+v", res.Kept, res)
			}
			if len(res.Removed) != tc.wantRemoved || res.DiskLow != tc.wantLow || res.FloorHeld != tc.wantHeld {
				t.Fatalf("removed %d low %v held %v, want %d %v %v", len(res.Removed), res.DiskLow, res.FloorHeld, tc.wantRemoved, tc.wantLow, tc.wantHeld)
			}
			for i, n := range res.Removed { // oldest first, and only hours 00-05
				if want := FileNameFor(from.Add(time.Duration(i) * time.Hour)); n != want {
					t.Fatalf("removed[%d] = %s, want %s", i, n, want)
				}
			}
			ents, _ := os.ReadDir(dir)
			left := 0
			for _, e := range ents {
				if ValidFileName(e.Name()) {
					left++
				}
			}
			if left != tc.wantLeft {
				t.Fatalf("%d recording files left, want %d", left, tc.wantLeft)
			}
			// The newest 24 hours are always there.
			if tc.wantRemoved <= 5 {
				for h := 5; h < 30; h++ {
					if _, err := os.Stat(filepath.Join(dir, FileNameFor(from.Add(time.Duration(h)*time.Hour)))); err != nil {
						t.Fatalf("hour %d inside the floor was removed", h)
					}
				}
			}
		})
	}
}

// The floor is measured from the newest recording, not from the clock: after a
// long stop "now" is days later, and the free-space rule must still not empty
// the folder.
func TestHousekeepKeepFloorIsFromNewestRecordingNotNow(t *testing.T) {
	from := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	s, dir, _ := filled(t, 30, from, 1000)
	_ = s.Close("stopped")
	c := &clock{t: from.Add(10 * 24 * time.Hour)}
	s2 := openT(t, dir, "r2", c)
	wantFloor(t, s2, dir, c.t, 5)
}

// A clock that ran ahead for an hour and was corrected leaves a file named in the
// future. The floor must not anchor on it: the real newest 24 hours survive.
func TestHousekeepKeepFloorIgnoresAFileNamedInTheFuture(t *testing.T) {
	from := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	s, dir, c := filled(t, 30, from, 1000)
	now := from.Add(29 * time.Hour)
	c.t = now.Add(48 * time.Hour)
	_ = s.Append(padded("r1", 99, c.t, 1000), "") // the clock ran two days ahead
	c.t = now                                     // and was corrected; the future file is no longer the open one
	_ = s.Close("stopped")
	s2 := openT(t, dir, "r2", c)
	wantFloor(t, s2, dir, now, 5)
	for h := 5; h < 30; h++ { // real hours 05-29 all survive
		if _, err := os.Stat(filepath.Join(dir, FileNameFor(from.Add(time.Duration(h)*time.Hour)))); err != nil {
			t.Fatalf("hour %d of the real newest 24 hours was removed", h)
		}
	}
}

// A clock that ran three days slow and was corrected leaves 30 files with old
// names and one file under the real hour. The time rule alone would hold only
// that one file; the newest-25-by-name rule must keep the old ones too.
func TestHousekeepKeepFloorAfterAClockThatRanSlow(t *testing.T) {
	from := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	s, dir, c := filled(t, 30, from, 1000)
	now := from.Add(29*time.Hour + 72*time.Hour)
	c.t = now
	if err := s.Append(padded("r1", 99, now, 1000), ""); err != nil { // the corrected clock
		t.Fatal(err)
	}
	wantFloor(t, s, dir, now, 6)
	left := 0
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if ValidFileName(e.Name()) {
			left++
		}
	}
	if left < 25 {
		t.Fatalf("%d files left, want at least the newest 25", left)
	}
	for h := 6; h < 30; h++ { // the newest 24 of the old files, plus the new one
		if _, err := os.Stat(filepath.Join(dir, FileNameFor(from.Add(time.Duration(h)*time.Hour)))); err != nil {
			t.Fatalf("old hour %d was removed", h)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, FileNameFor(now))); err != nil {
		t.Fatal("the new file was removed")
	}
}

// The floor is strict about 24 hours: a file exactly 24 hours before the newest
// hour is kept.
func TestHousekeepKeepFloorKeepsTheHourExactly24HoursBack(t *testing.T) {
	from := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	s, dir, _ := filled(t, 30, from, 1000)
	wantFloor(t, s, dir, from.Add(29*time.Hour), 5)
}

// The age rule is not limited by the floor: files older than the keep days go
// even when they are the newest recordings there are.
func TestHousekeepKeepFloorDoesNotLimitTheAgeRule(t *testing.T) {
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	s, _, _ := filled(t, 3, from, 100)
	now := from.Add(30 * 24 * time.Hour)
	res, err := s.Housekeep(Limits{KeepDays: 7}, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Removed) != 2 || res.FloorHeld {
		t.Fatalf("%+v", res)
	}
}

// The floor does not hide the open file or an empty folder: with nothing but
// protected files left, FloorHeld stays false (the Blackbox pauses as before).
func TestHousekeepKeepFloorNotReportedWhenOnlyProtectedFilesRemain(t *testing.T) {
	from := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	s, dir, _ := filled(t, 1, from, 1000)
	disk := &fakeDisk{dir: dir, total: 10000, other: 9500}
	res, _ := s.Housekeep(Limits{MinFreePercent: 50}, disk, from)
	if !res.DiskLow || res.FloorHeld || len(res.Removed) != 0 {
		t.Fatalf("%+v", res)
	}
}

// The recorder says so once, not every minute, and says it again only after the
// floor stopped holding.
func TestRecorderKeepFloorEventOncePerStretch(t *testing.T) {
	g := newRig(t, nil)
	held, known := true, true
	orig := housekeepFn
	housekeepFn = func(s *Store, l Limits, d DiskSpace, now time.Time) (Housekeeping, error) {
		return Housekeeping{FloorHeld: held && known, DiskLow: held && known, DiskKnown: known, FreePercent: 5}, nil
	}
	t.Cleanup(func() { housekeepFn = orig })
	count := func() int {
		n := 0
		for _, e := range g.s.Manifest().Events {
			if e.Kind == EventHousekeeping && e.Detail == FloorHeldMessage {
				n++
			}
		}
		return n
	}
	g.r.Tick(g.clk.t)
	g.tick(61 * time.Second)
	g.tick(61 * time.Second)
	if n := count(); n != 1 {
		t.Fatalf("floor events = %d, want 1", n)
	}
	// A disk read that fails on and off while the floor holds says nothing: the
	// event must not be raised again.
	for i := 0; i < 3; i++ {
		known = false
		g.tick(61 * time.Second)
		known = true
		g.tick(61 * time.Second)
	}
	if n := count(); n != 1 {
		t.Fatalf("floor events with a disk read failing on and off = %d, want 1", n)
	}
	held = false
	g.tick(61 * time.Second)
	held = true
	g.tick(61 * time.Second)
	if n := count(); n != 2 {
		t.Fatalf("floor events after it let go and held again = %d, want 2", n)
	}
}

// History cut short by a full drive must say why (live, 25 Dec 2026: six days of recordings went and the note gave no reason).
func TestHousekeepSaysWhenSpaceCutTheHistory(t *testing.T) {
	from := time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)
	s, dir, _ := filled(t, 30, from, 1000)
	disk := floorDisk(t, dir, 3)
	res, err := s.Housekeep(Limits{KeepDays: 7, MinFreePercent: 10}, disk, from.Add(29*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if res.ForSpace == 0 || res.ForSpace != len(res.Removed) {
		t.Fatalf("for space %d of %d removed", res.ForSpace, len(res.Removed))
	}
	ev := s.Manifest().Events
	want := fmt.Sprintf(ForSpaceDetail, res.ForSpace, 10.0)
	if len(ev) == 0 || !strings.Contains(ev[len(ev)-1].Detail, want+", oldest first: ") {
		t.Fatalf("events %+v, want %q", ev, want)
	}
	// The note the recorder really writes reads as the plain sentence on every door (BL-1351).
	if got := MarkerWords(EventHousekeeping, ev[len(ev)-1].Detail); !strings.HasPrefix(got, "3 recording files were deleted to keep 10% of the drive free.") {
		t.Fatalf("words %q for %q", got, ev[len(ev)-1].Detail)
	}
}

// floorDisk is a 100000 byte volume where the 10% free rule needs exactly n of the 1000 byte recording files removed.
func floorDisk(t *testing.T, dir string, n int) *fakeDisk {
	t.Helper()
	d := &fakeDisk{dir: dir, total: 100000}
	info, err := d.Free(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.other = info.Free - 10000 + uint64(n)*1000 //nolint:gosec // n is a small file count set by the test
	return d
}

// wantFloor checks which files the free-space rule may take: n files are outside the floor, so needing n removes exactly them,
// and needing n+1 removes nothing.
func wantFloor(t *testing.T, s *Store, dir string, now time.Time, n int) {
	t.Helper()
	res, err := s.Housekeep(Limits{MinFreePercent: 10}, floorDisk(t, dir, n+1), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Removed) != 0 || !res.DiskLow {
		t.Fatalf("needing %d files: %+v", n+1, res)
	}
	res, err = s.Housekeep(Limits{MinFreePercent: 10}, floorDisk(t, dir, n), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Removed) != n || res.DiskLow {
		t.Fatalf("needing %d files: %+v", n, res)
	}
}
