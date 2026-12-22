// Package importer is the contract every offline file importer implements.
// Importers read one local file, drop what the privacy rules forbid at parse
// time, and emit evidence.Event rows. They make no network calls, never keep
// raw bytes and never put a cell, line or message into an error, report or
// log (plan §4).
package importer

import (
	"context"
	"io"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/evidence"
)

// HeadSize is how many leading bytes Detect and Sniff see.
const HeadSize = 64 << 10

// Importer parses one file format.
type Importer interface {
	Name() string                            // stable: "iis-w3c", "mongod-json", ...
	Detect(head []byte, fileName string) int // 0..100 over the first 64 KiB; 0 = not mine
	// Parse reads r to the end or until an error. The caller wraps r in
	// LimitReader(MaxBytes) and has run Sniff on the head (Collect does both);
	// Parse enforces rows, line length, fields and the per-row rules itself
	// and checks ctx at least every few thousand rows.
	Parse(ctx context.Context, r io.Reader, opts Options, emit func(evidence.Event) error) (Report, error)
	AllowedAttrs() map[string]bool
	DefaultLimits() Limits
}

// HostHint describes a host: the one the user picked for a file or one
// looked up in hosts.json.
type HostHint struct {
	Label, Role  string         // "web-a", "iis" | "sql" | "mongo" | "app"
	TZ           *time.Location // nil: host-local fields are refused
	LogicalCores int            // 0: per-process CPU left undivided and flagged
	Runtime      string         // "iis-10", "sql-2019", "mongod-7.0"
}

// Window restricts events to a UTC range. The zero value means no restriction.
type Window struct{ From, To time.Time } // UTC

// Contains reports whether t lies in the window: From is included, To is not ([From, To), the one rule of every door); an unset bound
// is open.
func (w Window) Contains(t time.Time) bool {
	return (w.From.IsZero() || !t.Before(w.From)) && !w.PastEnd(t)
}

// PastEnd reports whether an event starting at t begins at or after the end of the window (To is not included). An unset To is never
// passed. Importers that check the end by themselves use this one helper.
func (w Window) PastEnd(t time.Time) bool { return !w.To.IsZero() && !t.Before(w.To) }

// GapOutsideWindow is the known gap of an import that dropped events outside
// its Window.
const GapOutsideWindow = "events outside the chosen time window were not imported"

// Overlaps reports whether an event spanning [start, end] touches the window [From, To): it ends at or after From and starts before To;
// an unset bound is open. It is the rule importers use to honour
// Options.Window.
func (w Window) Overlaps(start, end time.Time) bool {
	return (w.From.IsZero() || !end.Before(w.From)) && !w.PastEnd(start)
}

// Options carry everything an importer may know besides the file bytes.
type Options struct {
	CaseID, ImportNonce, FileName string                                 // FileName: sanitised base name, display only
	Host                          *HostHint                              // host the user picked for this file, if any
	Hosts                         func(observed string) (HostHint, bool) // hosts.json lookup for names inside the file
	// AllowUnlistedHost is set by the explicit import only, where a person picked
	// this file's computer: a file-named computer the host list does not know is
	// then filed under the host the person picked (UnlistedFallback). Discovery
	// leaves it false: an unlisted name there is refused with ErrUnknownHost. The
	// old no-host-map path (Hosts == nil, importer unit tests) keeps the fallback.
	AllowUnlistedHost bool
	Limits            Limits
	Window            Window
	Pseudonymize      func(kind, value string) string // keyed per case; kind "user" | "client"
	Supplied          map[string]string               // owner-supplied quality, e.g. "slowms": "100"
	CookiePolicy      *CookiePolicy                   // nil: no cookie value is ever stored, even as a digest
}

// HostKey is the key a machine name is compared and counted under: lower-cased,
// trimmed of surrounding spaces, with one trailing dot dropped. It is the same
// normalisation hosts.Map.Lookup uses, so "WEB-X", "web-x " and "web-x." are one
// machine.
func HostKey(name string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
}

// LookupHost maps one machine name observed inside a file through the host map.
// It reports false when no host map is wired, when the map does not know the
// name and when the found hint carries no label. A name with a domain part
// ("web-b.corp.example.test") falls back to its short name ("web-b"), so a
// fully qualified spelling of a listed host resolves to the listed hint.
func (o Options) LookupHost(observed string) (HostHint, bool) {
	if o.Hosts == nil {
		return HostHint{}, false
	}
	if h, ok := o.Hosts(observed); ok && h.Label != "" {
		return h, true
	}
	if i := strings.IndexByte(observed, '.'); i > 0 {
		if h, ok := o.Hosts(observed[:i]); ok && h.Label != "" {
			return h, true
		}
	}
	return HostHint{}, false
}

// UnlistedFallback reports whether a machine name the host list does not know
// may be filed under the host the person picked: yes when no host map is wired
// (the importer unit-test path) and otherwise only when AllowUnlistedHost was
// set by the explicit import.
func (o Options) UnlistedFallback() bool {
	return o.Hosts == nil || o.AllowUnlistedHost
}

// CookiePolicy is the case's cookie allowlist and the key used to digest
// their values. Allowed holds lower-cased cookie names whose values may be
// stored as digests; HMACKey is exactly 32 bytes; the zero value stores nothing.
type CookiePolicy struct {
	Allowed []string
	HMACKey []byte
}

// MaxReportErrors is how many row errors a Report keeps.
const MaxReportErrors = 100

// MaxObservedHosts bounds Report.ObservedHosts; one more is an ErrLimit.
const MaxObservedHosts = 1000

// RowError is one rejected row. It holds a line number and a fixed reason,
// never row content, and is also usable as an error value.
type RowError struct {
	Line   int64
	Reason Reason
}

func (e RowError) Error() string {
	return "line " + strconv.FormatInt(e.Line, 10) + ": " + string(e.Reason)
}

// Report is what an importer learned about a file besides the events.
type Report struct {
	Importer                string
	Rows, Emitted, Rejected int64
	Errors                  []RowError // first 100 only
	ObservedHosts           []string   // raw names; the service maps or refuses them, never stores them
	HostLabels              []string   // labels the emitted events were filed under (distinct, sorted); set by the server's import run, not by importers
	First, Last             time.Time  // UTC coverage
	Quality                 evidence.SourceQuality
	FieldRules              map[string]string // field -> clock.Rule*
	KnownGaps               []string          // fixed sentences only

	observed map[string]struct{} // index over ObservedHosts for Observe
}

// Reject counts a rejected row and keeps the first MaxReportErrors of them.
func (r *Report) Reject(line int64, reason Reason) {
	r.Rejected++
	if len(r.Errors) < MaxReportErrors {
		r.Errors = append(r.Errors, RowError{Line: line, Reason: reason})
	}
}

// Observe records a raw host name once. It returns *LimitError past
// MaxObservedHosts distinct names.
func (r *Report) Observe(host string) error {
	if r.observed == nil || len(r.observed) != len(r.ObservedHosts) {
		// Rebuilt from the slice so a Report copied or filled by hand still works.
		r.observed = make(map[string]struct{}, len(r.ObservedHosts))
		for _, h := range r.ObservedHosts {
			r.observed[h] = struct{}{}
		}
	}
	if _, ok := r.observed[host]; ok {
		return nil
	}
	if len(r.ObservedHosts) >= MaxObservedHosts {
		return &LimitError{Limit: "hosts", Max: MaxObservedHosts, At: MaxObservedHosts + 1}
	}
	r.observed[host] = struct{}{}
	r.ObservedHosts = append(r.ObservedHosts, host)
	return nil
}

// Cover widens First and Last to include t (converted to UTC).
func (r *Report) Cover(t time.Time) {
	t = t.UTC()
	if r.First.IsZero() || t.Before(r.First) {
		r.First = t
	}
	if r.Last.IsZero() || t.After(r.Last) {
		r.Last = t
	}
}

// Rule records that field was converted to UTC by rule (clock.Rule*).
func (r *Report) Rule(field, rule string) {
	if r.FieldRules == nil {
		r.FieldRules = map[string]string{}
	}
	r.FieldRules[field] = rule
}

// Gap records one fixed known-gap sentence once.
func (r *Report) Gap(sentence string) {
	for _, g := range r.KnownGaps {
		if g == sentence {
			return
		}
	}
	r.KnownGaps = append(r.KnownGaps, sentence)
}
