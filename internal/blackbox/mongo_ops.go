package blackbox

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

// M6: the optional group "mongoOps": the operations running now ($currentOp, at most 20) and the profiler's slow counts.
// It is the heaviest read on a busy server, so it is optional and not core tier: under own-load pressure the collector
// may move it up the 15/30/60 s ladder (group_collector.go). It has no connection of its own. It borrows the one session
// of the "mongo" group through the folder's holder (mongo.go), so there is still one connection and one request at a
// time, and when that session is down it reports nothing (the core group already says why).

func init() { RegisterGroup("mongoOps", true, newMongoOpsGroup) }

// Skip markers of the optional rows. A skipped row is never an error and never a back-off.
const (
	MongoSkipOps        = "ops-cancelled"  // currentOp did not answer
	MongoSkipSlow       = "slow-cancelled" // the profile count was stopped at its time limit, which protects the server
	MongoSkipSlowFailed = "slow-failed"    // the server answered the count with an error, or the connection broke
)

// mongoSlowDBs caps how many databases are asked for a profile count in one round.
const mongoSlowDBs = 8

// mongoProfiler is the part of bbmongo.Client that counts profiler entries.
type mongoProfiler interface {
	ProfileCount(ctx context.Context, database string, since time.Time) (bson.Raw, error)
}

type mongoOpsGroup struct {
	sh   *mongoShared
	ops  bool
	slow bool
	last time.Time // start of the slow window: the previous round
}

func newMongoOpsGroup(d GroupDeps) (Group, error) {
	if !d.Config.MongoOps() && !d.Config.MongoSlow() {
		return nil, errNotApplicable
	}
	return &mongoOpsGroup{sh: mongoSharedFor(d.Config.Folder), ops: d.Config.MongoOps(), slow: d.Config.MongoSlow()}, nil
}

func (g *mongoOpsGroup) Name() string   { return "mongoOps" }
func (g *mongoOpsGroup) Optional() bool { return true }
func (g *mongoOpsGroup) Close() error   { return nil } // the session belongs to the "mongo" group

func (g *mongoOpsGroup) Collect(now time.Time, _ float64) (any, error) {
	g.sh.use.Lock()
	defer g.sh.use.Unlock()
	s := g.sh.get()
	if s == nil {
		return nil, errNotApplicable
	}
	ctx, cancel := context.WithTimeout(context.Background(), mongoLiveness)
	defer cancel()
	out := &MongoOpsGroup{State: MongoOK}
	if g.ops {
		g.readOps(ctx, s, out)
	}
	if g.slow && g.readSlow(ctx, s, now, out) {
		g.last = now // a failed or refused read leaves the window start, so the next count covers the gap
	}
	return out, nil
}

func (g *mongoOpsGroup) readOps(ctx context.Context, s mongoSession, out *MongoOpsGroup) {
	raw, err := s.Run(ctx, bbmongo.CmdCurrentOp)
	switch {
	case err == nil:
		out.List = bbmongo.ParseOps(raw)
		out.Ops = len(out.List)
		if out.Ops > 0 {
			out.LongestMs = out.List[0].Secs * 1000 // the list is longest first
		}
	case errors.Is(err, bbmongo.ErrNoAccess):
		out.Denied = append(out.Denied, "currentOp")
	default:
		out.Skipped = MongoSkipOps
	}
}

// readSlow counts the profiler entries since the last round in each database the account may see. A database with no
// system.profile gives no count; when no database gives one, profiling is off and the row is left out. It says whether
// the read ran to the end, which is when the window may move on.
func (g *mongoOpsGroup) readSlow(ctx context.Context, s mongoSession, now time.Time, out *MongoOpsGroup) bool {
	p, ok := s.(mongoProfiler)
	if !ok {
		return false
	}
	since := g.last
	if since.IsZero() {
		since = now.Add(-time.Minute)
	}
	raw, err := s.Run(ctx, bbmongo.CmdListDatabases)
	if err != nil {
		g.slowFailed(err, out)
		if out.Skipped == MongoSkipSlow { // listDatabases has no limit of its own, so running out of time here is a slow server, not a cut count
			out.Skipped = MongoSkipSlowFailed
		}
		return false
	}
	var seen bool
	for _, db := range mongoDatabases(raw) {
		pr, err := p.ProfileCount(ctx, db, since)
		if err != nil {
			g.slowFailed(err, out)
			return false
		}
		prof := bbmongo.ParseProfile(pr)
		if prof.Count == nil {
			continue
		}
		seen = true
		out.SlowCount += int64(*prof.Count)
		if prof.MaxMs != nil {
			out.SlowMaxMs = max(out.SlowMaxMs, int64(*prof.MaxMs))
		}
		if prof.Level != nil {
			out.ProfileLevel = max(out.ProfileLevel, int(*prof.Level))
		}
	}
	if !seen {
		out.SlowCount, out.SlowMaxMs, out.ProfileLevel = 0, 0, 0
	}
	return true
}

// slowFailed turns a command the account may not run into a Denied name and any other failure into a skip marker: a count
// stopped at its time limit is expected on a very large profile, any other error is a fault (BL-1310: one word for both hid
// that the server refused every count). It also drops the counts of the databases read so far: the window does not move on
// a failure, so the next round counts them again.
func (g *mongoOpsGroup) slowFailed(err error, out *MongoOpsGroup) {
	out.SlowCount, out.SlowMaxMs, out.ProfileLevel = 0, 0, 0
	if errors.Is(err, bbmongo.ErrNoAccess) {
		out.Denied = append(out.Denied, "profile")
		return
	}
	out.Skipped = MongoSkipSlowFailed
	if errors.Is(err, bbmongo.ErrTimeLimit) {
		out.Skipped = MongoSkipSlow
	}
}

// mongoDatabases reads the names from a nameOnly listDatabases reply, at most mongoSlowDBs of them.
func mongoDatabases(raw bson.Raw) []string {
	rv, err := raw.LookupErr("databases")
	if err != nil {
		return nil
	}
	arr, ok := rv.ArrayOK()
	if !ok {
		return nil
	}
	vals, err := arr.Values()
	if err != nil {
		return nil
	}
	var names []string
	for _, v := range vals {
		d, ok := v.DocumentOK()
		if !ok {
			continue
		}
		name, ok := d.Lookup("name").StringValueOK()
		if ok && bbmongo.ValidAuthDB(name) {
			names = append(names, name)
		}
		if len(names) == mongoSlowDBs {
			break
		}
	}
	return names
}
