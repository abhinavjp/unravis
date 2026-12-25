package statuscards

import (
	"errors"
	"strings"

	"api-audit-explorer/internal/blackbox"
)

// The step-by-step fix help of a card (BBST-7) and the scripts behind it. The grant, Redis and MongoDB scripts are the recorder program's own
// text (internal/blackbox), the same text the window shows. The service-start script and the steps lived only in the window; this file is now
// their Go source, and fix_drift_test.go fails when the window copy and this file differ.

// The databases that have a fix script, and the reasons an SQL Server card can ask for one.
const (
	KindSQL   = "sql"
	KindRedis = "redis"
	KindMongo = "mongo"

	WhyGrant   = "grant"
	WhyStopped = "stopped"
)

// Kinds lists the databases a fix script exists for, in card order.
var Kinds = []string{KindSQL, KindRedis, KindMongo}

// Fix is one fix help: the steps a person does and the text they run. The script holds a placeholder or a prompt, never a password.
type Fix struct {
	Kind   string   `json:"kind"`
	Why    string   `json:"why"`
	Steps  []string `json:"steps"`
	Script string   `json:"script"`
}

// stoppedScript starts the recorder's own SQL service only when it is not already running. Safe to run twice.
const stoppedScript = "# Run in PowerShell as an administrator.\n# Safe to run again: the service is started only when it is stopped.\n$svc = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue\nif ($svc -and $svc.Status -ne 'Running') { Start-Service -Name 'UnravisBlackboxSql' }"

var stepsGrant = []string{"Open SQL Server Management Studio. Sign in as an admin.", "Copy the script and run it there. It gives the recorder’s login the right to read.", "Come back here and check again."}
var stepsStopped = []string{"Open PowerShell as an administrator.", "Copy the script and run it there. It starts the recorder’s SQL service only when it is stopped.", "Come back here and check again."}
var stepsRedis = []string{"Open redis-cli as an administrator. Choose a password of your own and keep it to yourself.", "Copy the script, replace the placeholder with that password, and run it. Never type the password into Unravis here.", "Come back here, press Change the whole connection, type the password there, and check again."}
var stepsMongo = []string{"Open mongosh as an administrator.", "Copy the script and run it. mongosh asks you for the new user’s password, so it is never written in the script.", "Come back here and check again."}

// The steps an admin does on another server, where Unravis cannot act (copy/blackboxWhyCopy.ts). Backticks are left out, as the window's copy text does
// (the drift test strips them from the window copy before it compares).
var adminSteps = map[string][]string{
	KindSQL: {
		"On that server, open a command prompt as an administrator and run unravis-blackbox install-sql. It installs the SQL reader stopped and prints the grant.",
		"In SSMS, as a SQL Server admin, run the grant below. It lets the reader's own Windows login read SQL Server. It never changes your data.",
		"Back at the prompt, run unravis-blackbox enable-sql. Then run unravis-blackbox sql-status. It shows where things stand.",
		"Press Check again here. This card changes once the Blackbox reports SQL Server.",
	},
	KindRedis: {
		"If Redis has no password, there is nothing to set up. The Blackbox reads it as it is. Run unravis-blackbox redis-status on that server to see where it stands.",
		"If Redis needs a password, open redis-cli as an administrator and run the lines below. They make a read-only user. Replace PASTE_A_PASSWORD with a password of your own.",
		"As an administrator on that server, run unravis-blackbox set-redis-password and give it that password on standard input. It tests it and saves it sealed. It is never printed.",
		"Press Check again here.",
	},
	KindMongo: {
		"On that server, open mongosh as an administrator and run the lines below. They make a read-only role and user. mongosh asks for the new user's password.",
		"On that server, as an administrator, run unravis-blackbox set-mongo-credentials --mongo-address host:port --credential-stdin. Give it the user and password as JSON on standard input. It tests them and saves them sealed. They are never printed.",
		"Run unravis-blackbox mongo-status to see where it stands. Then press Check again here.",
	},
}

// ErrUnknownFix is the answer for a kind or reason that has no script.
var ErrUnknownFix = errors.New("no fix script for that database")

// ErrBadLogin is the answer for a SQL login name that cannot be written into a script safely (blackbox.SQLGrantScriptFor), or a login given
// for anything but the SQL Server grant.
var ErrBadLogin = errors.New("the login name cannot be written into the script")

// FixForLogin is FixFor for a recorder that signs in with the SQL login named login (FID-24): the grant then names that login, as a
// bracketed identifier, and creates nothing. An empty login is FixFor.
func FixForLogin(kind, why, login string) (Fix, error) {
	if login == "" {
		return FixFor(kind, why)
	}
	if kind != KindSQL || (why != "" && why != WhyGrant) {
		return Fix{}, ErrBadLogin
	}
	script, ok := blackbox.SQLGrantScriptFor(login)
	if !ok {
		return Fix{}, ErrBadLogin
	}
	return Fix{Kind: kind, Why: WhyGrant, Steps: stepsGrant, Script: script}, nil
}

// FixFor returns the fix help of one database. why is only read for SQL Server ("grant", the default, or "stopped"); the other databases have one script.
func FixFor(kind, why string) (Fix, error) {
	switch kind {
	case KindSQL:
		switch why {
		case "", WhyGrant:
			return Fix{Kind: kind, Why: WhyGrant, Steps: stepsGrant, Script: blackbox.SQLGrantScript}, nil
		case WhyStopped:
			return Fix{Kind: kind, Why: WhyStopped, Steps: stepsStopped, Script: stoppedScript}, nil
		}
	case KindRedis:
		if why == "" || why == KindRedis {
			return Fix{Kind: kind, Why: KindRedis, Steps: stepsRedis, Script: blackbox.RedisAclScript()}, nil
		}
	case KindMongo:
		if why == "" || why == KindMongo {
			return Fix{Kind: kind, Why: KindMongo, Steps: stepsMongo, Script: blackbox.MongoAclScript()}, nil
		}
	}
	return Fix{}, ErrUnknownFix
}

// loginArg is a SQL login as one argument of the command line: bare when it is ASCII letters, digits and _ . @ -, in double quotes when
// it also has spaces, and the word NAME otherwise. A quote, a backslash (it escapes the closing quote), a dollar, a percent, a leading
// dash or @ (PowerShell splatting), a non-ASCII letter (a code page can map one to a quote) or a control character would change the
// command; the login itself is in the status answer's recorder block, sqlLogin.
func loginArg(login string) string {
	plain, spaced := login != "", false
	for _, r := range login {
		switch {
		case r == ' ':
			spaced = true
		case r == '_' || r == '.' || r == '@' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
		default:
			plain = false
		}
	}
	switch {
	case !plain || strings.HasPrefix(login, "-") || strings.HasPrefix(login, "@") || strings.TrimSpace(login) != login:
		return "NAME"
	case spaced:
		return `"` + login + `"`
	}
	return login
}

// fixCommand is the command line that prints the script of a card, for the card's own "fix" line.
func fixCommand(kind, why string) string {
	c := "unravis blackbox fix-script " + kind
	if kind == KindSQL && why == WhyStopped {
		c += " --why stopped"
	}
	return c
}
