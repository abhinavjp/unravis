package blackbox

import (
	"errors"
	"path/filepath"
	"sync"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/sealedfile"
)

// B4: the Redis collector. It runs inside the host recorder, talks to 127.0.0.1 on the Redis port, or to the other server
// sealed with its password (BL-1196), sends only the
// commands in bbredis.Allowed, and keeps numbers and fixed names (never a key, a value or a client address). A
// password, when the server wants one, is read from a sealed file in the Blackbox's locked redis folder; it never
// appears in blackbox.json, a pack, a log line or the sample.
//
// Redis for Windows is old (3.x) and Memurai differs; a command the server does not know is reported once in
// "unsupported" and skipped from then on, never faked.

func init() { RegisterGroup("redis", true, newRedisGroup) }

// RedisDataSubdir holds the sealed password, inside the Blackbox folder.
const RedisDataSubdir = "redis"

// RedisDataDir is the locked folder for the Redis password of the Blackbox at folder.
func RedisDataDir(folder string) string { return filepath.Join(folder, RedisDataSubdir) }

// Redis profiles: what the collector reads beyond the server figures (INFO, always).
const (
	RedisProfileStandard   = "standard"   // INFO and slow commands
	RedisProfileEverything = "everything" // also latency spikes and client counts
)

// RedisSettings is the "redis" block of blackbox.json. Settings only: a password is never kept in this file.
type RedisSettings struct {
	// Profile is "standard" (default) or "everything".
	Profile string `json:"profile,omitempty"`
	// Port is the Redis port on this PC. 0 means 6379. It is not used for a Redis on another server, whose address is
	// sealed with its password and never kept in this file.
	Port int `json:"port,omitempty"`
	// Slowlog, Latency and Clients switch one row on or off against the profile.
	Slowlog *bool `json:"slowlog,omitempty"`
	Latency *bool `json:"latency,omitempty"`
	Clients *bool `json:"clients,omitempty"`
	// SlowArgs also keeps the first argument of slow commands that take a key first (off unless ticked). Key names can
	// still say something about a business, which is why it is a separate, explicit choice.
	SlowArgs bool `json:"slowArgs,omitempty"`
}

func (s RedisSettings) validate() error {
	switch s.Profile {
	case "", RedisProfileStandard, RedisProfileEverything:
	default:
		return invalidf(`"redis.profile" must be "standard" or "everything"`)
	}
	if s.Port != 0 && (s.Port < 1 || s.Port > 65535) {
		return invalidf(`"redis.port" must be 1 to 65535`)
	}
	return nil
}

// RedisPort is the port the collector connects to on this PC.
func (c Config) RedisPort() int {
	if c.Redis == nil || c.Redis.Port == 0 {
		return bbredis.DefaultPort
	}
	return c.Redis.Port
}

func (c Config) redisRow(pick func(*RedisSettings) *bool, everythingDefault bool) bool {
	if c.Redis != nil {
		if v := pick(c.Redis); v != nil {
			return *v
		}
		if c.Redis.Profile == RedisProfileEverything {
			return true
		}
	}
	return everythingDefault
}

// RedisSlowlog, RedisLatency and RedisClients say which rows are on under this configuration.
func (c Config) RedisSlowlog() bool {
	return c.redisRow(func(r *RedisSettings) *bool { return r.Slowlog }, true)
}
func (c Config) RedisLatency() bool {
	return c.redisRow(func(r *RedisSettings) *bool { return r.Latency }, false)
}
func (c Config) RedisClients() bool {
	return c.redisRow(func(r *RedisSettings) *bool { return r.Clients }, false)
}

// RedisSlowArgs says whether the first argument of slow key commands is kept.
func (c Config) RedisSlowArgs() bool { return c.Redis != nil && c.Redis.SlowArgs }

// Sample states of the Redis block.
const (
	RedisOK              = "ok"
	RedisPasswordNeeded  = "password-needed"
	RedisPasswordRefused = "password-refused"
	RedisDown            = "down"        // not answering on this PC (stopped, restarting); looked at again after a pause
	RedisNotTrusted      = "not-trusted" // a program that is not an installed service holds the port: no password sent
	RedisDenied          = "denied"      // the Redis user may not run INFO (Redis 6 ACL)
)

// RedisGroup is the sample block of the Redis collector.
type RedisGroup struct {
	State string `json:"state"`
	// Flavour is the server that answered INFO: redis, garnet, valkey or unknown (bbredis.Flavour), set when State is
	// ok. On garnet the figures it has no data for are missing, never 0 (bbredis.DropNoData).
	Flavour string                 `json:"flavour,omitempty"`
	Numbers map[string]float64     `json:"numbers,omitempty"`
	Words   map[string]string      `json:"words,omitempty"`
	Keys    int64                  `json:"keys,omitempty"`
	Expires int64                  `json:"expires,omitempty"`
	Cmds    []bbredis.CommandStat  `json:"cmds,omitempty"`
	Slow    []bbredis.SlowEntry    `json:"slow,omitempty"`
	Latency []bbredis.LatencyEntry `json:"latency,omitempty"`
	Clients *bbredis.ClientCounts  `json:"clients,omitempty"`
	// Unsupported names the commands this server does not know (old Redis for Windows), Denied the ones its user may
	// not run, so a missing block is explained.
	Unsupported []string `json:"unsupported,omitempty"`
	Denied      []string `json:"denied,omitempty"`
}

// redisProtector is the machine-wide protector for the password file. A variable so tests run without Windows.
var redisProtector = func() (sealedfile.Protector, error) { return sealedfile.LocalMachine() }

// redisDial opens the connection. A variable so tests can use a fake server on any port.
var redisDial = bbredis.Dial

// redisDialTLS opens the connection with the saved TLS setting (BL-1040). A variable for the same reason. It is used only when a
// tls.sealed file exists; without one the recorder dials exactly as before.
var redisDialTLS = bbredis.DialTLS

// redisDialRemote opens the connection to another server (BL-1196). It refuses any address of this machine on the address
// it actually reaches. A variable for tests.
var redisDialRemote = bbredis.DialRemote

// remoteEndpoint is the other server sealed with the password, or nil. A file that cannot be read gives nil: the dial is
// then this machine's, and the local path finds no password it can use, so nothing is ever sent.
func remoteEndpoint(dir string) *bbredis.Endpoint {
	if !bbredis.HasPassword(dir) {
		return nil
	}
	prot, err := redisProtector()
	if err != nil {
		return nil
	}
	s, _, err := bbredis.LoadSaved(dir, prot)
	if err != nil {
		return nil
	}
	return s.Remote
}

const (
	redisTimeout  = 700 * time.Millisecond // one command or the connect, never more than what is left of redisBudget
	redisBudget   = 900 * time.Millisecond // one whole sample, inside the one-second group limit
	redisExtraMin = 300 * time.Millisecond // the slower read is skipped when less than this is left
	redisExtraGap = time.Minute            // the slower reads run once a minute
	redisMinUnix  = 1_000_000_000          // a smaller SLOWLOG time is not a Unix time
	redisBackoff0 = 30 * time.Second       // first pause after a failed connect; doubles up to redisBackoffMax
	// A refused or missing password is not tried again for this long (each try is a failed login in Redis 6 ACL LOG),
	// unless the sealed file changed, which means the owner set a new one.
	redisBackoffMax = 5 * time.Minute
	redisAuthPause  = 10 * time.Minute
)

type redisGroup struct {
	cfg Config
	dir string

	cmu sync.Mutex // guards c only: Close can run while a timed-out Collect is still finishing
	c   *bbredis.Client

	lastExtra   map[string]time.Time
	unsupported map[string]bool
	config      redisConfig // the settings of BL-1381, read once an hour
	denied      map[string]bool
	slowAfter   int64 // newest slow-log id seen; -1 = none (Redis numbers its entries from 0)
	slowRead    bool  // the slow log has been read once since this group started

	remote    *bbredis.Endpoint // the other server of the last connect, nil for this machine
	connMark  sealedfile.Mark   // the sealed password file as it was when the last connect began
	connTLS   sealedfile.Mark   // the sealed TLS file as it was when the last connect began (zero: none)
	holdState string            // state to report while waiting
	holdUntil time.Time
	backoff   time.Duration

	// What the public status file says (redisstatus.go): the last write, the last good sample, the major version last
	// read and whether a credential is saved (looked at about once a minute, not every sample).
	pub       redisPublished
	diag      *DiagLog // one line per state change; nil writes nothing
	diagState string   // the state last written to diag
	pubAt     time.Time
	lastOK    time.Time
	major     int
	cred      bool
	credAt    time.Time
}

func newRedisGroup(d GroupDeps) (Group, error) {
	g := &redisGroup{diag: d.Diag, cfg: d.Config, dir: RedisDataDir(d.Config.Folder), lastExtra: map[string]time.Time{},
		unsupported: map[string]bool{}, denied: map[string]bool{}, slowAfter: -1}
	// Is there a Redis on this PC? A refused connection means no: the group stays silent and looks again later. Any
	// answer, even "password needed", means yes. A Redis on another server was set on purpose, so it is always recorded:
	// when it does not answer it reads "down".
	if remoteEndpoint(g.dir) != nil {
		return g, nil
	}
	c, err := redisDial(g.cfg.RedisPort(), redisTimeout)
	if err != nil {
		return nil, errNotApplicable
	}
	_ = c.Close()
	return g, nil
}

func (g *redisGroup) Name() string   { return "redis" }
func (g *redisGroup) Optional() bool { return true }

func (g *redisGroup) Close() error { g.drop(); return nil }

func (g *redisGroup) client() *bbredis.Client {
	g.cmu.Lock()
	defer g.cmu.Unlock()
	return g.c
}

func (g *redisGroup) setClient(c *bbredis.Client) {
	g.cmu.Lock()
	g.c = c
	g.cmu.Unlock()
}

func (g *redisGroup) drop() {
	g.cmu.Lock()
	c := g.c
	g.c = nil
	g.config = redisConfig{} // another server may answer next
	g.cmu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

// hold records that the group is not usable and says what to report until it is looked at again. The pause grows
// after each failure; a missing or refused password waits until the sealed file changes or redisAuthPause passes. The
// change is judged against the files as they were when the connect began, so a save during the attempt counts.
func (g *redisGroup) hold(state string) string {
	g.drop()
	now := time.Now()
	switch state {
	case RedisPasswordNeeded, RedisPasswordRefused:
		g.backoff = redisAuthPause
	default:
		if g.backoff == 0 || g.backoff == redisAuthPause {
			g.backoff = redisBackoff0
		} else {
			g.backoff = min(g.backoff*2, redisBackoffMax)
		}
	}
	g.holdState, g.holdUntil = state, now.Add(g.backoff)
	return state
}

func (g *redisGroup) held(now time.Time) bool {
	if g.holdState == "" || !now.Before(g.holdUntil) {
		return false
	}
	if g.connTLS.Changed() {
		return false // the owner saved or removed the TLS setting: look again now
	}
	if g.connMark.Changed() {
		return false // the owner saved or removed the password, or the server's address with it
	}
	return true
}

// dial opens the connection: plain when no TLS setting is saved (as before), with TLS when one is. A setting that is there but cannot
// be read is an error, never a plain connection: the password would otherwise go out unencrypted to a Redis the owner meant to
// reach over TLS. The listener-owner check runs inside DialTLS before the handshake.
func (g *redisGroup) dial(to time.Duration) (*bbredis.Client, error) {
	if !bbredis.HasTLS(g.dir) {
		return redisDial(g.cfg.RedisPort(), to)
	}
	prot, perr := redisProtector()
	if perr != nil {
		return nil, bbredis.ErrTLSFile
	}
	t, _, lerr := bbredis.LoadTLS(g.dir, prot)
	if lerr != nil {
		return nil, bbredis.ErrTLSFile
	}
	return redisDialTLS(g.cfg.RedisPort(), to, t)
}

// connectRemote is connect for a Redis on another server. The address, pinned IP, encryption and password all come from
// the one sealed document, so the password can only go where it was typed for. The listener-owner check is for this
// machine's ports only; DialRemote refuses a name that has come to mean this machine, before anything is sent.
func (g *redisGroup) connectRemote(deadline time.Time, e *bbredis.Endpoint) string {
	to := min(redisTimeout, time.Until(deadline))
	if to <= 0 {
		return g.hold(RedisDown)
	}
	c, derr := redisDialRemote(*e, to)
	if derr != nil {
		return g.hold(RedisDown)
	}
	c.SetOverall(deadline)
	g.setClient(c)
	if _, err := c.Do("PING"); err != nil {
		switch {
		case bbredis.IsNoPerm(err):
		case !bbredis.IsNoAuth(err):
			return g.hold(RedisDown)
		default:
			prot, perr := redisProtector()
			if perr != nil {
				return g.hold(RedisPasswordNeeded)
			}
			s, _, lerr := bbredis.LoadSaved(g.dir, prot)
			// Read again: only a password sealed for the very server this connection went to may be sent on it.
			if lerr != nil || s.Remote == nil || s.Remote.Address() != e.Address() || s.Remote.IP != e.IP || s.Password == "" {
				return g.hold(RedisPasswordNeeded)
			}
			var aerr error
			if s.User != "" {
				aerr = c.AuthUser(s.User, s.Password)
			} else {
				aerr = c.Auth(s.Password)
			}
			if aerr != nil {
				if bbredis.IsNoAuth(aerr) {
					return g.hold(RedisPasswordRefused)
				}
				return g.hold(RedisDown)
			}
		}
	}
	g.backoff, g.holdState = 0, ""
	return RedisOK
}

// connect opens the connection and signs in if a password is saved. It returns the state to report; RedisOK means
// g.c is ready. It never returns an error: every failure becomes a state that is held for a while.
func (g *redisGroup) connect(deadline time.Time) string {
	g.connMark, g.connTLS = bbredis.PasswordMark(g.dir), bbredis.TLSMark(g.dir)
	if e := remoteEndpoint(g.dir); e != nil {
		g.remote = e
		return g.connectRemote(deadline, e)
	}
	g.remote = nil
	to := min(redisTimeout, time.Until(deadline))
	if to <= 0 {
		return g.hold(RedisDown)
	}
	c, derr := g.dial(to)
	if derr != nil {
		if errors.Is(derr, bbredis.ErrUntrustedListener) {
			return g.hold(RedisNotTrusted) // checked before any TLS byte or password: nothing was sent
		}
		return g.hold(RedisDown)
	}
	c.SetOverall(deadline)
	g.setClient(c)
	if _, err := c.Do("PING"); err != nil {
		if !bbredis.IsNoAuth(err) {
			if bbredis.IsNoPerm(err) {
				// PING denied is odd but INFO decides. The connection works, so the hold of an earlier outage is over: a
				// later failure starts its backoff afresh, as after any other good connect.
				g.backoff, g.holdState = 0, ""
				return RedisOK
			}
			return g.hold(RedisDown)
		}
		prot, perr := redisProtector()
		if perr != nil {
			return g.hold(RedisPasswordNeeded)
		}
		user, pw, found, lerr := bbredis.LoadCredential(g.dir, prot) // refuses a password sealed for another server
		if lerr != nil || !found {
			return g.hold(RedisPasswordNeeded)
		}
		// Loopback does not say who answers: any local user can open a port. The password is sent only when the
		// process that owns the server end of THIS connection (its row in the TCP table, not whoever listens) is a
		// Windows service or runs under a service account (SWP-1126-1 rule, SWP-1126-2 row).
		if bbredis.ListenerCheck(c, g.cfg.RedisPort()) != nil {
			return g.hold(RedisNotTrusted)
		}
		var aerr error
		if user != "" {
			aerr = c.AuthUser(user, pw)
		} else {
			aerr = c.Auth(pw)
		}
		if aerr != nil {
			if bbredis.IsNoAuth(aerr) {
				return g.hold(RedisPasswordRefused)
			}
			return g.hold(RedisDown)
		}
	}
	g.backoff, g.holdState = 0, ""
	return RedisOK
}

func (g *redisGroup) Collect(now time.Time, _ float64) (any, error) {
	out := g.collect(now)
	g.publish(now, out)
	return out, nil
}

func (g *redisGroup) collect(now time.Time) *RedisGroup {
	start := time.Now()
	deadline := start.Add(redisBudget)
	if g.client() != nil && (g.connMark.Changed() || g.remote == nil && g.connTLS.Changed()) {
		// The password, the server it belongs to or this machine's encryption setting changed: sign in again, the saved way.
		// Without the last one an open plain connection stayed plain after the owner switched encryption on (BL-1595).
		g.drop()
		g.holdState = ""
	}
	if g.client() == nil {
		if g.held(start) {
			return &RedisGroup{State: g.holdState}
		}
		if state := g.connect(deadline); state != RedisOK {
			return &RedisGroup{State: state}
		}
	}
	c := g.client()
	if c == nil {
		return &RedisGroup{State: RedisDown}
	}
	c.SetOverall(deadline)
	rep, err := c.Do("INFO")
	if err != nil {
		switch {
		case bbredis.IsNoAuth(err):
			return &RedisGroup{State: g.hold(RedisPasswordNeeded)}
		case bbredis.IsNoPerm(err):
			return &RedisGroup{State: RedisDenied} // still connected; the owner may change the ACL
		}
		return &RedisGroup{State: g.hold(RedisDown)}
	}
	info := bbredis.ParseInfo(rep.Str)
	out := &RedisGroup{State: RedisOK, Flavour: bbredis.Flavour(info), Numbers: bbredis.Numbers(info), Words: bbredis.Words(info)}
	bbredis.DropNoData(out.Numbers, out.Flavour)
	out.Keys, out.Expires = bbredis.Keyspace(info)
	if c.Remaining() >= redisExtraMin {
		g.extra(c, now, out)
	}
	// A read above may have dropped the connection; the slower reads of BL-1381 then wait for the next one.
	if g.client() == c && c.Remaining() >= redisExtraMin {
		g.settings(c, now, info, out)
	}
	for name := range g.unsupported {
		out.Unsupported = append(out.Unsupported, name)
	}
	for name := range g.denied {
		out.Denied = append(out.Denied, name)
	}
	sortStringsStable(out.Unsupported)
	sortStringsStable(out.Denied)
	return out
}

// extra runs at most ONE slower read per sample, the one that has waited longest, so a sample stays inside its budget.
func (g *redisGroup) extra(c *bbredis.Client, now time.Time, out *RedisGroup) {
	order := []string{"commandstats", "slowlog", "latency", "clients"}
	enabled := map[string]bool{"commandstats": true, "slowlog": g.cfg.RedisSlowlog(), "latency": g.cfg.RedisLatency(), "clients": g.cfg.RedisClients()}
	pick := ""
	var oldest time.Time
	for _, name := range order {
		if !enabled[name] || g.unsupported[name] || g.denied[name] {
			continue
		}
		last := g.lastExtra[name]
		if !last.IsZero() && now.Sub(last) < redisExtraGap-redisExtraGap/10 && !now.Before(last) {
			continue
		}
		if pick == "" || last.Before(oldest) {
			pick, oldest = name, last
		}
	}
	if pick == "" {
		return
	}
	g.lastExtra[pick] = now
	var rep bbredis.Reply
	var err error
	switch pick {
	case "commandstats":
		rep, err = c.Do("INFO", "commandstats")
	case "slowlog":
		rep, err = c.Do("SLOWLOG", "GET", "64")
	case "latency":
		rep, err = c.Do("LATENCY", "LATEST")
	case "clients":
		rep, err = c.Do("CLIENT", "LIST")
	}
	if err != nil {
		var re *bbredis.RedisError
		switch {
		case bbredis.IsNoPerm(err):
			g.denied[pick] = true // the Redis user may not run it: said so, not retried
		case errors.As(err, &re) && !bbredis.IsNoAuth(err):
			g.unsupported[pick] = true // an old server that does not know the command
		default:
			g.drop() // the connection is no good (or the password is gone); the next sample opens a new one
		}
		return
	}
	switch pick {
	case "commandstats":
		out.Cmds = bbredis.CommandStats(bbredis.ParseInfo(rep.Str))
	case "slowlog":
		entries := bbredis.SlowEntries(rep, g.slowAfter, g.cfg.RedisSlowArgs())
		// A restart of Redis starts the ids again from 0: a newest id below the cursor means the log was reset.
		if len(entries) == 0 && len(rep.Arr) > 0 && rep.Arr[0].Kind == '*' && len(rep.Arr[0].Arr) > 0 && rep.Arr[0].Arr[0].Int < g.slowAfter {
			g.slowAfter = -1
			entries = bbredis.SlowEntries(rep, -1, g.cfg.RedisSlowArgs())
		}
		first := !g.slowRead
		g.slowRead = true
		kept := entries[:0]
		for _, e := range entries {
			if e.ID > g.slowAfter {
				g.slowAfter = e.ID
			}
			// Garnet stamps an entry with seconds since the computer started, not Unix time, so it would fall outside
			// every window. The first read cannot tell how old its entries are, so they are not recorded; an entry
			// that is new on a later read gets the time it was read, about one slow-read gap after it ran at most.
			if e.Unix < redisMinUnix {
				if first {
					continue
				}
				e.Unix = now.Unix()
			}
			kept = append(kept, e)
		}
		out.Slow = kept
	case "latency":
		out.Latency = bbredis.LatencyEntries(rep)
	case "clients":
		cc := bbredis.CountClients(rep.Str)
		out.Clients = &cc
	}
}

func sortStringsStable(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}
