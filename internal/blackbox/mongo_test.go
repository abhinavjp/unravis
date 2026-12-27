package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/sealedfile"
)

const (
	mongoTestUser = "planted-mongo-user"
	mongoTestPass = "Pl4nted-Mongo-Secret" //nolint:gosec // a planted test value
)

// mongoFake is a Mongo session that answers from canned replies. Nothing here dials a socket.
type mongoFake struct {
	replies map[bbmongo.Cmd]bson.Raw
	errs    map[bbmongo.Cmd]error
	record  bool
	sent    []bbmongo.Cmd
	closed  int
	onRun   func(ctx context.Context, c bbmongo.Cmd)
}

func (f *mongoFake) Run(ctx context.Context, c bbmongo.Cmd) (bson.Raw, error) {
	if f.record {
		f.sent = append(f.sent, c)
	}
	if f.onRun != nil {
		f.onRun(ctx, c)
	}
	if err := f.errs[c]; err != nil {
		return nil, err
	}
	return f.replies[c], nil
}

func (f *mongoFake) Close(context.Context) { f.closed++ }

func (f *mongoFake) count(c bbmongo.Cmd) int {
	n := 0
	for _, s := range f.sent {
		if s == c {
			n++
		}
	}
	return n
}

func mongoDoc(t testing.TB, d bson.D) bson.Raw {
	t.Helper()
	raw, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mongoPrivs(t testing.TB, resource bson.D, actions ...string) bson.Raw {
	t.Helper()
	acts := bson.A{}
	for _, a := range actions {
		acts = append(acts, a)
	}
	return mongoDoc(t, bson.D{{Key: "authInfo", Value: bson.D{{Key: "authenticatedUserPrivileges", Value: bson.A{
		bson.D{{Key: "resource", Value: resource}, {Key: "actions", Value: acts}},
	}}}}, {Key: "ok", Value: 1}})
}

func mongoNarrow(t testing.TB) bson.Raw {
	return mongoPrivs(t, bson.D{{Key: "cluster", Value: true}}, "serverStatus", "replSetGetStatus")
}

func mongoStatusReply(t testing.TB, uptime, queries int) bson.Raw {
	return mongoDoc(t, bson.D{
		{Key: "uptime", Value: float64(uptime)},
		{Key: "connections", Value: bson.D{{Key: "current", Value: 12}, {Key: "available", Value: 800}}},
		{Key: "opcounters", Value: bson.D{{Key: "query", Value: queries}}},
		{Key: "ok", Value: 1},
	})
}

func newMongoFake(t testing.TB) *mongoFake {
	return &mongoFake{
		replies: map[bbmongo.Cmd]bson.Raw{
			bbmongo.CmdConnectionStatus: mongoNarrow(t),
			bbmongo.CmdHello:            mongoDoc(t, bson.D{{Key: "isWritablePrimary", Value: true}, {Key: "ok", Value: 1}}),
			bbmongo.CmdServerStatus:     mongoStatusReply(t, 100, 1000),
			bbmongo.CmdReplSetGetStatus: mongoDoc(t, bson.D{{Key: "set", Value: "rs0"}, {Key: "myState", Value: 1}, {Key: "ok", Value: 1}}),
		},
		errs:   map[bbmongo.Cmd]error{},
		record: true,
	}
}

// mongoRig wires the seams of the group to one fake and a clock the test moves.
type mongoRig struct {
	saves    int
	t        *testing.T
	cfg      Config
	fake     *mongoFake
	clock    time.Time
	connects int
	dialErr  error
}

func (r *mongoRig) saveCredential(c bbmongo.Credential) {
	r.t.Helper()
	dir := MongoDataDir(r.cfg.Folder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := bbmongo.SaveCredential(dir, c, xorSealer{}); err != nil {
		r.t.Fatal(err)
	}
	// The collector sees a new save by the file's time, and two saves can land in one tick of the file clock.
	r.saves++
	distinctFileTime(r.t, dir, r.saves)
}

// distinctFileTime gives the files of dir a time that no earlier save of this test can have had.
func distinctFileTime(t *testing.T, dir string, n int) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(time.Duration(n) * time.Second)
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		if err := os.Chtimes(filepath.Join(dir, f.Name()), when, when); err != nil {
			t.Fatal(err)
		}
	}
}

func mongoTestCredential() bbmongo.Credential {
	return bbmongo.Credential{User: mongoTestUser, Password: mongoTestPass, Host: "127.0.0.1", Port: 27017}
}

// BL-1040: the collector uses a sealed acceptance, publishes its status and stops using it when replaced.
func TestBL1040MongoCollectorUsesAndClearsPin(t *testing.T) {
	r := newMongoRig(t, false)
	c := mongoTestCredential()
	c.Host = "203.0.113.9"
	r.saveCredential(c)
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	if state := r.collect(g).State; state != MongoCredentialNeeded || r.connects != 0 {
		t.Fatalf("unpinned credential reached the dial: %s, connects=%d", state, r.connects)
	}
	c.AcceptedRemote = bbmongo.Address(c.Host, c.Port)
	c.AcceptedRemoteIP = c.Host
	r.saveCredential(c)
	r.clock = time.Now().Add(2 * time.Minute)
	var passedPin, passedIP string
	mongoConnect = func(c bbmongo.Credential) (mongoSession, error) {
		passedPin, passedIP = c.AcceptedRemote, c.AcceptedRemoteIP
		return r.fake, nil
	}
	if state := r.collect(g).State; state != MongoOK || passedPin != c.AcceptedRemote || passedIP != c.AcceptedRemoteIP {
		t.Fatalf("accepted credential: state=%s passed pin=%q", state, passedPin)
	}
	st := ReadMongoStatus(r.cfg.Folder, r.clock)
	if !st.AcceptedRemote || st.AcceptedRemoteAddress != c.AcceptedRemote {
		t.Fatalf("status did not report the exact acceptance: %+v", st)
	}
	r.saveCredential(mongoTestCredential())
	r.clock = r.clock.Add(time.Minute)
	if state := r.collect(g).State; state != MongoOK || passedPin != "" || r.fake.closed == 0 {
		t.Fatalf("local replacement: state=%s passed pin=%q closed=%d", state, passedPin, r.fake.closed)
	}
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.AcceptedRemote || st.AcceptedRemoteAddress != "" {
		t.Fatalf("the local replacement retained a remote mark: %+v", st)
	}
}

func newMongoRig(t *testing.T, withCredential bool) *mongoRig {
	t.Helper()
	r := &mongoRig{t: t, cfg: testConfig(t), fake: newMongoFake(t), clock: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	oldP, oldC, oldK, oldL, oldLive := mongoProtector, mongoConnect, mongoClock, mongoListening, mongoLiveness
	mongoProtector = func() (sealedfile.Protector, error) { return xorSealer{}, nil }
	mongoConnect = func(bbmongo.Credential) (mongoSession, error) {
		r.connects++
		if r.dialErr != nil {
			return nil, r.dialErr
		}
		return r.fake, nil
	}
	mongoClock = func() time.Time { return r.clock }
	mongoListening = func(int) bool { return true }
	t.Cleanup(func() {
		mongoProtector, mongoConnect, mongoClock, mongoListening, mongoLiveness = oldP, oldC, oldK, oldL, oldLive
	})
	if withCredential {
		r.saveCredential(mongoTestCredential())
	}
	return r
}

func (r *mongoRig) group() *mongoGroup {
	r.t.Helper()
	g, err := newMongoGroup(GroupDeps{Config: r.cfg})
	if err != nil {
		r.t.Fatal(err)
	}
	return g.(*mongoGroup)
}

// collect runs one round 15 s after the last one and checks the block carries no secret.
func (r *mongoRig) collect(g *mongoGroup) *MongoGroup {
	r.t.Helper()
	r.clock = r.clock.Add(15 * time.Second)
	v, err := g.Collect(r.clock, 15)
	if err != nil {
		r.t.Fatal(err)
	}
	out := v.(*MongoGroup)
	raw, _ := json.Marshal(out)
	for _, secret := range []string{mongoTestUser, mongoTestPass} {
		if strings.Contains(string(raw), secret) {
			r.t.Fatalf("the block carries a secret: %s", raw)
		}
	}
	return out
}

func TestMongoGroupStates(t *testing.T) {
	t.Run("credential missing", func(t *testing.T) {
		r := newMongoRig(t, false)
		g := r.group()
		if out := r.collect(g); out.State != MongoCredentialNeeded {
			t.Fatalf("state = %q", out.State)
		}
		if r.connects != 0 {
			t.Fatalf("connected %d times with no credential", r.connects)
		}
	})
	t.Run("host that is not this PC", func(t *testing.T) {
		r := newMongoRig(t, false)
		c := mongoTestCredential()
		c.Host = "db.example.test"
		r.saveCredential(c)
		if out := r.collect(r.group()); out.State != MongoCredentialNeeded || r.connects != 0 {
			t.Fatalf("state = %q, connects = %d", out.State, r.connects)
		}
	})
	t.Run("refused", func(t *testing.T) {
		r := newMongoRig(t, true)
		r.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrAuthRefused
		if out := r.collect(r.group()); out.State != MongoAuthRefused {
			t.Fatalf("state = %q", out.State)
		}
	})
	t.Run("down", func(t *testing.T) {
		r := newMongoRig(t, true)
		r.dialErr = bbmongo.ErrUnreachable
		if out := r.collect(r.group()); out.State != MongoDown {
			t.Fatalf("state = %q", out.State)
		}
		r2 := newMongoRig(t, true)
		r2.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrUnreachable
		if out := r2.collect(r2.group()); out.State != MongoDown {
			t.Fatalf("unreachable on first command: state = %q", out.State)
		}
	})
	t.Run("untrusted listener is held and looked at again", func(t *testing.T) {
		r := newMongoRig(t, true)
		r.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrUntrustedListener
		g := r.group()
		if out := r.collect(g); out.State != MongoNotTrusted {
			t.Fatalf("state = %q", out.State)
		}
		if out := r.collect(g); out.State != MongoNotTrusted || r.connects != 1 {
			t.Fatalf("held round: state = %q, connects = %d", out.State, r.connects)
		}
		delete(r.fake.errs, bbmongo.CmdConnectionStatus)
		r.clock = r.clock.Add(mongoBackoffMax)
		if out := r.collect(g); out.State != MongoOK || r.connects != 2 {
			t.Fatalf("after the hold: state = %q, connects = %d", out.State, r.connects)
		}
	})
	t.Run("wide", func(t *testing.T) {
		r := newMongoRig(t, true)
		r.fake.replies[bbmongo.CmdConnectionStatus] = mongoPrivs(t, bson.D{{Key: "anyResource", Value: true}}, "anyAction")
		out := r.collect(r.group())
		if out.State != MongoOK || out.Status == nil || !strings.Contains(out.Note, "more than read") || !strings.Contains(out.Note, "Unravis still only reads") {
			t.Fatalf("state = %q, status = %v, note = %q: want ok and the wide-rights warning", out.State, out.Status, out.Note)
		}
	})
	t.Run("wide but accepted", func(t *testing.T) {
		r := newMongoRig(t, false)
		c := mongoTestCredential()
		c.AcceptWide = true
		r.saveCredential(c)
		r.fake.replies[bbmongo.CmdConnectionStatus] = mongoPrivs(t, bson.D{{Key: "anyResource", Value: true}}, "anyAction")
		if out := r.collect(r.group()); out.State != MongoOK || out.Status == nil {
			t.Fatalf("state = %q, status = %v", out.State, out.Status)
		}
	})
	t.Run("denied", func(t *testing.T) {
		r := newMongoRig(t, true)
		r.fake.errs[bbmongo.CmdServerStatus] = bbmongo.ErrNoAccess
		g := r.group()
		out := r.collect(g)
		if out.State != MongoDenied || out.Status == nil || !out.Status.NoAccess || out.Cache == nil || !out.Cache.NoAccess {
			t.Fatalf("block = %+v", out)
		}
		if len(out.Denied) != 1 || out.Denied[0] != "serverStatus" {
			t.Fatalf("denied = %v", out.Denied)
		}
		for i := 0; i < 3; i++ {
			if again := r.collect(g); again.State != MongoDenied {
				t.Fatalf("round %d: state = %q", i, again.State)
			}
		}
		if n := r.fake.count(bbmongo.CmdServerStatus); n != 1 {
			t.Fatalf("serverStatus sent %d times, want once", n)
		}
	})
	t.Run("repl denied once", func(t *testing.T) {
		r := newMongoRig(t, true)
		r.fake.replies[bbmongo.CmdHello] = mongoDoc(t, bson.D{{Key: "setName", Value: "rs0"}, {Key: "ok", Value: 1}})
		r.fake.errs[bbmongo.CmdReplSetGetStatus] = bbmongo.ErrNoAccess
		g := r.group()
		for i := 0; i < 3; i++ {
			out := r.collect(g)
			if out.State != MongoOK || out.Status == nil || out.Repl == nil || !out.Repl.NoAccess || len(out.Denied) != 1 || out.Denied[0] != "replSetGetStatus" {
				t.Fatalf("round %d: block = %+v", i, out)
			}
		}
		if n := r.fake.count(bbmongo.CmdReplSetGetStatus); n != 1 {
			t.Fatalf("replSetGetStatus sent %d times, want once", n)
		}
	})
	t.Run("ok", func(t *testing.T) {
		r := newMongoRig(t, true)
		g := r.group()
		out := r.collect(g)
		if out.State != MongoOK || out.Status == nil || out.Cache == nil || out.Status.ConnCurrent == nil || *out.Status.ConnCurrent != 12 {
			t.Fatalf("block = %+v", out)
		}
		if out.Repl != nil {
			t.Fatal("a single node must not report mongo.repl")
		}
		if n := r.fake.count(bbmongo.CmdReplSetGetStatus); n != 0 {
			t.Fatalf("replSetGetStatus sent %d times on a single node", n)
		}
	})
	t.Run("ok on a replica set", func(t *testing.T) {
		r := newMongoRig(t, true)
		r.fake.replies[bbmongo.CmdHello] = mongoDoc(t, bson.D{{Key: "setName", Value: "rs0"}, {Key: "ok", Value: 1}})
		out := r.collect(r.group())
		if out.State != MongoOK || out.Repl == nil || out.Repl.MyState == nil || *out.Repl.MyState != 1 {
			t.Fatalf("block = %+v", out)
		}
	})
	t.Run("rates need two rounds", func(t *testing.T) {
		r := newMongoRig(t, true)
		g := r.group()
		first := r.collect(g)
		r.fake.replies[bbmongo.CmdServerStatus] = mongoStatusReply(t, 115, 1300)
		second := r.collect(g)
		if first.Status.QueryPerSec != nil || second.Status.QueryPerSec == nil || *second.Status.QueryPerSec != 20 {
			t.Fatalf("rates: first %v second %v", first.Status.QueryPerSec, second.Status.QueryPerSec)
		}
	})
}

func TestMongoGroupAbsentWithoutCredentialOrListener(t *testing.T) {
	r := newMongoRig(t, false)
	mongoListening = func(int) bool { return false }
	if _, err := newMongoGroup(GroupDeps{Config: r.cfg}); !errors.Is(err, errNotApplicable) {
		t.Fatalf("err = %v, want errNotApplicable", err)
	}
	mongoListening = func(int) bool { return true }
	if _, err := newMongoGroup(GroupDeps{Config: r.cfg}); err != nil {
		t.Fatalf("a listener on the port must make the group applicable: %v", err)
	}
}

func TestMongoGroupBackoffDoublesAndResets(t *testing.T) {
	r := newMongoRig(t, true)
	r.dialErr = bbmongo.ErrUnreachable
	g := r.group()
	r.collect(g)
	if g.backoff != 30*time.Second {
		t.Fatalf("first back-off = %v", g.backoff)
	}
	for _, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 5 * time.Minute, 5 * time.Minute} {
		r.clock = r.clock.Add(g.backoff)
		r.collect(g)
		if g.backoff != want {
			t.Fatalf("back-off = %v, want %v", g.backoff, want)
		}
	}
	before := r.connects
	r.collect(g) // inside the pause: no new connect
	if r.connects != before {
		t.Fatal("a connect was tried inside the pause")
	}
	r.dialErr = nil
	r.clock = r.clock.Add(g.backoff)
	if out := r.collect(g); out.State != MongoOK || g.backoff != 0 {
		t.Fatalf("state = %q, back-off = %v", out.State, g.backoff)
	}
}

func TestMongoGroupHoldReleasedWhenSealedFileChanges(t *testing.T) {
	r := newMongoRig(t, true)
	r.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrAuthRefused
	g := r.group()
	if out := r.collect(g); out.State != MongoAuthRefused {
		t.Fatalf("state = %q", out.State)
	}
	for i := 0; i < 5; i++ {
		if out := r.collect(g); out.State != MongoAuthRefused {
			t.Fatalf("held round %d: state = %q", i, out.State)
		}
	}
	if r.connects != 1 {
		t.Fatalf("connected %d times while held, want 1", r.connects)
	}
	// The owner saves a new credential: the file's time changes, the hold ends without waiting the 10 minutes.
	r.saveCredential(mongoTestCredential())
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(MongoDataDir(r.cfg.Folder), bbmongo.CredentialFile), later, later); err != nil {
		t.Fatal(err)
	}
	delete(r.fake.errs, bbmongo.CmdConnectionStatus)
	if out := r.collect(g); out.State != MongoOK || r.connects != 2 {
		t.Fatalf("state = %q, connects = %d", out.State, r.connects)
	}
}

func TestMongoGroupAuthPauseEndsAfterTenMinutes(t *testing.T) {
	r := newMongoRig(t, true)
	r.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrAuthRefused
	g := r.group()
	r.collect(g)
	r.clock = r.clock.Add(9 * time.Minute)
	r.collect(g)
	if r.connects != 1 {
		t.Fatalf("connects = %d inside the pause", r.connects)
	}
	r.clock = r.clock.Add(2 * time.Minute)
	r.collect(g)
	if r.connects != 2 {
		t.Fatalf("connects = %d after the pause", r.connects)
	}
}

func TestMongoGroupNeverSendsAfterWide(t *testing.T) {
	// rc.90: a wide login is a warning, never a hold. The group records every round and carries the warning as its note.
	r := newMongoRig(t, true)
	r.fake.replies[bbmongo.CmdConnectionStatus] = mongoPrivs(t, bson.D{{Key: "cluster", Value: true}}, "serverStatus", "shutdown")
	g := r.group()
	for i := 0; i < 3; i++ {
		out := r.collect(g)
		if out.State != MongoOK || out.Status == nil || !strings.Contains(out.Note, "changing or stopping the server") {
			t.Fatalf("round %d: state = %q, status = %v, note = %q", i, out.State, out.Status, out.Note)
		}
	}
	if len(r.fake.sent) < 2 || r.fake.sent[0] != bbmongo.CmdConnectionStatus {
		t.Fatalf("sent %v, want connectionStatus first and then the figures", r.fake.sent)
	}
}

func TestMongoGroupReplyWithoutPrivilegeListIsWide(t *testing.T) {
	// A reply without a privilege list is "could not check": a warning, and the recorder still records.
	r := newMongoRig(t, true)
	r.fake.replies[bbmongo.CmdConnectionStatus] = mongoDoc(t, bson.D{{Key: "ok", Value: 1}})
	out := r.collect(r.group())
	if out.State != MongoOK || !strings.Contains(out.Note, "could not check what this user can do") {
		t.Fatalf("state = %q, note = %q", out.State, out.Note)
	}
}

func TestMongoCoreNeverThinned(t *testing.T) {
	if !coreTier("mongo") {
		t.Fatal(`coreTier("mongo") is false`)
	}
	registryMu.Lock()
	reg, ok := registry["mongo"]
	registryMu.Unlock()
	if !ok || !reg.optional {
		t.Fatalf("mongo registered = %v, optional = %v; want registered and optional like redis", ok, reg.optional)
	}
	if row, ok := pgBudgets["mongo"]; !ok || !row.core {
		t.Fatalf("budget row for mongo = %+v, %v: want a core row", row, ok)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "blackbox", "bl813", "SPEC.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "| `mongo` |") {
		t.Fatal("the Core tier table of docs/blackbox/bl813/SPEC.md does not list mongo")
	}
	// A failing group is attempted every round and never reaches the retry back-off: it never returns an error.
	r := newMongoRig(t, true)
	r.dialErr = bbmongo.ErrUnreachable
	g := r.group()
	for i := 0; i < 20; i++ {
		r.clock = r.clock.Add(time.Hour)
		if v, err := g.Collect(r.clock, 15); err != nil || v == nil {
			t.Fatalf("round %d: v = %v, err = %v", i, v, err)
		}
	}
}

func TestMongoSlowAnswerIsAValueNotAFailure(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	r.fake.onRun = func(_ context.Context, c bbmongo.Cmd) {
		if c == bbmongo.CmdServerStatus {
			r.clock = r.clock.Add(12 * time.Second) // slow, but inside the liveness limit
		}
	}
	out := r.collect(g)
	if out.State != MongoOK || out.ServerStatusMs != 12000 || out.Status == nil || out.Skipped != "" {
		t.Fatalf("block = %+v", out)
	}
	if g.backoff != 0 || g.holdState != "" || r.connects != 1 {
		t.Fatalf("a slow answer changed the hold: back-off %v, state %q, connects %d", g.backoff, g.holdState, r.connects)
	}
	if again := r.collect(g); again.State != MongoOK || r.connects != 1 {
		t.Fatalf("the next round: state %q, connects %d", again.State, r.connects)
	}
}

func TestMongoSilentSocketSkipsTheRoundWithAMarker(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	r.collect(g) // connected
	mongoLiveness = 20 * time.Millisecond
	r.fake.onRun = func(ctx context.Context, c bbmongo.Cmd) {
		if c == bbmongo.CmdServerStatus {
			<-ctx.Done()
			r.fake.errs[c] = bbmongo.ErrUnreachable
		}
	}
	out := r.collect(g)
	if out.State != MongoOK || out.Skipped != MongoSkipLiveness || out.Status != nil {
		t.Fatalf("block = %+v", out)
	}
	if g.backoff != mongoBackoff0 || g.holdState != MongoDown {
		t.Fatalf("the skip did not start the short hold: back-off %v, state %q", g.backoff, g.holdState)
	}
	// Two failing rounds in a row make one connection attempt: the second round is held, not a new login.
	r.fake.onRun = nil
	mongoLiveness = 20 * time.Second
	if out := r.collect(g); out.State != MongoDown || r.connects != 1 {
		t.Fatalf("the held round: block = %+v, connects = %d", out, r.connects)
	}
	// After the hold a new connection is opened and the group carries on.
	r.fake.errs = map[bbmongo.Cmd]error{}
	if out := r.collect(g); out.State != MongoOK || out.Status == nil || r.connects != 2 {
		t.Fatalf("block = %+v, connects = %d", out, r.connects)
	}
}

// A failed replSetGetStatus keeps the session and leaves repl out for a few rounds: no new login each sample.
func TestMongoReplFailureKeepsSessionAndSkipsRepl(t *testing.T) {
	r := newMongoRig(t, true)
	r.fake.replies[bbmongo.CmdHello] = mongoDoc(t, bson.D{{Key: "setName", Value: "rs0"}, {Key: "ok", Value: 1}})
	g := r.group()
	r.collect(g)
	r.fake.errs[bbmongo.CmdReplSetGetStatus] = bbmongo.ErrUnreachable
	for i := 0; i < 2; i++ {
		if out := r.collect(g); out.State != MongoOK || out.Status == nil {
			t.Fatalf("round %d: block = %+v", i, out)
		}
	}
	if r.connects != 1 || r.fake.closed != 0 {
		t.Fatalf("connects = %d, closed = %d: the failed repl read dropped the session", r.connects, r.fake.closed)
	}
	if n := r.fake.count(bbmongo.CmdReplSetGetStatus); n != 2 { // the good first round and one failure
		t.Fatalf("replSetGetStatus sent %d times, want 2", n)
	}
	for i := 0; i < mongoReplSkipRounds-1; i++ { // the second round above already used one
		r.collect(g)
	}
	delete(r.fake.errs, bbmongo.CmdReplSetGetStatus)
	if out := r.collect(g); out.Repl == nil || r.connects != 1 {
		t.Fatalf("repl did not come back: block = %+v, connects = %d", out, r.connects)
	}
}

// A connect that finishes after Close must not leave a live client behind.
func TestMongoLateConnectAfterCloseIsClosed(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	r.collect(g)
	if err := g.Close(); err != nil || r.fake.closed != 1 {
		t.Fatalf("err = %v, closed = %d", err, r.fake.closed)
	}
	late := newMongoFake(t)
	g.setSession(late)
	if g.session() != nil || late.closed != 1 {
		t.Fatalf("a late client was kept: session %v, closed %d", g.session(), late.closed)
	}
	if again := r.group(); again.sh.closed {
		t.Fatal("a new group on the same folder stays closed")
	}
}

func TestMongoGroupServerErrorHoldsDownAndRecovers(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	r.collect(g)
	r.fake.errs[bbmongo.CmdServerStatus] = bbmongo.ErrUnreachable
	if out := r.collect(g); out.State != MongoDown {
		t.Fatalf("state = %q", out.State)
	}
	delete(r.fake.errs, bbmongo.CmdServerStatus)
	r.clock = r.clock.Add(time.Minute)
	if out := r.collect(g); out.State != MongoOK {
		t.Fatalf("state = %q after the pause", out.State)
	}
}

func TestMongoGroupCloseClosesTheSession(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	r.collect(g)
	if err := g.Close(); err != nil || r.fake.closed != 1 {
		t.Fatalf("err = %v, closed = %d", err, r.fake.closed)
	}
}

// Per-round caps over the M3 fixtures (serverstatus_big.json, replset_40.json): about 1.5 times the measured figure.
// pgBudgets holds the looser per-group row, which runs the group through the real recorder.
const (
	mongoRoundMaxBytes  = 19700 // measured 13137 B at most over 3 runs (2026-12-02)
	mongoRoundMaxAllocs = 180   // measured 119 allocs at most over 3 runs
)

func TestMongoRoundBudgetBytesAndAllocs(t *testing.T) {
	cfg := testConfig(t)
	dir := MongoDataDir(cfg.Folder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := bbmongo.SaveCredential(dir, mongoTestCredential(), xorSealer{}); err != nil {
		t.Fatal(err)
	}
	pgMongoSeams(t)
	g, err := newMongoGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	round := func(i int) *MongoGroup {
		v, err := g.Collect(t0.Add(time.Duration(i)*15*time.Second), 15)
		if err != nil {
			t.Fatal(err)
		}
		return v.(*MongoGroup)
	}
	for i := 0; i < 8; i++ {
		round(i)
	}
	runtime.GC()
	var a, b runtime.MemStats
	var bytes, allocs uint64
	const rounds = 64
	for i := 0; i < rounds; i++ {
		runtime.ReadMemStats(&a)
		out := round(8 + i)
		runtime.ReadMemStats(&b)
		bytes += b.TotalAlloc - a.TotalAlloc
		allocs += b.Mallocs - a.Mallocs
		if out.State != MongoOK || out.Status == nil || out.Repl == nil || len(out.Repl.Members) == 0 {
			t.Fatalf("round %d: block = %+v", i, out)
		}
	}
	bytes, allocs = bytes/rounds, allocs/rounds
	t.Logf("mongo round: %d B, %d allocs", bytes, allocs)
	if !raceEnabled && (bytes > mongoRoundMaxBytes || allocs > mongoRoundMaxAllocs) {
		t.Errorf("a Mongo round allocated %d B and %d objects; caps are %d B and %d objects", bytes, allocs, mongoRoundMaxBytes, mongoRoundMaxAllocs)
	}
}

func TestMongoLocalIgnoresCaseOfLocalhost(t *testing.T) {
	for host, want := range map[string]bool{"localhost": true, "LOCALHOST": true, "LocalHost": true, "127.0.0.1": true, "::1": false, "[::1]": false, "::ffff:127.0.0.1": false} {
		if got := mongoLocal(host); got != want {
			t.Errorf("mongoLocal(%q) = %v, want %v", host, got, want)
		}
	}
}
