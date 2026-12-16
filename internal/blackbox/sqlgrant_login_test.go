package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FID-24: a SQL login goes into the grant script only as one bracketed identifier. The same table drives the window's rule
// (web/tests/blackbox.sql.grantlogin.test.cjs), so the two cannot drift.

type sqlLoginCase struct {
	Name  string  `json:"name"`
	Login string  `json:"login"`
	Ident *string `json:"ident"`
}

func sqlLoginCases(t *testing.T) []sqlLoginCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "sql-login-ident.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []sqlLoginCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Cases) < 20 {
		t.Fatalf("the shared table did not load (%v, %d cases)", err, len(doc.Cases))
	}
	return doc.Cases
}

// readBracketed reads one T-SQL bracketed identifier at the start of s, the way SQL Server does: "]]" is one "]" and the first single
// "]" ends it. It returns the name and the rest of s after it.
func readBracketed(t *testing.T, s string) (name, rest string) {
	t.Helper()
	if !strings.HasPrefix(s, "[") {
		t.Fatalf("no identifier at %q", s)
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		if s[i] != ']' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == ']' {
			b.WriteByte(']')
			i++
			continue
		}
		return b.String(), s[i+1:]
	}
	t.Fatalf("the identifier in %q never ends", s)
	return "", ""
}

func TestSQLGrantForALoginNamesOnlyThatLogin(t *testing.T) {
	for _, tc := range sqlLoginCases(t) {
		t.Run(tc.Name, func(t *testing.T) {
			script, ok := SQLGrantScriptFor(tc.Login)
			if tc.Ident == nil {
				if ok || script != "" {
					t.Fatalf("a name the rule refuses was written into a script:\n%s", script)
				}
				return
			}
			if !ok {
				t.Fatalf("refused %q; want %s", tc.Login, *tc.Ident)
			}
			// Every statement line ends with the identifier and a semicolon, and the identifier SQL Server reads is the trimmed login.
			grants := 0
			for _, line := range strings.Split(script, "\n") {
				if strings.HasPrefix(line, "--") {
					if strings.Contains(line, tc.Login) && strings.TrimSpace(tc.Login) != "" && len(tc.Login) > 3 {
						t.Fatalf("the login leaked into a comment line: %q", line)
					}
					continue
				}
				head, tail, found := strings.Cut(line, " TO ")
				if !found || (head != "GRANT VIEW SERVER PERFORMANCE STATE" && head != "GRANT VIEW ANY DATABASE") {
					t.Fatalf("unexpected statement line %q", line)
				}
				name, rest := readBracketed(t, tail)
				if name != strings.TrimSpace(tc.Login) || rest != ";" {
					t.Fatalf("SQL Server would read the name %q followed by %q; want %q then ;", name, rest, strings.TrimSpace(tc.Login))
				}
				if !strings.HasPrefix(tail, *tc.Ident+";") {
					t.Fatalf("identifier %q; want %s", tail, *tc.Ident)
				}
				grants++
			}
			if grants != 2 {
				t.Fatalf("%d grant lines; want the two read rights", grants)
			}
			if strings.ReplaceAll(script, *tc.Ident, SQLLoginPlaceholder) != SQLLoginGrantTemplate {
				t.Fatal("the script differs from the template in more than the login")
			}
		})
	}
}

func TestSQLLoginTemplateCreatesNothingAndMatchesTheWindowsScript(t *testing.T) {
	if strings.Contains(SQLLoginGrantTemplate, "CREATE") || strings.Contains(SQLLoginGrantTemplate, "UnravisBlackboxSql") {
		t.Fatal("the SQL login grant creates a login or names the Windows account")
	}
	if strings.Count(SQLLoginGrantTemplate, SQLLoginPlaceholder) != 2 {
		t.Fatal("the template must name the login in both grants")
	}
	// The same two rights and the same 2019 line as the recorder's own script, so the window's version picker works on both.
	for _, line := range []string{"GRANT VIEW SERVER PERFORMANCE STATE TO ", "-- SQL Server 2019 and older: use VIEW SERVER STATE instead.", "GRANT VIEW ANY DATABASE TO "} {
		if !strings.Contains(SQLLoginGrantTemplate, line) || !strings.Contains(SQLGrantScript, line) {
			t.Fatalf("%q is not in both scripts", line)
		}
	}
}
