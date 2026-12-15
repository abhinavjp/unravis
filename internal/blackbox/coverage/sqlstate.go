package coverage

import (
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox/state"
)

// Closed serviceState values for SQL coverage.
const (
	ServiceNotInstalled = "not_installed"
	ServiceNeedsGrant   = "needs_grant"
	ServiceWorking      = "working"
	ServiceTurnedOff    = "turned_off"
	ServiceStopped      = "stopped"
	ServiceUnknown      = "unknown"
)

// Closed profile values for SQL coverage.
const (
	ProfileStandard   = "standard"
	ProfileEverything = "everything"
	ProfileDeep       = "deep"
	ProfileUnknown    = "unknown"
)

// SQLStateInput is the door-agnostic set of facts used by both `unravis ops coverage`
// and MCP `blackbox_get_coverage` to compute the shared SQL coverage state.
type SQLStateInput struct {
	ServiceState     string
	SQLVerdict       string
	MissingGrant     string
	Profile          string
	Recorded         bool
	Readable         bool
	HostCountersOnly bool
	RowCount         int
	NewestAt         *time.Time
	LastOKAt         *time.Time
	Samples          int
	HostStale        bool
	SQLStale         bool
	AgeSeconds       int64
	Truncated        bool
	Now              time.Time
}

// SQLStateOut is the shared SQL state output carried on the `sql` coverage entry
// of both `unravis ops coverage` and MCP `blackbox_get_coverage`.
type SQLStateOut struct {
	State        state.State `json:"state"`
	StateReason  string      `json:"stateReason,omitempty"`
	Say          string      `json:"say"`
	ServiceState string      `json:"serviceState"`
	Profile      string      `json:"profile"`
	Readable     bool        `json:"readable"`
}

// NormalizeProfile returns one of standard, everything, deep, or unknown.
func NormalizeProfile(p string) string {
	switch p {
	case ProfileStandard, ProfileEverything, ProfileDeep:
		return p
	default:
		return ProfileUnknown
	}
}

// NormalizeServiceState maps SQL status/verdict words to the closed serviceState set.
func NormalizeServiceState(s string) string {
	switch s {
	case ServiceNotInstalled, "not-installed":
		return ServiceNotInstalled
	case ServiceNeedsGrant, "needs-grant", "denied", "too-many-rights":
		return ServiceNeedsGrant
	case ServiceWorking, "ok", "on", "ready":
		return ServiceWorking
	case ServiceTurnedOff, "turned-off", "auto-off", "off", "not-recording":
		return ServiceTurnedOff
	case ServiceStopped, "backing-off":
		return ServiceStopped
	default:
		return ServiceUnknown
	}
}

// VerdictServiceState maps an MCP SQL verdict word to the closed serviceState set.
func VerdictServiceState(verdict string) string {
	switch verdict {
	case "not-installed":
		return ServiceNotInstalled
	case "needs-grant", "too-many-rights", "denied":
		return ServiceNeedsGrant
	case "ready":
		return ServiceWorking
	case "not-recording":
		return ServiceTurnedOff
	default:
		return ServiceUnknown
	}
}

// SQLState computes the shared state, stateReason, say, serviceState, profile and readable
// fields for SQL coverage using only the evidence-checked constructors of internal/blackbox/state.
func SQLState(in SQLStateInput) SQLStateOut {
	svc := NormalizeServiceState(in.ServiceState)
	if svc == ServiceUnknown && in.SQLVerdict != "" {
		svc = VerdictServiceState(in.SQLVerdict)
	}
	profile := NormalizeProfile(in.Profile)

	age := in.AgeSeconds
	if age < 0 && in.NewestAt != nil && !in.Now.IsZero() {
		d := int64(in.Now.Sub(*in.NewestAt) / time.Second)
		if d < 0 {
			d = 0
		}
		age = d
	}

	var ans state.Answer
	var err error

	// Evidence beats the status word: fresh SQL rows in the window are observed whatever the service record says (the record may be
	// missing on a remote door, or lag the data). Rows that are old fall through to the service state below.
	freshRows := in.Readable && in.RowCount > 0 && in.NewestAt != nil && !in.NewestAt.IsZero() && !in.SQLStale && !in.HostCountersOnly
	if freshRows {
		ans, err = state.Observed(*in.NewestAt, in.RowCount)
	} else {
		ans, err = sqlStateFromService(in, svc, age)
	}

	return finishSQLState(in, svc, profile, ans, err)
}

// sqlStateFromService is the state when there are no fresh SQL rows: the service record and the window decide.
func sqlStateFromService(in SQLStateInput, svc string, age int64) (state.Answer, error) {
	var ans state.Answer
	var err error
	switch svc {
	case ServiceNotInstalled:
		ans, err = state.ServiceUnavailable("not_installed")
	case ServiceNeedsGrant:
		missing := strings.TrimSpace(in.MissingGrant)
		if missing == "" {
			missing = "sql_grant"
		}
		ans, err = state.InsufficientPermissions(missing)
	case ServiceTurnedOff:
		ans, err = state.Disabled("sql")
	case ServiceUnknown:
		ans, err = state.ServiceUnavailable("unknown")
	case ServiceStopped:
		if in.SQLStale || in.HostStale || age >= 0 {
			ans, err = state.StaleOrFailed(age, "stale")
		} else {
			ans, err = state.ServiceUnavailable("stopped")
		}
	case ServiceWorking:
		switch {
		case in.Readable && in.RowCount > 0 && in.NewestAt != nil && !in.NewestAt.IsZero() && !in.SQLStale && !in.HostCountersOnly:
			ans, err = state.Observed(*in.NewestAt, in.RowCount)
		case in.SQLStale || in.HostStale:
			ans, err = state.StaleOrFailed(age, "stale")
		case in.Truncated && !in.Readable:
			ans, err = state.StaleOrFailed(-1, "partial")
		case !in.HostCountersOnly && in.Samples > 0 && in.LastOKAt != nil && !in.LastOKAt.IsZero():
			ans, err = state.NoIncident(in.Samples, *in.LastOKAt)
		default:
			ans, err = state.NoData("sql")
		}
	default:
		ans, err = state.ServiceUnavailable("unknown")
	}

	return ans, err
}

// finishSQLState applies the evidence fallbacks and builds the output.
func finishSQLState(in SQLStateInput, svc, profile string, ans state.Answer, err error) SQLStateOut {
	// If a constructor refused for lack of evidence, fall back to no_data or stale_or_failed,
	// never to observed or no_incident.
	if err != nil {
		if in.Truncated {
			ans, _ = state.StaleOrFailed(-1, "partial")
		} else if in.SQLStale || in.HostStale {
			ans, _ = state.StaleOrFailed(-1, "stale")
		} else {
			ans, _ = state.NoData("sql")
		}
	}

	// Never report observed when the reader returned no SQL rows in this window.
	if !in.Readable && ans.State == state.StateObserved {
		ans, _ = state.NoData("sql")
	}

	say := ans.Say
	if in.HostCountersOnly && !in.Readable {
		say += " Only host SQL counters (sqlHost) were recorded in this window; the SQL service wrote no rows."
	}

	return SQLStateOut{
		State:        ans.State,
		StateReason:  ans.Reason,
		Say:          say,
		ServiceState: svc,
		Profile:      profile,
		Readable:     in.Readable,
	}
}
