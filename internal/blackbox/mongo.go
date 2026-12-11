package blackbox

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/sealedfile"
)

// M5: the core Mongo group (mongo.status, mongo.cache and mongo.repl from one serverStatus and, on a replica set, one
// replSetGetStatus). It runs inside the host recorder, sends only commands from bbmongo's closed list, and keeps numbers
// and fixed names. The server address, user name and password come from the sealed credential only (never from
// blackbox.json); the group refuses a host that is not this PC. docs/blackbox/MONGO-COLLECTOR.md has the plan.
//
// A slow answer is a value (ServerStatusMs), never a failure and never a longer back-off (LOAD-NOT-DURATION.md). The one
// ceiling is the socket-liveness limit, which skips the round with a marker.

func init() { RegisterGroup("mongo", true, newMongoGroup) }

// mongoShared is the one connection of a Blackbox folder. The core group opens and closes it; the mongoOps group only
// borrows it, and use keeps the two from sending at the same moment.
type mongoShared struct {
	mu  sync.Mutex // guards s only: Close can run while a timed-out Collect is still finishing
	s   mongoSession
	use sync.Mutex // held for the length of one group's round

	closed bool // guarded by mu: set by the core group's Close, so a late connect does not keep a client
}

func (h *mongoShared) get() mongoSession {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s
}

// set stores s and says whether it was kept; after Close it is not.
func (h *mongoShared) set(s mongoSession) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return false
	}
	h.s = s
	return true
}

func (h *mongoShared) setClosed(c bool) {
	h.mu.Lock()
	h.closed = c
	h.mu.Unlock()
}

// take empties the holder and returns what it held.
func (h *mongoShared) take() mongoSession {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.s
	h.s = nil
	return s
}

var (
	mongoSharedMu sync.Mutex
	mongoSharedBy = map[string]*mongoShared{}
)

// mongoSharedFor returns the holder of the Blackbox at folder, made on first use.
func mongoSharedFor(folder string) *mongoShared {
	mongoSharedMu.Lock()
	defer mongoSharedMu.Unlock()
	h := mongoSharedBy[folder]
	if h == nil {
		h = &mongoShared{}
		mongoSharedBy[folder] = h
	}
	return h
}

// The words of the block's state beyond MongoOK, MongoDown and MongoDenied (mongo_settings.go).
const (
	MongoCredentialNeeded = "credential-needed" //nolint:gosec // a state word, not a credential
	MongoAuthRefused      = "auth-refused"      // the server refused the saved user and password
	MongoWide             = "wide"              // the account may do more than read: nothing else is sent
)

// MongoSkipLiveness marks a round skipped because the server did not answer within mongoLiveness.
const MongoSkipLiveness = "socket-liveness"

const (
	mongoBackoff0   = 30 * time.Second // first pause after a failed connect; doubles up to mongoBackoffMax
	mongoBackoffMax = 5 * time.Minute
	mongoAuthPause  = 10 * time.Minute // a missing, refused or too wide account waits this long unless the sealed file changes
	mongoCloseGrace = 2 * time.Second

	mongoReplSkipRounds = 4
	mongoCmdServer      = "serverStatus"
	mongoCmdReplStat    = "replSetGetStatus"
)

// mongoSession is what the group needs from a connection; bbmongo.Client satisfies it.
type mongoSession interface {
	Run(ctx context.Context, c bbmongo.Cmd) (bson.Raw, error)
	Close(ctx context.Context)
}

// Seams, so tests run without Windows, a socket or a server.
var (
	mongoProtector = func() (sealedfile.Protector, error) { return sealedfile.LocalMachine() }
	mongoConnect   = func(c bbmongo.Credential) (mongoSession, error) {
		cl, err := bbmongo.NewClient(c)
		if err != nil {
			return nil, err
		}
		return cl, nil
	}
	mongoListening = func(port int) bool {
		c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 700*time.Millisecond)
		if err != nil {
			return false
		}
		_ = c.Close()
		return true
	}
	mongoClock = time.Now
	// mongoLiveness is the only time limit on a command: a socket that stays silent this long is dropped.
	mongoLiveness = 20 * time.Second
)

type mongoGroup struct {
	cfg Config
	dir string

	sh *mongoShared // the one session, also borrowed by the mongoOps group

	replica bool // hello named a replica set on this connection
	denied  map[string]bool

	replSkip int // rounds left without replSetGetStatus after it failed

	prev    bbmongo.Counters
	hasPrev bool
	prevAt  time.Time

	holdState string
	holdUntil time.Time
	backoff   time.Duration
	holdMod   time.Time // the sealed file's time when the hold began

	// The public status file (mongostatus.go).
	wide           bool // the login was accepted although its privileges are too wide (not: could not be read)
	warning        string
	major          int       // major version from serverStatus, 0 until seen
	lastOK         time.Time // the last round whose state was ok
	pub            mongoPublished
	diag           *DiagLog // one line per state change; nil writes nothing
	diagState      string   // the state last written to diag
	pubAt          time.Time
	cred           bool
	credAt         time.Time
	credMod        time.Time
	acceptedRemote string
}

func newMongoGroup(d GroupDeps) (Group, error) {
	g := &mongoGroup{diag: d.Diag, cfg: d.Config, dir: MongoDataDir(d.Config.Folder), denied: map[string]bool{}, sh: mongoSharedFor(d.Config.Folder)}
	// Is there a Mongo to look at? A saved credential means the owner wants one; otherwise only a listener on the port.
	if !bbmongo.HasCredential(g.dir) && !mongoListening(g.cfg.MongoPort()) {
		return nil, errNotApplicable
	}
	g.sh.setClosed(false) // a new group on a folder whose earlier group was closed
	return g, nil
}

func (g *mongoGroup) Name() string   { return "mongo" }
func (g *mongoGroup) Optional() bool { return true }

func (g *mongoGroup) Close() error {
	g.sh.setClosed(true)
	g.drop()
	return nil
}

func (g *mongoGroup) session() mongoSession { return g.sh.get() }

// setSession keeps s, or closes it at once when the group was closed while it was being opened.
func (g *mongoGroup) setSession(s mongoSession) {
	if !g.sh.set(s) {
		closeMongoSession(s)
	}
}

func (g *mongoGroup) drop() {
	s := g.sh.take()
	g.replica = false
	if s != nil {
		closeMongoSession(s)
	}
}

func closeMongoSession(s mongoSession) {
	ctx, cancel := context.WithTimeout(context.Background(), mongoCloseGrace)
	s.Close(ctx)
	cancel()
}

func mongoAuthState(state string) bool {
	return state == MongoCredentialNeeded || state == MongoAuthRefused || state == MongoWide
}

// hold records that the group is not usable and says what to report until it is looked at again. A missing, refused or
// too wide account waits until the sealed file changes or mongoAuthPause passes; the rest back off 30 s doubling to 5 min.
func (g *mongoGroup) hold(state string) string {
	g.drop()
	if mongoAuthState(state) {
		g.backoff = mongoAuthPause
		g.holdMod = bbmongo.CredentialModTime(g.dir)
	} else {
		if g.backoff == 0 || g.backoff == mongoAuthPause {
			g.backoff = mongoBackoff0
		} else {
			g.backoff = min(g.backoff*2, mongoBackoffMax)
		}
		g.holdMod = time.Time{}
	}
	g.holdState, g.holdUntil = state, mongoClock().Add(g.backoff)
	return state
}

func (g *mongoGroup) held(now time.Time) bool {
	if g.holdState == "" || !now.Before(g.holdUntil) {
		return false
	}
	if mongoAuthState(g.holdState) && !bbmongo.CredentialModTime(g.dir).Equal(g.holdMod) {
		return false // the owner saved or removed the credential
	}
	return true
}

// mongoLocal applies the same this-machine rule as the helper and the dialer.
func mongoLocal(host string) bool { return bbmongo.ThisMachineHost(host) }

// connect opens the session, checks the account's own privileges and asks hello. It returns the state to report;
// MongoOK means g.s is ready. Sign-in and connection failures become held states.
func (g *mongoGroup) connect() string {
	prot, err := mongoProtector()
	if err != nil {
		return g.hold(MongoCredentialNeeded)
	}
	cred, found, err := bbmongo.LoadCredential(g.dir, prot)
	if err != nil || !found || (cred.RemotePin() == "" && !mongoLocal(cred.Host)) {
		g.wide = false
		return g.hold(MongoCredentialNeeded)
	}
	g.wide, g.warning = false, ""
	s, err := mongoConnect(cred)
	if err != nil {
		return g.hold(failState(err))
	}
	g.setSession(s)
	ctx, cancel := context.WithTimeout(context.Background(), mongoLiveness)
	defer cancel()
	status, err := s.Run(ctx, bbmongo.CmdConnectionStatus)
	if err != nil {
		return g.hold(failState(err))
	}
	g.warning = bbmongo.RightsWarning(status)
	g.wide = mongoTooWide(g.warning)
	raw, err := s.Run(ctx, bbmongo.CmdHello)
	if err != nil {
		return g.hold(failState(err))
	}
	_, herr := raw.LookupErr("setName")
	g.replica = herr == nil
	g.backoff, g.holdState = 0, ""
	return MongoOK
}

// mongoUncheckedPhrase is in the one warning that says the privileges could not be read (bbmongo.RightsWarning).
const mongoUncheckedPhrase = "could not check what this user can do"

// mongoTooWide is true only when the login was accepted although its privileges are too wide. A warning that says the
// privileges could not be read is a note, not a wide login, and an empty warning is neither.
func mongoTooWide(warning string) bool {
	return warning != "" && !strings.Contains(warning, mongoUncheckedPhrase)
}

func failState(err error) string {
	if bbmongo.IsUntrusted(err) {
		return MongoNotTrusted
	}
	if errors.Is(err, bbmongo.ErrAuthRefused) {
		return MongoAuthRefused
	}
	return MongoDown
}

func (g *mongoGroup) Collect(now time.Time, _ float64) (any, error) {
	out := g.collect(now)
	g.publish(now, out)
	return out, nil
}

func (g *mongoGroup) collect(now time.Time) *MongoGroup {
	g.sh.use.Lock() // one request at a time on the shared connection
	defer g.sh.use.Unlock()
	g.refreshMongoCredential(now)
	if g.session() == nil {
		if g.held(mongoClock()) {
			return &MongoGroup{State: g.holdState}
		}
		if state := g.connect(); state != MongoOK {
			return &MongoGroup{State: state}
		}
	}
	s := g.session()
	if s == nil {
		return &MongoGroup{State: MongoDown}
	}
	ctx, cancel := context.WithTimeout(context.Background(), mongoLiveness)
	defer cancel()
	out := &MongoGroup{State: MongoOK, Note: g.warning}
	if early := g.status(ctx, s, now, out); early != nil {
		return early
	}
	g.repl(ctx, s, out)
	g.listDenied(out)
	return out
}

// status runs serverStatus unless the account was refused it earlier in this run. A non-nil result ends the round.
func (g *mongoGroup) status(ctx context.Context, s mongoSession, now time.Time, out *MongoGroup) *MongoGroup {
	if g.denied[mongoCmdServer] {
		g.markNoAccess(out)
		return nil
	}
	t0 := mongoClock()
	raw, err := s.Run(ctx, bbmongo.CmdServerStatus)
	ms := mongoClock().Sub(t0).Milliseconds()
	switch {
	case err == nil:
	case ctx.Err() != nil:
		g.hold(MongoDown) // a silent socket: skip this round, then wait out the usual hold before a new login
		return &MongoGroup{State: MongoOK, Skipped: MongoSkipLiveness}
	case errors.Is(err, bbmongo.ErrNoAccess):
		g.denied[mongoCmdServer] = true
		g.markNoAccess(out)
		return nil
	default:
		return &MongoGroup{State: g.hold(failState(err))}
	}
	var dt float64
	if g.hasPrev {
		dt = now.Sub(g.prevAt).Seconds()
	}
	prev := &g.prev
	if !g.hasPrev {
		prev = nil
	}
	if v, ok := raw.Lookup("version").StringValueOK(); ok {
		if m := mongoMajorOf(v); m > 0 {
			g.major = m
		}
	}
	st, cache, cur := bbmongo.ParseStatus(raw, prev, dt)
	if st.NoAccess {
		g.denied[mongoCmdServer] = true
		g.markNoAccess(out)
		return nil
	}
	g.prev, g.hasPrev, g.prevAt = cur, true, now
	out.Status, out.Cache, out.ServerStatusMs = &st, &cache, ms
	return nil
}

func (g *mongoGroup) markNoAccess(out *MongoGroup) {
	out.State = MongoDenied
	out.Status, out.Cache = &bbmongo.Status{NoAccess: true}, &bbmongo.Cache{NoAccess: true}
}

// repl runs replSetGetStatus on a replica set only. Any other failure keeps the connection (a broken one shows on
// serverStatus, which holds as usual) and leaves repl out for the next mongoReplSkipRounds rounds; this round's figures stay.
func (g *mongoGroup) repl(ctx context.Context, s mongoSession, out *MongoGroup) {
	if !g.replica {
		return
	}
	if g.replSkip > 0 {
		g.replSkip--
		return
	}
	if g.denied[mongoCmdReplStat] {
		out.Repl = &bbmongo.Repl{NoAccess: true}
		return
	}
	raw, err := s.Run(ctx, bbmongo.CmdReplSetGetStatus)
	switch {
	case err == nil:
		r := bbmongo.ParseRepl(raw)
		out.Repl = &r
	case ctx.Err() != nil:
		g.hold(MongoDown)
		out.Skipped = MongoSkipLiveness
	case errors.Is(err, bbmongo.ErrNoAccess):
		g.denied[mongoCmdReplStat] = true
		out.Repl = &bbmongo.Repl{NoAccess: true}
	default:
		g.replSkip = mongoReplSkipRounds
	}
}

func (g *mongoGroup) listDenied(out *MongoGroup) {
	for name := range g.denied {
		out.Denied = append(out.Denied, name)
	}
	sortStringsStable(out.Denied)
}
