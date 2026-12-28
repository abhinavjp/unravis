package bbmongo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const marker = "PLANTED-MARKER-ZX81"

// Caps on what one round stores and on what parsing one reply may allocate.
const (
	maxStatusStored = 1536
	maxReplStored   = 3072
	maxOpsStored    = 4096
	maxParseAllocs  = 40  // measured 19
	maxReplAllocs   = 170 // measured 81
)

func mustRaw(t testing.TB, v any) bson.Raw {
	t.Helper()
	b, err := bson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return bson.Raw(b)
}

func fixture(t testing.TB, name string) bson.Raw {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // a fixed testdata name
	if err != nil {
		t.Fatal(err)
	}
	var d bson.D
	if err := bson.UnmarshalExtJSON(text, false, &d); err != nil {
		t.Fatal(err)
	}
	return mustRaw(t, d)
}

func js(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func want(t *testing.T, name string, got *float64, w float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: absent, want %v", name, w)
	}
	if d := *got - w; d > 1e-6 || d < -1e-6 {
		t.Fatalf("%s = %v, want %v", name, *got, w)
	}
}

func absent(t *testing.T, name string, got *float64) {
	t.Helper()
	if got != nil {
		t.Fatalf("%s = %v, want absent", name, *got)
	}
}

func TestParseStatusFixture(t *testing.T) {
	st, c, cur := ParseStatus(fixture(t, "serverstatus_big.json"), nil, 0)
	want(t, "uptimeSec", st.UptimeSec, 86400)
	want(t, "connCurrent", st.ConnCurrent, 2000)
	want(t, "connAvailable", st.ConnAvailable, 48000)
	want(t, "memResidentBytes", st.MemResidentBytes, 7168*1048576)
	want(t, "memVirtualBytes", st.MemVirtualBytes, 15360*1048576)
	want(t, "queueReaders", st.QueueReaders, 2)
	want(t, "queueWriters", st.QueueWriters, 3)
	want(t, "activeReaders", st.ActiveReaders, 4)
	want(t, "activeWriters", st.ActiveWriters, 5)
	want(t, "asserts", st.Asserts, 43)
	want(t, "cacheBytes", c.CacheBytes, 6442450944)
	want(t, "cacheDirtyBytes", c.CacheDirtyBytes, 322122547)
	want(t, "cacheMaxBytes", c.CacheMaxBytes, 8589934592)
	want(t, "cacheUsedPct", c.CacheUsedPct, 75)
	want(t, "cacheDirtyPct", c.CacheDirtyPct, 322122547.0/8589934592*100)
	want(t, "ticketsReadOut", c.TicketsReadOut, 3)
	want(t, "ticketsReadAvail", c.TicketsReadAvail, 125)
	want(t, "ticketsWriteOut", c.TicketsWriteOut, 1)
	want(t, "ticketsWriteAvail", c.TicketsWriteAvail, 127)
	// No earlier round: no rates, never 0.
	absent(t, "queryPerSec", st.QueryPerSec)
	absent(t, "netInBytesPerSec", st.NetInBytesPerSec)
	absent(t, "pageFaultsPerSec", st.PageFaultsPerSec)
	if cur.Uptime != 86400 {
		t.Fatalf("counters uptime = %v", cur.Uptime)
	}
}

func statusDoc(uptime, query, bytesIn, faults int64) bson.D {
	return bson.D{
		{Key: "uptime", Value: float64(uptime)},
		{Key: "opcounters", Value: bson.D{{Key: "query", Value: query}, {Key: "command", Value: query * 2}}},
		{Key: "network", Value: bson.D{{Key: "bytesIn", Value: bytesIn}, {Key: "bytesOut", Value: bytesIn / 2}}},
		{Key: "extra_info", Value: bson.D{{Key: "page_faults", Value: int32(faults)}}}, //nolint:gosec // a small test value
	}
}

func TestStatusRates(t *testing.T) {
	_, _, c1 := ParseStatus(mustRaw(t, statusDoc(100, 1000, 10000, 10)), nil, 0)
	st, _, c2 := ParseStatus(mustRaw(t, statusDoc(115, 1300, 25000, 40)), &c1, 15)
	want(t, "queryPerSec", st.QueryPerSec, 20)
	want(t, "commandPerSec", st.CommandPerSec, 40)
	want(t, "netInBytesPerSec", st.NetInBytesPerSec, 1000)
	want(t, "netOutBytesPerSec", st.NetOutBytesPerSec, 500)
	want(t, "pageFaultsPerSec", st.PageFaultsPerSec, 2)
	absent(t, "insertPerSec", st.InsertPerSec) // the reply has no insert counter

	// A restart: uptime goes down and the counters start again. One round without rates, then rates resume.
	st, _, c3 := ParseStatus(mustRaw(t, statusDoc(5, 20, 300, 1)), &c2, 15)
	absent(t, "queryPerSec after restart", st.QueryPerSec)
	absent(t, "netInBytesPerSec after restart", st.NetInBytesPerSec)
	st, _, _ = ParseStatus(mustRaw(t, statusDoc(20, 170, 300, 1)), &c3, 15)
	want(t, "queryPerSec after the round", st.QueryPerSec, 10)
}

func TestStatusCounterGoingDownAndNoTime(t *testing.T) {
	_, _, c1 := ParseStatus(mustRaw(t, statusDoc(100, 1000, 10000, 10)), nil, 0)
	// Same uptime, one counter down (a reset by the server): that rate is absent, the others stay.
	st, _, _ := ParseStatus(mustRaw(t, statusDoc(115, 900, 25000, 40)), &c1, 15)
	absent(t, "queryPerSec", st.QueryPerSec)
	want(t, "netInBytesPerSec", st.NetInBytesPerSec, 1000)
	st, _, _ = ParseStatus(mustRaw(t, statusDoc(115, 1300, 25000, 40)), &c1, 0)
	absent(t, "queryPerSec with dt 0", st.QueryPerSec)
}

func TestMissingSectionsGiveAbsentFields(t *testing.T) {
	st, c, _ := ParseStatus(mustRaw(t, bson.D{{Key: "uptime", Value: int32(7)}}), nil, 0)
	want(t, "uptimeSec", st.UptimeSec, 7)
	if got := js(t, c); got != "{}" {
		t.Fatalf("no wiredTiger: cache = %s, want {}", got)
	}
	for _, k := range []string{"connCurrent", "memResidentBytes", "queueReaders", "asserts", "PerSec"} {
		if strings.Contains(js(t, st), k) {
			t.Fatalf("status has %s although the reply had no such section: %s", k, js(t, st))
		}
	}
	// Not in a replica set: the server answers ok 0 with another code.
	notRepl := mustRaw(t, bson.D{{Key: "ok", Value: 0.0}, {Key: "code", Value: int32(76)}, {Key: "codeName", Value: "NoReplicationEnabled"}})
	if r := ParseRepl(notRepl); r.NoAccess || js(t, r) != "{}" {
		t.Fatalf("single node: repl = %s", js(t, r))
	}
	if r := ParseRepl(mustRaw(t, bson.D{{Key: "ok", Value: 1.0}})); js(t, r) != "{}" {
		t.Fatalf("no members: repl = %s", js(t, r))
	}
	if p := ParseProfile(mustRaw(t, bson.D{})); js(t, p) != "{}" {
		t.Fatalf("empty profile reply = %s", js(t, p))
	}
	if ops := ParseOps(mustRaw(t, bson.D{})); len(ops) != 0 {
		t.Fatalf("no inprog gave %d ops", len(ops))
	}
}

func TestNoAccess(t *testing.T) {
	denied := mustRaw(t, bson.D{{Key: "ok", Value: 0.0}, {Key: "errmsg", Value: "not authorized on admin to execute command"}, {Key: "code", Value: int32(13)}, {Key: "codeName", Value: "Unauthorized"}})
	st, c, _ := ParseStatus(denied, nil, 0)
	if !st.NoAccess || !c.NoAccess || st.UptimeSec != nil {
		t.Fatalf("status: %s %s", js(t, st), js(t, c))
	}
	if r := ParseRepl(denied); !r.NoAccess || len(r.Members) != 0 {
		t.Fatalf("repl: %s", js(t, r))
	}
	if p := ParseProfile(denied); !p.NoAccess || p.Count != nil {
		t.Fatalf("profile: %s", js(t, p))
	}
	// The error text of the server is never copied into the answer.
	if strings.Contains(js(t, st)+js(t, ParseRepl(denied)), "authorized") {
		t.Fatal("server text copied")
	}
}

func TestBigStatusStaysUnderCaps(t *testing.T) {
	d := bson.D{}
	if err := bson.Unmarshal(fixture(t, "serverstatus_big.json"), &d); err != nil {
		t.Fatal(err)
	}
	pad := bson.D{}
	for i := 0; i < 1500; i++ {
		pad = append(pad, bson.E{Key: "stat counter number " + strconv.Itoa(i), Value: int64(i) * 12345})
	}
	d = append(d, bson.E{Key: "tcmalloc", Value: pad}, bson.E{Key: "metrics", Value: pad})
	raw := mustRaw(t, d)
	if len(raw) < 50000 {
		t.Fatalf("fixture is only %d bytes", len(raw))
	}
	st, c, _ := ParseStatus(raw, nil, 0)
	if n := len(js(t, st)) + len(js(t, c)); n > maxStatusStored {
		t.Fatalf("stored %d bytes, cap %d", n, maxStatusStored)
	}
	allocs := testing.AllocsPerRun(20, func() { ParseStatus(raw, nil, 0) })
	t.Logf("ParseStatus: %v allocations (cap %d)", allocs, maxParseAllocs)
	if !raceEnabled && allocs > maxParseAllocs {
		t.Fatalf("%v allocations, cap %d", allocs, maxParseAllocs)
	}
}

func TestRepl40Members(t *testing.T) {
	raw := fixture(t, "replset_40.json")
	r := ParseRepl(raw)
	if len(r.Members) != MaxMembers {
		t.Fatalf("%d members stored, want %d", len(r.Members), MaxMembers)
	}
	want(t, "myState", r.MyState, 1)
	want(t, "electionCount", r.ElectionCount, 3)
	m := r.Members
	if m[0].Name != "mongo-0.fixture.internal:27017" {
		t.Fatalf("first member %q", m[0].Name)
	}
	want(t, "primary lag", m[0].LagSec, 0)
	want(t, "member 2 lag", m[2].LagSec, 3)
	want(t, "member 2 state", m[2].State, 2)
	want(t, "member 2 ping", m[2].PingMs, 2)
	if n := len(js(t, r)); n > maxReplStored {
		t.Fatalf("stored %d bytes, cap %d", n, maxReplStored)
	}
	allocs := testing.AllocsPerRun(20, func() { ParseRepl(raw) })
	t.Logf("ParseRepl: %v allocations (cap %d)", allocs, maxReplAllocs)
	if !raceEnabled && allocs > maxReplAllocs {
		t.Fatalf("%v allocations, cap %d", allocs, maxReplAllocs)
	}
}

func TestReplNoPrimaryHasNoLag(t *testing.T) {
	raw := mustRaw(t, bson.D{{Key: "ok", Value: 1.0}, {Key: "members", Value: bson.A{
		bson.D{{Key: "name", Value: "a:1"}, {Key: "state", Value: int32(2)}, {Key: "optimeDate", Value: bson.NewDateTimeFromTime(timeAt(5))}},
		bson.D{{Key: "name", Value: "b:1"}, {Key: "state", Value: int32(55)}},
	}}})
	r := ParseRepl(raw)
	if len(r.Members) != 2 || r.Members[0].LagSec != nil || r.Members[1].LagSec != nil {
		t.Fatalf("repl = %s", js(t, r))
	}
	want(t, "unknown state", r.Members[1].State, stateUnknown)
}

func plantedOp(i int, secs int64) bson.D {
	return bson.D{
		{Key: "opid", Value: int32(i)}, {Key: "op", Value: "query"}, {Key: "ns", Value: "shop.orders"}, //nolint:gosec // a small test loop index
		{Key: "secs_running", Value: secs}, {Key: "waitingForLock", Value: true}, {Key: "numYields", Value: int32(7)},
		{Key: "planSummary", Value: "IXSCAN { customer: 1 }"},
		{Key: "client", Value: "10.9.8.7:5555"}, {Key: "appName", Value: marker}, {Key: "msg", Value: marker},
		{Key: "command", Value: bson.D{{Key: "find", Value: "orders"}, {Key: "filter", Value: bson.D{{Key: "secret", Value: marker}}}}},
		{Key: "query", Value: bson.D{{Key: "secret", Value: marker}}},
		{Key: "filter", Value: marker},
	}
}

func TestPlantedCommandFilterQueryNeverStored(t *testing.T) {
	reply := mustRaw(t, bson.D{{Key: "inprog", Value: bson.A{plantedOp(1, 3), plantedOp(2, 9)}}})
	ops := ParseOps(reply)
	all := js(t, ops) + js(t, ParseRepl(fixture(t, "replset_40.json")))
	st, c, _ := ParseStatus(fixture(t, "serverstatus_big.json"), nil, 0)
	all += js(t, st) + js(t, c)
	for _, bad := range []string{marker, "10.9.8.7", "secret", "customer", "find"} {
		if strings.Contains(all, bad) {
			t.Fatalf("%q reached the stored output: %s", bad, all)
		}
	}
	if len(ops) != 2 || ops[0].Secs != 9 || ops[0].Plan != "IXSCAN" || !ops[0].Waiting || ops[0].Yields != 7 || ops[0].NS != "shop.orders" {
		t.Fatalf("ops = %s", js(t, ops))
	}
}

func TestOpsHaveNoNameLikeFields(t *testing.T) {
	var items []map[string]any
	if err := json.Unmarshal([]byte(js(t, ParseOps(mustRaw(t, bson.D{{Key: "inprog", Value: bson.A{plantedOp(1, 1)}}})))), &items); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"name", "state", "pool", "instance", "target"} {
		if _, has := items[0][k]; has {
			t.Fatalf("op item has %q: the series walker would turn it into series", k)
		}
	}
}

func TestOpsBounds(t *testing.T) {
	var list bson.A
	for i := 0; i < 100; i++ {
		list = append(list, plantedOp(i, int64(i)))
	}
	odd := plantedOp(500, 1000)
	odd = setField(odd, "op", "weird")
	odd = setField(odd, "ns", strings.Repeat("é", 100)+".x")
	odd = setField(odd, "planSummary", "SOMETHING_NEW")
	list = append(list, odd)
	ops := ParseOps(mustRaw(t, bson.D{{Key: "inprog", Value: list}}))
	if len(ops) != MaxOps {
		t.Fatalf("%d ops, want %d", len(ops), MaxOps)
	}
	if ops[0].Secs != 1000 || ops[0].Op != "other" || ops[0].Plan != "other" {
		t.Fatalf("slowest = %+v", ops[0])
	}
	if len(ops[0].NS) > MaxNSBytes || !strings.HasPrefix(ops[0].NS, "éé") {
		t.Fatalf("ns = %q (%d bytes)", ops[0].NS, len(ops[0].NS))
	}
	for i := 1; i < len(ops); i++ {
		if ops[i].Secs > ops[i-1].Secs {
			t.Fatal("not sorted by time")
		}
	}
	if n := len(js(t, ops)); n > maxOpsStored {
		t.Fatalf("stored %d bytes, cap %d", n, maxOpsStored)
	}
}

func timeAt(sec int64) time.Time { return time.Unix(sec, 0) }

func setField(d bson.D, key string, v any) bson.D {
	for i := range d {
		if d[i].Key == key {
			d[i].Value = v
		}
	}
	return d
}

func TestParseProfile(t *testing.T) {
	p := ParseProfile(mustRaw(t, bson.D{{Key: "was", Value: int32(1)}, {Key: "n", Value: int32(4)}, {Key: "maxMillis", Value: int64(2500)}}))
	want(t, "profileLevel", p.Level, 1)
	want(t, "slowCount", p.Count, 4)
	want(t, "slowMaxMs", p.MaxMs, 2500)
	p = ParseProfile(mustRaw(t, bson.D{{Key: "cursor", Value: bson.D{{Key: "firstBatch", Value: bson.A{
		bson.D{{Key: "n", Value: int32(0)}, {Key: "maxMillis", Value: int32(0)}, {Key: "op", Value: marker}},
	}}}}}))
	want(t, "slowCount from cursor", p.Count, 0)
	if strings.Contains(js(t, p), marker) {
		t.Fatal("entry body stored")
	}
}

// TestOpsFromAggregateCursor: CmdCurrentOp is an aggregate with $currentOp, and its answer carries the operations in
// cursor.firstBatch, not inprog. The live reply shape must give the same list as the legacy one (WO02-F01).
func TestOpsFromAggregateCursor(t *testing.T) {
	db, doc, ok := CmdCurrentOp.build()
	if !ok || db != "admin" || doc[0].Key != "aggregate" {
		t.Fatalf("CmdCurrentOp is no longer an aggregate (%q on %q): revisit this test", doc[0].Key, db)
	}
	reply := mustRaw(t, bson.D{
		{Key: "cursor", Value: bson.D{
			{Key: "firstBatch", Value: bson.A{plantedOp(1, 3), plantedOp(2, 9)}},
			{Key: "id", Value: int64(0)},
			{Key: "ns", Value: "admin.$cmd.aggregate"},
		}},
		{Key: "ok", Value: 1},
	})
	ops := ParseOps(reply)
	if len(ops) != 2 || ops[0].Secs != 9 || ops[0].OpID != 2 || ops[1].Secs != 3 {
		t.Fatalf("ops from the aggregate cursor = %s", js(t, ops))
	}
	if all := js(t, ops); strings.Contains(all, marker) || strings.Contains(all, "10.9.8.7") {
		t.Fatalf("a planted value reached the output: %s", all)
	}
}

func latencyDoc(uptime, rMicros, rOps, wMicros, wOps int64) bson.D {
	side := func(us, n int64) bson.D { return bson.D{{Key: "latency", Value: us}, {Key: "ops", Value: n}} }
	return bson.D{{Key: "uptime", Value: float64(uptime)}, {Key: "opLatencies", Value: bson.D{
		{Key: "reads", Value: side(rMicros, rOps)}, {Key: "writes", Value: side(wMicros, wOps)}}}}
}

// BL-1647: average time per operation from the running totals of opLatencies.
func TestStatusLatency(t *testing.T) {
	st, _, c1 := ParseStatus(mustRaw(t, latencyDoc(100, 4_000_000, 1000, 500_000, 10)), nil, 0)
	absent(t, "readLatencyMs on the first round", st.ReadLatencyMs)
	st, _, c2 := ParseStatus(mustRaw(t, latencyDoc(115, 4_600_000, 1300, 500_000, 10)), &c1, 15)
	want(t, "readLatencyMs", st.ReadLatencyMs, 2)
	absent(t, "writeLatencyMs when no write finished", st.WriteLatencyMs)
	absent(t, "commandLatencyMs when the section has no commands", st.CommandLatencyMs)
	// A restart lowers uptime and the totals: nothing to say for one round.
	st, _, _ = ParseStatus(mustRaw(t, latencyDoc(5, 900, 1, 900, 1)), &c2, 15)
	absent(t, "readLatencyMs after a restart", st.ReadLatencyMs)
	// A reply without the section (an account or server that leaves it out) gives nothing.
	st, _, _ = ParseStatus(mustRaw(t, bson.D{{Key: "uptime", Value: 130.0}}), &c2, 15)
	absent(t, "readLatencyMs without opLatencies", st.ReadLatencyMs)
}
