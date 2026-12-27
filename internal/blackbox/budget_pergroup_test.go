package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
	"unsafe"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/sealedfile"
)

// Per-group footprint budgets (enforced in CI).
//
// budget_composition_test.go gates the whole tick; budget_bench_test.go uses six
// substitute groups. Neither says which PRODUCTION group got more expensive. This
// file gives every group in the collector catalogue its own row in a declared
// budget table and fails when a group allocates more bytes or more objects per
// round than its row allows.
//
// Method (the same one the composition gate uses):
//   - the groups come out of the composition rig, so they are the real production
//     factories, wrapped by the real BuildGroups (tracked, every, lazy), over the
//     rig's fakes. Five groups need their own fixture because the rig leaves them
//     out or would touch the machine: redis (an in-memory conn, no socket), facts
//     (a fake read), paths (a fake stat), extraCounters (a fake counter source) and
//     sqlLog (a temp ERRORLOG);
//   - after a warm-up each group is collected for pgRounds rounds of 15 s of
//     simulated time. The test runs the garbage collector once, then reads
//     runtime.MemStats around every Collect call and adds up the TotalAlloc and
//     Mallocs differences, so only the group's own work is counted (the fixtures
//     between calls are not);
//   - nothing here compares wall time. A slow read is never a failure (see
//     docs/blackbox/LOAD-NOT-DURATION.md); the limits are on bytes and objects.
//
// Limits are about twice the measured figure, rounded up to a clean number.
// A row is the group's cost in a round in which it runs; for a group that runs less
// often than every sample the figure is the cost of one run (facts, paths) or the
// average over its own cycle (sqlLog polls once a minute, redis reads its slower
// figures once a minute).
//
// What this does not prove: live CPU. The figures are allocations over fakes. The
// native call of a group (PDH, registry, wevtapi, the TCP table) is not included,
// and the shared fake counter source returns every fixture reading on each call,
// which adds the same small fixture cost to every counter group. Live numbers come
// from the recorder on UK-01 (docs/blackbox/bl813/SPEC.md).

const (
	pgWarmup = 8  // rounds before measuring (a multiple of 4 so sqlLog's 60 s poll lines up)
	pgRounds = 64 // measured rounds: 16 simulated minutes at 15 s, so every cycle repeats
	pgStep   = compInterval * time.Second
)

// Cadence kinds: how a group's declared cadence is enforced.
const (
	cadenceSample    = ""          // every sample
	cadenceCatalogue = "catalogue" // the collector catalogue's default or the owner's everySec (an everyGroup wrapper)
	cadenceInternal  = "internal"  // the group polls itself and answers "not applicable" in between
)

// Held-back markers: what the recorder leaves in its own record when a group is
// held back by a declared slower cadence.
const (
	markerNone      = ""          // nothing is written; the cadence is declared only in "config show"
	markerThrottled = "throttled" // a throttled manifest event
	markerMissing   = "missing"   // a Missing entry in the sample
)

// groupBudget is one row of the per-group budget table.
type groupBudget struct {
	maxBytesPerRound  uint64
	maxAllocsPerRound uint64
	core              bool          // core tier: never thinned, never in back-off
	cadence           time.Duration // 0 = every sample
	cadenceKind       string        // cadenceSample, cadenceCatalogue or cadenceInternal
	marker            string        // what a held-back round leaves behind (cadence > 0 only)
	fake              string        // what the measurement fakes (shown in the docs)
}

// pgBudgets is the declared budget table. EVERY catalogue group needs a row here or
// a reason in pgUnmeasured: TestPerGroupTableCoversCatalogue fails otherwise, so a
// new group cannot ship without a footprint budget.
//
// The comment beside each row is the measured figure on the day the row was set
// (bytes and allocations per round, over the fakes named in the row).
var pgBudgets = map[string]groupBudget{
	// 500 new HTTPERR rows from a temporary folder every round, the Windows share-mode open not included
	"httpErr": {maxBytesPerRound: 600000, maxAllocsPerRound: 4000, fake: "temporary folder, 500 new rows per round"},
	// 500 new log lines every round, the Windows share-mode open not included
	"redisLog": {maxBytesPerRound: 320000, maxAllocsPerRound: 1100, fake: "temporary file, 500 new lines per round"},
	"saltLog":  {maxBytesPerRound: 130000, maxAllocsPerRound: 1100, fake: "temporary file, 500 new lines per round"},
	"mongoLog": {maxBytesPerRound: 130000, maxAllocsPerRound: 1100, fake: "temporary file, 500 new lines per round"},
	// BL-1008 P-02 (REQ-008d): measured 928 B and 4 allocs (12 watched services of 200, one change a round, every row with a change time); the ceiling is 4,000 bytes and 40 allocations
	"services": {maxBytesPerRound: 2000, maxAllocsPerRound: 10, fake: "in-memory service manager: 200 installed, 12 services watched, one state change a round; the listing is not in a normal round"},
	// measured about 12.5 kB, 104 allocs (20 operations, listDatabases and a profile count per database, every round)
	"mongoOps": {maxBytesPerRound: 25000, maxAllocsPerRound: 210, fake: "in-memory Mongo session, 20 running operations, 2 databases with one profile count"},
	// measured 2897 B, 44 allocs
	"redis": {maxBytesPerRound: 6000, maxAllocsPerRound: 90, core: true, fake: "in-memory Redis connection"},
	// measured about 13.1 kB, 119 allocs (serverStatus and replSetGetStatus every round)
	"mongo": {maxBytesPerRound: 27000, maxAllocsPerRound: 240, core: true, fake: "in-memory Mongo session, 2000-connection serverStatus, 40-member replSetGetStatus"},
	// measured about 33.7 kB, 222 allocs (one run; it runs once an hour)
	"facts": {maxBytesPerRound: 68000, maxAllocsPerRound: 450, cadence: time.Hour, cadenceKind: cadenceCatalogue, marker: markerNone, fake: "fake registry, boot time, 8 links, 40 services, 30 certificates"},
	// measured 8280 B, 204 allocs (one run; it runs once an hour; was 2456 B, 22 allocs before the SWP-1126-3 link walk)
	"paths": {maxBytesPerRound: 10000, maxAllocsPerRound: 260, cadence: time.Hour, cadenceKind: cadenceCatalogue, marker: markerNone, fake: "fake file stat and fake Lstat (link walk), 20 extra paths"},
	// measured 5400 B, 21 allocs
	"extraCounters": {maxBytesPerRound: 11000, maxAllocsPerRound: 45, fake: "fake counter source, 20 extra counters"},
	// measured 6464 B, 29 allocs with the PK-COUNTERS per-processor counters (4 cores x 3, BL-1150) in the fixture; was 3980 B, 24
	// allocs before them (about 1.4 kB of the rise is the larger shared fixture, which every counter group pays)
	"diskCpu": {maxBytesPerRound: 13000, maxAllocsPerRound: 58, core: true, fake: "fake counter source"},
	// measured 4552 B, 15 allocs with the page file peak and the three Windows Time Service counters (BL-1151, BL-1152); was
	// 3088 B, 10 allocs (about 1.4 kB of the rise is the larger shared fixture)
	"memPressure": {maxBytesPerRound: 9100, maxAllocsPerRound: 30, core: true, fake: "fake counter source"},
	// measured 2935 B, 11 allocs
	"tcp": {maxBytesPerRound: 6000, maxAllocsPerRound: 25, fake: "fake counter source, fake TCP table"},
	// measured 2592 B, 5 allocs
	"vm": {maxBytesPerRound: 5200, maxAllocsPerRound: 10, fake: "fake counter source"},
	// measured 606 B, 11 allocs
	"events": {maxBytesPerRound: 1400, maxAllocsPerRound: 25, fake: "fake event query, one new record a round"},
	// measured 51 B, 1 alloc
	"dumps": {maxBytesPerRound: 200, maxAllocsPerRound: 4, fake: "fake dump scan, one dump"},
	// measured 5520 B, 16 allocs
	"proc10": {maxBytesPerRound: 11000, maxAllocsPerRound: 33, fake: "fake counter source, fake process list"},
	// measured 6288 B, 26 allocs
	"procIO": {maxBytesPerRound: 13000, maxAllocsPerRound: 55, fake: "fake counter source, fake process list"},
	// measured 3352 B, 21 allocs with the four fixed queue counters (the three plus the versioned ASP.NET Apps one, read
	// but folded into one field; was 2840 B, 15 allocs before them)
	// PK-COUNTERS (BL-1153): 7008 B, 33 allocs with the six APP_POOL_WAS counters of both pools (one allocation per pool row);
	// was 3928 B, 23 allocs (about 1.4 kB of the rise is the larger shared fixture)
	"http": {maxBytesPerRound: 14000, maxAllocsPerRound: 66, fake: "fake counter source"},
	// per-site web service counters over the shared fake source (row 71)
	"iisSites": {maxBytesPerRound: 20000, maxAllocsPerRound: 90, fake: "fake counter source"},
	// measured 5728 B, 23 allocs
	"iis": {maxBytesPerRound: 11500, maxAllocsPerRound: 46, core: true, fake: "fake counter source, fake process list"},
	// measured 2656 B, 9 allocs
	"aspnet": {maxBytesPerRound: 5400, maxAllocsPerRound: 18, fake: "fake counter source"},
	// measured 6768 B, 28 allocs
	"clr": {maxBytesPerRound: 14000, maxAllocsPerRound: 56, fake: "fake counter source, fake process list"},
	// measured 4112 B, 42 allocs with the eleven PK-COUNTERS extras (BL-1154, 24 counters on one instance); was 2096 B, 23 allocs
	"sqlHost": {maxBytesPerRound: 8300, maxAllocsPerRound: 84, core: true, fake: "fake counter source, fake instance discovery"},
	// measured 21958 B, 140 allocs (8 site folders, 200 new requests in each every round, byte cap and fair share on; no wall time is compared)
	"iisLog": {maxBytesPerRound: 44000, maxAllocsPerRound: 290, fake: "temp W3SVC folders (8 sites), 200 new requests a site a round, fake folder list"},
	// measured 3.1 to 4.3 kB (varies run to run), 17 allocs, averaged over every sample (it polls once a minute, so about 12 KB and 70 allocs a poll)
	"sqlLog": {maxBytesPerRound: 7500, maxAllocsPerRound: 35, cadence: sqlLogPollEvery, cadenceKind: cadenceInternal, marker: markerNone, fake: "temp ERRORLOG, three new lines a poll"},
}

// pgUnmeasured lists catalogue groups no test can run, with the one-line reason.
// It is empty: every group runs through a fake. A group may move here only with a
// reason, and it must still appear in the catalogue.
var pgUnmeasured = map[string]string{
	// off until switched on, and it reads a live .NET program: netcore_test.go drives it with a fake and, on request, a real one
	"netCore": "off by default; needs a running .NET program",
}

// The SQL service's groups have a separate runner and are measured at their row
// caps over fake replies. One round includes decoding and encoding its sample.
func TestSQLExtraPerGroupFootprint(t *testing.T) {
	if raceEnabled {
		t.Skip("race instrumentation changes allocation counts")
	}
	start := time.Date(2026, 12, 6, 12, 0, 0, 123456700, time.UTC)
	for _, b := range []struct {
		kind             string
		rows             int
		maxBytes         uint64
		maxAllocs        uint64
		maxRecordedBytes int
		row              func(int, int, time.Time) bbsql.Row
	}{
		{"deadlocks", bbsql.CapDeadlocks, 18000, 22, 2176, func(_ int, i int, now time.Time) bbsql.Row {
			return bbsql.Row{"timestamp_utc": now.Add(-time.Duration(i) * time.Second), "deadlock_count": int64(1)}
		}},
		// BL-1172: q_max_elapsed_us and q_max_cpu_us track the same growing cumulative value (so qNewRecord is set on every row
		// past the first) and q_plan_created is a fixed constant (so no round looks like a recompile): the widest-case shape.
		{"qhash", bbsql.CapQHash, 410000, 3500, 20 << 10, func(round, i int, _ time.Time) bbsql.Row {
			cum := int64(1000000000000000) + int64(round)*100000
			return bbsql.Row{"qhash": "0xFFFFFFFFFFFFFFFF", "qplanhash": fmt.Sprintf("0x%016X", i),
				"q_execs": cum, "q_cpu_us": cum, "q_elapsed_us": cum, "q_reads": cum,
				"q_max_elapsed_us": cum, "q_max_cpu_us": cum, "q_plan_created": int64(1765900800)}
		}},
	} {
		t.Run(b.kind, func(t *testing.T) {
			s := bbsql.Extras([]string{b.kind})[0]
			observe := s.(bbsql.ObservingSampler)
			var bytes, allocs uint64
			for i := range pgWarmup + pgRounds {
				now := start.Add(time.Duration(i) * s.Interval())
				reply := make([]bbsql.Row, b.rows+1)
				for j := range reply {
					reply[j] = b.row(i, j, now)
				}
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				observe.Observe(bbsql.Observation{Time: now})
				payload, cut, err := s.Decode(reply)
				if err != nil || !cut {
					t.Fatalf("cap reply: cut=%v, err=%v", cut, err)
				}
				data, err := json.Marshal(bbsql.SampleDoc{V: 1, T: now, Kind: b.kind, Truncated: cut, Rows: payload})
				runtime.ReadMemStats(&after)
				if err != nil || len(data)+1 > b.maxRecordedBytes {
					t.Fatalf("encoded %d bytes, limit %d: %v", len(data)+1, b.maxRecordedBytes, err)
				}
				if i >= pgWarmup {
					if payload == nil {
						t.Fatal("no payload measured")
					}
					bytes += after.TotalAlloc - before.TotalAlloc
					allocs += after.Mallocs - before.Mallocs
				}
			}
			bytes /= pgRounds
			allocs /= pgRounds
			t.Logf("%d B and %d allocations per capped reply", bytes, allocs)
			if bytes > b.maxBytes || allocs > b.maxAllocs {
				t.Errorf("budget per reply is %d B and %d allocations", b.maxBytes, b.maxAllocs)
			}
		})
	}
}

// catalogueGroups lists the recorder group of every catalogue entry that has one.
func catalogueGroups() []string {
	var out []string
	for _, c := range catalogue {
		if c.Group != "" {
			out = append(out, c.Group)
		}
	}
	sort.Strings(out)
	return out
}

// --- fixtures ---------------------------------------------------------------

// pgRedisConn is an in-memory Redis server for one connection. It answers every
// command from a canned reply inside Write, so there is no socket, no goroutine
// and no timing: the recorder's own bbredis.Client talks to it unchanged.
type pgRedisConn struct {
	cur                                                 []byte
	ping, info, cmdstats, slowlog, latency, clients, no []byte
}

type pgAddr struct{}

func (pgAddr) Network() string { return "pipe" }
func (pgAddr) String() string  { return "redis-fake" }

var pgRedisReplies = struct{ ping, info, cmdstats, slowlog, latency, clients, no []byte }{
	ping:     []byte("+PONG\r\n"),
	info:     []byte(redisBulk(fakeInfo)),
	cmdstats: []byte(redisBulk(fakeCmdstats)),
	slowlog: []byte("*2\r\n" +
		"*6\r\n:2\r\n:1700000200\r\n:15000\r\n*2\r\n" + redisBulk("GET") + redisBulk("user:42") + redisBulk("10.9.9.9:1") + redisBulk("secretname") +
		"*6\r\n:1\r\n:1700000100\r\n:12000\r\n*2\r\n" + redisBulk("AUTH") + redisBulk("hunter2") + redisBulk("10.9.9.9:1") + redisBulk("")),
	latency: []byte("*1\r\n*4\r\n" + redisBulk("command") + ":1700000000\r\n:12\r\n:40\r\n"),
	clients: []byte(redisBulk(fakeClients)),
	no:      []byte("-ERR no\r\n"),
}

func newPGRedisConn() *pgRedisConn { return &pgRedisConn{} }

// Write reads the command name out of the RESP request (*N, $len, NAME ...) and
// queues the canned answer. No allocation: it only scans the request bytes.
func (c *pgRedisConn) Write(p []byte) (int, error) {
	r := &pgRedisReplies
	argc := 0
	rest := p
	if len(rest) > 1 && rest[0] == '*' {
		i := bytes.IndexByte(rest, '\n')
		for _, d := range rest[1 : i-1] {
			argc = argc*10 + int(d-'0')
		}
		rest = rest[i+1:]
	}
	var name []byte
	if len(rest) > 0 && rest[0] == '$' {
		i := bytes.IndexByte(rest, '\n')
		rest = rest[i+1:]
		j := bytes.IndexByte(rest, '\r')
		name = rest[:j]
	}
	switch {
	case bytes.EqualFold(name, []byte("PING")):
		c.cur = r.ping
	case bytes.EqualFold(name, []byte("INFO")) && argc == 1:
		c.cur = r.info
	case bytes.EqualFold(name, []byte("INFO")):
		c.cur = r.cmdstats
	case bytes.EqualFold(name, []byte("SLOWLOG")):
		c.cur = r.slowlog
	case bytes.EqualFold(name, []byte("LATENCY")):
		c.cur = r.latency
	case bytes.EqualFold(name, []byte("CLIENT")):
		c.cur = r.clients
	default:
		c.cur = r.no
	}
	return len(p), nil
}

func (c *pgRedisConn) Read(p []byte) (int, error) {
	if len(c.cur) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.cur)
	c.cur = c.cur[n:]
	return n, nil
}

func (*pgRedisConn) Close() error                     { return nil }
func (*pgRedisConn) LocalAddr() net.Addr              { return pgAddr{} }
func (*pgRedisConn) RemoteAddr() net.Addr             { return pgAddr{} }
func (*pgRedisConn) SetDeadline(time.Time) error      { return nil }
func (*pgRedisConn) SetReadDeadline(time.Time) error  { return nil }
func (*pgRedisConn) SetWriteDeadline(time.Time) error { return nil }

// pgMongoFixture reads a captured Mongo reply (extended JSON) from the bbmongo test data.
func pgMongoFixture(t *testing.T, name string) bson.Raw {
	t.Helper()
	js, err := os.ReadFile(filepath.Join("..", "bbmongo", "testdata", name)) //nolint:gosec // a fixed testdata name
	if err != nil {
		t.Fatal(err)
	}
	var raw bson.Raw
	if err := bson.UnmarshalExtJSON(js, false, &raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

// pgMongoSeams points the Mongo group at a fake session: no socket, no Windows seal. The session does not record what
// it was sent, so the count is only the group's own work.
func pgMongoSeams(t *testing.T) *opsFake {
	t.Helper()
	fake := newOpsFake(t)
	fake.record = false
	cur := bson.A{}
	for i := 0; i < bbmongo.MaxOps; i++ {
		cur = append(cur, opDoc(i, i, bson.E{Key: "client", Value: "10.20.30.40:50000"}))
	}
	fake.replies[bbmongo.CmdCurrentOp] = mongoDoc(t, bson.D{{Key: "inprog", Value: cur}, {Key: "ok", Value: 1}})
	fake.profile["app"] = profileReply(t, 40, 900)
	fake.replies[bbmongo.CmdServerStatus] = pgMongoFixture(t, "serverstatus_big.json")
	fake.replies[bbmongo.CmdReplSetGetStatus] = pgMongoFixture(t, "replset_40.json")
	fake.replies[bbmongo.CmdHello] = mongoDoc(t, bson.D{{Key: "setName", Value: "rs0"}, {Key: "ok", Value: 1}})
	oldP, oldC, oldL := mongoProtector, mongoConnect, mongoListening
	mongoProtector = func() (sealedfile.Protector, error) { return xorSealer{}, nil }
	mongoConnect = func(bbmongo.Credential) (mongoSession, error) { return fake, nil }
	mongoListening = func(int) bool { return true }
	t.Cleanup(func() { mongoProtector, mongoConnect, mongoListening = oldP, oldC, oldL })
	return fake
}

func pgFactsRead() *FactsGroup {
	f := &FactsGroup{
		OS: "Windows Server 2019 Standard 17763.5936", DotNetRelease: 528372, IIS: "10.0",
		SQL:      map[string]string{"MSSQLSERVER": "15.0.4375.4 Enterprise Edition", "REPORTING": "15.0.4375.4 Standard Edition"},
		TimeZone: "GMT Standard Time", BootTime: "2026-12-01T03:04:05Z",
	}
	for i := 0; i < 8; i++ {
		f.LinkMbps = append(f.LinkMbps, LinkFact{Name: fmt.Sprintf("Ethernet %d", i), Mbps: 10000})
	}
	for i := 0; i < 40; i++ {
		f.Services = append(f.Services, ServiceFact{Name: fmt.Sprintf("Service%02d", i), State: "running", Start: "auto"})
	}
	for i := 0; i < 30; i++ {
		f.Certs = append(f.Certs, CertFact{
			Subject: fmt.Sprintf("CN=host%02d.example.test", i), Thumbprint: fmt.Sprintf("%040X", i),
			NotAfter: fmt.Sprintf("2027-%02d-15T00:00:00Z", i%12+1),
		})
	}
	return f
}

// pgFileInfo is a fake os.FileInfo for the paths group.
type pgFileInfo struct {
	name string
	size int64
	dir  bool
}

func (f pgFileInfo) Name() string       { return f.name }
func (f pgFileInfo) Size() int64        { return f.size }
func (f pgFileInfo) Mode() fs.FileMode  { return 0o644 }
func (f pgFileInfo) ModTime() time.Time { return time.Unix(1700000000, 0) }
func (f pgFileInfo) IsDir() bool        { return f.dir }
func (f pgFileInfo) Sys() any           { return nil }

// pgExtraPaths are the extra counter paths of the extraCounters fixture: 20, which
// is more than an owner usually adds and well under the cap of 50.
func (e *pgEnv) appendHTTPErr(t *testing.T) {
	t.Helper()
	f, err := os.OpenFile(e.httpErrLog, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	row := "2026-12-23 10:00:00 203.0.113.9 5000 10.0.0.1 443 HTTP/1.1 GET /x 503 1 AppOffline ApiPool\n"
	if _, err := f.WriteString(strings.Repeat(row, 500)); err != nil {
		t.Fatal(err)
	}
}

func pgExtraPaths() []string {
	var out []string
	for i := 0; i < 14; i++ {
		out = append(out, fmt.Sprintf(`\Extra Object(inst%02d)\Gauge %02d`, i, i))
	}
	for i := 0; i < 6; i++ {
		out = append(out, fmt.Sprintf(`\Extra Rates\Thing %02d/sec`, i))
	}
	return out
}

// pgEnv is the composition rig with the five extra fixtures wired in.
type pgEnv struct {
	rig        *compRig
	errlog     string   // the fake SQL Server ERRORLOG
	lines      int      // lines appended so far (they differ so the poll has something to read)
	iisLog     []string // the fake IIS daily logs, one per site folder
	httpErrLog string   // the fake HTTPERR log
	redisLog   string
	mongoLog   string
	saltLog    string
	scm        *pgSCM // the services group's fake service manager
}

// pgSCM is the services group's fake service manager in the rig: 200 installed services, 12 of them on the default
// watch list. It records nothing, so the measured round holds only the group's own work.
type pgSCM struct {
	names  []string
	status map[string]serviceStatus
}

// pgWatchedServices are the 12 watched services of the rig.
var pgWatchedServices = []string{
	"W3SVC", "WAS", "MSSQLSERVER", "SQLSERVERAGENT", "MSSQL$SALES", "SQLAgent$SALES",
	"Redis", "MongoDB", "UnravisBlackbox", "UnravisBlackboxSql", "UnravisKeeper", "Memurai",
}

func newPGSCM() *pgSCM {
	f := &pgSCM{status: map[string]serviceStatus{}}
	for i, n := range pgWatchedServices {
		f.names = append(f.names, n)
		f.status[n] = serviceStatus{State: ServiceRunning, PID: uint32(1000 + i)}
	}
	for i := len(f.names); i < 200; i++ {
		n := fmt.Sprintf("Svc%03d", i)
		f.names = append(f.names, n)
		f.status[n] = serviceStatus{State: ServiceRunning, PID: uint32(2000 + i)}
	}
	return f
}

// change makes one state change before round call: the watched services take turns going down and coming back.
func (f *pgSCM) change(call int) {
	n := pgWatchedServices[call%len(pgWatchedServices)]
	if st := f.status[n]; st.State == ServiceRunning {
		f.status[n] = serviceStatus{State: ServiceStopped, ExitCode: 1067}
	} else {
		f.status[n] = serviceStatus{State: ServiceRunning, PID: st.PID + 1}
	}
}

func (f *pgSCM) Names() ([]string, error) { return f.names, nil }

func (f *pgSCM) Status(name string, _ uint32) (serviceStatus, error) {
	st, ok := f.status[name]
	if !ok {
		return serviceStatus{}, errServiceAbsent
	}
	return st, nil
}

func (f *pgSCM) Close() error { return nil }

// pgIISSites is how many site folders the iisLog fixture has, and pgIISRows the requests it appends to each every round.
const (
	pgIISSites = 8
	pgIISRows  = 200
)

// appendIIS appends pgIISRows requests to each fake site log: a spread of statuses and durations, with a private URL,
// query, address, user and cookie in every row that must never come out.
func (e *pgEnv) appendIIS(t *testing.T) {
	t.Helper()
	var b strings.Builder
	for i := 0; i < pgIISRows; i++ {
		status := []int{200, 200, 200, 200, 302, 404, 500, 503}[i%8]
		fmt.Fprintf(&b, "2026-12-06 01:02:03 /private/path/%d q=secret 203.0.113.9 someuser session=abc %d %d\r\n", i, status, 1+(i*37)%3000)
	}
	for _, path := range e.iisLog {
		appendFile(t, path, []byte(b.String()))
	}
}

// appendErrors writes three error lines dated at now to the fake ERRORLOG.
func (e *pgEnv) appendErrors(t *testing.T, now time.Time) {
	t.Helper()
	stamp := now.UTC().Format("2006-01-02 15:04:05.00")
	var b strings.Builder
	for i := 0; i < 3; i++ {
		e.lines++
		fmt.Fprintf(&b, "%s Logon       Error: %d, Severity: 14, State: %d.\r\n", stamp, 18456+i, 8+i)
	}
	appendFile(t, e.errlog, utf16le(b.String(), false))
}

// newPGEnv builds the composition rig with real factories for every catalogue group.
// The registry is copied and restored, so other tests see the original factories.
func newPGEnv(t *testing.T) *pgEnv {
	t.Helper()
	env := &pgEnv{}

	registryMu.Lock()
	saved := registry
	registry = make(map[string]registration, len(saved))
	for k, v := range saved {
		registry[k] = v
	}
	registryMu.Unlock()
	t.Cleanup(func() {
		registryMu.Lock()
		registry = saved
		registryMu.Unlock()
	})

	// redis: the group's own dial seam hands out an in-memory conn.
	oldDial := redisDial
	redisDial = func(_ int, timeout time.Duration) (*bbredis.Client, error) {
		return bbredis.NewClient(newPGRedisConn(), timeout), nil
	}
	t.Cleanup(func() { redisDial = oldDial })

	// httpErr: the production group over a temporary folder; the measurement appends rows before each round.
	httpErrDir := t.TempDir()
	oldErrFolder := httpErrFolder
	httpErrFolder = func() string { return httpErrDir }
	t.Cleanup(func() { httpErrFolder = oldErrFolder })
	head := "#Fields: date time c-ip c-port s-ip s-port cs-version cs-method cs-uri sc-status s-siteid s-reason s-queuename\n"
	if err := os.WriteFile(filepath.Join(httpErrDir, "httperr1.log"), []byte(head), 0o600); err != nil {
		t.Fatal(err)
	}
	env.httpErrLog = filepath.Join(httpErrDir, "httperr1.log")

	// redisLog and mongoLog: the production groups over temporary files; the measurement appends lines before each round.
	dbDir := t.TempDir()
	env.redisLog, env.mongoLog = filepath.Join(dbDir, "redis.log"), filepath.Join(dbDir, "mongod.log")
	for _, p := range []string{env.redisLog, env.mongoLog} {
		if err := os.WriteFile(p, []byte("\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env.saltLog = filepath.Join(dbDir, "minion")
	if err := os.WriteFile(env.saltLog, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldSaltLogs := saltLogPaths
	saltLogPaths = func() []string { return []string{env.saltLog} }
	t.Cleanup(func() { saltLogPaths = oldSaltLogs })
	oldRedisLogs, oldMongoLogs := redisLogPaths, mongoLogPaths
	redisLogPaths = func() []string { return []string{env.redisLog} }
	mongoLogPaths = func() []string { return []string{env.mongoLog} }
	t.Cleanup(func() { redisLogPaths, mongoLogPaths = oldRedisLogs, oldMongoLogs })

	// services: the production group over an in-memory service manager (pgSCM).
	env.scm = newPGSCM()
	oldSCM := openServiceManager
	openServiceManager = func(uint32) (serviceManager, error) { return env.scm, nil }
	t.Cleanup(func() { openServiceManager = oldSCM })

	// mongo: the production group over a fake session that answers with the M3 fixtures (2000 connections, 40 members).
	pgMongoSeams(t)
	mongoFolder := filepath.Join(t.TempDir(), "UnravisBlackbox")
	// mongoOps: the production group over the same fake (20 operations, a profile count in one of two databases),
	// borrowing the session through the folder's holder as it does in the recorder.
	RegisterGroup("mongoOps", true, func(d GroupDeps) (Group, error) {
		d.Config.Folder = mongoFolder
		d.Config.Mongo = &MongoSettings{Profile: MongoProfileEverything}
		return newMongoOpsGroup(d)
	})
	RegisterGroup("mongo", true, func(d GroupDeps) (Group, error) {
		d.Config.Folder = mongoFolder
		dir := MongoDataDir(d.Config.Folder)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		cred := bbmongo.Credential{User: "pg-user", Password: "pg-pass", Host: "127.0.0.1", Port: 27017}
		if err := bbmongo.SaveCredential(dir, cred, xorSealer{}); err != nil {
			return nil, err
		}
		g, err := newMongoGroup(d)
		if err != nil {
			return nil, err
		}
		// Connect now, so mongoOps finds the session and the core group has seen hello (a replica set).
		if state := g.(*mongoGroup).connect(); state != MongoOK {
			return nil, errors.New("pg: the fake Mongo did not connect: " + state)
		}
		return g, nil
	})

	// facts: the production group over a fake read (the real one needs Windows).
	RegisterGroup("facts", true, func(GroupDeps) (Group, error) {
		return &factsGroup{read: pgFactsRead}, nil
	})

	// paths: the production factory, with the owner's most extra paths and a fake stat.
	RegisterGroup("paths", true, func(d GroupDeps) (Group, error) {
		extra := make([]string, 0, maxExtraPaths)
		for i := 0; i < maxExtraPaths; i++ {
			extra = append(extra, filepath.Join(os.TempDir(), "bbpergroup", fmt.Sprintf("extra%02d.log", i)))
		}
		d.Config.Paths = &PathSettings{Extra: extra}
		g, err := newPathsGroup(d)
		if err != nil {
			return nil, err
		}
		if got := len(g.(*pathsGroup).list); got < len(FixedPaths())+maxExtraPaths {
			return nil, fmt.Errorf("paths fixture: the group kept %d paths, want the fixed list plus %d extra", got, maxExtraPaths)
		}
		// The link walk (SWP-1126-3) runs in the same rig: a fake Lstat that reports every element as a plain folder,
		// so the walk's full cost (all elements of every path) is measured with no real file system.
		g.(*pathsGroup).lstat = func(p string) (os.FileInfo, error) {
			return pgFileInfo{name: filepath.Base(p), dir: true}, nil
		}
		n := 0
		g.(*pathsGroup).stat = func(p string) (os.FileInfo, error) {
			n++
			switch n % 3 {
			case 0:
				return pgFileInfo{name: filepath.Base(p), dir: true}, nil
			case 1:
				return pgFileInfo{name: filepath.Base(p), size: 1 << 20}, nil
			}
			return nil, fs.ErrNotExist
		}
		return g, nil
	})

	// extraCounters: the production factory over its own fake counter source.
	extraSrc := newCompCounterSource(func() time.Time { return time.Unix(0, 0) })
	for i, p := range pgExtraPaths() {
		if strings.HasSuffix(p, "/sec") {
			extraSrc.addRate(p, 100, 0)
		} else {
			extraSrc.add(p, float64(i))
		}
	}
	RegisterGroup("extraCounters", true, func(d GroupDeps) (Group, error) {
		d.Config.Counters = &CounterSettings{Extra: pgExtraPaths()}
		d.Source = extraSrc
		return newExtraCountersGroup(d)
	})

	// sqlLog: the production group over a temp ERRORLOG.
	env.errlog = filepath.Join(logTempDir(t), "ERRORLOG")
	writeFile(t, env.errlog, utf16le(logBanner, true))
	RegisterGroup("sqlLog", true, func(GroupDeps) (Group, error) {
		return newTestLogGroup(env.errlog, true, false), nil
	})

	// iisLog: the production group over temp W3SVC folders, with the folder list given by a fake (no IIS settings are read).
	iisRoot := logTempDir(t)
	var iisSites []IISLogSiteDir
	for i := 1; i <= pgIISSites; i++ {
		dir := filepath.Join(iisRoot, fmt.Sprintf("W3SVC%d", i))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "u_ex261206.log")
		writeFile(t, path, []byte("#Software: Microsoft Internet Information Services 10.0\r\n#Fields: date time cs-uri-stem cs-uri-query c-ip cs-username cs(Cookie) sc-status time-taken\r\n"))
		env.iisLog = append(env.iisLog, path)
		iisSites = append(iisSites, IISLogSiteDir{ID: fmt.Sprint(i), Name: fmt.Sprintf("Site %d", i), Dir: dir})
	}
	RegisterGroup("iisLog", true, func(d GroupDeps) (Group, error) {
		d.IISLogSites = func() IISLogDiscovery { return IISLogDiscovery{Sites: iisSites} }
		return newIISLogGroup(d)
	})

	env.rig = newCompRig(t, compOpts{})
	return env
}

// groups returns the production groups the rig built, by name.
func (e *pgEnv) groups(t *testing.T) map[string]Group {
	t.Helper()
	gc, ok := e.rig.gate.inner.(*groupCollector)
	if !ok {
		t.Fatalf("rig collector is %T, want *groupCollector", e.rig.gate.inner)
	}
	out := map[string]Group{}
	for _, g := range gc.groups {
		out[g.Name()] = g
	}
	return out
}

// stepOf is how far apart the rounds of g are: the sample interval, or the group's
// own period when the catalogue made it an everyGroup (so each measured round is a
// round in which it runs).
func stepOf(g Group) time.Duration {
	if tg, ok := g.(*trackedGroup); ok {
		g = tg.inner
	}
	if eg, ok := g.(*everyGroup); ok {
		return eg.every
	}
	return pgStep
}

// pgResult is what one group did over the measured rounds.
type pgResult struct {
	bytes, allocs uint64 // per round (integer average)
	produced      int    // rounds that returned a payload
	quiet         int    // rounds that answered "not applicable" (held back)
}

// measureGroup collects g for pgWarmup + pgRounds rounds and returns the average
// allocated bytes and objects per measured round. Only the Collect call (and the
// ack the recorder makes after a write) is counted. pre runs before each call,
// outside the count, to move a fixture on.
func measureGroup(t *testing.T, g Group, clk *compClock, pre func(call int, now time.Time)) pgResult {
	t.Helper()
	step := stepOf(g)
	var now time.Time
	call := 0
	one := func() (any, error) {
		clk.advance(step)
		now = clk.now()
		if pre != nil {
			pre(call, now)
		}
		call++
		return g.Collect(now, pgStep.Seconds())
	}
	for i := 0; i < pgWarmup; i++ {
		if _, err := one(); err != nil && !errors.Is(err, errNotApplicable) {
			t.Fatalf("%s warm-up: %v", g.Name(), err)
		}
	}
	runtime.GC()
	var res pgResult
	var a, b runtime.MemStats
	for i := 0; i < pgRounds; i++ {
		clk.advance(step)
		now = clk.now()
		if pre != nil {
			pre(call, now)
		}
		call++
		runtime.ReadMemStats(&a)
		v, err := g.Collect(now, pgStep.Seconds())
		switch x := v.(type) {
		case *EventsGroup:
			x.Ack()
		case *SQLLogGroup:
			x.Ack()
		}
		runtime.ReadMemStats(&b)
		res.bytes += b.TotalAlloc - a.TotalAlloc
		res.allocs += b.Mallocs - a.Mallocs
		switch {
		case errors.Is(err, errNotApplicable):
			res.quiet++
		case err != nil:
			t.Fatalf("%s round %d: %v", g.Name(), i, err)
		case v != nil:
			res.produced++
		}
	}
	res.bytes /= pgRounds
	res.allocs /= pgRounds
	return res
}

// --- the tests --------------------------------------------------------------

// TestPerGroupTableCoversCatalogue is the forced-edit gate: a catalogue group with
// no budget row (and no stated reason it cannot be measured) fails here, as does a
// row or a reason for a group that is not in the catalogue.
func TestPerGroupTableCoversCatalogue(t *testing.T) {
	inCat := map[string]bool{}
	for _, name := range catalogueGroups() {
		inCat[name] = true
		_, budgeted := pgBudgets[name]
		why, unmeasured := pgUnmeasured[name]
		switch {
		case !budgeted && !unmeasured:
			t.Errorf("catalogue group %q has no row in pgBudgets and is not in pgUnmeasured: add its per-group footprint budget (and a row in docs/blackbox/LOAD-NOT-DURATION.md)", name)
		case budgeted && unmeasured:
			t.Errorf("group %q is in both pgBudgets and pgUnmeasured", name)
		case unmeasured && strings.TrimSpace(why) == "":
			t.Errorf("group %q is unmeasured but gives no reason", name)
		}
	}
	for name := range pgBudgets {
		if !inCat[name] {
			t.Errorf("pgBudgets has a row for %q, which is not a catalogue group", name)
		}
	}
	for name := range pgUnmeasured {
		if !inCat[name] {
			t.Errorf("pgUnmeasured names %q, which is not a catalogue group", name)
		}
	}
	// Every registered group is a catalogue group, so the catalogue gate above is complete.
	for _, name := range registeredNames() {
		if !inCat[name] {
			t.Errorf("registered group %q has no collector catalogue entry", name)
		}
	}
	for name, b := range pgBudgets {
		if b.maxBytesPerRound == 0 || b.maxAllocsPerRound == 0 {
			t.Errorf("%s: a budget needs both a byte and an allocation limit", name)
		}
		if b.core != coreTier(name) {
			t.Errorf("%s: core = %v in the table, but coreTier says %v", name, b.core, coreTier(name))
		}
		if (b.cadence > 0) != (b.cadenceKind != cadenceSample) {
			t.Errorf("%s: cadence %v and cadenceKind %q disagree", name, b.cadence, b.cadenceKind)
		}
		if b.cadence == 0 && b.marker != markerNone {
			t.Errorf("%s: a marker is declared for a group that runs every sample", name)
		}
		if b.core && b.cadence > 0 {
			t.Errorf("%s: a core group must run every sample", name)
		}
	}
}

// TestPerGroupFootprintBudget measures every group on its own and holds it to its row.
func TestPerGroupFootprintBudget(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation budgets are not measured under the race detector (it changes sizes and counts); the normal run enforces them")
	}
	env := newPGEnv(t)
	groups := env.groups(t)

	for _, name := range catalogueGroups() {
		if _, skip := pgUnmeasured[name]; skip {
			continue
		}
		row, ok := pgBudgets[name]
		if !ok {
			continue // TestPerGroupTableCoversCatalogue reports it
		}
		g, built := groups[name]
		if !built {
			t.Errorf("%s: the rig did not build the group (a switched-off or missing factory); measure it through a fake or list it in pgUnmeasured", name)
			continue
		}
		var pre func(int, time.Time)
		switch name {
		case "redisLog":
			pre = func(int, time.Time) {
				env.appendDBLog(t, env.redisLog, "1:M 23 Dec 2026 10:00:00.000 # Background saving error")
			}
		case "saltLog":
			pre = func(int, time.Time) {
				env.appendDBLog(t, env.saltLog, "2026-12-27 10:00:00,123 [salt.minion      :1234][ERROR   ][5678] SaltReqTimeoutError")
			}
		case "mongoLog":
			pre = func(int, time.Time) { env.appendDBLog(t, env.mongoLog, `{"s":"I","c":"COMMAND","msg":"Slow query"}`) }
		case "httpErr":
			pre = func(int, time.Time) { env.appendHTTPErr(t) }
		case "sqlLog":
			// One poll a minute: put three new lines in the file just before each poll.
			pre = func(call int, now time.Time) {
				if call%4 == 0 {
					env.appendErrors(t, now)
				}
			}
		case "iisLog":
			// New requests in every site's log before every round.
			pre = func(int, time.Time) { env.appendIIS(t) }
		case "services":
			// One state change before every round.
			pre = func(call int, _ time.Time) { env.scm.change(call) }
		}
		res := measureGroup(t, g, env.rig.clk, pre)
		t.Logf("%-13s %7d bytes/round %5d allocs/round (limit %7d / %5d); produced %d, quiet %d of %d",
			name, res.bytes, res.allocs, row.maxBytesPerRound, row.maxAllocsPerRound, res.produced, res.quiet, pgRounds)

		if res.bytes > row.maxBytesPerRound {
			t.Errorf("%s: %d bytes/round exceeds its budget %d", name, res.bytes, row.maxBytesPerRound)
		}
		if res.allocs > row.maxAllocsPerRound {
			t.Errorf("%s: %d allocs/round exceeds its budget %d", name, res.allocs, row.maxAllocsPerRound)
		}
		// The figure only means something if the group did its work.
		if res.produced == 0 {
			t.Errorf("%s: produced no reading in %d rounds, so the measurement proves nothing", name, pgRounds)
		}
		// A group held back on some rounds must say so in its row.
		if res.quiet > 0 && row.cadence == 0 {
			t.Errorf("%s: held back on %d of %d rounds but its row declares a cadence of every sample", name, res.quiet, pgRounds)
		}
	}
}

func TestEventsBurstFootprintBudget(t *testing.T) {
	const (
		attemptCap = 256
		batchCap   = 64
		stateCap   = 64 << 10
		encodedCap = 32 << 10
	)
	now := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.FixedZone("fixture", 23*3600+59*60))
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	for i := range 2 * attemptCap {
		// Distinct, wide row keys and a full-width timestamp force one
		// encoded row per readable record.
		id := uint64(i + 1)
		eventID := ^uint32(0) - uint32(i)
		sys.records = append(sys.records, ev(1, id, eventID, 255, now))
		app.records = append(app.records, ev(2, id, eventID, 255, now))
	}
	g, subs := subsGroup(sys, app)
	// First, let Application use nearly all the share so the test also
	// accounts for buffers retained after the channel shares change.
	allSystem := sys.records
	sys.records = sys.records[:1]
	for round, want := range [][2]int{{1, 255}, {128, 128}, {128, 128}} {
		before := [2]int{sys.pos, app.pos}
		sys.maxPull, app.maxPull = 0, 0
		v, err := g.Collect(now, 15)
		if err != nil || v == nil {
			t.Fatalf("round %d: Collect = (%v, %v)", round, v, err)
		}
		eg := v.(*EventsGroup)
		if got := [2]int{sys.pos - before[0], app.pos - before[1]}; got != want || got[0]+got[1] != attemptCap {
			t.Fatalf("round %d: attempted %v, want %v (%d total)", round, got, want, attemptCap)
		}
		if sys.maxPull != batchCap || app.maxPull != batchCap {
			t.Fatalf("round %d: largest pulls System=%d Application=%d, want %d", round, sys.maxPull, app.maxPull, batchCap)
		}
		wantUnreadable := [3]uint32{0, 2, 0}[round]
		if !eg.Truncated || eg.Unreadable != wantUnreadable || len(eg.Events)+int(eg.Unreadable) != attemptCap {
			t.Fatalf("round %d: truncated=%t rows=%d unreadable=%d, want %d unreadable", round, eg.Truncated, len(eg.Events), eg.Unreadable, wantUnreadable)
		}
		// Include capacities (even empty space held after ack), both
		// cursor identities, and the worker-owned structs. The fake's
		// input log is outside the reader, like the native event queue.
		retained := unsafe.Sizeof(*g) + unsafe.Sizeof(*subs) + unsafe.Sizeof(*eg) +
			2*unsafe.Sizeof(eventCursors{}) + uintptr(cap(eg.Events))*unsafe.Sizeof(EventEntry{})
		for _, st := range subs.ch {
			retained += uintptr(cap(st.buf)) * unsafe.Sizeof(eventFetch{})
		}
		if retained > stateCap {
			t.Fatalf("round %d retained %d bytes, limit %d", round, retained, stateCap)
		}
		b, err := json.Marshal(eg)
		if err != nil || len(b) > encodedCap {
			t.Fatalf("round %d encoded %d bytes, limit %d: %v", round, len(b), encodedCap, err)
		}
		t.Logf("round %d: %d retained bytes, %d encoded bytes", round, retained, len(b))
		eg.Ack()
		sys.records = allSystem
		sys.unreadable = map[uint64]bool{2: true}
		app.unreadable = map[uint64]bool{256: true}
	}
}

// pgSamples reads every sample written so far, oldest first, across the hourly files.
func pgSamples(t *testing.T, r *compRig) []Sample {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(r.store.Dir(), "bb-*.ndjson"))
	if err != nil || len(names) == 0 {
		t.Fatalf("no recording files in %s (%v)", r.store.Dir(), err)
	}
	sort.Strings(names)
	var out []Sample
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(r.store.Dir(), filepath.Base(name)))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var s Sample
			if err := json.Unmarshal([]byte(line), &s); err != nil {
				t.Fatalf("sample line: %v", err)
			}
			out = append(out, s)
		}
	}
	return out
}

// TestPerGroupCadenceDeclaredAndVisible checks every group that is held back by a
// slower cadence: the cadence is in the table and matches what the catalogue and the
// group say, and what the held-back rounds leave in the recorder's own record is
// exactly what the row declares. Today that is nothing for all three (see the
// docs): the cadence is visible only in "config show".
func TestPerGroupCadenceDeclaredAndVisible(t *testing.T) {
	env := newPGEnv(t)
	r := env.rig
	cfg := r.cfg
	base := time.Duration(cfg.IntervalSeconds) * time.Second

	// 1. Declared cadence agrees with the catalogue (both ways) and with the group.
	groups := env.groups(t)
	for _, name := range catalogueGroups() {
		row, ok := pgBudgets[name]
		if !ok {
			continue
		}
		info, _ := CollectorOfGroup(name)
		every := cfg.CollectorEvery(info.ID)
		g := groups[name]
		inner := g
		if tg, ok := g.(*trackedGroup); ok {
			inner = tg.inner
		}
		eg, wrapped := inner.(*everyGroup)
		switch row.cadenceKind {
		case cadenceCatalogue:
			if every != row.cadence {
				t.Errorf("%s: the table says %v, the catalogue gives %v", name, row.cadence, every)
			}
			if !wrapped || eg.every != row.cadence {
				t.Errorf("%s: BuildGroups did not hold it to %v (everyGroup = %v)", name, row.cadence, wrapped)
			}
			// The same cadence is what "config show" prints for the collector.
			shown := false
			for _, st := range cfg.CollectorStates() {
				if st.ID == info.ID {
					shown = true
					if time.Duration(st.EverySec)*time.Second != row.cadence {
						t.Errorf("%s: config show says every %d s, the table says %v", name, st.EverySec, row.cadence)
					}
				}
			}
			if !shown {
				t.Errorf("%s: not listed by config show", name)
			}
		case cadenceInternal:
			if wrapped {
				t.Errorf("%s: declared internal but wrapped by an everyGroup", name)
			}
			if every > base {
				t.Errorf("%s: the catalogue slows it to %v but the row says it polls itself", name, every)
			}
		default:
			if every > base || wrapped {
				t.Errorf("%s: the catalogue holds it back (every %v) but its row says every sample", name, every)
			}
		}
	}
	if sqlLogPollEvery != pgBudgets["sqlLog"].cadence {
		t.Errorf("sqlLog polls every %v but the table says %v", sqlLogPollEvery, pgBudgets["sqlLog"].cadence)
	}

	// 2. Run the real recorder for 16 simulated minutes and see what a held-back round
	// leaves behind, group by group.
	for i := 0; i < 64; i++ {
		if i%4 == 0 {
			env.appendErrors(t, r.clk.now().Add(pgStep))
		}
		r.tick()
	}
	samples := pgSamples(t, r)
	if len(samples) != 64 {
		t.Fatalf("recorder wrote %d samples, want 64", len(samples))
	}
	events := eventsOfKinds(r.store.Manifest(), EventThrottled)
	for _, name := range catalogueGroups() {
		row, ok := pgBudgets[name]
		if !ok || row.cadence == 0 {
			continue
		}
		observed := markerNone
		for _, e := range events {
			if strings.HasSuffix(e.Detail, ":"+name) {
				observed = markerThrottled
			}
		}
		if observed == markerNone {
			for _, s := range samples[1:] { // the first sample may be a warm-up
				if missingHas(s, name) || missingHas(s, name+": busy") {
					observed = markerMissing
				}
			}
		}
		if observed != row.marker {
			t.Errorf("%s: held-back rounds leave marker %q, the row declares %q (update the row and the docs)", name, observed, row.marker)
		}
		// How often it actually landed in a sample over the 16 minutes.
		landed := 0
		for _, s := range samples {
			switch name {
			case "facts":
				if s.Facts != nil {
					landed++
				}
			case "paths":
				if s.Paths != nil {
					landed++
				}
			case "sqlLog":
				if s.SQLLog != nil {
					landed++
				}
			}
		}
		maxLanded := 1 + int((64*pgStep)/row.cadence)
		minLanded := 1
		if name == "sqlLog" {
			minLanded = 2 // polled more than once: a group that polls once and stops must fail
		}
		if landed < minLanded || landed > maxLanded {
			t.Errorf("%s: landed in %d of 64 samples, want %d to %d for a cadence of %v", name, landed, minLanded, maxLanded, row.cadence)
		}
		t.Logf("%s: cadence %v, in %d of 64 samples, marker when held back: %q", name, row.cadence, landed, observed)
	}
}

var pgSpecRowRe = regexp.MustCompile("^\\| `([A-Za-z0-9]+)` \\|")

// TestPerGroupCoreTierNeverThinned ties the table to docs/blackbox/bl813/SPEC.md and
// shows that, in a calm run, every group the spec names core produces its reading on
// every round and no throttled marker is written.
func TestPerGroupCoreTierNeverThinned(t *testing.T) {
	// The spec's core table is the single list: the table, coreTier and the spec agree.
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "blackbox", "bl813", "SPEC.md"))
	if err != nil {
		t.Fatal(err)
	}
	specCore := map[string]bool{}
	inCore := false
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "## Core tier"):
			inCore = true
		case strings.HasPrefix(line, "## "):
			inCore = false
		case inCore:
			if m := pgSpecRowRe.FindStringSubmatch(line); m != nil {
				specCore[m[1]] = true
			}
		}
	}
	if len(specCore) == 0 {
		t.Fatal("found no core groups in the Core tier table of docs/blackbox/bl813/SPEC.md")
	}
	for name := range specCore {
		if !coreTier(name) {
			t.Errorf("the spec names %q core but coreTier says it is not", name)
		}
		if row, ok := pgBudgets[name]; ok && !row.core {
			t.Errorf("the spec names %q core but its budget row says it is not", name)
		}
	}
	for name, row := range pgBudgets {
		if row.core && !specCore[name] {
			t.Errorf("%q is core in the budget table but not in the spec's Core tier table", name)
		}
	}
	if !specCore[hostGroup] {
		t.Errorf("the spec's core table does not list %q", hostGroup)
	}

	// A calm run through the real recorder.
	env := newPGEnv(t)
	r := env.rig
	const rounds = 48
	for i := 0; i < rounds; i++ {
		r.tick()
	}
	samples := pgSamples(t, r)
	if len(samples) != rounds {
		t.Fatalf("recorder wrote %d samples, want %d", len(samples), rounds)
	}
	const settle = 3 // rate counters need two reads before they report
	for i, s := range samples {
		if i < settle {
			continue
		}
		have := map[string]bool{
			hostGroup:     s.CPU != nil && s.MemAvail != nil,
			"diskCpu":     s.DiskCPU != nil,
			"memPressure": s.MemPressure != nil,
			"iis":         s.IIS != nil,
			"redis":       s.Redis != nil && s.Redis.State == RedisOK,
			"mongo":       s.Mongo != nil && s.Mongo.State == MongoOK && s.Mongo.Status != nil,
			"sqlHost":     s.SQLHost != nil,
		}
		for name := range specCore {
			present, known := have[name]
			if !known {
				t.Fatalf("test does not know how to see core group %q in a sample: extend it", name)
			}
			if !present || missingHas(s, name) {
				t.Errorf("sample %d: core group %q was thinned or missing (missing = %v)", i+1, name, s.Missing)
			}
		}
	}
	if marks := eventsOfKinds(r.store.Manifest(), EventThrottled); len(marks) != 0 {
		t.Errorf("throttled markers in a calm run: %v", marks)
	}
}

// appendDBLog writes 500 new lines to a fake database log.
func (e *pgEnv) appendDBLog(t *testing.T, path, line string) {
	t.Helper()
	appendLines(t, path, strings.Repeat(line+"\n", 499)+line)
}
