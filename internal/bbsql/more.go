// more.go: the second line of a reading (BL-1591).
//
// The incident figures came to readings that older copies of Unravis already know. Those copies refuse a line with a key, a counter or a
// number of rows they do not know and then lose the old figures on it too. So the first line of a reading stays exactly what it was, and
// the new figures go on a second line of the same kind and time with "v":2, which an older reader skips as "newer". The reader of this
// version adds it to the first line: the two are one reading.
//
// The second line is left out when it would say nothing: the reader works out a largest grant of no grants, and the like, by itself.
package bbsql

import (
	"math"
	"slices"
	"time"
)

// MoreVersion is the "v" of a second line.
const MoreVersion = 2

// WithMore is a payload with the figures of a second line beside it. A sampler that has none returns the plain payload.
type WithMore struct {
	Payload any
	More    any
}

// SampleDocs is what one reading writes: its line and, when there is more to say, the second one.
func SampleDocs(t time.Time, kind string, truncated bool, payload any) []SampleDoc {
	two, ok := payload.(WithMore)
	if !ok {
		return []SampleDoc{{V: 1, T: t.UTC(), Kind: kind, Truncated: truncated, Rows: payload}}
	}
	return []SampleDoc{{V: 1, T: t.UTC(), Kind: kind, Truncated: truncated, Rows: two.Payload}, {V: MoreVersion, T: t.UTC(), Kind: kind, Rows: two.More}}
}

// moreColumns are the columns of a statement that belong to the second line. They are taken out of a row before the first line is decoded.
var moreColumns = map[string][]string{
	"bb:requests": {"rollback_ops", "rollback_pct"},
	"bb:waits":    {"wait_all_ms", "wait_all_tasks"},
	"bb:grants":   {"grants_max_granted_kb", "grants_max_requested_kb"},
	"bb:conns":    {"conns_idle_tran"},
	"bb:trans":    {"trans_implicit"},
}

// takeMore moves the columns of the second line out of the rows. A column the server did not return is simply not there.
func takeMore(id string, rows []Row) []Row {
	out := make([]Row, len(rows))
	for i, row := range rows {
		out[i] = Row{}
		for _, col := range moreColumns[id] {
			if v, ok := row[col]; ok {
				out[i][col] = v
				delete(row, col)
			}
		}
	}
	return out
}

// wholeUpTo is a whole number from 0 to top, or nil: a figure out of range is left out and never costs the ones beside it.
func wholeUpTo(v any, top uint64) *uint64 {
	n, ok := v.(int64)
	if !ok || n < 0 || uint64(n) > top {
		return nil
	}
	u := uint64(n)
	return &u
}

// RequestsMore says how many requests were rolling back and the lowest share done of those that report one: the rollback with the most left
// to do. A reading without a rollback has no such line.
type RequestsMore struct {
	RollbackOps    uint32   `json:"rollbackOps"`
	RollbackMinPct *float64 `json:"rollbackMinPct,omitempty"`
}

// ValidRequestsMore: something was rolling back, and a share is above 0 (SQL Server gives 0 when it does not know) and at most 100.
func ValidRequestsMore(m RequestsMore) bool {
	return m.RollbackOps > 0 && (m.RollbackMinPct == nil || (*m.RollbackMinPct > 0 && *m.RollbackMinPct <= 100))
}

func requestsMore(out []Requests, more []Row) *RequestsMore {
	var m RequestsMore
	for i, r := range out {
		ops := wholeUpTo(more[i]["rollback_ops"], uint64(r.Tasks))
		if ops == nil || *ops == 0 {
			continue
		}
		m.RollbackOps += uint32(*ops) //nolint:gosec // at most Tasks, a uint32
		if pct, ok := more[i]["rollback_pct"].(float64); ok && pct > 0 && pct <= 100 && (m.RollbackMinPct == nil || pct < *m.RollbackMinPct) {
			m.RollbackMinPct = &pct
		}
	}
	if m.RollbackOps == 0 {
		return nil
	}
	return &m
}

// WatchedWaits are the wait types whose time is recorded even when it is far from the longest: no worker thread free, no memory for a query
// or for compiling one, a disk read or write tried again, a Resource Governor group at its request limit, and a debugger attached.
var WatchedWaits = []string{"THREADPOOL", "RESOURCE_SEMAPHORE", "RESOURCE_SEMAPHORE_QUERY_COMPILE", "IO_RETRY", "RESMGR_THROTTLED", "PREEMPTIVE_DEBUG"}

// WaitsMore is the change over every wait type the filter keeps and that of the watched ones. A watched type that is in neither list was
// read and did not wait. Unread names those with no change to give: the server never returned the type, or only began to with this reading.
// Cleared is 1 when the statistics were seen to be cleared since the reading before; everything else is then empty.
type WaitsMore struct {
	AllMs    uint64   `json:"allMs"`
	AllTasks uint64   `json:"allTasks"`
	Cleared  uint8    `json:"cleared,omitempty"`
	Watched  []Waits  `json:"watched,omitempty"`
	Unread   []string `json:"unread,omitempty"`
}

// ValidWaitsMore says whether m is what the writer could have stored.
func ValidWaitsMore(m WaitsMore) bool {
	if m.Cleared != 0 {
		return m.Cleared == 1 && m.AllMs == 0 && m.AllTasks == 0 && len(m.Watched) == 0 && len(m.Unread) == 0
	}
	seen := map[string]bool{}
	once := func(waitType string) bool {
		ok := slices.Contains(WatchedWaits, waitType) && !seen[waitType]
		seen[waitType] = true
		return ok
	}
	for _, w := range m.Watched {
		if !once(w.WaitType) || w.DeltaMs > m.AllMs || w.DeltaTasks > m.AllTasks {
			return false
		}
	}
	for _, waitType := range m.Unread {
		if !once(waitType) {
			return false
		}
	}
	return true
}

// GrantsMore is the largest single memory grant given and asked for.
type GrantsMore struct {
	MaxGrantedKb   *uint64 `json:"grantsMaxGrantedKb,omitempty"`
	MaxRequestedKb *uint64 `json:"grantsMaxRequestedKb,omitempty"`
}

// Of says whether m can be of the same reading as g: the largest one is no larger than all together.
func (m GrantsMore) Of(g Grants) bool {
	return (m.MaxGrantedKb == nil || *m.MaxGrantedKb <= g.GrantedKb) && (m.MaxRequestedKb == nil || *m.MaxRequestedKb <= g.RequestedKb)
}

func grantsMore(g Grants, more Row) any {
	m := GrantsMore{MaxGrantedKb: wholeUpTo(more["grants_max_granted_kb"], g.GrantedKb), MaxRequestedKb: wholeUpTo(more["grants_max_requested_kb"], g.RequestedKb)}
	if g.Total == 0 || m == (GrantsMore{}) {
		return g
	}
	return WithMore{Payload: g, More: m}
}

// ConnsMore counts the sessions that sat idle with a transaction open.
type ConnsMore struct {
	IdleTran uint32 `json:"connsIdleTran"`
}

// Of says whether m can be of the same reading as c: those sessions are idle and have a transaction open.
func (m ConnsMore) Of(c Conns) bool { return m.IdleTran <= min(c.InTran, c.Sleeping) }

func connsMore(c Conns, more Row) any {
	most := min(c.InTran, c.Sleeping)
	n := wholeUpTo(more["conns_idle_tran"], uint64(most))
	if most == 0 || n == nil {
		return c
	}
	return WithMore{Payload: c, More: ConnsMore{IdleTran: uint32(*n)}} //nolint:gosec // at most a uint32
}

// TransMore counts the open transactions that SQL Server began by itself for a client with implicit transactions on.
type TransMore struct {
	Implicit uint32 `json:"transImplicit"`
}

// Of says whether m can be of the same reading as t: the implicit ones are open.
func (m TransMore) Of(t Trans) bool { return m.Implicit <= t.Open }

func transMore(t Trans, more Row) any {
	n := wholeUpTo(more["trans_implicit"], uint64(t.Open))
	if t.Open == 0 || n == nil {
		return t
	}
	return WithMore{Payload: t, More: TransMore{Implicit: uint32(*n)}} //nolint:gosec // at most a uint32
}

// The two clerks that are reported at any size: the security token cache and In-Memory OLTP. They are on the second line only when they
// are not among the ten biggest of the first.
const (
	ClerkTokenPerm = "USERSTORE_TOKENPERM"
	ClerkXTP       = "MEMORYCLERK_XTP"
)

// WatchedClerk says whether t is one of the two.
func WatchedClerk(t string) bool { return t == ClerkTokenPerm || t == ClerkXTP }

// ValidMoreClerk: a second line holds the watched clerks only.
func ValidMoreClerk(c MemClerk) bool { return WatchedClerk(c.Type) }

// CapMoreClerks is the most clerks of a second line, CapMorePerf the most counters.
const (
	CapMoreClerks = 2
	CapMorePerf   = 5
)

// perfMore are the counters of the second line, by their key.
var perfMore = map[string]bool{"bm.bgwriter": true, "mm.free": true, "mm.maxworkspace": true, "mm.stolen": true, "wg.suboptimal": true}

// PerfPayload puts the counters of one reading on their lines.
func PerfPayload(counters []PerfCounter) any {
	first := make([]PerfCounter, 0, len(counters))
	var more []PerfCounter
	for _, c := range counters {
		if perfMore[c.K] {
			more = append(more, c)
		} else {
			first = append(first, c)
		}
	}
	var payload any
	if len(first) > 0 {
		payload = first
	}
	if len(more) > 0 {
		return WithMore{Payload: payload, More: more}
	}
	return payload
}

// ValidMorePerf: a second line holds those counters only, none of them of a database.
func ValidMorePerf(c PerfCounter) bool { return perfMore[c.K] && c.DB == nil }

// maxWait bounds a total of the wait statistics, a bigint.
const maxWait = math.MaxInt64
