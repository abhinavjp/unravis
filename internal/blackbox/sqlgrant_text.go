package blackbox

import (
	"strings"
	"unicode"

	"api-audit-explorer/internal/dbhealth"
)

// SQLGrantScript is the plain part of the owner-run SQL grant: what an administrator runs in SSMS so the recorder's own Windows
// login can read SQL Server. The Blackbox never runs it. The recorder program prints it (with a longer comment under it) and the
// Blackbox screen shows the same text for a Blackbox on another server, so there is one wording (BBFLOW-8).
const SQLGrantScript = `-- Run in SSMS as an admin. The Blackbox never runs this for you.
-- Safe to run again: the login is only created when it is missing, and a repeat GRANT changes nothing.
IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'NT SERVICE\UnravisBlackboxSql')
    CREATE LOGIN [NT SERVICE\UnravisBlackboxSql] FROM WINDOWS WITH DEFAULT_DATABASE=master;
GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\UnravisBlackboxSql];
-- SQL Server 2019 and older: use VIEW SERVER STATE instead.
GRANT VIEW ANY DATABASE TO [NT SERVICE\UnravisBlackboxSql];`

// SQLLoginPlaceholder marks, in SQLLoginGrantTemplate, where the recorder's SQL login goes (FID-24). It is not valid SQL on purpose: a
// template that was never filled in fails in SSMS instead of granting anything.
const SQLLoginPlaceholder = "{{login}}"

// SQLLoginGrantTemplate is the grant for a recorder that signs in with a saved SQL login instead of its own Windows login (FID-24). The
// login already exists (it signed in), so nothing is created; only the two read rights are granted to it. SQLGrantScriptFor fills it in
// for the CLI and MCP; the window fills in the same template (the Blackbox list answer carries it) with the same identifier rule.
const SQLLoginGrantTemplate = `-- Run in SSMS as an admin. The Blackbox never runs this for you.
-- The recorder signs in with this SQL login. Safe to run again: a repeat GRANT changes nothing.
GRANT VIEW SERVER PERFORMANCE STATE TO ` + SQLLoginPlaceholder + `;
-- SQL Server 2019 and older: use VIEW SERVER STATE instead.
GRANT VIEW ANY DATABASE TO ` + SQLLoginPlaceholder + `;`

// SQLGrantScriptFor is the grant for the SQL login the recorder signs in with. The name goes into the text only as a bracketed identifier
// (dbhealth.QuoteIdent: ] doubled; empty, longer than 128 characters, control characters, a semicolon or a comment marker refused; and
// here also any character that does not print). ok is
// false for a name that rule refuses, and the script is then empty: the caller shows the Windows-login script and says to give the same
// rights to the SQL login, rather than print a name it cannot write safely.
func SQLGrantScriptFor(login string) (script string, ok bool) {
	q, ok := dbhealth.QuoteIdent(login)
	if !ok {
		return "", false
	}
	// Stricter than an identifier needs: a character that does not print (a right-to-left mark, a zero-width space, a line separator)
	// could make the script the admin reads differ from the script SSMS runs, so such a name is refused too.
	for _, r := range strings.TrimSpace(login) {
		if !unicode.IsPrint(r) {
			return "", false
		}
	}
	return strings.ReplaceAll(SQLLoginGrantTemplate, SQLLoginPlaceholder, q), true
}
