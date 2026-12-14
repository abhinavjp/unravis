package sqlserver

import (
	"context"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/textio"
	"api-audit-explorer/internal/join"
)

// The system_health session records wait_info only for lock waits over 30 s
// and latch waits over 15 s (and wait_info_external for preemptive waits over
// 5 s). A shorter wait never appears, so absence is worded with this
// threshold and never as "SQL was not waiting" (R8-B2).
const (
	XEName = "sql-xe"
	// XESource is the source name used in §6.6 wordings.
	XESource = "system_health"
	// XEThreshold is SourceQuality.Threshold for every XE import (card P3).
	XEThreshold = "lock waits over 30 s, latch waits over 15 s and preemptive waits over 5 s"
	// XEAbsenceThreshold is the threshold phrase of the R8-B2 absence wording.
	XEAbsenceThreshold = XEThreshold
)

// Event kinds emitted by the XE importer.
const (
	KindWait        = "wait"
	KindDiagnostics = "diagnostics"
	KindError       = "error"
	KindNonYielding = "non-yielding"
	KindDeadlock    = "deadlock"
	KindCall        = "call"
	KindBlocked     = "blocked-process"
	KindAttention   = "attention"
)

// xeKinds is the allowlist of system_health event names, plus two completed-call
// events (rpc_completed, sql_batch_completed) that system_health does not
// capture; they come only from a custom session export. Any other event name
// is counted (Rows) but not imported.
var xeKinds = map[string]string{
	"wait_info":                              KindWait,
	"wait_info_external":                     KindWait,
	"sp_server_diagnostics_component_result": KindDiagnostics,
	"error_reported":                         KindError,
	"scheduler_monitor_non_yielding_ring_buffer_recorded":      KindNonYielding,
	"scheduler_monitor_non_yielding_iocp_ring_buffer_recorded": KindNonYielding,
	"scheduler_monitor_non_yielding_rm_ring_buffer_recorded":   KindNonYielding,
	"xml_deadlock_report":    KindDeadlock,
	"rpc_completed":          KindCall,
	"sql_batch_completed":    KindCall,
	"blocked_process_report": KindBlocked,
	"attention":              KindAttention,
}

// xeScrubFragments: a header whose letters and digits contain any of these
// quarantines the file (unscrubbed-column). The card's list is sql_text,
// statement, input_buffer, xml_report, client_hostname, username,
// nt_username and database_name; the extra fragments close obvious variants
// (deadlock and blocked-process reports, raw event_data XML, query plans,
// batch text, principal and application names, error message text). The R12
// DBA dry run confirms or extends this list before any real export.
var xeScrubFragments = []string{
	"sqltext", "statement", "inputbuffer", "xmlreport", "clienthostname", "username", "ntusername", "databasename",
	"report", "xml", "eventdata", "hostname", "text", "queryplan", "showplan", "principal", "clientappname",
	"appname", "message", "login",
}

// xeRoles maps a normalised header (lower case, runs of other characters
// collapsed to "_") to the field it fills. Every other column is dropped.
var xeRoles = map[string]string{
	"timestamp_utc":         "ts",
	"name":                  "event",
	"event_name":            "event",
	"event":                 "event",
	"wait_type":             "wait_type",
	"duration":              "duration",
	"duration_ms":           "duration",
	"duration_us":           "duration_us",
	"duration_microseconds": "duration_us",
	"component":             "component",
	"state":                 "state",
	"state_desc":            "state",
	"error_number":          "error",
	"error":                 "error",
	"severity":              "severity",
	"server_instance_name":  "host",
}

var xeAttrs = map[string]bool{
	"event": true, "wait_type": true, "wait_class": true, "component": true, "state": true,
	"error_number": true, "sql_severity": true,
}

// xeWaitTimestampIsEnd: wait_info and wait_info_external fire when the wait
// completes, so the row time is the end and the start is time - duration.
const xeWaitTimestampIsEnd = true

const (
	gapXEWaitStart = "wait start is the event time minus its duration (wait_info fires when the wait ends)"
	gapXERetention = "system_health keeps a small rolling file target; an interval outside the export's coverage was not recorded"
	gapXEOther     = "system_health events of other types were counted, not imported"
	// gapXENoSeverity: error_reported rows with no severity value carry severity "unknown".
	gapXENoSeverity = "some error_reported rows have no severity value; their severity is unknown"
)

type xeImporter struct{}

// NewXE returns the system_health Extended Events CSV importer ("sql-xe").
func NewXE() importer.Importer { return xeImporter{} }

func (xeImporter) Name() string { return XEName }

func (xeImporter) AllowedAttrs() map[string]bool {
	out := make(map[string]bool, len(xeAttrs))
	for k := range xeAttrs {
		out[k] = true
	}
	return out
}

func (xeImporter) DefaultLimits() importer.Limits {
	return importer.Limits{MaxBytes: 512 << 20, MaxRows: 2_000_000, MaxLineBytes: 64 << 10, MaxFields: 4096, MaxRejectFraction: 0.05}
}

// normHeader lower-cases a header and collapses every run of characters other
// than letters and digits into one "_" ("timestamp (UTC)" -> "timestamp_utc").
func normHeader(h string) string {
	var b strings.Builder
	us := false
	for _, r := range strings.ToLower(strings.TrimSpace(h)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			us = false
			continue
		}
		if !us && b.Len() > 0 {
			b.WriteByte('_')
			us = true
		}
	}
	return strings.TrimSuffix(b.String(), "_")
}

// scrubKey keeps letters and digits only, for fragment matching.
func scrubKey(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// unscrubbed returns the first scrub fragment the header contains, or "". The
// fragment is one of our own fixed names, so it is safe to report as the column.
func unscrubbed(header string) string {
	k := scrubKey(header)
	for _, f := range xeScrubFragments {
		if strings.Contains(k, f) {
			return f
		}
	}
	return ""
}

func splitHeader(line string) []string {
	parts := strings.Split(line, ",")
	for i, p := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(p), `"`)
	}
	return parts
}

// Detect scores a CSV whose header has timestamp_utc and an event-name
// column. App Insights exports (itemType, operation_Id) score 0.
func (xeImporter) Detect(head []byte, fileName string) int {
	lines := firstLines(headText(head), 1)
	if len(lines) == 0 {
		return 0
	}
	roles := map[string]bool{}
	for _, h := range splitHeader(lines[0]) {
		n := normHeader(h)
		if n == "itemtype" || n == "operation_id" {
			return 0
		}
		if r, ok := xeRoles[n]; ok {
			roles[r] = true
		}
	}
	if !roles["ts"] {
		return 0
	}
	score := 30
	if roles["event"] {
		score += 40
	}
	if roles["wait_type"] || roles["component"] || roles["duration"] {
		score += 20
	}
	if strings.HasSuffix(strings.ToLower(fileName), ".csv") {
		score += 10
	}
	return score
}

// xeTimeLayouts accept datetime2(7) as fn_xe_file_target_read_file returns
// it, with a space or "T" separator and an optional "Z". Go accepts any
// fractional digits after the seconds.
var xeTimeLayouts = []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04:05Z", "2006-01-02T15:04:05Z", "2006-01-02T15:04:05-07:00", "2006-01-02 15:04:05-07:00"}

func parseUTCField(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	for _, l := range xeTimeLayouts {
		t, err := time.Parse(l, v)
		if err != nil {
			continue
		}
		if _, off := t.Zone(); off != 0 {
			return time.Time{}, false // a "UTC" field carrying a non-zero offset is not trusted
		}
		if t.IsZero() {
			return time.Time{}, false // 0001-01-01 00:00:00 is the unset time
		}
		return t.UTC(), true
	}
	return time.Time{}, false
}

func waitClass(waitType string) string {
	w := strings.ToUpper(waitType)
	switch {
	case strings.HasPrefix(w, "LCK_"):
		return "lock"
	case strings.Contains(w, "LATCH"):
		return "latch"
	case strings.HasPrefix(w, "PREEMPTIVE_"):
		return "preemptive"
	}
	return "other"
}

// Parse reads a system_health CSV. A scrub-list column or a missing
// timestamp_utc refuses the file before any row is read.
func (x xeImporter) Parse(ctx context.Context, r io.Reader, opts importer.Options, emit func(evidence.Event) error) (importer.Report, error) {
	lim := effectiveLimits(opts.Limits, x.DefaultLimits())
	s := newSink(ctx, XEName, opts, lim, emit)
	s.rep.Quality = evidence.SourceQuality{Threshold: XEThreshold, TimezoneRule: clock.RuleUTCField}
	s.rep.FieldRules = map[string]string{"timestamp_utc": clock.RuleUTCField}
	if err := ctx.Err(); err != nil {
		return s.rep, err
	}
	br, _, err := sniffed(importer.LimitReader(r, lim.MaxBytes))
	if err != nil {
		return s.rep, err
	}
	// textio bounds every decoded line (LimitError "line-bytes") and record
	// before encoding/csv buffers it. An empty file is textio.ErrEmpty, passed
	// through as is (a shared value, never modified).
	csvr, _, err := textio.NewCSV(br, textio.CSVOptions{MaxFields: lim.MaxFields, MaxLine: lim.MaxLineBytes})
	if err != nil {
		return s.rep, err
	}
	header := csvr.Header()
	for _, h := range header {
		if f := unscrubbed(h); f != "" {
			return s.rep, &importer.QuarantineError{Reason: importer.ReasonUnscrubbedColumn, Column: f}
		}
	}
	col := map[string]int{}
	for i, h := range header {
		role, ok := xeRoles[normHeader(h)]
		if !ok {
			continue
		}
		if _, dup := col[role]; dup {
			// normHeader of a header in xeRoles is one of our own names.
			return s.rep, &importer.QuarantineError{Reason: importer.ReasonUnsupportedFormat, Column: normHeader(h)}
		}
		col[role] = i
	}
	if _, ok := col["ts"]; !ok {
		return s.rep, &importer.QuarantineError{Reason: importer.ReasonUnsupportedFormat, Column: "timestamp_utc"}
	}
	if _, ok := col["event"]; !ok {
		return s.rep, &importer.QuarantineError{Reason: importer.ReasonUnsupportedFormat, Column: "name"}
	}
	_, hostCol := col["host"]
	picked := ""
	if opts.Host != nil {
		picked = opts.Host.Label
	}
	if !hostCol && picked == "" {
		return s.rep, importer.ErrUnknownHost
	}
	observed := map[string]string{} // raw name -> label, within this parse only
	filer := importer.NewHostFiler(opts)
	cell := func(rec []string, role string) string {
		i, ok := col[role]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}

	var other, waits, noSeverity bool
	badRun := 0
	for {
		rec, line, err := csvr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			// A RowError (field count, broken quoting, bad text) rejects the
			// row; anything else (a limit, a read error) ends the import.
			var re importer.RowError
			if !errors.As(err, &re) {
				return s.rep, err
			}
			if rerr := s.row(); rerr != nil {
				return s.rep, rerr
			}
			if re.Line < 1 {
				re.Line = line
			}
			s.reject(re.Line, re.Reason)
			if badRun++; badRun > 1000 {
				return s.rep, &importer.QuarantineError{Reason: importer.ReasonRejectFraction}
			}
			continue
		}
		badRun = 0
		if err := s.row(); err != nil {
			return s.rep, err
		}
		ts, ok := parseUTCField(cell(rec, "ts"))
		if !ok {
			s.reject(line, importer.ReasonBadTime)
			continue
		}
		host := picked
		if hostCol {
			raw := cell(rec, "host")
			if raw != "" && !validHostCell(raw) {
				s.reject(line, importer.ReasonUnsupportedFormat)
				continue
			}
			label, known := observed[raw]
			if !known {
				// The raw name goes to Report.ObservedHosts only; the error
				// never names it.
				if err := s.rep.Observe(raw); err != nil {
					return s.rep, err
				}
				// A host column needs the host list. Each name is filed by
				// importer.HostFiler: a listed name (or a full name whose first
				// label is listed) takes its listed host; an unlisted name goes
				// under the picked host only on the explicit import and for one
				// machine only. A name listed under another host than the one
				// picked refuses the file, as does an empty cell.
				if opts.Hosts == nil || raw == "" {
					return s.rep, importer.ErrUnknownHost
				}
				hint, ferr := filer.File(raw)
				if ferr != nil || (picked != "" && hint.Label != picked) {
					return s.rep, importer.ErrUnknownHost
				}
				label = hint.Label
				observed[raw] = label
			}
			host = label
		}
		// Every XE attribute is typed: an allowlisted event name, a vocabulary
		// token, a fixed word or a number. A cell that is none of these (a
		// formula such as =HYPERLINK(...), free text) rejects the row; it is
		// never stored, and never silently dropped (f0-deviations M2).
		name := strings.ToLower(cell(rec, "event"))
		if !isToken(name, 80) {
			s.reject(line, importer.ReasonUnsupportedFormat)
			continue
		}
		kind, known := xeKinds[name]
		if !known {
			s.seen(ts)
			other = true
			continue
		}
		e := evidence.Event{Kind: kind, Host: host, Start: ts, End: ts, TZRule: clock.RuleUTCField, Attrs: map[string]string{"event": name}}
		switch kind {
		case KindWait:
			e.Severity = "warning"
			wt := cell(rec, "wait_type")
			switch {
			case isToken(wt, 60):
				e.Attrs["wait_type"] = strings.ToUpper(wt)
				e.Attrs["wait_class"] = waitClass(wt)
			case wt == "":
				e.Attrs["wait_class"] = "other"
			default:
				s.reject(line, importer.ReasonUnsupportedFormat)
				continue
			}
			if d := cell(rec, "duration"); d != "" {
				ms, err := strconv.ParseFloat(d, 64)
				if err != nil || ms < 0 || math.IsNaN(ms) || math.IsInf(ms, 0) || ms > 7*24*3600*1000 {
					s.reject(line, importer.ReasonBadNumber)
					continue
				}
				e.DurationMs, e.Unit = ptr(ms), "ms"
				if xeWaitTimestampIsEnd {
					e.Start = ts.Add(-time.Duration(ms * float64(time.Millisecond)))
				}
			}
			waits = true
		case KindDiagnostics:
			c := cell(rec, "component")
			st := strings.ToLower(cell(rec, "state"))
			if (c != "" && !isToken(c, 40)) || (st != "" && !isToken(st, 40)) {
				s.reject(line, importer.ReasonUnsupportedFormat)
				continue
			}
			if c != "" {
				e.Attrs["component"] = strings.ToLower(c)
			}
			switch st {
			case "clean":
				e.Severity = "info"
			case "warning":
				e.Severity = "warning"
			case "error":
				e.Severity = "error"
			default:
				st = "unknown"
			}
			e.Attrs["state"] = st
		case KindError:
			if v := cell(rec, "error"); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					s.reject(line, importer.ReasonBadNumber)
					continue
				}
				e.Attrs["error_number"] = strconv.Itoa(n)
			}
			if v := cell(rec, "severity"); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 25 {
					s.reject(line, importer.ReasonBadNumber)
					continue
				}
				e.Attrs["sql_severity"] = strconv.Itoa(n)
				e.Severity = sqlSeverity(n)
			} else {
				// No severity value: say so, never leave it looking like a low one.
				e.Attrs["sql_severity"] = "unknown"
				noSeverity = true
			}
		case KindCall:
			e.Severity = "info"
			if d := cell(rec, "duration_us"); d != "" {
				us, err := strconv.ParseFloat(d, 64)
				if err != nil || us < 0 || math.IsNaN(us) || math.IsInf(us, 0) || us > 7*24*3600*1e6 {
					s.reject(line, importer.ReasonBadNumber)
					continue
				}
				ms := us / 1000
				e.DurationMs, e.Unit = ptr(ms), "ms"
				e.Start = ts.Add(-time.Duration(ms * float64(time.Millisecond)))
			}
		case KindBlocked:
			e.Severity = "warning"
		case KindAttention:
			e.Severity = "warning"
		case KindNonYielding:
			e.Severity = "error"
		case KindDeadlock:
			e.Severity = "warning"
		}
		// A start that falls on the zero time reads as unset and would abort the import.
		if e.Start.IsZero() {
			s.reject(line, importer.ReasonBadTime)
			continue
		}
		// Coverage grows with the row time only. The start of a wait is derived from a
		// duration the importer cannot check, so it never widens coverage.
		s.seen(ts)
		if err := s.put(e, line, 0); err != nil {
			return s.rep, err
		}
	}
	s.rep.KnownGaps = append(s.rep.KnownGaps, gapXERetention)
	if waits {
		s.rep.KnownGaps = append(s.rep.KnownGaps, gapXEWaitStart)
	}
	if other {
		s.rep.KnownGaps = append(s.rep.KnownGaps, gapXEOther)
	}
	if noSeverity {
		s.rep.KnownGaps = append(s.rep.KnownGaps, gapXENoSeverity)
	}
	return s.finish()
}

// Statement is one §6.6 sentence about an audit interval and a SQL source.
// Label is Symptom or Correlation only; Correlation only for a unique join.
type Statement struct {
	Text       string
	Label      string
	Class      evidence.JoinClass
	Candidates []string
}

func qualifiesWait(e evidence.Event) bool { return e.Source == XEName && e.Kind == KindWait }

func waitPhrase(class string) string {
	switch class {
	case "lock", "latch", "preemptive":
		return class + " wait"
	}
	return "wait"
}

// XEStatement words what system_health shows for one stalled audit interval.
// A unique overlapping wait gives OverlapUnique (Correlation); several give
// OverlapAmbiguous and are never counted. With no overlapping wait it gives
// the threshold wording (R8-B2), or the gap wording when the export has
// coverage that does not include the interval. It never says that SQL was
// not waiting, nor that the API waited for SQL.
func XEStatement(iv join.Interval, events []evidence.Event, q evidence.SourceQuality, tol join.Tolerance) Statement {
	m := join.Overlap([]join.Interval{iv}, events, tol, qualifiesWait)[0]
	st := Statement{Class: m.Class, Candidates: m.Candidates, Label: audit.EvidenceSymptom}
	switch m.Class {
	case evidence.JoinUnique:
		for _, e := range events {
			if e.EvidenceID != m.Candidates[0] {
				continue
			}
			secs := e.End.Sub(e.Start).Seconds()
			if e.DurationMs != nil {
				secs = *e.DurationMs / 1000
			}
			st.Text = evidence.OverlapUnique(XESource, waitPhrase(e.Attrs["wait_class"]), secs)
			st.Label = audit.EvidenceCorrelation
		}
	case evidence.JoinAmbiguous:
		st.Text = evidence.OverlapAmbiguous(len(m.Candidates))
	default:
		// The threshold wording needs the whole interval inside the export's coverage.
		slack := tol.Total()
		if q.CoverageFirst == nil || q.CoverageLast == nil ||
			iv.Start.Before(q.CoverageFirst.Add(-slack)) || iv.End.After(q.CoverageLast.Add(slack)) {
			st.Text = evidence.NotObservedGap("the " + XESource + " export does not cover the whole interval")
		} else {
			st.Text = evidence.NotObservedThreshold(XESource, XEAbsenceThreshold)
		}
	}
	return st
}
