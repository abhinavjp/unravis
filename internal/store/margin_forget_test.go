package store

import (
	"context"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
)

// WO20-F03: a source's _id calibration goes with the source. A discarded name that comes back for other data must calibrate afresh, not
// reuse the margin measured on the data it named before.
func TestRemovedSourceForgetsItsIDMargin(t *testing.T) {
	ctx := context.Background()
	s := newNamedTestStore()
	for _, remove := range []func(context.Context, string) error{s.DiscardSource, s.DeleteSource} {
		if _, err := s.AddSource(ctx, named("norfolk-live", "mongodb://host", "suffolk", "audit")); err != nil {
			t.Fatal(err)
		}
		s.marginMu.Lock()
		s.margins["norfolk-live"] = audit.IDMargin{MarginMs: 1, CalibratedAt: time.Now()}
		s.marginMu.Unlock()
		if err := remove(ctx, "norfolk-live"); err != nil {
			t.Fatal(err)
		}
		s.marginMu.Lock()
		_, kept := s.margins["norfolk-live"]
		s.marginMu.Unlock()
		if kept {
			t.Fatal("the removed source's calibration is still cached under its name")
		}
	}
}
