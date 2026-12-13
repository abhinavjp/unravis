// Package tracingview is the read side of the Investigation timeline for the doors that are not the screen (the command line, the MCP tools
// and Code mode). It decodes the answer of the dashboard's own POST /api/cases/{id}/tracing route into plain Go types, says in words why a
// lane is empty or partial, and works out the suspect verdicts. It holds no case, opens no file and makes no request: the route builds the
// lanes (internal/server), this package only reads what the route answered.
//
// The wording here is the wording of the Tracing paper screen (web/src/lib/tracing/lanes.ts and sourceStates.ts), written once more in Go so a
// person at the command line and an AI tool read the same sentence a person at the screen reads.
package tracingview

import "time"

// Window is the window the answer is about, and the axis the bars sit on. The axis is floored to whole multiples of the bar width.
type Window struct {
	Start         time.Time `json:"start"`
	End           time.Time `json:"end"`
	AxisStart     time.Time `json:"axisStart"`
	AxisEnd       time.Time `json:"axisEnd"`
	BucketSeconds int       `json:"bucketSeconds"`
	Buckets       int       `json:"buckets"`
}

// Bucket is one bar of a lane. Errors and the timings are left out by the route when the lane has none.
type Bucket struct {
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	Count        int64     `json:"count"`
	Errors       *int64    `json:"errors,omitempty"`
	ClientErrors *int64    `json:"clientErrors,omitempty"`
	TimedCount   int64     `json:"timedCount,omitempty"`
	AvgMs        *float64  `json:"avgMs,omitempty"`
	P50Ms        *float64  `json:"p50Ms,omitempty"`
	P95Ms        *float64  `json:"p95Ms,omitempty"`
	MaxMs        *float64  `json:"maxMs,omitempty"`
	BusyMs       *float64  `json:"busyMs,omitempty"`
	Clipped      bool      `json:"clipped"`
	Complete     bool      `json:"complete"`
}

// Ref is one source the answer names.
type Ref struct {
	SourceID string `json:"sourceId"`
	Label    string `json:"label"`
	NoFile   bool   `json:"noFile,omitempty"`
	Capped   bool   `json:"capped,omitempty"`
}

// SourceState says, for one listed source, what the case holds for it (see internal/server/tracing_states.go).
type SourceState struct {
	SourceID string     `json:"sourceId"`
	State    string     `json:"state"`
	Importer string     `json:"importer,omitempty"`
	Files    int        `json:"files,omitempty"`
	Rows     int64      `json:"rows,omitempty"`
	From     *time.Time `json:"from,omitempty"`
	To       *time.Time `json:"to,omitempty"`
	Reason   string     `json:"reason,omitempty"`
	FileName string     `json:"fileName,omitempty"`
}

// Lane is one row of the Tracing paper: the API requests (audit), the database (sql) or the web server (iis). The events the route also
// sends are not read here: the bars carry every count, and the events are only the markers of the screen.
type Lane struct {
	Key               string     `json:"key"`
	Label             string     `json:"label"`
	State             string     `json:"state"`
	Origin            string     `json:"origin"`
	AsOf              time.Time  `json:"asOf"`
	Complete          bool       `json:"complete"`
	Truncated         bool       `json:"truncated"`
	ReasonCode        string     `json:"reasonCode"`
	Reason            string     `json:"reason"`
	Note              string     `json:"note,omitempty"`
	Scanned           int64      `json:"scanned"`
	Consistency       string     `json:"consistency"`
	Disabled          string     `json:"disabled,omitempty"`
	Sources           []Ref      `json:"sources"`
	Buckets           []Bucket   `json:"buckets"`
	Hidden            int        `json:"hidden"`
	ChunksTotal       int        `json:"chunksTotal,omitempty"`
	ChunksRead        int        `json:"chunksRead,omitempty"`
	ReadThrough       *time.Time `json:"readThrough,omitempty"`
	SourcesRead       []Ref      `json:"sourcesRead,omitempty"`
	SavedNotConnected []string   `json:"savedNotConnected,omitempty"`
	ImportedFrom      *time.Time `json:"importedFrom,omitempty"`
	ImportedTo        *time.Time `json:"importedTo,omitempty"`
	ImportedPartial   bool       `json:"importedPartial,omitempty"`
	BlockSeconds      int        `json:"blockSeconds,omitempty"`
	Since             *time.Time `json:"since,omitempty"`
	Estimates         bool       `json:"estimates,omitempty"`
}

// ReconnectFail is a saved audit database the app tried to open again and could not.
type ReconnectFail struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Action string `json:"action"`
}

// Response is the answer of POST /api/cases/{id}/tracing.
type Response struct {
	CaseID            string          `json:"caseId"`
	AsOf              time.Time       `json:"asOf"`
	Window            Window          `json:"window"`
	Truncated         bool            `json:"truncated"`
	MixedConsistency  bool            `json:"mixedConsistency"`
	AllLanesStored    bool            `json:"allLanesStored"`
	Warnings          []string        `json:"warnings"`
	Sources           []Ref           `json:"sources"`
	SourceStates      []SourceState   `json:"sourceStates"`
	Lanes             []Lane          `json:"lanes"`
	AuditSources      []Ref           `json:"auditSources,omitempty"`
	SavedNotConnected []string        `json:"savedNotConnected,omitempty"`
	ReconnectFailed   []ReconnectFail `json:"reconnectFailed,omitempty"`
}

// The lane keys and states of the route (internal/calltrace).
const (
	LaneAudit = "audit"
	LaneSQL   = "sql"
	LaneIIS   = "iis"

	StateEvents         = "events"
	StateNoneSeen       = "none-seen"
	StateNoData         = "no-data"
	StateClockUnchecked = "clock-unchecked"
	StateIncomplete     = "incomplete"
	StateOutOfRange     = "out-of-range"
)

// LaneName is the plain name of a lane, as the screen writes it.
func LaneName(key string) string {
	switch key {
	case LaneAudit:
		return "API requests (audit log)"
	case LaneSQL:
		return "Database (SQL Server)"
	case LaneIIS:
		return "Web server (IIS)"
	}
	return key
}
