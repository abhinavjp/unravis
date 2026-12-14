package store

import (
	"context"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"go.mongodb.org/mongo-driver/v2/mongo"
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

// WO20 fix review: a calibration that is still running when its source is removed must not put the old margin back afterwards. The
// source is removed from inside the calibration's own aggregate, so the order is fixed and the test is deterministic.
func TestCalibrationFinishingAfterRemovalIsNotCached(t *testing.T) {
	s, p, handle, release := idStore(t, false)
	defer release()
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	docs := calibrationDocs(t, now.Add(-time.Hour), 1000)
	id := p.source.ID
	handle.aggregateFn = func(ctx context.Context, _, _ string, _ mongo.Pipeline) (mongoCursor, error) {
		if err := s.DeleteSource(ctx, id); err != nil {
			t.Errorf("delete during calibration: %v", err)
		}
		return &fakeCursor{docs: docs}, nil
	}
	if _, err := s.idMargin(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	s.marginMu.Lock()
	_, kept := s.margins[id]
	s.marginMu.Unlock()
	if kept {
		t.Fatal("a calibration that finished after its source was removed was cached under the removed name")
	}
}
