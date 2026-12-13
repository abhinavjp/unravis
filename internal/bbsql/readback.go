package bbsql

import (
	"sort"
	"strings"
)

// readback.go is the small public face the READER of the sample files needs. The
// samplers write; Unravis (a different process, usually a different account)
// reads the hourly files back. Both sides must agree on the same shapes, so the
// reader checks every line against the SAME rules the writer applied: the wait
// type shape (C9), the row caps (C6) and the availability-group state domain.
// Nothing here opens a connection or touches a file.

// SampleKinds are the only "kind" values a sample line may carry, mapped to the
// most rows one line of that kind may hold (the C6 caps). A line with another
// kind, or with more rows than its cap, was not written by this program.
var SampleKinds = map[string]int{
	"requests":    CapRequests,
	"waits":       CapWaits,
	"schedulers":  CapSchedulers,
	"semaphores":  CapSemaphores,
	"tempdb":      CapTempdb,
	"filestats":   CapFileStats,
	"ag":          CapAG,
	"health":      CapHealth, // Legacy BL-790 ring-buffer recordings
	deadlocksKind: CapDeadlocks,
	"qhash":       CapQHash,
	"waiting":     CapWaiting, // BL-792, Everything tier
	"locks":       CapLocks,   // BL-792, Everything tier
	// BL-1130: the rest of the Everything tier, read back since BL-1130 (before it every
	// such line was counted damaged).
	"latches":   CapLatches,
	"trans":     CapTrans,
	"grants":    CapGrants,
	"mem":       CapMem,
	"memclerks": CapMemClerks,
	"conns":     CapConns,
	"workers":   CapWorkers,
	"rg":        CapRG,
	"perfctr":   CapPerfctr,
	"pendingio": CapPendingIO,
	"agdetail":  CapAGDetail,
	"facts":     CapFacts,
	"factsdb":   CapFactsDB,
	"factscfg":  CapFactsCfg,
}

// NotServedKinds are the kinds the writer can record that the reader never serves, each
// with the reason. A line of such a kind is skipped and counted as "not served", never as
// damaged. qtext (BL-1131 decision): the scrubbed statement text of the busiest query
// hashes. It is written to its own file (bb-sqlq-<hour>.ndjson, TextSamplePath), the pull
// plan refuses that file, and no chart, MCP tool or CLI reads it: it stays on the server
// for a person who opens the file there. If a qtext line ever turns up in a numbers file
// it is still not decoded, so statement text can never reach a series or a row.
var NotServedKinds = map[string]string{
	qtextKind: "scrubbed statement text: kept on the server, never served",
}

// WrittenKinds lists every kind the writer can put on a sample line, sorted: the
// Standard samplers and every registered extra, the text sampler included. The reader's
// guard test walks it, so a new kind is either read back or named in NotServedKinds.
func WrittenKinds() []string {
	seen := map[string]bool{}
	registryMu.Lock()
	for _, e := range registry {
		seen[e.kind] = true
	}
	registryMu.Unlock()
	extraMu.Lock()
	for _, e := range extraRegistry {
		seen[e.kind] = true
	}
	extraMu.Unlock()
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ValidQHash checks the fixed fingerprints, including recordings that predate
// the optional plan fingerprint.
func ValidQHash(q QHash) bool {
	return qHashRe.MatchString(q.Hash) && (q.PlanHash == "" || qHashRe.MatchString(q.PlanHash))
}

// ValidHealthEvent says whether e is a bb:health entry the writer could have stored:
// a fixed kind, a plausible time and a duration inside the writer's bound.
func ValidHealthEvent(e HealthEvent) bool {
	switch e.Kind {
	case HealthDeadlock:
		if e.Ms != 0 {
			return false
		}
	case HealthLongWait:
		if e.Ms <= healthLongWaitMs {
			return false
		}
	default:
		return false
	}
	return !e.T.IsZero() && e.Ms < healthMaxMs
}

// ValidWaitType says whether s is a wait type the writer could have stored: the
// strict C9 shape, or the fixed sentinel for running requests.
func ValidWaitType(s string) bool {
	return s == WaitTypeRunning || waitTypeRe.MatchString(s)
}

// maxSessionID is the largest session id the engine reports: session_id and
// blocking_session_id are smallint in sys.dm_exec_requests.
const maxSessionID = 32767

// zeroQueryHash is the 8-byte "no hash" value the bb:requests statement uses for
// a blocker that has no running statement. It is turned into "unknown" (nil).
const zeroQueryHash = "0x0000000000000000"

// ValidRequests says whether r is a bb:requests row the writer could have stored:
// the wait type, and (BL-815) the head-blocker identity. A session id is 1 to
// 32767, a query hash is the strict 0x plus 16 hex digits and is never the
// all-zero hash (that is stored as nil), and a hash with no session id is
// impossible because the two come out of one packed value. Both fields nil is the
// normal case, and exactly what a recording from before BL-815 decodes to. The
// writer's own decode calls normalizeHeadBlocker, which ends in this same check.
func ValidRequests(r Requests) bool {
	if !ValidWaitType(r.WaitType) {
		return false
	}
	if !validMaintenance(r) {
		return false
	}
	if r.HeadSessionID == nil {
		return r.HeadQueryHash == nil
	}
	if *r.HeadSessionID < 1 || *r.HeadSessionID > maxSessionID {
		return false
	}
	if r.HeadQueryHash == nil {
		return true
	}
	return qHashRe.MatchString(*r.HeadQueryHash) && !strings.EqualFold(*r.HeadQueryHash, zeroQueryHash)
}

// validMaintenance checks the BL-819 pair: a count no larger than the group, and a
// percent in 0..100 that only exists beside a non-zero count.
func validMaintenance(r Requests) bool {
	if r.MaintOps > r.Tasks {
		return false
	}
	if r.MaintMaxPct == nil {
		return true
	}
	p := *r.MaintMaxPct
	return r.MaintOps > 0 && p >= 0 && p <= 100
}

// normalizeHeadBlocker checks the head-blocker identity the statement returned and
// maps the all-zero hash (a blocker with no running statement) to nil, so
// "unknown" has exactly one stored form. Fixed error only: no value leaks.
func normalizeHeadBlocker(r *Requests) error {
	if r.HeadSessionID == nil && r.HeadQueryHash != nil {
		return errHeadBlocker
	}
	normalized := *r
	if normalized.HeadQueryHash != nil && strings.EqualFold(*normalized.HeadQueryHash, zeroQueryHash) {
		normalized.HeadQueryHash = nil
	}
	if !ValidRequests(normalized) {
		return errHeadBlocker
	}
	*r = normalized
	return nil
}

// ValidWaiting says whether w is a bb:waiting row the writer could have stored. The
// writer's own Decode calls this same function, so reader and writer cannot drift.
func ValidWaiting(w Waiting) bool { return waitTypeRe.MatchString(w.WaitType) }

// ValidLockCount says whether l is a bb:locks row the writer could have stored: the
// type, mode and status are engine enums, kept only in their strict shapes. The writer's
// own Decode calls this same function.
func ValidLockCount(l LockCount) bool {
	return lockTypeRe.MatchString(l.Type) && lockModeRe.MatchString(l.Mode) && lockTypeRe.MatchString(l.Status)
}

// ValidSyncState says whether n is inside the availability-group state domain.
func ValidSyncState(n uint8) bool { return n <= agSyncStateMax }

// SamplePrefix and SampleSuffix frame the hourly file name: bb-sql-<hour>.ndjson.
const (
	SamplePrefix = "bb-sql-"
	SampleSuffix = ".ndjson"
)

// SampleHourLayout is the hour part of the file name.
const SampleHourLayout = hourLayout
