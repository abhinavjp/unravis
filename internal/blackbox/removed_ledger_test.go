package blackbox

import (
	"testing"
	"time"
)

func TestBL1211RemovedLedgerFixture(t *testing.T) {
	t.Run("BL-1211 fixture: housekeeping writes the removed hours to the ledger, merged, kept in the manifest file", func(t *testing.T) {
		from := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
		s, dir, c := filled(t, 6, from, 300)
		c.t = from.Add(6 * time.Hour)
		res, err := s.Housekeep(Limits{MaxBytes: 700}, &fakeDisk{dir: dir, total: 1 << 30}, c.t)
		if err != nil || len(res.Removed) < 2 {
			t.Fatalf("removed %v err %v", res.Removed, err)
		}
		m := s.Manifest()
		if len(m.Removed) != 1 || !m.Removed[0].From.Equal(from) || !m.Removed[0].To.Equal(from.Add(time.Duration(len(res.Removed))*time.Hour)) {
			t.Fatalf("ledger %+v after removing %v", m.Removed, res.Removed)
		}
		if m.RemovedSince.IsZero() {
			t.Fatal("the ledger says since when it is kept")
		}
		if err := s.Close("stopped"); err != nil {
			t.Fatal(err)
		}
		back, err := ReadManifest(dir)
		if err != nil || len(back.Removed) != 1 {
			t.Fatalf("the ledger must reach the manifest file: %v %+v", err, back.Removed)
		}
	})
	t.Run("BL-1211 fixture: the ledger is bounded and drops the oldest span, never invents hours", func(t *testing.T) {
		var m Manifest
		base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < maxRemovedSpans+5; i++ {
			m.addRemovedLocked(base.Add(time.Duration(2*i)*time.Hour), base) // every other hour: no merging
		}
		if len(m.Removed) != maxRemovedSpans {
			t.Fatalf("spans %d", len(m.Removed))
		}
		if m.RemovedSince.After(m.Removed[0].From) {
			t.Errorf("since %v must not be after the oldest kept span %v", m.RemovedSince, m.Removed[0].From)
		}
	})
}
