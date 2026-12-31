package blackbox

import (
	"strconv"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// B3 (read-only part): the SQL status in plain words, and the one next step. Nothing here connects to SQL, starts a
// service or runs a grant (rule C14: the Blackbox prints the grant, the owner runs it). The words come from two things
// that are already safe to read: the state of the SQL service, and the public status the SQL runner writes (the four
// fields of SQLStatus).
//
// Why no automatic start: a safe pre-check that the grant is in place would need an offline connect with the service
// account, and a start before the grant latches a denial that survives restarts (W8-03). Until that design is settled
// (docs/blackbox/WHOLE-STACK.md 4.2), the owner's grant and `enable-sql` stay the way in.

// Words of SQLWords.State: one fixed word for each situation.
const (
	SQLWordNotInstalled = "not-installed" // the SQL service is not there
	SQLWordNeedsGrant   = "needs-grant"   // installed, stopped (or refused): the owner runs the grant, then enable-sql
	SQLWordStarting     = "starting"      // the service is changing state
	SQLWordWorking      = "ok"            // running and the runner reports a good read
	SQLWordWaiting      = "waiting"       // running, but the runner is backing off or has no good read yet
	SQLWordTurnedOff    = "turned-off"    // running, the runner turned itself off after failures: owner action
	SQLWordUnknown      = "unknown"       // the service state could not be read
)

// SQLWords is the answer of `unravis-blackbox sql-status`.
type SQLWords struct {
	State string `json:"state"`
	Say   string `json:"say"`
	Next  string `json:"next,omitempty"` // the one command or action that moves it on
	// ShowGrant is true when the grant text is the useful next thing to show.
	ShowGrant bool       `json:"showGrant"`
	Service   string     `json:"service"`
	Runner    SQLStatus  `json:"runner"`
	LastOK    *time.Time `json:"lastOK,omitempty"`
	// Reason is the closed-set word of the last failed connect (connect, tls, login, timeout, query, other), empty when there is none (BL-811).
	Reason string `json:"reason,omitempty"`
	// Code is the fixed public code of the last failure (for example login-failed, permission, too-many-rights) and FailedAt its UTC time; both are omitted when empty.
	Code     string     `json:"code,omitempty"`
	FailedAt *time.Time `json:"failedAt,omitempty"`
	// Note is the fixed rights warning while the login can do more than the recorder needs. It is only a warning: recording goes
	// on and nothing has to change. Empty when there is none.
	Note string `json:"note,omitempty"`
}

// ReadSQLStatus reads the SQL runner's public status for the Blackbox at folder (see readSQLStatus for the rules).
func ReadSQLStatus(folder string, now time.Time) SQLStatus { return readSQLStatus(folder, now) }

// DescribeSQL turns the service state and the runner's public status into plain words. svcErr is a failure to read the
// service state. It is a pure function so the whole table is testable on any platform.
func DescribeSQL(svc SvcState, svcErr error, run SQLStatus) SQLWords {
	w := SQLWords{Service: svc.String(), Runner: run, LastOK: run.LastOK, Reason: run.Reason, Code: run.Code, FailedAt: run.FailedAt}
	if svcErr != nil {
		w.Service = "unknown"
		w.State, w.Say = SQLWordUnknown, "The SQL service could not be read. Run this as an administrator."
		return w
	}
	switch svc {
	case SvcNotInstalled:
		w.State = SQLWordNotInstalled
		w.Say = "Deep SQL recording is off: the SQL service is not installed."
		w.Next = "install-sql"
	case SvcStopped:
		w.State = SQLWordNeedsGrant
		w.Say = "The SQL service is installed and stopped. Run the grant in SSMS, then enable-sql."
		w.Next = "enable-sql"
		w.ShowGrant = true
	case SvcStartPending, SvcStopPending:
		w.State, w.Say = SQLWordStarting, "The SQL service is changing state. Read this again in a moment."
	case SvcRunning:
		switch {
		case run.State == bbsql.StateWaitingGrant:
			// The word stays needs-grant: every door already knows it, and the grant is still what is needed.
			w.State, w.Next, w.ShowGrant = SQLWordNeedsGrant, "enable-sql", true
			w.Say = "Waiting for the grant. Run it in SSMS: the SQL reader checks once an hour and starts the Standard checks by itself, or run enable-sql to start now."
			if run.FailedAt != nil {
				w.Say += " Last try: " + run.FailedAt.UTC().Format(time.RFC3339) + "."
			}
		case run.State == "denied":
			w.State = SQLWordNeedsGrant
			w.Next = "enable-sql"
			reason := run.Reason
			if reason != "" && !bbsql.ValidReason(reason) {
				reason = bbsql.ReasonOther
			}
			switch reason {
			case "":
				w.Say = "The SQL reader is latched off as denied, with no reason saved (an older version or a restart). Run enable-sql once; if it stops again the reason shows here."
				w.ShowGrant = true
			case bbsql.ReasonLogin:
				w.Say = "SQL refused the login. Run the grant in SSMS, then enable-sql."
				w.ShowGrant = true
			default:
				w.Say = "The SQL reader latched itself off (reason " + reason + "). " + SQLReasonSay(reason) + " Then enable-sql."
				w.ShowGrant = reason == bbsql.ReasonRights // a missing permission or too many rights is fixed by the grant
			}
		case run.State == "auto-off":
			w.State = SQLWordTurnedOff
			w.Say = "The SQL reader is switched off. Fix the cause shown, then run enable-sql."
			w.Next = "enable-sql"
		case run.Enabled && run.State == "on" && run.LastOK != nil:
			w.State, w.Say = SQLWordWorking, "SQL is being recorded."
		case run.State == "backing-off" && run.Failures >= bbsql.AutoOffFailures:
			w.State = SQLWordWaiting
			w.Say = "SQL has not answered for " + strconv.Itoa(run.Failures) + " reads in a row. The reader keeps trying every 15 minutes and starts recording again by itself when SQL answers. Check that SQL Server is running and that the port, instance and certificate are right."
			if s := SQLReasonSay(run.Reason); s != "" {
				w.Say += " Last reason: " + s
			}
		default:
			w.State = SQLWordWaiting
			w.Say = "The SQL service is running but has not had a good read yet (state " + safeWord(run.State) + ")."
		}
	default:
		w.State, w.Say = SQLWordUnknown, "The SQL service is in a state this version does not know."
	}
	if svc == SvcRunning && run.Enabled && bbsql.ValidRightsNote(run.Note) {
		w.Note = run.Note
	}
	return w
}

// safeWord keeps the runner's state word only when it is one of the fixed ones; anything else prints as "unknown".
func safeWord(s string) string {
	switch s {
	case "off", "on", "backing-off", "auto-off", "denied", bbsql.StateWaitingGrant:
		return s
	}
	return "unknown"
}

// SQLReasonSay is the one plain sentence for each failure reason word (BL-811). It is fixed text: an unknown or empty word gives "".
func SQLReasonSay(reason string) string {
	switch reason {
	case bbsql.ReasonConnect:
		return "The SQL Server did not accept the connection. Check the port or instance name and that SQL Server is running."
	case bbsql.ReasonTLS:
		return "The secure connection could not be trusted. Fetch the server certificate (sql-fetch-cert) and pin it."
	case bbsql.ReasonLogin:
		return "SQL Server refused the Windows login. Run the grant, then enable-sql."
	case bbsql.ReasonTimeout:
		return "The server did not answer the connection in time."
	case bbsql.ReasonQuery:
		return "Connected, but a check could not finish."
	case bbsql.ReasonRights:
		return "The SQL login is missing a permission the recorder needs, or has more rights than it allows. Check the grant."
	case bbsql.ReasonOther:
		return "The reader stopped for another reason."
	}
	return ""
}
