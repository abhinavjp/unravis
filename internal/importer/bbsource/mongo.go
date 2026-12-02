package bbsource

import (
	"encoding/json"
	"strconv"
	"time"

	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/wincsv"
)

// The Mongo blocks of a sample ("mongo" and "mongoOps", internal/blackbox/mongo.go). Each figure the recorder kept becomes one
// "metric" event whose "metric" attribute is "mongo." and the recorder's own field name, so a lane never mixes it with a Redis
// or process figure. The recording holds numbers, the state word, a replica set member's name and, for each running operation,
// its kind, a clipped namespace, its opid and a plan word; never the client address and never the command body. The importer
// reads only what it needs: the namespace, opid and plan word never become an event attribute.

// KindMongoMetric is the kind of a Mongo figure (the shared metric kind of the blackbox-source).
const KindMongoMetric = "metric"

// KindMongoInflightOp is the kind of a running operation, the one the mongo-currentop importer writes.
const KindMongoInflightOp = "inflight-op"

// Index bases of the events of the Mongo blocks on one line, so their ids never meet another kind's.
const (
	idxMongoStatus = 1 << 22
	idxMongoMember = 1<<22 + 1<<16
	idxMongoOps    = 1<<22 + 1<<17
	idxMongoOpList = 1<<22 + 1<<18
	mongoMemberGap = 8 // event index slots per replica set member (4 are used)
)

const (
	maxMongoOps     = 20 // the recorder keeps no more
	maxMongoOpSecs  = 1e8
	maxMongoMembers = 64
	maxMongoFigure  = 1e15
	mongoUptimeKey  = "uptimeSec"
)

// mongoFigure names one number of the recording. Rate says it is a per-second figure, which a restart makes meaningless.
type mongoFigure struct {
	key, unit string
	rate      bool
}

// mongoFigures is the one list of the figures of the status and cache blocks, in the order of their event index.
var mongoFigures = []mongoFigure{
	{mongoUptimeKey, "seconds", false}, {"connCurrent", "count", false}, {"connAvailable", "count", false},
	{"memResidentBytes", "bytes", false}, {"memVirtualBytes", "bytes", false},
	{"netInBytesPerSec", "bytes-per-sec", true}, {"netOutBytesPerSec", "bytes-per-sec", true},
	{"queryPerSec", "per-sec", true}, {"insertPerSec", "per-sec", true}, {"updatePerSec", "per-sec", true},
	{"deletePerSec", "per-sec", true}, {"getmorePerSec", "per-sec", true}, {"commandPerSec", "per-sec", true},
	{"pageFaultsPerSec", "per-sec", true},
	{"queueReaders", "count", false}, {"queueWriters", "count", false},
	{"activeReaders", "count", false}, {"activeWriters", "count", false}, {"asserts", "count", false},
	{"cacheBytes", "bytes", false}, {"cacheDirtyBytes", "bytes", false}, {"cacheMaxBytes", "bytes", false},
	{"cacheUsedPct", "percent", false}, {"cacheDirtyPct", "percent", false},
	{"ticketsReadOut", "count", false}, {"ticketsReadAvail", "count", false},
	{"ticketsWriteOut", "count", false}, {"ticketsWriteAvail", "count", false},
}

// mongoOpsFigures is the list of the figures of the optional operations block.
var mongoOpsFigures = []mongoFigure{
	{"ops", "count", false}, {"longestMs", "ms", false}, {"profileLevel", "count", false},
	{"slowCount", "count", false}, {"slowMaxMs", "ms", false},
}

type mongoMemberIn struct {
	Name   string   `json:"name"`
	State  *float64 `json:"state"`
	Health *float64 `json:"health"`
	LagSec *float64 `json:"lagSec"`
	PingMs *float64 `json:"pingMs"`
}

type mongoReplIn struct {
	MyState       *float64        `json:"myState"`
	ElectionCount *float64        `json:"electionCount"`
	Members       []mongoMemberIn `json:"members"`
}

type mongoGroupIn struct {
	State          string                     `json:"state"`
	Status         map[string]json.RawMessage `json:"status"`
	Cache          map[string]json.RawMessage `json:"cache"`
	Repl           *mongoReplIn               `json:"repl"`
	ServerStatusMs *float64                   `json:"serverStatusMs"`
}

// mongoState is what the Mongo blocks need from one sample to the next in one file: the uptime, so a restart is told from
// the uptime going down even when the recorder did not drop the rates of that sample.
type mongoState struct {
	prevUp float64
	haveUp bool

	// prevTotal and prevT are the last reading of each running total and when it was read, for its rate.
	prevTotal map[string]float64
	prevT     time.Time

	service serviceStateTracker
}

// mongoTotals are the running totals since server start; each also gets a rate per second, <key>_per_sec.
var mongoTotals = []string{"asserts"}

const mongoRateSuffix = "_per_sec"

// mongoMaker makes the events of one sample's Mongo blocks.
type mongoMaker struct {
	opts importer.Options
	no   int64
	t    time.Time
	host string
	nt   *notes
	evs  []evidence.Event
}

func (m *mongoMaker) add(idx int, metric, unit string, v float64, extra map[string]string) {
	if !validNumber(v) || v > maxMongoFigure {
		m.nt.damaged = true
		return
	}
	attrs := map[string]string{"metric": "mongo." + metric}
	for k, x := range extra {
		attrs[k] = x
	}
	e := wincsv.NewEvent(m.opts, Name, m.no, idx)
	e.Kind, e.Host, e.TZRule, e.Attrs, e.Start, e.End = KindMongoMetric, m.host, clock.RuleUTCField, attrs, m.t, m.t
	e.Value, e.Unit = &v, unit
	m.evs = append(m.evs, e)
}

// figures adds the figures of one object of the recording that the list names.
func (m *mongoMaker) figures(base int, obj map[string]json.RawMessage, list []mongoFigure, restarted bool) {
	for i, f := range list {
		raw, have := obj[f.key]
		if !have || (f.rate && restarted) {
			continue
		}
		var v float64
		if json.Unmarshal(raw, &v) != nil {
			m.nt.damaged = true
			continue
		}
		m.add(base+i, f.key, f.unit, v, nil)
	}
}

func (m *mongoMaker) opt(idx int, metric, unit string, p *float64, extra map[string]string) {
	if p != nil {
		m.add(idx, metric, unit, *p, extra)
	}
}

// replEvents adds the replica set figures. A member is told by its name, as the recorder keeps it.
func (m *mongoMaker) replEvents(r *mongoReplIn) {
	m.opt(idxMongoStatus+len(mongoFigures), "myState", "count", r.MyState, nil)
	m.opt(idxMongoStatus+len(mongoFigures)+1, "electionCount", "count", r.ElectionCount, nil)
	members := r.Members
	if len(members) > maxMongoMembers {
		members, m.nt.cut = members[:maxMongoMembers], true
	}
	for i, mb := range members {
		x := map[string]string{"instance": m.memberLabel(mb.Name, i)}
		base := idxMongoMember + i*mongoMemberGap
		m.opt(base, "memberState", "count", mb.State, x)
		m.opt(base+1, "memberHealth", "count", mb.Health, x)
		m.opt(base+2, "replLagSec", "seconds", mb.LagSec, x)
		m.opt(base+3, "memberPingMs", "ms", mb.PingMs, x)
	}
}

// memberLabel is the member's name, or its keyed pseudonym when the case asks for one; a member with no name is told by its place.
func (m *mongoMaker) memberLabel(name string, i int) string {
	if name == "" {
		return "member-" + strconv.Itoa(i+1)
	}
	if m.opts.Pseudonymize != nil {
		if p := m.opts.Pseudonymize("instance", name); p != "" {
			return wincsv.ClipAttr(p)
		}
		return "member-" + strconv.Itoa(i+1)
	}
	return wincsv.ClipAttr(name)
}

// mongoEvents makes the events of the "mongo" block of one sample. A figure that is not a valid reading is left out by
// itself and the report says so; it never costs the rest of the sample.
func mongoEvents(raw json.RawMessage, t time.Time, no int64, opts importer.Options, host string, nt *notes) []evidence.Event {
	var g mongoGroupIn
	if json.Unmarshal(raw, &g) != nil {
		nt.damaged = true
		return nil
	}
	nt.mongoSeen = true
	st := nt.mongo
	if st == nil {
		st = &mongoState{}
		nt.mongo = st
	}
	stateEvs := serviceStateEvents(&st.service, serviceMongo, g.State, mongoStateWords, t, no, opts, host)
	if g.State != "ok" {
		return stateEvs // a block of a server that was not read has no figures
	}
	m := &mongoMaker{opts: opts, no: no, t: t, host: host, nt: nt, evs: stateEvs}
	restarted := false
	if up, have := mongoNumber(g.Status, mongoUptimeKey); have && validNumber(up) {
		restarted = st.haveUp && up < st.prevUp
		st.prevUp, st.haveUp = up, true
	}
	m.figures(idxMongoStatus, g.Status, mongoFigures, restarted)
	m.figures(idxMongoStatus, g.Cache, mongoFigures, restarted)
	m.totalRates(st, g.Status, restarted)
	m.opt(idxMongoStatus+len(mongoFigures)+2, "serverStatusMs", "ms", g.ServerStatusMs, nil)
	if g.Repl != nil {
		m.replEvents(g.Repl)
	}
	return m.evs
}

// totalRates adds the rate per second of each running total of the status block, between this sample and the last one that
// read it. A first reading, a restart and a total that went down give none.
func (m *mongoMaker) totalRates(st *mongoState, status map[string]json.RawMessage, restarted bool) {
	dt := m.t.Sub(st.prevT).Seconds()
	now := map[string]float64{}
	for i, key := range mongoTotals {
		v, have := mongoNumber(status, key)
		if !have || !validNumber(v) || v > maxMongoFigure {
			continue
		}
		now[key] = v
		if rate, ok := counterRate(st.prevTotal, key, v, dt, restarted); ok {
			m.add(idxMongoStatus+len(mongoFigures)+3+i, key+mongoRateSuffix, "per-sec", rate, nil)
		}
	}
	st.prevTotal, st.prevT = now, m.t
}

func mongoNumber(obj map[string]json.RawMessage, key string) (float64, bool) {
	raw, have := obj[key]
	var v float64
	if !have || json.Unmarshal(raw, &v) != nil {
		return 0, false
	}
	return v, true
}

// mongoOpsEvents makes the events of the optional "mongoOps" block: counts and milliseconds only.
func mongoOpsEvents(raw json.RawMessage, t time.Time, no int64, opts importer.Options, host string, nt *notes) []evidence.Event {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		nt.damaged = true
		return nil
	}
	nt.mongoSeen = true
	var state string
	if s, have := obj["state"]; have && json.Unmarshal(s, &state) != nil {
		nt.damaged = true
		return nil
	}
	if state != "ok" {
		return nil
	}
	m := &mongoMaker{opts: opts, no: no, t: t, host: host, nt: nt}
	m.figures(idxMongoOps, obj, mongoOpsFigures, false)
	if list, have := obj["list"]; have {
		m.opList(list)
	}
	return m.evs
}

// mongoOpIn is one running operation as the recorder keeps it (bbmongo.Op). Its namespace and opid are never read.
type mongoOpIn struct {
	Op      string  `json:"op"`
	Secs    float64 `json:"secs"`
	Waiting bool    `json:"waiting"`
	Plan    string  `json:"plan"`
	Yields  int64   `json:"yields"`
}

var (
	mongoOpWords   = fixedWords("none", "insert", "update", "remove", "query", "getmore", "command", "killcursors")
	mongoPlanWords = fixedWords("COLLSCAN", "IXSCAN", "IDHACK", "COUNT_SCAN", "DISTINCT_SCAN", "TEXT", "EOF", "FETCH")
)

func fixedWords(w ...string) map[string]bool {
	s := make(map[string]bool, len(w))
	for _, x := range w {
		s[x] = true
	}
	return s
}

// opList adds one in-flight-operation event, shaped like the mongo-currentop importer's, for each running operation. It
// ends at the sample and began "secs" before it; the namespace the recorder kept is not shown.
func (m *mongoMaker) opList(raw json.RawMessage) {
	var ops []mongoOpIn
	if json.Unmarshal(raw, &ops) != nil {
		m.nt.damaged = true
		return
	}
	if len(ops) > maxMongoOps {
		ops, m.nt.cut = ops[:maxMongoOps], true
	}
	for i, o := range ops {
		if !validNumber(o.Secs) || o.Secs > maxMongoOpSecs || o.Yields < 0 {
			m.nt.damaged = true
			continue
		}
		attrs := map[string]string{"waitingForLock": strconv.FormatBool(o.Waiting), "numYields": itoa(o.Yields)}
		if mongoOpWords[o.Op] {
			attrs["op"] = o.Op
		}
		if mongoPlanWords[o.Plan] {
			attrs["planSummary"] = o.Plan
		}
		d := o.Secs * 1000
		e := wincsv.NewEvent(m.opts, Name, m.no, idxMongoOpList+i)
		e.Kind, e.Host, e.TZRule, e.Attrs = KindMongoInflightOp, m.host, clock.RuleUTCField, attrs
		e.Start, e.End = m.t.Add(-time.Duration(d*float64(time.Millisecond))), m.t
		e.DurationMs, e.Unit = &d, "ms"
		m.evs = append(m.evs, e)
	}
}
