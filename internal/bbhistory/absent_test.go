package bbhistory

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1230: the recorder's absent list says a collector does not apply on this PC. Fixture recordings only; not a live check.
func TestBL1230AbsentListIsNotAFailure(t *testing.T) {
	mk := func(mod func(s *blackbox.Sample)) Coverage {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 4, func(i int, s *blackbox.Sample) {
			s.CPU = nil
			mod(s)
		})
		return cov(t, run(t, rec.server(), req(at(15, 0, 0), at(16, 0, 0), "cpu"), opts()), "cpu")
	}
	t.Run("absent names the collector: collector_off, not-applicable, not collection_failed", func(t *testing.T) {
		c := mk(func(s *blackbox.Sample) { s.Absent = []string{"cpu"} })
		if c.Status != StatusCollectorOff || c.Spans[0].Reason != ReasonNotApplicable || c.Spans[0].Evidence != EvidenceSample {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("old file without the list reads as before", func(t *testing.T) {
		c := mk(func(s *blackbox.Sample) {})
		if c.Status != StatusCollectorOff || c.Spans[0].Reason != "not-in-recorded-samples" {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("old file with a Missing word is still collection_failed", func(t *testing.T) {
		c := mk(func(s *blackbox.Sample) { s.Missing = []string{"cpu"} })
		if c.Status != StatusCollectionFailed || c.Spans[0].Reason != "collector-reported-missing" {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("a real failure beats the absent list in the same hour", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 4, func(i int, s *blackbox.Sample) {
			s.CPU = nil
			if i == 0 {
				s.Missing = []string{"cpu"}
			} else {
				s.Absent = []string{"cpu"}
			}
		})
		c := cov(t, run(t, rec.server(), req(at(15, 0, 0), at(16, 0, 0), "cpu"), opts()), "cpu")
		if c.Status != StatusCollectionFailed {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("another collector's name in the list changes nothing", func(t *testing.T) {
		c := mk(func(s *blackbox.Sample) { s.Absent = []string{"iis", "free text from a hostile file"} })
		if c.Spans[0].Reason != "not-in-recorded-samples" {
			t.Fatalf("%+v", c)
		}
	})
}
