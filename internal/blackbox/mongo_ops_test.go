package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

const mongoOpsMarker = "PLANTED-OP-MARKER"

// opsFake adds the profile count to the fake session.
type opsFake struct {
	*mongoFake
	profile  map[string]bson.Raw
	profErr  error
	profSent []string
	sinces   []time.Time
}

func (f *opsFake) ProfileCount(_ context.Context, db string, since time.Time) (bson.Raw, error) {
	f.profSent = append(f.profSent, db)
	f.sinces = append(f.sinces, since)
	if f.profErr != nil {
		return nil, f.profErr
	}
	return f.profile[db], nil
}

func newOpsFake(t testing.TB) *opsFake {
	f := newMongoFake(t)
	f.replies[bbmongo.CmdCurrentOp] = mongoDoc(t, bson.D{{Key: "inprog", Value: bson.A{}}, {Key: "ok", Value: 1}})
	f.replies[bbmongo.CmdListDatabases] = mongoDoc(t, bson.D{{Key: "databases", Value: bson.A{
		bson.D{{Key: "name", Value: "app"}}, bson.D{{Key: "name", Value: "logs"}},
	}}, {Key: "ok", Value: 1}})
	return &opsFake{mongoFake: f, profile: map[string]bson.Raw{}}
}

func profileReply(t testing.TB, n, maxMillis int) bson.Raw {
	return mongoDoc(t, bson.D{{Key: "cursor", Value: bson.D{{Key: "firstBatch", Value: bson.A{
		bson.D{{Key: "_id", Value: nil}, {Key: "n", Value: n}, {Key: "maxMillis", Value: maxMillis}},
	}}}}, {Key: "ok", Value: 1}})
}

func emptyProfileReply(t testing.TB) bson.Raw {
	return mongoDoc(t, bson.D{{Key: "cursor", Value: bson.D{{Key: "firstBatch", Value: bson.A{}}}}, {Key: "ok", Value: 1}})
}

func opsGroupFor(t *testing.T, ops, slow bool, s mongoSession) *mongoOpsGroup {
	t.Helper()
	cfg := testConfig(t)
	on := &MongoSettings{Ops: &ops, Slow: &slow}
	cfg.Mongo = on
	g, err := newMongoOpsGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if s != nil {
		mongoSharedFor(cfg.Folder).set(s)
	}
	return g.(*mongoOpsGroup)
}

func collectOps(t *testing.T, g *mongoOpsGroup, now time.Time) *MongoOpsGroup {
	t.Helper()
	v, err := g.Collect(now, 15)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*MongoOpsGroup)
}

func opDoc(id, secs int, extra ...bson.E) bson.D {
	d := bson.D{{Key: "opid", Value: id}, {Key: "op", Value: "query"}, {Key: "ns", Value: "app.orders"},
		{Key: "secs_running", Value: secs}, {Key: "waitingForLock", Value: false}, {Key: "planSummary", Value: "COLLSCAN"}, {Key: "numYields", Value: 3}}
	return append(d, extra...)
}

func TestOpsGroupPlantedMarkerNeverRecorded(t *testing.T) {
	f := newOpsFake(t)
	f.replies[bbmongo.CmdCurrentOp] = mongoDoc(t, bson.D{{Key: "inprog", Value: bson.A{
		opDoc(7, 9,
			bson.E{Key: "command", Value: bson.D{{Key: "find", Value: mongoOpsMarker}}},
			bson.E{Key: "appName", Value: mongoOpsMarker},
			bson.E{Key: "msg", Value: mongoOpsMarker},
			bson.E{Key: "client", Value: "10.9.8.7:5555"}),
	}}, {Key: "ok", Value: 1}})
	f.profile["app"] = profileReply(t, 4, 1500)
	g := opsGroupFor(t, true, true, f)
	out := collectOps(t, g, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	if out.State != MongoOK || out.Ops != 1 || out.LongestMs != 9000 {
		t.Fatalf("ops = %d, longest = %d, state = %q", out.Ops, out.LongestMs, out.State)
	}
	if out.SlowCount != 4 || out.SlowMaxMs != 1500 {
		t.Fatalf("slow = %d, max = %d", out.SlowCount, out.SlowMaxMs)
	}
	raw, _ := json.Marshal(out)
	for _, planted := range []string{mongoOpsMarker, "10.9.8.7"} {
		if strings.Contains(string(raw), planted) {
			t.Fatalf("the block carries %q: %s", planted, raw)
		}
	}
}

func TestOpsGroupCapsAtTwenty(t *testing.T) {
	f := newOpsFake(t)
	ops := bson.A{}
	for i := 0; i < 50; i++ {
		ops = append(ops, opDoc(i, i))
	}
	f.replies[bbmongo.CmdCurrentOp] = mongoDoc(t, bson.D{{Key: "inprog", Value: ops}, {Key: "ok", Value: 1}})
	out := collectOps(t, opsGroupFor(t, true, false, f), time.Now())
	if out.Ops != 20 || len(out.List) != 20 || out.LongestMs != 49000 {
		t.Fatalf("ops = %d, list = %d, longest = %d", out.Ops, len(out.List), out.LongestMs)
	}
	if len(f.profSent) != 0 || f.count(bbmongo.CmdListDatabases) != 0 {
		t.Fatal("the slow row ran although it is switched off")
	}
}

func TestOpsGroupSkipsWhenSessionDown(t *testing.T) {
	g := opsGroupFor(t, true, true, nil)
	v, err := g.Collect(time.Now(), 15)
	if !errors.Is(err, errNotApplicable) || v != nil {
		t.Fatalf("got %v, %v; want a silent skip", v, err)
	}
}

func TestSlowSkippedWhenProfilingOff(t *testing.T) {
	f := newOpsFake(t)
	f.profile["app"] = emptyProfileReply(t)
	f.profile["logs"] = emptyProfileReply(t)
	out := collectOps(t, opsGroupFor(t, false, true, f), time.Now())
	if len(f.profSent) != 2 {
		t.Fatalf("asked %d databases", len(f.profSent))
	}
	if out.SlowCount != 0 || out.SlowMaxMs != 0 || out.ProfileLevel != 0 || out.Skipped != "" {
		t.Fatalf("a slow figure was kept with profiling off: %+v", out)
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "slow") {
		t.Fatalf("the slow row is in the sample: %s", raw)
	}
}

func TestSlowCancelledIsASkipNotAnError(t *testing.T) {
	f := newOpsFake(t)
	f.profErr = bbmongo.ErrUnreachable // what a maxTimeMS cut looks like to the client
	g := opsGroupFor(t, false, true, f)
	out := collectOps(t, g, time.Now())
	if out.State != MongoOK || out.Skipped != MongoSkipSlow {
		t.Fatalf("state = %q, skipped = %q", out.State, out.Skipped)
	}
	if g.sh.get() == nil {
		t.Fatal("the shared session was dropped by the optional group")
	}
}

// The slow window moves on only after a read that ran to the end, so a failed or refused one is counted next time.
func TestSlowWindowStaysAfterASkippedOrDeniedRead(t *testing.T) {
	for name, perr := range map[string]error{"skipped": bbmongo.ErrUnreachable, "denied": bbmongo.ErrNoAccess} {
		f := newOpsFake(t)
		f.profile["app"], f.profile["logs"] = profileReply(t, 1, 5), profileReply(t, 1, 5)
		g := opsGroupFor(t, false, true, f)
		t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		collectOps(t, g, t0) // a good round: the window starts at t0
		f.profErr = perr
		collectOps(t, g, t0.Add(15*time.Second))
		if !g.last.Equal(t0) {
			t.Errorf("%s: the window moved to %v after a failed read", name, g.last)
		}
		f.profErr, f.sinces = nil, nil
		collectOps(t, g, t0.Add(30*time.Second))
		if len(f.sinces) == 0 || !f.sinces[0].Equal(t0) {
			t.Errorf("%s: the next count started at %v, want %v", name, f.sinces, t0)
		}
		if !g.last.Equal(t0.Add(30 * time.Second)) {
			t.Errorf("%s: a good read did not move the window: %v", name, g.last)
		}
	}
}

func TestOpsGroupNoAccessIsNamed(t *testing.T) {
	f := newOpsFake(t)
	f.errs[bbmongo.CmdCurrentOp] = bbmongo.ErrNoAccess
	out := collectOps(t, opsGroupFor(t, true, false, f), time.Now())
	if out.State != MongoOK || len(out.Denied) != 1 || out.Denied[0] != "currentOp" {
		t.Fatalf("%+v", out)
	}
}

func TestOpsGroupNotBuiltWithBothRowsOff(t *testing.T) {
	if _, err := newMongoOpsGroup(GroupDeps{Config: testConfig(t)}); !errors.Is(err, errNotApplicable) {
		t.Fatalf("err = %v", err)
	}
}

func TestOpsGroupIsOptionalAndNotCore(t *testing.T) {
	g := &mongoOpsGroup{}
	if !g.Optional() || coreTier(g.Name()) {
		t.Fatal("mongoOps must be optional and outside the core tier")
	}
}
