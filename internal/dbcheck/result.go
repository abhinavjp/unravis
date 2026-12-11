// Package dbcheck answers one question for a saved database source: does it work, and if not, what is the exact
// plain reason and the next step? It is the one place that holds the words and the closed list of reason codes for
// the SQL Server, Redis and MongoDB "Check connection" answer.
//
// Rules kept here:
//   - Read only. Redis sends AUTH, PING and INFO server and nothing else. SQL and MongoDB reuse the wizard's own
//     connection test (connect, version, list the databases the login can see) and the SQL access probe.
//   - The answer is built from fixed sentences. Host names, user names, passwords, driver text and server text never
//     reach it; only a reason code, a fixed sentence, a fixed next step and (for Redis and SQL) a version number.
//   - Nothing here stores or logs a password. The Redis password is used for one call and dropped.
package dbcheck

import (
	"net"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Budget is how long one check may take before it answers "timeout".
const Budget = 8 * time.Second

// budget is Budget; a test shortens it.
var budget = Budget

// Kinds.
const (
	KindSQL   = "sql"
	KindRedis = "redis"
	KindMongo = "mongo"
)

// Reason codes. The set is closed: the page maps each to its own words and nothing else ever reaches it.
const (
	ReasonOK                = "ok"
	ReasonNotSetUp          = "not_set_up"
	ReasonHostNotFound      = "host_not_found"
	ReasonCannotReach       = "cannot_reach"
	ReasonTimeout           = "timeout"
	ReasonBlockedAddress    = "blocked_address"
	ReasonLoginRefused      = "login_refused"
	ReasonWrongDatabase     = "wrong_database"
	ReasonTLS               = "tls"
	ReasonCertificate       = "certificate"
	ReasonPermissionMissing = "permission_missing"
	ReasonTooManyRights     = "too_many_rights"
	ReasonDriverTooOld      = "driver_too_old"
	ReasonWindowsAuth       = "windows_auth"
	ReasonNotRedis          = "not_redis"
	ReasonTooMany           = "too_many"
	ReasonKeeperDown        = "keeper_unavailable"
	ReasonBusy              = "busy"
	ReasonUnavailable       = "unavailable"
	ReasonFailed            = "failed"
)

// Next-step actions. The page maps each to a button; the label is ours and fixed.
const (
	ActionRetry          = "retry"
	ActionOpenServer     = "open-wizard-server"
	ActionOpenLogin      = "open-wizard-login"
	ActionOpenSecurity   = "open-wizard-security"
	ActionOpenDatabase   = "open-wizard-database"
	ActionChangeSaved    = "change-saved"
	ActionCopyFixScript  = "copy-fix-script"
	ActionAskServerAdmin = "ask-server-admin"
	ActionNone           = "none"
)

// NextStep is the one thing to do next.
type NextStep struct {
	Label  string `json:"label"`
	Action string `json:"action"`
}

// Result is the whole answer. OK is true only for ReasonOK.
type Result struct {
	OK         bool     `json:"ok"`
	Kind       string   `json:"kind"`
	ReasonCode string   `json:"reasonCode"`
	Plain      string   `json:"plain"`
	NextStep   NextStep `json:"nextStep"`
	// Fix is an additive hint: the one command or button that fixes the reason. Empty when nothing needs fixing.
	Fix string `json:"fix,omitempty"`
	// Warnings are things worth knowing that did not stop the check (for example a login with more rights than it needs).
	Warnings []Warning `json:"warnings,omitempty"`
	// Version is the server version number when the check read it (SQL Server, Redis). Never a name or an address.
	Version string `json:"version,omitempty"`
	// TookMs is how long the check ran, in milliseconds.
	TookMs int64 `json:"tookMs"`
}

// Warning is one fixed notice that travels with an answer that still passed.
type Warning struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// WideRightsCode is the stable code of the wide-rights warning on every surface.
const WideRightsCode = "wide-rights"

// WithWideRightsWarning adds the wide-rights warning to a passing answer. The text is the caller's fixed sentence.
func (r Result) WithWideRightsWarning(text string) Result {
	r.Warnings = append(r.Warnings, Warning{Code: WideRightsCode, Text: text})
	return r
}

// SQLServiceNotInstalledFix is the one next step when the recorder's SQL service is not installed.
const SQLServiceNotInstalledFix = "Install it with: unravis-blackbox setup-sql, or the Set up SQL recording button."

// SQLServiceNotInstalled reports the recorder check without implying that the typed server was contacted. The reason
// code is the unchanged not_set_up; only the sentence and the additive Fix say what was checked.
func SQLServiceNotInstalled(host string, port int) Result {
	res := Build(KindSQL, ReasonNotSetUp, "")
	res.Fix = SQLServiceNotInstalledFix
	res.Plain = "The recorder's SQL service is not installed on this PC, so it has not read SQL Server yet. " + res.Fix
	host = strings.TrimSpace(host)
	if host != "" && len(host) <= 255 && strings.IndexFunc(host, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".-_:[]", r)
	}) == -1 {
		if port > 0 && port <= 65535 {
			host = net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
		}
		res.Plain += " Requested address: " + host + "."
	} else if host == "" && port > 0 && port <= 65535 {
		res.Plain += " Requested port: " + strconv.Itoa(port) + "."
	}
	return res
}

var kindWord = map[string]string{KindSQL: "SQL Server", KindRedis: "Redis", KindMongo: "MongoDB"}

// Word is the product name for a kind, as the sentences use it.
func Word(kind string) string {
	if w, ok := kindWord[kind]; ok {
		return w
	}
	return "The database"
}

const vpnHint = " If this server is only reachable over the company network, connect the VPN first."

// loginStep is the next step for a refused sign-in: SQL Server and MongoDB keep their saved sign-in, Redis asks again.
func loginStep(kind string) NextStep {
	if kind == KindRedis {
		return NextStep{"Enter the password again", ActionOpenLogin}
	}
	return NextStep{"Change the saved sign-in", ActionChangeSaved}
}

// Build makes the answer for a kind and a reason from the fixed sentences. An unknown reason becomes ReasonFailed.
func Build(kind, reason, version string) Result {
	w := Word(kind)
	res := Result{Kind: kind, ReasonCode: reason, Version: version}
	switch reason {
	case ReasonOK:
		res.OK = true
		res.Plain = "Works. " + w + " answered and accepted the sign-in."
		res.NextStep = NextStep{"Check again", ActionRetry}
	case ReasonNotSetUp:
		res.Plain = "This database is not set up yet, so there is nothing to check."
		res.NextStep = NextStep{"Set it up", ActionOpenServer}
	case ReasonHostNotFound:
		res.Plain = "This computer cannot find a server with that name. The name may have a typo, or it only exists on the company network." + vpnHint
		res.NextStep = NextStep{"Fix the server name", ActionOpenServer}
	case ReasonCannotReach:
		res.Plain = "Nothing answered at that address and port. The server may be switched off, the port may be wrong, or a firewall is in the way." + vpnHint
		res.NextStep = NextStep{"Check the server and port", ActionOpenServer}
	case ReasonTimeout:
		res.Plain = "The server did not answer within 8 seconds. It may be busy, or a firewall may be silently blocking the port." + vpnHint
		res.NextStep = NextStep{"Try again", ActionRetry}
	case ReasonBlockedAddress:
		res.Plain = "That address is a special one (not a normal server), so this check will not connect to it."
		res.NextStep = NextStep{"Fix the server name", ActionOpenServer}
	case ReasonLoginRefused:
		res.Plain = w + " was reached, but it refused the sign-in. The user name or password is wrong, or the password has expired."
		res.NextStep = loginStep(kind)
	case ReasonWrongDatabase:
		res.Plain = "The sign-in works, but this login is not allowed to open that database, or the database name is wrong."
		res.NextStep = NextStep{"Change the database name", ActionOpenDatabase}
	case ReasonTLS:
		res.Plain = "The server was reached, but the secure (encrypted) connection could not be set up. The Encrypt setting may not match what the server expects."
		res.NextStep = NextStep{"Change the security setting", ActionOpenSecurity}
	case ReasonCertificate:
		res.Plain = "The server's security certificate is not trusted by this computer. It may be self-made, expired, or issued for another name."
		res.NextStep = NextStep{"Review the certificate setting", ActionOpenSecurity}
	case ReasonPermissionMissing:
		res.Plain = "The sign-in works, but the database refused a read the recorder needs."
		res.NextStep = NextStep{"Copy the fix for the server admin", ActionCopyFixScript}
	case ReasonTooManyRights:
		// rc.90: kept for old pages and files. It is a warning, not a refusal: nothing needs to change.
		res.Plain = "The sign-in works. This login can do more than read, which is only a warning: Unravis still only reads."
		res.NextStep = NextStep{"Check again", ActionRetry}
	case ReasonDriverTooOld:
		res.Plain = "The server was reached, but its version is one this app cannot read yet."
		res.NextStep = NextStep{"Ask the server admin about the version", ActionAskServerAdmin}
	case ReasonWindowsAuth:
		res.Plain = "Windows sign-in did not work. This PC or account may not be allowed on that server."
		res.NextStep = NextStep{"Use a SQL login instead", ActionChangeSaved}
	case ReasonNotRedis:
		res.Plain = "Something answered, but not like Redis. The port may belong to another program, or Redis may need a secure (TLS) connection."
		res.NextStep = NextStep{"Check the port", ActionOpenServer}
	case ReasonTooMany:
		res.Plain = "Too many checks in the last minute. Nothing was sent to the server."
		res.NextStep = NextStep{"Wait a minute, then try again", ActionRetry}
	case ReasonKeeperDown:
		res.Plain = "The saved password is kept by the key keeper, and it is not running right now, so nothing could be checked."
		res.NextStep = NextStep{"Restart Unravis, then try again", ActionRetry}
	case ReasonBusy:
		res.Plain = "Another check of this source is already running. Wait for it to finish."
		res.NextStep = NextStep{"Try again", ActionRetry}
	case ReasonUnavailable:
		res.Plain = "The saved connections could not be read on this computer, so nothing could be checked."
		res.NextStep = NextStep{"Open the saved connections", ActionChangeSaved}
	default:
		res.ReasonCode = ReasonFailed
		res.Plain = "The check did not work, and the reason is not one this app can name. Check the server name, the port and the sign-in."
		res.NextStep = NextStep{"Open the setup", ActionOpenServer}
	}
	return res
}
