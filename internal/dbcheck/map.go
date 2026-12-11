package dbcheck

import (
	"net/http"

	"api-audit-explorer/internal/sqlaccess"
)

// FromSQLCode turns a code of the wizard's SQL connection test (dbhealth.ClassifyConnect) into a reason.
func FromSQLCode(code string) string {
	switch code {
	case "login_failed":
		return ReasonLoginRefused
	case "database":
		return ReasonWrongDatabase
	case "certificate":
		return ReasonCertificate
	case "tls":
		return ReasonTLS
	case "timeout":
		return ReasonTimeout
	case "network":
		return ReasonCannotReach
	case "windows_auth":
		return ReasonWindowsAuth
	}
	return ReasonFailed
}

// FromRecorderSQL turns the recorder's own SQL state (its sql-status, which signs in with the recorder's Windows login) and the
// reason it gave into a reason. An empty state means the recorder could not be asked: nothing is set up to check.
func FromRecorderSQL(state, reason string) string {
	switch state {
	case "ok":
		return ReasonOK
	case "needs-grant":
		// The recorder also says needs-grant for a refused login or a server it could not reach: only a missing right is "the sign-in works".
		switch reason {
		case "", "rights", "query":
			return ReasonPermissionMissing
		}
	case "", "turned-off":
		return ReasonNotSetUp
	}
	switch reason {
	case "connect":
		return ReasonCannotReach
	case "tls":
		return ReasonTLS
	case "login":
		return ReasonWindowsAuth
	case "timeout":
		return ReasonTimeout
	case "query":
		return ReasonPermissionMissing
	}
	return ReasonFailed
}

// FromRecorderMongo turns the recorder's own MongoDB state (its mongo-status: the saved read-only user it signs in with) into a
// reason. A state this build does not know, an empty one, "unknown" and "not-installed" mean nothing is set up to check.
func FromRecorderMongo(state string) string {
	switch state {
	case "ok", "no-credential-needed":
		return ReasonOK
	case "credential-needed", "auth-refused":
		return ReasonLoginRefused
	case "wide":
		return ReasonTooManyRights // legacy: the recorder no longer writes "wide" (rc.90 records and warns); only an old status file can say it
	case "denied":
		return ReasonPermissionMissing
	case "down":
		return ReasonCannotReach
	case "not-trusted":
		return ReasonFailed
	}
	return ReasonNotSetUp
}

// FromRecorderRedis turns the recorder's own Redis state (its redis-status: the saved password it signs in with, if any) into a
// reason. A state this build does not know, an empty one and "not-installed" mean nothing is set up to check.
func FromRecorderRedis(state string) string {
	switch state {
	case "ok", "no-password-needed":
		return ReasonOK
	case "password-needed", "password-refused":
		return ReasonLoginRefused
	case "denied":
		return ReasonPermissionMissing
	case "down":
		return ReasonCannotReach
	case "not-trusted":
		return ReasonFailed
	}
	return ReasonNotSetUp
}

// FromMongoCode turns a code of the wizard's MongoDB connection test (audit.ConnectionError) into a reason.
func FromMongoCode(code string) string {
	switch code {
	case "credentials_rejected":
		return ReasonLoginRefused
	case "permission_denied", "database_listing_failed":
		return ReasonPermissionMissing
	case "network_timeout":
		return ReasonTimeout
	case "connection_refused", "network_failure":
		return ReasonCannotReach
	case "dns_failure":
		return ReasonHostNotFound
	case "tls_failure", "handshake_failed":
		return ReasonTLS
	case "certificate_expired", "certificate_untrusted", "hostname_mismatch":
		return ReasonCertificate
	case "unsupported_version":
		return ReasonDriverTooOld
	}
	return ReasonFailed
}

// FromStatus is the reason for an answer of the wizard's own handler that carries no connect code: the saved source is
// missing, the limit was hit, the key keeper is down or the saved file is unreadable.
func FromStatus(status int, code string) string {
	switch {
	case code == "keeper-stopped" || code == "keeper-impostor":
		return ReasonKeeperDown
	case code == "keeper-busy" || code == "keeper-audit-busy":
		return ReasonBusy
	case code == "keeper-rate":
		return ReasonTooMany
	case status == http.StatusTooManyRequests:
		return ReasonTooMany
	case status == http.StatusNotFound:
		return ReasonNotSetUp
	case status == http.StatusServiceUnavailable:
		return ReasonUnavailable
	}
	return ReasonFailed
}

// FromSQLAccess is the reason for a SQL login that connected, from the access probe's verdict: ReasonOK when the
// Blackbox can read everything it needs with a login that holds no more than it accepts.
func FromSQLAccess(rep sqlaccess.Report) string {
	switch rep.Verdict {
	case sqlaccess.VerdictReady:
		return ReasonOK
	case sqlaccess.VerdictNeedsGrant:
		return ReasonPermissionMissing
	case sqlaccess.VerdictTooMany:
		return ReasonTooManyRights // legacy: the access probe no longer returns this verdict (rc.90: extra rights are a warning on the rights check)
	}
	return ReasonFailed
}
