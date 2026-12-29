package bbsource

import (
	"strings"
	"time"

	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/wincsv"
)

// A HTTP.sys request queue is named by its app pool, a client name that never reaches an event. So that the Investigation
// timeline can still say which pool was the busiest (BL-AUD-077, D-4 A), each queue figure carries the attribute "pool"
// with the same keyed "pool-<hex>" label the watched programs have (programs.go).

// KindHTTPPool marks that a file holds queue figures of one labelled pool, so a reader can offer the pools without
// scanning every figure. One per pool per file.
const KindHTTPPool = "http-queue-pool"

const idxHTTPPool = 1 << 26 // above every other base on a line

// poolLabel is the name-free label of one app pool, or "" when the case cannot make it.
func poolLabel(pool string, pseudonymize func(kind, value string) string) string {
	if strings.TrimSpace(pool) == "" {
		return ""
	}
	return programLabel("pool:"+pool, pseudonymize)
}

// httpPoolMarks returns one mark for each pool label of this sample that the file has not marked yet.
func httpPoolMarks(rs []reading, t time.Time, no int64, opts importer.Options, host string, nt *notes) (marks []evidence.Event) {
	for _, r := range rs {
		if r.pool == "" || nt.httpPools[r.pool] {
			continue
		}
		if nt.httpPools == nil {
			nt.httpPools = map[string]bool{}
		}
		nt.httpPools[r.pool] = true
		e := wincsv.NewEvent(opts, Name, no, idxHTTPPool+len(nt.httpPools))
		e.Kind, e.Host, e.Start, e.End = KindHTTPPool, host, t, t
		e.Severity, e.TZRule, e.Attrs = "info", clock.RuleUTCField, map[string]string{"instance": r.pool}
		marks = append(marks, e)
	}
	return marks
}
