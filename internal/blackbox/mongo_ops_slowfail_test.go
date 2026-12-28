package blackbox

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

// laterFailFake succeeds for the first database and fails for "logs".
type laterFailFake struct{ *opsFake }

func (f laterFailFake) ProfileCount(ctx context.Context, db string, since time.Time) (bson.Raw, error) {
	if db == "logs" {
		return nil, bbmongo.ErrTimeLimit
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

// TestBL1310ListingThatRunsOutOfTimeIsNoCutCount: the list of databases has no limit of its own, so a stall there is a slow server.
func TestBL1310ListingThatRunsOutOfTimeIsNoCutCount(t *testing.T) {
	out := collectOps(t, opsGroupFor(t, false, true, stalledListFake{newOpsFake(t)}), time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	if out.Skipped != MongoSkipSlowFailed || out.SlowCount != 0 {
		t.Fatalf("%+v, want skipped %q", out, MongoSkipSlowFailed)
	}
}

// stalledListFake runs out of time while it lists the databases.
type stalledListFake struct{ *opsFake }

func (f stalledListFake) Run(ctx context.Context, cmd bbmongo.Cmd) (bson.Raw, error) {
	if cmd == bbmongo.CmdListDatabases {
		return nil, bbmongo.ErrTimeLimit
	}
	return f.opsFake.Run(ctx, cmd)
}

// BL-1310: one word for every failure hid that the server refused the count. Each cause has its own, and none reads as a zero.
func TestBL1310SlowCountFailuresKeepTheirOwnWord(t *testing.T) {
	for name, c := range map[string]struct {
		err     error
		skipped string
		denied  int
	}{
		"time limit":   {bbmongo.ErrTimeLimit, "slow-cancelled", 0},
		"server error": {bbmongo.ErrCommandFailed, "slow-failed", 0},
		"unreachable":  {bbmongo.ErrUnreachable, "slow-failed", 0},
		"no access":    {bbmongo.ErrNoAccess, "", 1},
	} {
		f := newOpsFake(t)
		f.profErr = c.err
		out := collectOps(t, opsGroupFor(t, false, true, f), time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
		if out.State != MongoOK || out.Skipped != c.skipped || len(out.Denied) != c.denied || out.SlowCount != 0 {
			t.Errorf("%s: %+v, want skipped %q and %d denied", name, out, c.skipped, c.denied)
		}
	}
}
