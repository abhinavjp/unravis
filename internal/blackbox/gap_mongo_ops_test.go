package blackbox

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

func TestGapMongoSlowReadsAtMostEightDatabases(t *testing.T) {
	f := newOpsFake(t)
	dbs := bson.A{}
	for i := 0; i < 20; i++ {
		name := fmt.Sprintf("db%02d", i)
		dbs = append(dbs, bson.D{{Key: "name", Value: name}})
		f.profile[name] = profileReply(t, 1, 10)
	}
	f.replies[bbmongo.CmdListDatabases] = mongoDoc(t, bson.D{{Key: "databases", Value: dbs}, {Key: "ok", Value: 1}})
	out := collectOps(t, opsGroupFor(t, false, true, f), time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC))
	if len(f.profSent) != mongoSlowDBs || mongoSlowDBs != 8 {
		t.Fatalf("profile counts asked for %d databases (%v), want %d", len(f.profSent), f.profSent, mongoSlowDBs)
	}
	if out.SlowCount != int64(mongoSlowDBs) {
		t.Fatalf("slow count = %d, want %d", out.SlowCount, mongoSlowDBs)
	}
}

func TestGapMongoCurrentOpFailureSkipsOpsKeepsSlow(t *testing.T) {
	f := newOpsFake(t)
	f.errs[bbmongo.CmdCurrentOp] = errors.New("currentOp cancelled")
	f.profile["app"] = profileReply(t, 4, 1500)
	out := collectOps(t, opsGroupFor(t, true, true, f), time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC))
	if out.Skipped != MongoSkipOps {
		t.Fatalf("skipped = %q, want %q", out.Skipped, MongoSkipOps)
	}
	if out.State != MongoOK || out.SlowCount != 4 || out.SlowMaxMs != 1500 {
		t.Fatalf("state = %q, slow = %d, max = %d; the other readings must stay", out.State, out.SlowCount, out.SlowMaxMs)
	}
	if out.Ops != 0 || len(out.List) != 0 {
		t.Fatalf("ops = %d, list = %d after a failed currentOp", out.Ops, len(out.List))
	}
}
