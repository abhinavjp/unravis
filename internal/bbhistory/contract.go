// Package bbhistory is the one engine behind every historical Blackbox read (BL-1211, packets H0 and H2): an absolute UTC range
// [from, to) of one server's recordings, every collector, paged by cursor, with a coverage answer per collector in a closed
// vocabulary. The contract is history.v1 (docs/blackbox/HISTORY-CONTRACT.md).
//
// It reads through the existing readers (clioffline.ReadWindow over blackbox.ReadSamples, blackbox.ReadSQLSamplesFor) one UTC hour at
// a time and never holds the window in memory. A missing hour is never healthy and never zero: it carries a status word.
package bbhistory

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/clioffline"
)

// Contract is the version word every request and answer carries.
const Contract = "history.v1"

// Bounds is the boundary rule, echoed in every answer: a sample at exactly From is in, a sample at exactly To is not.
const Bounds = "[)"

// The closed status vocabulary. Every span of every collector carries exactly one of these words.
const (
	// StatusData: the collector has readings in the span.
	StatusData = "data"
	// StatusNoEvents: the collector was recorded and held nothing to report (an event collector with no event).
	StatusNoEvents = "no_events"
	// StatusNeverRecorded: the span is before this recording existed.
	StatusNeverRecorded = "never_recorded"
	// StatusCollectorOff: the recording ran but this collector was not recording (not ticked, service off, or told off by the caller).
	StatusCollectorOff = "collector_off"
	// StatusCollectionFailed: the recording should hold the span and does not (a failed read of the collector, a gap, a file that cannot be read,
	// or a read that stopped before reaching it).
	StatusCollectionFailed = "collection_failed"
	// StatusExpired: the recording held the span and housekeeping removed it.
	StatusExpired = "expired"
	// StatusRestricted: the collector is not served to this caller (policy, or a folder this account may not read).
	StatusRestricted = "restricted"
)

// ReasonNotApplicable is the fixed reason of a collector_off span whose samples said the collector does not apply on this PC (the recorder's
// absent list, BL-1230): not installed here, not a failure.
const ReasonNotApplicable = "not-applicable"

// Statuses lists the closed vocabulary.
func Statuses() []string {
	return []string{StatusData, StatusNoEvents, StatusNeverRecorded, StatusCollectorOff, StatusCollectionFailed, StatusExpired, StatusRestricted}
}

// Evidence words say what a status rests on.
const (
	EvidenceSample       = "sample"
	EvidenceSampleMiss   = "sample.missing"
	EvidenceManifest     = "manifest"
	EvidenceHousekeeping = "housekeeping"
	EvidenceConfig       = "config"
	EvidencePolicy       = "policy"
	EvidenceReader       = "reader"
	// EvidenceInferred: no record proves it. Reserved for an hour older than the oldest kept file with no removal record (the
	// manifest's event list holds at most 200 events). H1, the retention ledger, replaces it with proof.
	EvidenceInferred = "inferred"
	// EvidenceLedger: the manifest's removed-hours ledger (H1) names the hour. This is proof.
	EvidenceLedger = "ledger"
)

// Limits of one request. They are stated, not hidden: a bound that is hit is said in the read report.
const (
	DefaultPageLimit = 500
	MaxPageLimit     = 5000
	// MaxRange is the longest range one request may name. Retention is 1 to 365 days.
	MaxRange = 366 * 24 * time.Hour
	// DefaultPageBytes is the most a page's rows may add up to (their JSON size).
	DefaultPageBytes = 1 << 20
	// DefaultReadBytes is the most input the whole read may take from recording files (the server read budget).
	DefaultReadBytes = 128 << 20
	// DefaultWallCap is the read wall cap (the existing server read timeout).
	DefaultWallCap = 40 * time.Second
	// DefaultRequestWall and DefaultRequestBytes bound one whole request over all its servers (each server also has WallCap and MaxReadBytes).
	// A server the request budget leaves no room for is answered collection_failed with the reason "request-budget".
	DefaultRequestWall  = 90 * time.Second
	DefaultRequestBytes = 256 << 20
)

// Request is a history.v1 request for one server (the engine reads one; fan-out over servers is packet H4).
type Request struct {
	Contract string `json:"contract"`
	Range    Range  `json:"range"`
	// Collectors names what to read: main groups ("cpu", "procs", "redis", ...), SQL kinds ("sqlDmv.qhash", ...), or ["*"] (or empty) for all.
	Collectors []string `json:"collectors,omitempty"`
	// View is "coverage", "timeline" or both; empty means both. Coverage needs a pass over the whole range, so it is given on the first page
	// only (empty cursor); a later page is the timeline alone.
	View []string `json:"view,omitempty"`
	Page PageReq  `json:"page,omitzero"`
}

// Range is [From, To) in UTC. Offsets in the request are converted to UTC.
type Range struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// PageReq is the paging part of a request.
type PageReq struct {
	Limit  int    `json:"limit,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}

// ParseRequest decodes a request strictly (unknown fields refused) and checks the contract word.
func ParseRequest(b []byte) (Request, *Error) {
	var r Request
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Request{}, &Error{Code: CodeBadRequest, Message: "The request is not valid history.v1 JSON: " + err.Error()}
	}
	if r.Contract != Contract {
		return Request{}, &Error{Code: CodeBadRequest, Message: `The request must say "contract":"history.v1".`}
	}
	return r, nil
}

// Error codes.
const (
	CodeBadRequest = "bad_request"
	CodeBusy       = "busy"
	CodeCancelled  = "cancelled"
)

// Error is a request the engine refused or could not start. A read that is cut short is not an error: it is told in the read report.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Response is a history.v1 answer.
type Response struct {
	Contract string         `json:"contract"`
	Range    RangeOut       `json:"range"`
	Servers  []ServerResult `json:"servers"`
	Timeline []Row          `json:"timeline,omitempty"`
	Page     PageOut        `json:"page"`
	// UntrustedStatementText is the one field that may carry SQL statement text, absent unless it was asked for by name through open doors.
	UntrustedStatementText *StatementText `json:"untrustedStatementText,omitempty"`
}

// RangeOut echoes the range in UTC with the boundary rule.
type RangeOut struct {
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Bounds   string    `json:"bounds"`
	TimeZone string    `json:"timeZone"`
	// ClippedTo is true when To was after now and was cut back to now: time that has not happened is not asked of the recording.
	ClippedTo bool `json:"clippedTo,omitempty"`
}

// PageOut says where the next page starts. NextCursor is empty on the last page.
type PageOut struct {
	NextCursor string `json:"nextCursor"`
	Rows       int    `json:"rows"`
	Bytes      int    `json:"bytes"`
}

// ServerResult is what one server's recording said for the range.
type ServerResult struct {
	Host string `json:"host,omitempty"`
	ID   string `json:"id,omitempty"`
	// Status is data when the server was read (the coverage says how completely), or collection_failed when it could not be (Reason says why:
	// unreachable, busy, manifest-unreadable). One server failing never fails the others.
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	// Complete is the one flag to read first: true when the recording was read without loss and no requested collector has a span the recording
	// lost (collection_failed, expired or never_recorded). collector_off, no_events and restricted do not make it false: they are not lost data.
	// A later page (no coverage) judges the read alone. A server that could not be read is never complete.
	Complete bool `json:"complete"`
	// RetainedFrom is the start of the oldest hour file the recording still holds (nil when it holds none).
	RetainedFrom *time.Time `json:"retainedFrom,omitempty"`
	// CoverageTo is set when the read stopped (read.stopped: byte-budget, reader-limit, time-cap or cancelled) before the end of the range: the
	// coverage spans reach this time only, and the hours from it to the end of the range were NOT READ. That says nothing about the recording
	// (it is not a failure and not an absence); ask again with from = coverageTo for the rest. Equal to the range start: not even the first
	// hour could be read, the server is answered collection_failed "read-stopped-<why>" and has no coverage.
	CoverageTo *time.Time `json:"coverageTo,omitempty"`
	Read       ReadInfo   `json:"read"`
	Coverage   []Coverage `json:"coverage,omitempty"`
}

// Coverage is one collector's answer for the range. It is given for every requested collector, even an empty one.
type Coverage struct {
	Collector string `json:"collector"`
	// Status is the one word for the collector over the whole range: data when it has readings anywhere in it, otherwise the leading missing
	// word (restricted, collection_failed, expired, never_recorded, collector_off, no_events). Complete tells whether the range is covered:
	// data with Complete false is partial and the spans say where it is not.
	Status   string        `json:"status"`
	Complete bool          `json:"complete"`
	Spans    []HistorySpan `json:"spans"`
}

// Span is a stretch of the range, whole UTC hours clipped to the range, with one status.
type HistorySpan struct {
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Status   string    `json:"status"`
	Reason   string    `json:"reason,omitempty"`
	Evidence string    `json:"evidence,omitempty"`
}

// ReadInfo is the read report: what was opened, what could not be read, and what stopped the read.
type ReadInfo struct {
	Files   int      `json:"files"`
	Samples int      `json:"samples"`
	Torn    []string `json:"torn,omitempty"`
	Dropped []string `json:"dropped,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Corrupt []string `json:"corrupt,omitempty"`
	Newer   bool     `json:"newer,omitempty"`
	// BytesRead is the input taken from recording files; ByteBudget is the most it may take.
	BytesRead  int64 `json:"bytesRead"`
	ByteBudget int64 `json:"byteBudget"`
	// PeakSamplesHeld is the most samples held in memory at once: one hourly file's, never the window's.
	PeakSamplesHeld int     `json:"peakSamplesHeld"`
	SQL             SQLInfo `json:"sql"`
	// Stopped is empty when the read reached the end it was asked for, else why it stopped: "byte-budget", "time-cap", "cancelled" or "page-full"
	// (a timeline-only page stops once its page and one more row are known).
	Stopped string `json:"stopped,omitempty"`
	// Complete is true when no file was lost, torn, corrupt, capped or cut and nothing stopped the read (page-full excepted).
	Complete bool `json:"complete"`
}

// SQLInfo is the SQL part of the read report (counts only; statement text is never read).
type SQLInfo struct {
	Files       int  `json:"files"`
	Samples     int  `json:"samples"`
	Missing     int  `json:"missing"`
	Dropped     int  `json:"dropped"`
	Corrupt     int  `json:"corrupt"`
	Torn        int  `json:"torn"`
	NotServed   int  `json:"notServed"`
	Locked      bool `json:"locked,omitempty"`
	Unsupported bool `json:"unsupported,omitempty"`
	Limited     bool `json:"limited,omitempty"`
}

// Row is one reading on the timeline, ordered by (T, Collector, Seq, Run) and by Server when several servers are merged (H4).
type Row struct {
	T         time.Time `json:"t"`
	Server    string    `json:"server,omitempty"`
	Collector string    `json:"collector"`
	Run       string    `json:"run,omitempty"`
	Seq       uint64    `json:"seq,omitempty"`
	// RecordID is stable for the same record and unique across servers (Options.RecordID, the Blackbox record id rule, when given).
	RecordID string `json:"recordId,omitempty"`
	// Values is the collector's own figures. A reading that was not taken is absent, never 0.
	Values map[string]any `json:"values"`
}

// Options are the engine's budgets and the caller's knowledge about collectors. The zero value takes the defaults.
type Options struct {
	// Now is the clock for clipping a range that reaches into the future (default time.Now).
	Now func() time.Time
	// MaxReadBytes bounds the input taken from recording files over the whole read (default DefaultReadBytes). Spent means the read stops and says so.
	MaxReadBytes int64
	// MaxPageBytes bounds one page's rows by JSON size (default DefaultPageBytes).
	MaxPageBytes int
	// WallCap bounds the whole read in time (default DefaultWallCap).
	WallCap time.Duration
	// Off names collectors the caller knows were off (today's settings: they say nothing about a time when the collector did record). It
	// only changes the word for hours with no reading, never hides a reading. Value is the reason word.
	Off map[string]string
	// Restricted names collectors this caller may not be served (policy). They are neither read nor listed in rows. Value is the reason word.
	Restricted map[string]string
	// RecordID makes a row's record id from the server key, the collector, the time and a discriminator (collector, run, seq). The server route gives
	// the Blackbox record id rule; the default is a plain colon-joined id.
	RecordID func(server, collector string, t time.Time, disc string) string
	// OnRead is asked for every chunk of bytes taken from a recording file (the ops reader's byte budget); false stops the read like a spent
	// MaxReadBytes. Nil means no extra budget.
	OnRead func(n int64) bool
	// RequestWall and RequestBytes bound the whole request over every server (defaults DefaultRequestWall and DefaultRequestBytes).
	RequestWall  time.Duration
	RequestBytes int64
	// TextDoors are the interfaces this answer goes out through (BL-1211 H10). Statement text is read only when every one of them is open in
	// internal/bbtextgate (none is, as shipped), the request names sqlDmv.qtext, and TextAudit is set. Empty means no statement text.
	TextDoors []bbtextgate.Door
	// TextAudit records one retrieval of statement text (counts only, never text or hashes) before it is handed out. An error withholds it.
	TextAudit func(context.Context, TextAudit) error
}

// qtextCollector is the SQL statement text collector. It is restricted unless the caller's doors are all open (statementtext.go).
const qtextCollector = "sqlDmv.qtext"

// mainCollectors are the groups one hourly file's samples carry, as the reader names them.
var mainCollectors = clioffline.GroupNames()

// sqlPrefix starts every SQL collector name.
const sqlPrefix = "sqlDmv."

// sqlAll names every SQL kind at once (what the docs, the help and the tools call plain sqlDmv).
const sqlAll = "sqlDmv"

// AllCollectors lists every collector name the engine knows, sorted: the main groups, the SQL kinds the reader serves, and the
// statement text collector (restricted unless its doors are open).
func AllCollectors() []string {
	out := append([]string(nil), mainCollectors...)
	for k := range bbsql.SampleKinds {
		out = append(out, sqlPrefix+k)
	}
	out = append(out, qtextCollector)
	sort.Strings(out)
	return out
}

func isSQL(c string) bool { return strings.HasPrefix(c, sqlPrefix) }

func validCollector(c string) bool {
	if isSQL(c) {
		if c == qtextCollector {
			return true
		}
		_, ok := bbsql.SampleKinds[strings.TrimPrefix(c, sqlPrefix)]
		return ok
	}
	return clioffline.ValidGroup(c)
}

// cursor is the position after the last row of a page. Q ties it to the query that made it.
type cursor struct {
	Q   string    `json:"q"`
	T   time.Time `json:"t"`
	C   string    `json:"c"`
	S   uint64    `json:"s"`
	Srv string    `json:"v,omitempty"`
	Run string    `json:"r,omitempty"`
	// Lost names the servers an earlier page could not read in full: their rows before this cursor are gone from the pages.
	Lost []string `json:"l,omitempty"`
}

func encodeCursor(c cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

var errCursor = errors.New("the cursor is not one this query gave")

func decodeCursor(s string) (cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursor{}, errCursor
	}
	var c cursor
	if json.Unmarshal(b, &c) != nil || c.Q == "" || c.T.IsZero() {
		return cursor{}, errCursor
	}
	return c, nil
}

// rowAfter says whether a row sorts after the cursor.
func (c cursor) rowAfter(t time.Time, srv, coll string, seq uint64, run string) bool {
	switch {
	case !t.Equal(c.T):
		return t.After(c.T)
	case srv != c.Srv:
		return srv > c.Srv
	case coll != c.C:
		return coll > c.C
	case seq != c.S:
		return seq > c.S
	default:
		return run > c.Run
	}
}

// MaxServers is the most servers one request may name.
const MaxServers = 16

func defaultRecordID(server, collector string, t time.Time, disc string) string {
	return server + ":" + collector + ":" + t.UTC().Format("20060102T150405.000000000Z") + ":" + disc
}
