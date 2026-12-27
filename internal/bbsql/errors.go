// errors.go is the C10 classifier: every driver failure becomes one fixed
// code with a fixed sentence. The Error type lives in conn.go (Code + fixed
// Message); driver text, instance names and login names are never copied into
// a code or message. The number/phrase approach follows dbhealth's
// ClassifyConnect pattern but is written fresh for the Blackbox.
package bbsql

import (
	"context"
	"errors"
	"slices"
	"strings"

	mssql "github.com/microsoft/go-mssqldb"
)

// Fixed C10 codes. CodeConnectTimeout ("timeout") is the driver/connect
// timeout; CodeTimeout ("query-timeout", conn.go) is the C4 query budget.
const (
	CodeLoginFailed    = "login-failed"
	CodeDatabase       = "database"
	CodePermission     = "permission"
	CodeConnectTimeout = "timeout"
	CodeNetwork        = "network"
	CodeTLS            = "tls"
	CodeTooManyRights  = "too-many-rights"
	CodeDiskLow        = "disk-low"
	CodeFailed         = "failed"
	CodeNotSupported   = "not-supported"
)

// fixedStatementQueryError handles the version-specific column binding before
// the driver error is scrubbed. SQL Server 2016 and earlier lack timestamp_utc.
func fixedStatementQueryError(ctx context.Context, text string, err error) error {
	var se mssql.Error
	if text == stmtDeadlocks && ctx.Err() == nil && errors.As(err, &se) && se.Number == 207 {
		// The text pin makes error 207 mean one thing: timestamp_utc is missing
		// (SQL Server 2016 and earlier). The message text is localized, so it is
		// not tested.
		return &Error{CodeNotSupported, "Deadlock event timestamps are not supported on this SQL Server version."}
	}
	if queryStoreStatement(text) && ctx.Err() == nil && errors.As(err, &se) && se.Number == 207 {
		return &Error{CodeNotSupported, "Query Store is not supported on this SQL Server version."}
	}
	if slices.Contains([]string{stmtFacts, stmtFactsDumps, stmtFactsOS, stmtFactsDB, stmtFactsDBOld}, text) && ctx.Err() == nil && errors.As(err, &se) && se.Number == 207 {
		return &Error{CodeNotSupported, "Some server facts are not supported on this SQL Server version."}
	}
	return fixedQueryError(ctx, err)
}

// classified returns the fixed sentence for a code; nothing is built from
// driver text.
func classified(code string) *Error {
	switch code {
	case CodeLoginFailed:
		return &Error{code, "The server refused this login."}
	case CodeDatabase:
		return &Error{code, "The login cannot open the database."}
	case CodePermission:
		return &Error{code, "The login is missing a permission it needs."}
	case CodeConnectTimeout:
		return &Error{code, "The server did not answer in time."}
	case CodeNetwork:
		return &Error{code, "The local SQL Server could not be reached."}
	case CodeTLS:
		return &Error{code, "The secure connection could not be set up."}
	case CodeTooManyRights:
		return ErrTooManyRights
	default:
		return &Error{CodeFailed, "The SQL operation failed."}
	}
}

// Classify maps any error to a fixed-code *Error. Already-fixed errors pass
// through unchanged; driver errors match on SQL Server numbers first and
// stable phrases second. The raw text is read for matching only — it is never
// stored, wrapped or surfaced.
func Classify(err error) *Error {
	if err == nil {
		return nil
	}
	var fixed *Error
	if errors.As(err, &fixed) {
		return fixed
	}
	var se mssql.Error
	if errors.As(err, &se) {
		switch se.Number {
		case 18401, 18451, 18461, 17142, 17188, 6005:
			// BL-1505: SQL Server is starting, stopping, paused, in single user mode or running its upgrade scripts after a
			// patch. It words these as "Login failed", but the login is fine and the server lets it in again by itself, so
			// this is an outage to retry, never a refused login (which stops the recorder until a person turns it on).
			return classified(CodeNetwork)
		case 18456:
			switch se.State {
			case 13: // the service is paused
				return classified(CodeNetwork)
			case 38, 40: // the database the login opens is not available yet
				return classified(CodeDatabase)
			}
			return classified(CodeLoginFailed)
		case 18452, 18488, 18487:
			return classified(CodeLoginFailed)
		case 4060, 4064, 911:
			return classified(CodeDatabase)
		case 229, 230, 262, 297, 916, 15151, 15247:
			return classified(CodePermission)
		case -2:
			return classified(CodeConnectTimeout)
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return classified(CodeConnectTimeout)
	}
	m := strings.ToLower(err.Error()) // matching only; never surfaced
	switch {
	case strings.Contains(m, "login failed"):
		return classified(CodeLoginFailed)
	case strings.Contains(m, "cannot open database"):
		return classified(CodeDatabase)
	case strings.Contains(m, "permission"):
		return classified(CodePermission)
	case strings.Contains(m, "timeout") || strings.Contains(m, "deadline"):
		// Before the TLS words: "tls: handshake timeout" is a server that did
		// not answer, not a certificate problem (BL-811).
		return classified(CodeConnectTimeout)
	case strings.Contains(m, "certificate") || strings.Contains(m, "x509") ||
		strings.Contains(m, "tls") || strings.Contains(m, "handshake") || strings.Contains(m, "encryption"):
		return classified(CodeTLS)
	case strings.Contains(m, "no such host") || strings.Contains(m, "lookup") ||
		strings.Contains(m, "connection refused") || strings.Contains(m, "unreachable") ||
		strings.Contains(m, "dial") || strings.Contains(m, "unable to open tcp") || strings.Contains(m, "network"):
		return classified(CodeNetwork)
	}
	return classified(CodeFailed)
}

// Failure reasons (BL-811): the closed set of words status.json and
// `sql-status` show for the last failed connect. They are coarser than the C10
// codes on purpose: a person can act on them, and none of them can carry a
// host, a user, a password or driver text.
const (
	ReasonConnect = "connect" // refused, unreachable, wrong port
	ReasonTLS     = "tls"     // the certificate is not trusted, or the secure handshake failed
	ReasonLogin   = "login"   // the Windows login was denied
	ReasonTimeout = "timeout" // a connect or dial guard ran out
	ReasonQuery   = "query"   // connected, but a statement failed or its budget ran out
	ReasonRights  = "rights"  // the login lacks a permission, or has more rights than the recorder allows
	ReasonOther   = "other"
)

// FailReasons lists the closed set, in the order documents show it.
var FailReasons = []string{ReasonConnect, ReasonTLS, ReasonLogin, ReasonTimeout, ReasonQuery, ReasonRights, ReasonOther}

// ValidCode reports whether s is one of the package's fixed public codes.
func ValidCode(s string) bool {
	_, ok := reasonByCode[s]
	return ok
}

// ValidReason reports whether s is one of the closed reason words.
func ValidReason(s string) bool {
	for _, r := range FailReasons {
		if s == r {
			return true
		}
	}
	return false
}

// reasonByCode maps every fixed code to its reason word. A test fails when a
// Code* constant is missing here, so a new code cannot ship without a word. A
// permission or rights-ceiling failure is not "login": the Windows login got
// in, it just may not do what the sampler asks.
var reasonByCode = map[string]string{
	CodeRemoteTarget:    ReasonOther,
	CodeConnect:         ReasonConnect,
	CodeNotAllowed:      ReasonOther,
	CodeTimeout:         ReasonQuery,
	CodeQuery:           ReasonQuery,
	CodeLoginFailed:     ReasonLogin,
	CodeDatabase:        ReasonLogin,
	CodePermission:      ReasonRights,
	CodeConnectTimeout:  ReasonTimeout,
	CodeNetwork:         ReasonConnect,
	CodeTLS:             ReasonTLS,
	CodeTooManyRights:   ReasonRights,
	CodeDiskLow:         ReasonOther,
	CodeFailed:          ReasonOther,
	CodeFolder:          ReasonOther,
	CodeLoginInvalid:    ReasonOther,
	CodeLoginUnreadable: ReasonOther,
	CodeDiskUnreadable:  ReasonOther,
	CodeWriteFailed:     ReasonOther,
	CodeNotSupported:    ReasonOther,
	CodeTrustNotThisPC:  ReasonOther, // a refused request (the skip is for this PC only), not a failed connection
	// SWP-1129-3: an impostor on the port is "SQL Server could not be reached" to the person (it will be retried), not a login
	// problem: nothing was sent to it.
	CodeListenerNotTrusted: ReasonConnect,
}

// ReasonOf turns any failure into one reason word. connectPhase is true only
// while the connection is being opened: "timeout" and "connect" belong to that
// phase alone. A statement that ran out of its budget, or a connection that
// dropped mid-query, is "query" (the owner's rule: limit load, not duration; a
// slow reply is not a failure of reach). The raw error is read for
// classification only and is never kept.
func ReasonOf(err error, connectPhase bool) string {
	if err == nil {
		return ""
	}
	code := Classify(err).Code
	r, ok := reasonByCode[code]
	if !ok {
		r = ReasonOther
	}
	// A failed rights proof is "rights" unless its public code already says the
	// login was refused or the server did not answer.
	if IsCeilingFailure(err) && code != CodeLoginFailed && code != CodeTimeout && r != ReasonTimeout && r != ReasonConnect && r != ReasonLogin {
		r = ReasonRights
	}
	if !connectPhase && (r == ReasonConnect || r == ReasonTimeout) {
		return ReasonQuery
	}
	return r
}
