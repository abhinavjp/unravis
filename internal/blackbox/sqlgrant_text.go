package blackbox

import (
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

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
// (dbhealth.QuoteIdent: ] doubled; empty, control characters, a semicolon or a comment marker refused). This rule is stricter than an
// identifier needs, so the script an admin reads is the script SSMS runs, for exactly that login:
//   - not valid UTF-8, or U+FFFD: the admin would read a replacement mark SQL Server never sees;
//   - a leading space: SQL Server keeps it, so trimming it would name another login (trailing U+0020 spaces are dropped: SQL Server ignores
//     only those, so a trailing tab, no-break space, newline or U+3000 stays and is refused as not printable);
//   - over 128 UTF-16 units (sysname is nvarchar(128); a character outside the BMP counts twice);
//   - a character that does not print (a right-to-left mark, a zero-width space, a line separator);
//   - a look-alike of SQL syntax: a character whose NFKC form holds [ ] ' ; - / * (a fullwidth bracket, a small hyphen).
//
// The window applies the same rule (web/src/lib/blackboxSql.ts sqlLoginIdent; table testdata/sql-login-ident.json). ok is false for a
// name the rule refuses, and the script is then empty: the caller shows the Windows-login script and says to give the same rights to the
// SQL login, rather than print a name it cannot write safely.
func SQLGrantScriptFor(login string) (script string, ok bool) {
	if !utf8.ValidString(login) {
		return "", false
	}
	if r, _ := utf8.DecodeRuneInString(login); unicode.IsSpace(r) {
		return "", false
	}
	name := strings.TrimRight(login, " ")
	if len(utf16.Encode([]rune(name))) > sqlNameUnits {
		return "", false
	}
	q, ok := dbhealth.QuoteIdent(name)
	if !ok {
		return "", false
	}
	for _, r := range name {
		if r == utf8.RuneError || !unicode.IsPrint(r) || sqlSyntaxLookalike(r) {
			return "", false
		}
	}
	// Split and join, not a replace with patterns: the name goes in exactly as quoted.
	return strings.Join(strings.Split(SQLLoginGrantTemplate, SQLLoginPlaceholder), q), true
}

// sqlNameUnits is SQL Server's sysname length, in UTF-16 code units.
const sqlNameUnits = 128

// sqlSyntax is what a look-alike may not turn into under NFKC.
const sqlSyntax = "[]';-/*"

// sqlSyntaxLookalike says whether r is not itself SQL syntax but its compatibility form is (U+FF3D FULLWIDTH RIGHT SQUARE BRACKET is "]").
func sqlSyntaxLookalike(r rune) bool {
	if strings.ContainsRune(sqlSyntax, r) {
		return false
	}
	return strings.ContainsAny(norm.NFKC.String(string(r)), sqlSyntax)
}
