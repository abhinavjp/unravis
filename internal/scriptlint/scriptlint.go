// Package scriptlint checks the script text the recorder shows or prints for an owner to run (SQL for SSMS, mongosh and redis-cli text) against
// one rule: running it a second time must not fail and must not leave a different result (BBSC-1). It reads text only; it never runs a script and
// never talks to a server. The tests of the packages that build the text call it, so a new script that is not safe to repeat fails a test.
package scriptlint

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	sqlCreate  = regexp.MustCompile(`(?i)\bCREATE\s+(LOGIN|USER)\s+(\[(?:[^\]]|\]\])+\])`)
	sqlAlter   = regexp.MustCompile(`(?i)\bALTER\s+LOGIN\b`)
	sqlDrop    = regexp.MustCompile(`(?i)\bDROP\s+(LOGIN|USER)\b`)
	sqlAddMem  = regexp.MustCompile(`(?i)\bADD\s+MEMBER\b`)
	sqlGuardRe = regexp.MustCompile(`(?i)IF\s+NOT\s+EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+sys\.(server|database)_principals\s+WHERE\s+name\s*=\s*N'((?:[^']|'')*)'\s*\)`)
	sqlIfExist = regexp.MustCompile(`(?i)IF\s+EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+sys\.(server|database)_principals\s+WHERE\s+name\s*=\s*N'((?:[^']|'')*)'\s*\)`)
	sqlRoleOK  = regexp.MustCompile(`(?i)IS_(SRV)?ROLEMEMBER\s*\(`)
	sqlPwd     = regexp.MustCompile(`(?i)PASSWORD\s*=\s*N?'([^']*)'`)
	sqlStmt    = regexp.MustCompile(`(?i)^(IF |CREATE |ALTER |DROP |GRANT |REVOKE )`)
	sqlEnd     = regexp.MustCompile(`(?i)^END;?$`)
)

// SQL returns one message per way the T-SQL text is not safe to run twice. A statement inside a "-- " comment is checked as well, because an owner is
// told to remove the dashes and run it. A message is empty-list when the text is fine.
func SQL(text string) []string {
	var bad []string
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	// code returns the line with a leading comment marker removed when what follows is a statement (an owner is told to remove the dashes).
	code := func(l string) string {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "--") {
			l = strings.TrimSpace(strings.TrimPrefix(l, "--"))
			if !sqlStmt.MatchString(l) {
				return ""
			}
		}
		return l
	}
	exists := 0 // depth of open IF EXISTS ... BEGIN blocks
	open := false
	for i, raw := range lines {
		l := code(raw)
		if l == "" {
			continue
		}
		if sqlIfExist.MatchString(l) && !strings.Contains(strings.ToUpper(l), "NOT EXISTS") {
			open = true
		}
		if open && strings.EqualFold(l, "BEGIN") {
			exists++
			open = false
		}
		if exists > 0 && sqlEnd.MatchString(l) {
			exists--
		}
		prev := ""
		for j := i - 1; j >= 0; j-- {
			if p := code(lines[j]); p != "" {
				prev = p
				break
			}
		}
		if m := sqlCreate.FindStringSubmatch(l); m != nil {
			kind := strings.ToUpper(m[1])
			want := "server"
			if kind == "USER" {
				want = "database"
			}
			name := strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(m[2], "["), "]"), "]]", "]")
			g := sqlGuardRe.FindStringSubmatch(l)
			if g == nil {
				g = sqlGuardRe.FindStringSubmatch(prev)
			}
			switch {
			case g == nil:
				bad = append(bad, fmt.Sprintf("CREATE %s without an IF NOT EXISTS guard on the line before: %q", kind, l))
			case strings.ToLower(g[1]) != want:
				bad = append(bad, fmt.Sprintf("CREATE %s is guarded by sys.%s_principals, want sys.%s_principals: %q", kind, g[1], want, l))
			case strings.ReplaceAll(g[2], "''", "'") != name:
				bad = append(bad, fmt.Sprintf("the guard names %q but the statement creates %q: %q", g[2], name, l))
			}
		}
		if sqlAlter.MatchString(l) && exists == 0 && !sqlIfExist.MatchString(prev) {
			bad = append(bad, fmt.Sprintf("ALTER LOGIN outside an IF EXISTS look at sys.server_principals: %q", l))
		}
		if sqlDrop.MatchString(l) && exists == 0 && !sqlIfExist.MatchString(prev) {
			bad = append(bad, fmt.Sprintf("DROP outside an IF EXISTS look at sys.*_principals: %q", l))
		}
		if sqlAddMem.MatchString(l) && !sqlRoleOK.MatchString(prev) {
			bad = append(bad, fmt.Sprintf("ADD MEMBER without an IS_ROLEMEMBER look on the line before: %q", l))
		}
		for _, m := range sqlPwd.FindAllStringSubmatch(l, -1) {
			if !strings.HasPrefix(m[1], "<") || !strings.HasSuffix(m[1], ">") {
				bad = append(bad, fmt.Sprintf("a password that is not a <placeholder>: %q", l))
			}
		}
	}
	if exists != 0 {
		bad = append(bad, "an IF EXISTS ... BEGIN block is not closed with END")
	}
	return bad
}

var (
	mongoCreate = regexp.MustCompile(`\.(createUser|createRole)\(`)
	mongoDrop   = regexp.MustCompile(`\.(dropUser|dropRole)\(`)
	mongoPwd    = regexp.MustCompile(`\bpwd["']?\s*:\s*([^,}\s]+)`) // also a quoted key: "pwd": "x"
	mongoDecl   = regexp.MustCompile(`(^|[\s;{(])(const|let)\s+\w`)
)

// Mongo returns one message per way the mongosh text is not safe to run twice: a create that is not the else branch of a getUser/getRole look, a
// drop that does not look first, a password that is not asked for with passwordPrompt(), and const/let (a second paste in one session would fail).
func Mongo(text string) []string {
	var bad []string
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "//") {
			continue
		}
		if m := mongoCreate.FindStringSubmatchIndex(t); m != nil {
			// The else must come before the create on this line or be the end of the line before, and a getUser/getRole must be in the if.
			head := t[:m[0]]
			prev := ""
			if i > 0 {
				prev = strings.TrimSpace(lines[i-1])
			}
			if !strings.Contains(head, "else") && !strings.HasSuffix(prev, "else {") && !strings.HasSuffix(prev, "} else {") {
				bad = append(bad, fmt.Sprintf("%s without an else branch of an existence look: %q", t[m[0]+1:m[1]-1], t))
			}
			if !strings.Contains(strings.Join(lines[:i+1], "\n"), "get"+strings.TrimPrefix(t[m[0]+1:m[1]-1], "create")+"(") {
				bad = append(bad, fmt.Sprintf("%s with no get%s look before it: %q", t[m[0]+1:m[1]-1], strings.TrimPrefix(t[m[0]+1:m[1]-1], "create"), t))
			}
		}
		if m := mongoDrop.FindStringSubmatchIndex(t); m != nil {
			kind := strings.TrimPrefix(t[m[0]+1:m[1]-1], "drop")
			if !strings.Contains(t[:m[0]], "get"+kind+"(") {
				bad = append(bad, fmt.Sprintf("drop%s without a get%s look first: %q", kind, kind, t))
			}
		}
		for _, m := range mongoPwd.FindAllStringSubmatch(t, -1) {
			if m[1] != "passwordPrompt()" {
				bad = append(bad, fmt.Sprintf("a password that is not passwordPrompt(): %q", t))
			}
		}
		if mongoDecl.MatchString(t) {
			bad = append(bad, fmt.Sprintf("const or let in a pasted script fails when it is pasted twice in one session, use var: %q", t))
		}
	}
	return bad
}

// Redis returns one message per way the redis-cli text is not safe to run twice: an ACL SETUSER that does not start from "reset" (a repeat with another
// password would add a second one), a password word other than the placeholder, and any ACL command other than SETUSER and DELUSER, which both repeat safely.
func Redis(text string) []string {
	var bad []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		f := strings.Fields(l)
		if len(f) < 2 || !strings.EqualFold(f[0], "ACL") {
			continue
		}
		switch strings.ToUpper(f[1]) {
		case "SETUSER":
			if len(f) < 4 || f[3] != "reset" {
				bad = append(bad, fmt.Sprintf("ACL SETUSER without reset as its first rule: %q", l))
			}
			for _, w := range f[2:] {
				if strings.HasPrefix(w, ">") && w != ">PASTE_A_PASSWORD" {
					bad = append(bad, fmt.Sprintf("a password word that is not the placeholder: %q", l))
				}
				if strings.HasPrefix(w, "#") {
					bad = append(bad, fmt.Sprintf("a hash in the text: %q", l))
				}
			}
		case "DELUSER":
		default:
			bad = append(bad, fmt.Sprintf("an ACL command that is not SETUSER or DELUSER: %q", l))
		}
	}
	return bad
}
