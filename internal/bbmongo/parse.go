package bbmongo

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Everything here turns a server reply into the numbers the recorder stores. Each value is read by its fixed path with
// LookupErr; a reply is never decoded into a map, so the parse stays small however big the reply is. Nothing that can
// hold a document, a filter, a command body, an application name or a client address is read.
//
// Output field names end in the unit the chart shows (bbSeriesUnit looks at the last word). A value the server did not
// send is nil and left out of the JSON; it is never stored as 0.

// Bounds on what is stored.
const (
	MaxMembers   = 12
	MaxOps       = 20
	MaxNSBytes   = 120
	maxNameLen   = 64
	maxScanned   = 64   // members looked at to find the primary's time
	maxOpsScan   = 4096 // operations looked at
	mbBytes      = 1 << 20
	codeUnauth   = 13
	stateUnknown = 99
)

// Counters are the running totals of one reply; the next reply's rates are the difference over the time between them.
type Counters struct {
	Uptime float64
	has    [nCounters]bool
	v      [nCounters]float64
}

const (
	cQuery = iota
	cInsert
	cUpdate
	cDelete
	cGetmore
	cCommand
	cNetIn
	cNetOut
	cFaults
	cReadMicros
	cReadOps
	cWriteMicros
	cWriteOps
	cCommandMicros
	cCommandOps
	nCounters
)

// Status is the mongo.status group.
type Status struct {
	NoAccess          bool     `json:"noAccess,omitempty"`
	UptimeSec         *float64 `json:"uptimeSec,omitempty"`
	ConnCurrent       *float64 `json:"connCurrent,omitempty"`
	ConnAvailable     *float64 `json:"connAvailable,omitempty"`
	MemResidentBytes  *float64 `json:"memResidentBytes,omitempty"`
	MemVirtualBytes   *float64 `json:"memVirtualBytes,omitempty"`
	NetInBytesPerSec  *float64 `json:"netInBytesPerSec,omitempty"`
	NetOutBytesPerSec *float64 `json:"netOutBytesPerSec,omitempty"`
	QueryPerSec       *float64 `json:"queryPerSec,omitempty"`
	InsertPerSec      *float64 `json:"insertPerSec,omitempty"`
	UpdatePerSec      *float64 `json:"updatePerSec,omitempty"`
	DeletePerSec      *float64 `json:"deletePerSec,omitempty"`
	GetmorePerSec     *float64 `json:"getmorePerSec,omitempty"`
	CommandPerSec     *float64 `json:"commandPerSec,omitempty"`
	PageFaultsPerSec  *float64 `json:"pageFaultsPerSec,omitempty"`
	QueueReaders      *float64 `json:"queueReaders,omitempty"`
	QueueWriters      *float64 `json:"queueWriters,omitempty"`
	ActiveReaders     *float64 `json:"activeReaders,omitempty"`
	ActiveWriters     *float64 `json:"activeWriters,omitempty"`
	Asserts           *float64 `json:"asserts,omitempty"`
	// BL-1647: the average time of one operation of each kind that finished since the previous round, from
	// serverStatus.opLatencies (running totals of microseconds and operations). Absent when none finished.
	ReadLatencyMs    *float64 `json:"readLatencyMs,omitempty"`
	WriteLatencyMs   *float64 `json:"writeLatencyMs,omitempty"`
	CommandLatencyMs *float64 `json:"commandLatencyMs,omitempty"`
}

// Cache is the mongo.cache group: the WiredTiger cache and the read/write tickets.
type Cache struct {
	NoAccess          bool     `json:"noAccess,omitempty"`
	CacheBytes        *float64 `json:"cacheBytes,omitempty"`
	CacheDirtyBytes   *float64 `json:"cacheDirtyBytes,omitempty"`
	CacheMaxBytes     *float64 `json:"cacheMaxBytes,omitempty"`
	CacheUsedPct      *float64 `json:"cacheUsedPct,omitempty"`
	CacheDirtyPct     *float64 `json:"cacheDirtyPct,omitempty"`
	TicketsReadOut    *float64 `json:"ticketsReadOut,omitempty"`
	TicketsReadAvail  *float64 `json:"ticketsReadAvail,omitempty"`
	TicketsWriteOut   *float64 `json:"ticketsWriteOut,omitempty"`
	TicketsWriteAvail *float64 `json:"ticketsWriteAvail,omitempty"`
}

// Member is one replica set member. Name is the key the series walker uses.
type Member struct {
	Name   string   `json:"name"`
	State  *float64 `json:"state,omitempty"`
	Health *float64 `json:"health,omitempty"`
	LagSec *float64 `json:"lagSec,omitempty"`
	PingMs *float64 `json:"pingMs,omitempty"`
}

// Repl is the mongo.repl group.
type Repl struct {
	NoAccess      bool     `json:"noAccess,omitempty"`
	MyState       *float64 `json:"myState,omitempty"`
	ElectionCount *float64 `json:"electionCount,omitempty"`
	Members       []Member `json:"members,omitempty"`
}

// Op is one running operation. It has no field the series walker takes for a name, and no client address.
type Op struct {
	OpID    int64  `json:"opid"`
	Op      string `json:"op"`
	NS      string `json:"ns,omitempty"`
	Secs    int64  `json:"secs"`
	Waiting bool   `json:"waiting"`
	Plan    string `json:"plan,omitempty"`
	Yields  int64  `json:"yields"`
}

// Profile is the mongo.slow group: counts from system.profile, never an entry.
type Profile struct {
	NoAccess bool     `json:"noAccess,omitempty"`
	Level    *float64 `json:"profileLevel,omitempty"`
	Count    *float64 `json:"slowCount,omitempty"`
	MaxMs    *float64 `json:"slowMaxMs,omitempty"`
}

func ptr(f float64) *float64 { return &f }

// num reads a number at a path, whatever its BSON number type.
func num(raw bson.Raw, path ...string) (float64, bool) {
	rv, err := raw.LookupErr(path...)
	if err != nil {
		return 0, false
	}
	if f, ok := rv.DoubleOK(); ok {
		// JSON cannot hold NaN or Inf: such a figure counts as absent
		return f, !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	if n, ok := rv.AsInt64OK(); ok {
		return float64(n), true
	}
	return 0, false
}

func numPtr(raw bson.Raw, path ...string) *float64 {
	if f, ok := num(raw, path...); ok {
		return ptr(f)
	}
	return nil
}

func str(raw bson.Raw, path ...string) string {
	rv, err := raw.LookupErr(path...)
	if err != nil {
		return ""
	}
	s, _ := rv.StringValueOK()
	return s
}

// denied is true when the server answered "not authorized" (ok 0, code 13): the account lacks a right the group needs.
func denied(raw bson.Raw) bool {
	if ok, has := num(raw, "ok"); !has || ok != 0 {
		return false
	}
	if c, has := num(raw, "code"); has && int(c) == codeUnauth {
		return true
	}
	return str(raw, "codeName") == "Unauthorized"
}

func mb(p *float64) *float64 {
	if p == nil {
		return nil
	}
	return ptr(*p * mbBytes)
}

func pct(part, whole *float64) *float64 {
	if part == nil || whole == nil || *whole <= 0 {
		return nil
	}
	return ptr(*part / *whole * 100)
}

// ParseStatus reads a serverStatus reply. prev is the previous round's Counters (nil on the first round) and dt the
// seconds between the two replies. The returned Counters are always this round's, so a restart only costs one round
// of rates.
func ParseStatus(raw bson.Raw, prev *Counters, dt float64) (Status, Cache, Counters) {
	if denied(raw) {
		return Status{NoAccess: true}, Cache{NoAccess: true}, Counters{}
	}
	var cur Counters
	cur.Uptime, _ = num(raw, "uptime")
	paths := [nCounters][]string{
		cQuery: {"opcounters", "query"}, cInsert: {"opcounters", "insert"}, cUpdate: {"opcounters", "update"},
		cDelete: {"opcounters", "delete"}, cGetmore: {"opcounters", "getmore"}, cCommand: {"opcounters", "command"},
		cNetIn: {"network", "bytesIn"}, cNetOut: {"network", "bytesOut"}, cFaults: {"extra_info", "page_faults"},
		cReadMicros: {"opLatencies", "reads", "latency"}, cReadOps: {"opLatencies", "reads", "ops"},
		cWriteMicros: {"opLatencies", "writes", "latency"}, cWriteOps: {"opLatencies", "writes", "ops"},
		cCommandMicros: {"opLatencies", "commands", "latency"}, cCommandOps: {"opLatencies", "commands", "ops"},
	}
	for i, p := range paths {
		cur.v[i], cur.has[i] = num(raw, p...)
	}
	rate := func(i int) *float64 { return cur.rate(prev, dt, i) }

	st := Status{
		UptimeSec:         numPtr(raw, "uptime"),
		ConnCurrent:       numPtr(raw, "connections", "current"),
		ConnAvailable:     numPtr(raw, "connections", "available"),
		MemResidentBytes:  mb(numPtr(raw, "mem", "resident")),
		MemVirtualBytes:   mb(numPtr(raw, "mem", "virtual")),
		NetInBytesPerSec:  rate(cNetIn),
		NetOutBytesPerSec: rate(cNetOut),
		QueryPerSec:       rate(cQuery),
		InsertPerSec:      rate(cInsert),
		UpdatePerSec:      rate(cUpdate),
		DeletePerSec:      rate(cDelete),
		GetmorePerSec:     rate(cGetmore),
		CommandPerSec:     rate(cCommand),
		PageFaultsPerSec:  rate(cFaults),
		QueueReaders:      numPtr(raw, "globalLock", "currentQueue", "readers"),
		QueueWriters:      numPtr(raw, "globalLock", "currentQueue", "writers"),
		ActiveReaders:     numPtr(raw, "globalLock", "activeClients", "readers"),
		ActiveWriters:     numPtr(raw, "globalLock", "activeClients", "writers"),
		Asserts:           asserts(raw),
		ReadLatencyMs:     cur.latencyMs(prev, dt, cReadMicros, cReadOps),
		WriteLatencyMs:    cur.latencyMs(prev, dt, cWriteMicros, cWriteOps),
		CommandLatencyMs:  cur.latencyMs(prev, dt, cCommandMicros, cCommandOps),
	}
	return st, parseCache(raw), cur
}

// rate is the per-second change of counter i since prev, or nil when there is nothing sound to say: the first round,
// a restart (uptime went down), a counter that went down, or no time between the two.
func (c *Counters) rate(prev *Counters, dt float64, i int) *float64 {
	if prev == nil || dt <= 0 || !c.has[i] || !prev.has[i] {
		return nil
	}
	if c.Uptime > 0 && prev.Uptime > 0 && c.Uptime < prev.Uptime {
		return nil
	}
	if c.v[i] < prev.v[i] {
		return nil
	}
	return ptr((c.v[i] - prev.v[i]) / dt)
}

// latencyMs is the average milliseconds per operation between two rounds, or nil when rate has nothing sound to say for
// either total, or when no operation of the kind finished (never 0 for "nothing ran").
func (c *Counters) latencyMs(prev *Counters, dt float64, micros, ops int) *float64 {
	us, n := c.rate(prev, dt, micros), c.rate(prev, dt, ops)
	if us == nil || n == nil || *n <= 0 {
		return nil
	}
	return ptr(*us / *n / 1000)
}

func asserts(raw bson.Raw) *float64 {
	var sum float64
	found := false
	for _, k := range []string{"regular", "warning", "msg", "user"} {
		if f, ok := num(raw, "asserts", k); ok {
			sum += f
			found = true
		}
	}
	if !found {
		return nil
	}
	return ptr(sum)
}

func parseCache(raw bson.Raw) Cache {
	const wt, cache = "wiredTiger", "cache"
	c := Cache{
		CacheBytes:        numPtr(raw, wt, cache, "bytes currently in the cache"),
		CacheDirtyBytes:   numPtr(raw, wt, cache, "tracked dirty bytes in the cache"),
		CacheMaxBytes:     numPtr(raw, wt, cache, "maximum bytes configured"),
		TicketsReadOut:    numPtr(raw, wt, "concurrentTransactions", "read", "out"),
		TicketsReadAvail:  numPtr(raw, wt, "concurrentTransactions", "read", "available"),
		TicketsWriteOut:   numPtr(raw, wt, "concurrentTransactions", "write", "out"),
		TicketsWriteAvail: numPtr(raw, wt, "concurrentTransactions", "write", "available"),
	}
	// MongoDB 8 dropped wiredTiger.concurrentTransactions; the same figures are under queues.execution (seen on 8.0.40).
	for _, t := range []struct {
		out, avail **float64
		kind       string
	}{{&c.TicketsReadOut, &c.TicketsReadAvail, "read"}, {&c.TicketsWriteOut, &c.TicketsWriteAvail, "write"}} {
		if *t.out == nil {
			*t.out = numPtr(raw, "queues", "execution", t.kind, "out")
		}
		if *t.avail == nil {
			*t.avail = numPtr(raw, "queues", "execution", t.kind, "available")
		}
	}
	c.CacheUsedPct = pct(c.CacheBytes, c.CacheMaxBytes)
	c.CacheDirtyPct = pct(c.CacheDirtyBytes, c.CacheMaxBytes)
	return c
}

// ParseRepl reads a replSetGetStatus reply. A server that is not in a replica set answers ok 0 with another code, and
// gives an empty Repl (all fields absent).
func ParseRepl(raw bson.Raw) Repl {
	if denied(raw) {
		return Repl{NoAccess: true}
	}
	if ok, has := num(raw, "ok"); has && ok == 0 {
		return Repl{}
	}
	r := Repl{MyState: numPtr(raw, "myState"), ElectionCount: elections(raw)}
	arr := array(raw, "members")
	docs := docsOf(arr, maxScanned)
	primary, hasPrimary := primaryTime(docs)
	for _, m := range docs {
		if len(r.Members) == MaxMembers {
			break
		}
		r.Members = append(r.Members, member(m, primary, hasPrimary))
	}
	return r
}

func member(m bson.Raw, primary int64, hasPrimary bool) Member {
	out := Member{
		Name:   clip(str(m, "name"), maxNameLen),
		Health: numPtr(m, "health"),
		PingMs: numPtr(m, "pingMs"),
	}
	if s, ok := num(m, "state"); ok {
		if s < 0 || s > 10 {
			s = stateUnknown
		}
		out.State = ptr(s)
	}
	if t, ok := dateOf(m, "optimeDate"); ok && hasPrimary {
		lag := float64(primary-t) / 1000
		if lag < 0 {
			lag = 0
		}
		out.LagSec = ptr(lag)
	}
	return out
}

func primaryTime(docs []bson.Raw) (int64, bool) {
	for _, m := range docs {
		if s, ok := num(m, "state"); ok && s == 1 {
			return dateOf(m, "optimeDate")
		}
	}
	return 0, false
}

func dateOf(raw bson.Raw, path ...string) (int64, bool) {
	rv, err := raw.LookupErr(path...)
	if err != nil {
		return 0, false
	}
	return rv.DateTimeOK()
}

func elections(raw bson.Raw) *float64 {
	var sum float64
	found := false
	for _, k := range []string{"stepUpCmd", "priorityTakeover", "catchUpTakeover", "electionTimeout"} {
		if f, ok := num(raw, "electionMetrics", k, "called"); ok {
			sum += f
			found = true
		}
	}
	if !found {
		return nil
	}
	return ptr(sum)
}

// ParseOps reads a currentOp reply and keeps the MaxOps operations that have run longest. Each keeps its kind, a clipped
// namespace, its opid, run time, waiting flag, plan word and yield count. The command, filter, query, application name,
// message and client address of an operation are not read.
//
// CmdCurrentOp runs an aggregate with $currentOp, whose answer carries the operations in cursor.firstBatch; the older
// currentOp command answers with inprog. Both shapes are read, so a live server's operations are never shown as none.
func ParseOps(raw bson.Raw) []Op {
	list := array(raw, "inprog")
	if list == nil {
		list = array(raw, "cursor", "firstBatch")
	}
	var ops []Op
	for _, d := range docsOf(list, maxOpsScan) {
		secs, _ := num(d, "secs_running")
		op := Op{
			Op:   word(str(d, "op"), opWords),
			NS:   clipNS(str(d, "ns")),
			Secs: int64(secs),
			Plan: planWord(str(d, "planSummary")),
		}
		if id, ok := num(d, "opid"); ok {
			op.OpID = int64(id)
		}
		if rv, err := d.LookupErr("waitingForLock"); err == nil {
			op.Waiting, _ = rv.BooleanOK()
		}
		if y, ok := num(d, "numYields"); ok {
			op.Yields = int64(y)
		}
		ops = append(ops, op)
	}
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].Secs > ops[j].Secs })
	if len(ops) > MaxOps {
		ops = ops[:MaxOps]
	}
	return ops
}

var opWords = map[string]bool{"none": true, "insert": true, "update": true, "remove": true, "query": true, "getmore": true, "command": true, "killcursors": true}

var planWords = map[string]bool{"COLLSCAN": true, "IXSCAN": true, "IDHACK": true, "COUNT_SCAN": true, "DISTINCT_SCAN": true, "TEXT": true, "EOF": true, "FETCH": true}

func word(s string, set map[string]bool) string {
	if set[s] {
		return s
	}
	return "other"
}

// planWord keeps the first word of a plan summary ("IXSCAN { a: 1 }" -> "IXSCAN"); the key pattern after it is dropped.
func planWord(s string) string {
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, " ,"); i >= 0 {
		s = s[:i]
	}
	return word(s, planWords)
}

func clipNS(s string) string { return clip(s, MaxNSBytes) }

// clip cuts s to at most n bytes without splitting a character, and makes the rest valid text.
func clip(s string, n int) string {
	if len(s) > n {
		s = s[:n]
		for len(s) > 0 && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return strings.ToValidUTF8(s, "?")
}

func array(raw bson.Raw, path ...string) bson.RawArray {
	rv, err := raw.LookupErr(path...)
	if err != nil {
		return nil
	}
	a, _ := rv.ArrayOK()
	return a
}

// docsOf returns the first limit documents of an array.
func docsOf(a bson.RawArray, limit int) []bson.Raw {
	vals, err := a.Values()
	if err != nil {
		return nil
	}
	var out []bson.Raw
	for _, v := range vals {
		if len(out) == limit {
			break
		}
		if d, ok := v.DocumentOK(); ok {
			out = append(out, d)
		}
	}
	return out
}

// ParseProfile reads the counts of a system.profile query: the profile level (level or was), the number of entries
// (n) and the slowest time (maxMillis). The reply is either the document itself or the first document of a cursor.
func ParseProfile(raw bson.Raw) Profile {
	if denied(raw) {
		return Profile{NoAccess: true}
	}
	doc := raw
	if first := docsOf(array(raw, "cursor", "firstBatch"), 1); len(first) == 1 {
		doc = first[0]
	}
	p := Profile{Count: numPtr(doc, "n"), MaxMs: numPtr(doc, "maxMillis")}
	if p.Level = numPtr(raw, "level"); p.Level == nil {
		p.Level = numPtr(raw, "was")
	}
	return p
}
