package coverage

import (
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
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
	// Door names the door that holds recorded rows but cannot read them (the MCP overview reads no recording): recorded and not
	// readable then says recorded_not_exposed instead of claiming anything about the rows. Empty when the door reads the files itself.
	Door       string
	HostStale  bool
	SQLStale   bool
	AgeSeconds int64
	Truncated  bool
	// Locked says the SQL service's sample files are there but this account may not open them: no rows read then says nothing about
	// what was recorded, nor that the service is down.
	Locked bool
	Now    time.Time
	// WindowEnd is the end of the window that was read. A window that ended well before Now is history: the recording being old
	// now says nothing about the rows inside it, so staleness only counts for a live window. Zero means live (the safe side).
	WindowEnd time.Time
}

// liveWindowSlack is how long after its end a window still counts as live (the coverage staleness limit).
const liveWindowSlack = 5 * time.Minute

// windowIsLive reports whether the window read reaches up to now, within the staleness limit.
func (in SQLStateInput) windowIsLive() bool {
	return in.WindowEnd.IsZero() || in.Now.IsZero() || in.Now.Sub(in.WindowEnd) <= liveWindowSlack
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
	// Setting is what is off (disabled) and Missing the right that is missing (insufficient_permissions): fixed words, never a secret.
	Setting string `json:"setting,omitempty"`
	Missing string `json:"missing,omitempty"`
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
	case ServiceNeedsGrant, "needs-grant", "denied", "too-many-rights", "waiting-grant":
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
	default: // not-recording and not-reported: the status page cannot tell turned off from stopped or not installed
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
	if !in.windowIsLive() {
		in.SQLStale, in.HostStale = false, false // a past window: how old the recording is now does not say the rows in it are missing
	}
	freshRows := in.Readable && in.RowCount > 0 && in.NewestAt != nil && !in.NewestAt.IsZero() && !in.SQLStale && !in.HostCountersOnly
	// Fresh rows beat a service word only when the service is working or cannot say, or when the window is past: for a live window a
	// refused login, a service turned off or a service not installed is the answer, not rows that may be old.
	if freshRows && (svc == ServiceWorking || svc == ServiceUnknown || !in.windowIsLive()) {
		ans, err = state.Observed(*in.NewestAt, in.RowCount)
	} else if lockedOut(in.Locked, in.RowCount, svc) {
		ans, err = state.InsufficientPermissions(sqlSampleFiles)
		ans.Say = sqlLockedSay
	} else {
		ans, err = sqlStateFromService(in, svc, age)
	}

	return finishSQLState(in, svc, profile, ans, err)
}

const (
	sqlSampleFiles = "sql_sample_files"
	sqlLockedSay   = "This account may not read the SQL samples: run the reader as an administrator or as SYSTEM."
)

// SQLLockedSay is the sentence for SQL sample files this account may not open, for a door that names no state.
const SQLLockedSay = sqlLockedSay

// lockedOut says whether locked sample files are the answer: nothing was read, and the service record does not already explain why
// there would be nothing (not installed, turned off, stopped, a missing grant).
func lockedOut(locked bool, rows int, svc string) bool {
	return locked && rows == 0 && (svc == ServiceUnknown || svc == ServiceWorking)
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
		case in.Recorded && !in.Readable && !in.HostCountersOnly && in.Door != "":
			ans, err = state.RecordedNotExposed(in.Door)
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

	say := sqlSay(ans)
	if in.HostCountersOnly && !in.Readable && !in.Truncated && !in.Locked {
		say += " Only host SQL counters (sqlHost) were recorded in this window; the SQL service wrote no rows."
	}

	return SQLStateOut{
		State:        ans.State,
		StateReason:  ans.Reason,
		Setting:      settingOf(ans),
		Missing:      ans.Missing,
		Say:          say,
		ServiceState: svc,
		Profile:      profile,
		Readable:     in.Readable,
	}
}

// settingOf is the setting of a disabled answer; no_data carries one too, but there nothing is off.
func settingOf(ans state.Answer) string {
	if ans.State != state.StateDisabled {
		return ""
	}
	return ans.Setting
}

// sqlSay is the sentence of a SQL answer: a disabled one names the setting and a refused one the missing right, each with the next step.
func sqlSay(ans state.Answer) string {
	const look = " unravis-blackbox sql-status on that server says more and prints the exact read-only rights to give."
	switch {
	case ans.State == state.StateDisabled && ans.Setting == "sql":
		return "SQL recording is switched off on this server (setting sql). Run unravis-blackbox sql-status there to see why."
	case ans.State == state.StateInsufficientPermissions && ans.Missing == sqlSampleFiles:
		return sqlLockedSay
	case ans.State == state.StateInsufficientPermissions && ans.Missing == bbsql.CodeTooManyRights:
		return "The SQL login holds more rights than the recorder accepts, so it stopped (" + ans.Missing + ")." + look
	case ans.State == state.StateInsufficientPermissions && (ans.Missing == bbsql.CodeLoginFailed || ans.Missing == bbsql.ReasonLogin || ans.Missing == "sql_login"):
		return "SQL Server refused the recorder's sign-in (" + ans.Missing + ")." + look
	case ans.State == state.StateInsufficientPermissions:
		return "The recorder's SQL login lacks a right it needs (" + ans.Missing + "): VIEW SERVER PERFORMANCE STATE, or VIEW SERVER STATE on SQL Server 2019 and older." + look
	}
	return ans.Say
}
