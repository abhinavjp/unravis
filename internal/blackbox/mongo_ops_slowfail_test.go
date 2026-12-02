package blackbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// laterFailFake succeeds for the first database and fails for "logs".
type laterFailFake struct{ *opsFake }

func (f laterFailFake) ProfileCount(ctx context.Context, db string, since time.Time) (bson.Raw, error) {
	if db == "logs" {
		return nil, errors.New("cut by maxTimeMS")
	}
	return f.opsFake.ProfileCount(ctx, db, since)
}

func TestSlowLaterDatabaseFailureEmitsNoCounts(t *testing.T) {
	f := newOpsFake(t)
	f.profile["app"] = profileReply(t, 4, 1500)
	g := opsGroupFor(t, false, true, laterFailFake{f})
	out := collectOps(t, g, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	if out.Skipped != MongoSkipSlow || out.SlowCount != 0 || out.SlowMaxMs != 0 || out.ProfileLevel != 0 {
		t.Fatalf("skipped = %q, slow = %d, max = %d, level = %d; want a skip with zero counts",
			out.Skipped, out.SlowCount, out.SlowMaxMs, out.ProfileLevel)
	}
	if !g.last.IsZero() {
		t.Fatal("the window moved on a failed read")
	}
}
