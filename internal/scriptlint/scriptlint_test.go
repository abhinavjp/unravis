package scriptlint_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/dbhealth"
	"api-audit-explorer/internal/scriptlint"
	"api-audit-explorer/internal/sqlaccess"
)

type script struct {
	name, kind, text string
}

// everyScript is the one list of every script text the recorder shows or prints for an owner to run, reached through the public builders. The
// cmd/unravis-blackbox grant and revoke text is checked in that package (it is package main), by the same lint.
func everyScript() []script {
	var all []script
	add := func(name, kind, text string) { all = append(all, script{name, kind, text}) }
	add("blackbox.SQLGrantScript", "sql", blackbox.SQLGrantScript)
	for id, text := range blackbox.SQLCardFixScripts() {
		add("blackbox.SQLCardFixScripts "+id, "sql", text)
	}
	add("blackbox.MongoAclScript", "mongo", blackbox.MongoAclScript())
	add("blackbox.RedisAclScript", "redis", blackbox.RedisAclScript())
	for _, login := range []string{"unravis_ro", "", "a'b", "a]b", "x]; DROP LOGIN sa; --"} {
		for _, era := range []dbhealth.SQLEra{dbhealth.Era2019, dbhealth.Era2022} {
			for _, c := range []string{dbhealth.CheckServer, dbhealth.CheckErrorLog, dbhealth.CheckQueryStore, dbhealth.CheckAgentJobs} {
				add("dbhealth.SQLCheckGrant/"+c+"/"+string(era)+"/"+login, "sql", dbhealth.SQLCheckGrant(c, era, login, "AuditDb").Script)
			}
			add("dbhealth.SQLGrantScript/"+string(era)+"/"+login, "sql", dbhealth.SQLGrantScript(era, login, "AuditDb"))
		}
		add("dbhealth.MongoGrantScript/"+login, "mongo", dbhealth.MongoGrantScript(login, "AuditDb"))
	}
	g := dbhealth.MongoProfilerGuide("AuditDb")
	add("dbhealth.MongoProfilerGuide.Check", "mongo", g.Check)
	add("dbhealth.MongoProfilerGuide.SwitchOn", "mongo", g.SwitchOn)
	add("dbhealth.MongoProfilerGuide.SwitchOff", "mongo", g.SwitchOff)
	for _, major := range []int{15, 16} {
		add("sqlaccess.ReadOnlyLoginScript", "sql", sqlaccess.ReadOnlyLoginScript(major))
		for _, state := range []bool{false, true} {
			for _, anyDB := range []bool{false, true} {
				add("sqlaccess.GrantScript", "sql", sqlaccess.GrantScript("unravis_reader", major, state, anyDB))
			}
		}
	}
	return all
}

// Static: every offered script passes the run-twice lint, and the lint is not asleep (each kind has a script with a statement it actually checks).
func TestBBSC1EveryOfferedScriptIsSafeToRunTwice(t *testing.T) {
	for _, s := range everyScript() {
		var bad []string
		switch s.kind {
		case "sql":
			bad = scriptlint.SQL(s.text)
		case "mongo":
			bad = scriptlint.Mongo(s.text)
		case "redis":
			bad = scriptlint.Redis(s.text)
		}
		for _, b := range bad {
			t.Errorf("%s: %s\n%s", s.name, b, s.text)
		}
	}
}

// Shape of the guard, written out so a reader sees what SQL Server will be asked.
func TestSQLGuardsAreTheDocumentedPatterns(t *testing.T) {
	for _, want := range []string{
		"IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'NT SERVICE\\UnravisBlackboxSql')\n    CREATE LOGIN [NT SERVICE\\UnravisBlackboxSql]",
	} {
		if !strings.Contains(blackbox.SQLGrantScript, want) {
			t.Errorf("the grant lacks %q", want)
		}
	}
	q := dbhealth.SQLCheckGrant(dbhealth.CheckQueryStore, dbhealth.Era2022, "a'b", "d").Script
	if !strings.Contains(q, "WHERE name = N'a''b')\n    CREATE USER [a'b] FOR LOGIN [a'b];") {
		t.Errorf("a quote in a login name is not doubled in the guard:\n%s", q)
	}
	a := dbhealth.SQLCheckGrant(dbhealth.CheckAgentJobs, dbhealth.Era2022, "u", "d").Script
	if !strings.Contains(a, "IF ISNULL(IS_ROLEMEMBER(N'SQLAgentReaderRole', N'u'), 0) = 0\n    ALTER ROLE SQLAgentReaderRole ADD MEMBER [u];") {
		t.Errorf("the role membership is not guarded:\n%s", a)
	}
}

// The lint must refuse the old text: this is what the scripts looked like before BBSC-1.
func TestLintRefusesTheOldUnguardedText(t *testing.T) {
	for name, c := range map[string]struct {
		lint func(string) []string
		text string
	}{
		"create login":   {scriptlint.SQL, "CREATE LOGIN [x] FROM WINDOWS;"},
		"create user":    {scriptlint.SQL, "USE d;\nCREATE USER [x] FOR LOGIN [x];"},
		"wrong guard":    {scriptlint.SQL, "IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'y')\n    CREATE LOGIN [x] FROM WINDOWS;"},
		"user in server": {scriptlint.SQL, "IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'x')\n    CREATE USER [x] FOR LOGIN [x];"},
		"alter login":    {scriptlint.SQL, "ALTER LOGIN [x] WITH PASSWORD = N'<p>';"},
		"drop login":     {scriptlint.SQL, "DROP LOGIN [x];"},
		"add member":     {scriptlint.SQL, "ALTER ROLE r ADD MEMBER [x];"},
		"real password":  {scriptlint.SQL, "IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'x')\n    CREATE LOGIN [x] WITH PASSWORD = N'Hunter2!';"},
		"commented":      {scriptlint.SQL, "-- CREATE LOGIN [x] FROM WINDOWS;"},
		"createUser":     {scriptlint.Mongo, `db.getSiblingDB("admin").createUser({user: "u", pwd: passwordPrompt(), roles: []})`},
		"createRole":     {scriptlint.Mongo, `db.createRole({role: "r", privileges: [], roles: []})`},
		"dropUser":       {scriptlint.Mongo, `db.dropUser("u")`},
		"mongo pwd":      {scriptlint.Mongo, `if (db.getUser("u")) { } else { db.createUser({user: "u", pwd: "secret", roles: []}) }`},
		"const":          {scriptlint.Mongo, `const d = db.getSiblingDB("x");`},
		"no reset":       {scriptlint.Redis, "ACL SETUSER u on >PASTE_A_PASSWORD -@all +ping"},
		"redis secret":   {scriptlint.Redis, "ACL SETUSER u reset on >hunter2 -@all +ping"},
		"redis other":    {scriptlint.Redis, "ACL SAVE\nACL LOAD"},
	} {
		if len(c.lint(c.text)) == 0 {
			t.Errorf("%s: the lint accepted %q", name, c.text)
		}
	}
	// And it accepts the good forms (so it is not simply refusing everything).
	for _, c := range []struct {
		lint func(string) []string
		text string
	}{
		{scriptlint.SQL, "IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'a''b')\n    CREATE LOGIN [a'b] FROM WINDOWS;"},
		{scriptlint.SQL, "-- IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'x') CREATE LOGIN [x] WITH PASSWORD = N'<set by the owner>';"},
		{scriptlint.SQL, "IF EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'x')\nBEGIN\n    DROP LOGIN [x];\nEND;"},
		{scriptlint.Mongo, `if (db.getUser("u")) { db.updateUser("u", {roles: []}) } else { db.createUser({user: "u", pwd: passwordPrompt(), roles: []}) }`},
		{scriptlint.Mongo, `if (db.getUser("u")) db.dropUser("u")`},
		{scriptlint.Redis, "ACL SETUSER u reset on >PASTE_A_PASSWORD -@all +ping\nACL DELUSER u"},
	} {
		if bad := c.lint(c.text); len(bad) != 0 {
			t.Errorf("the lint refused %q: %v", c.text, bad)
		}
	}
}

// A new script text must be added to everyScript. This reads the Go source (not the tests) and fails when a file other than the known builders
// contains the words that make an account, so a new script cannot slip past the lint above.
func TestNoScriptBuilderIsMissingFromTheList(t *testing.T) {
	known := map[string]bool{
		"cmd/unravis-blackbox/grant.go":          true,
		"internal/blackbox/mongostatus_words.go": true,
		"internal/blackbox/redisstatus_words.go": true,
		"internal/blackbox/sqlcheckcards.go":     true,
		"internal/blackbox/sqlgrant_text.go":     true,
		"internal/dbhealth/grants.go":            true,
		"internal/sqlaccess/access.go":           true,
		"internal/scriptlint/scriptlint.go":      true,
	}
	words := []string{"CREATE LOGIN", "CREATE USER", "createUser", "createRole", "ACL SETUSER", "ALTER LOGIN", "DROP LOGIN", "ADD MEMBER"}
	root := filepath.Join("..", "..")
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.Walk(filepath.Join(root, dir), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p) //nolint:gosec // G304: walks this repository's own source
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			for _, w := range words {
				if strings.Contains(string(b), w) && !known[rel] {
					t.Errorf("%s holds script text (%q) that is not in everyScript: add its builder to the list and make it safe to run twice", rel, w)
					break
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// harness runs a mongosh-style script in node against a fake db. The fake refuses what a real mongod refuses: createUser or createRole on a name that
// exists, updateUser or updateRole, dropUser or dropRole on a name that is missing. The script is run in one shared context, the way a person pastes
// into one mongosh session, so a repeated const or let would fail here too.
const harness = `
const fs = require('fs'), vm = require('vm');
const users = {}, roles = {}, log = [];
const profile = { was: 0, slowms: 100, sampleRate: 1, collection: false };
function need(cond, msg) { if (!cond) { log.push('ERROR ' + msg); throw new Error(msg); } }
const one = {
  getUser(n) { return users[n] || null; },
  createUser(d) { need(!users[d.user], 'createUser exists ' + d.user); need(d.pwd === 'prompted', 'no passwordPrompt'); users[d.user] = { roles: d.roles }; log.push('createUser ' + d.user); },
  updateUser(n, d) { need(users[n], 'updateUser missing ' + n); users[n].roles = d.roles; log.push('updateUser ' + n); },
  dropUser(n) { need(users[n], 'dropUser missing ' + n); delete users[n]; log.push('dropUser ' + n); },
  getRole(n) { return roles[n] || null; },
  createRole(d) { need(!roles[d.role], 'createRole exists ' + d.role); roles[d.role] = { privileges: d.privileges }; log.push('createRole ' + d.role); },
  updateRole(n, d) { need(roles[n], 'updateRole missing ' + n); roles[n].privileges = d.privileges; log.push('updateRole ' + n); },
  dropRole(n) { need(roles[n], 'dropRole missing ' + n); delete roles[n]; log.push('dropRole ' + n); },
  getProfilingStatus() { return { was: profile.was, slowms: profile.slowms, sampleRate: profile.sampleRate }; },
  setProfilingLevel(l, o) { profile.was = l; if (o) { profile.slowms = o.slowms; } log.push('setProfilingLevel ' + l); },
  system: { profile: { drop() { log.push('profile.drop'); profile.collection = false; return true; } } },
  createCollection(n) { need(!profile.collection, 'createCollection exists'); profile.collection = true; log.push('createCollection'); },
};
const db = Object.assign({ getSiblingDB() { return one; } }, one);
const ctx = vm.createContext({ db, passwordPrompt: () => 'prompted', print: (m) => log.push('print ' + m) });
let failed = '';
for (const f of process.argv.slice(2)) {
  try { vm.runInContext(fs.readFileSync(f, 'utf8'), ctx); } catch (e) { failed = f + ': ' + e.message; break; }
}
console.log(JSON.stringify({ failed, log, users, roles, profile }));
`

type nodeRun struct {
	Failed  string
	Log     []string
	Users   map[string]struct{ Roles []any }
	Roles   map[string]any
	Profile struct {
		Was        int
		Slowms     int
		Collection bool
	}
}

func runNode(t *testing.T, scripts ...string) nodeRun {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH: the run-twice test of the mongosh text needs it (the static lint above still ran)")
	}
	dir := t.TempDir()
	h := filepath.Join(dir, "harness.js")
	if err := os.WriteFile(h, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{h}
	for i, s := range scripts {
		f := filepath.Join(dir, "s"+string(rune('a'+i))+".js")
		if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, f)
	}
	out, err := exec.Command(node, args...).CombinedOutput() //nolint:gosec // G204: node and a harness this test wrote
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var r nodeRun
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return r
}

func count(log []string, prefix string) int {
	n := 0
	for _, l := range log {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// jsOnly keeps the lines of a printed script that are code: the printed text mixes sentences, "use admin" (a mongosh command, not JavaScript) and the code.
func jsOnly(text string) (create, undo string) {
	part := &create
	for _, l := range strings.Split(text, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "To take them away again") {
			part = &undo
			continue
		}
		if strings.HasPrefix(t, "var ") || strings.HasPrefix(t, "if (") || strings.HasPrefix(t, "} ") || strings.HasPrefix(t, "d.") || strings.HasPrefix(t, "admin.") || t == "}" || strings.HasPrefix(t, "print(") {
			*part += l + "\n"
		}
	}
	return create, undo
}

func TestMongoAclScriptRunsTwice(t *testing.T) {
	create, undo := jsOnly(blackbox.MongoAclScript())
	if create == "" || undo == "" {
		t.Fatalf("could not split the script:\n%s", blackbox.MongoAclScript())
	}
	r := runNode(t, create, create)
	if r.Failed != "" {
		t.Fatalf("second run failed: %s\n%v", r.Failed, r.Log)
	}
	if len(r.Users) != 1 || len(r.Roles) != 1 || count(r.Log, "createUser") != 1 || count(r.Log, "createRole") != 1 || count(r.Log, "updateUser") != 1 || count(r.Log, "updateRole") != 1 {
		t.Errorf("a second run must update, not create again: %v", r.Log)
	}
	r = runNode(t, undo, undo) // the undo of nothing, twice
	if r.Failed != "" {
		t.Fatalf("undo of a missing user failed: %s", r.Failed)
	}
	r = runNode(t, create, undo, undo, create)
	if r.Failed != "" || len(r.Users) != 1 || len(r.Roles) != 1 {
		t.Fatalf("create, undo, undo, create: failed=%q users=%v roles=%v log=%v", r.Failed, r.Users, r.Roles, r.Log)
	}
	if count(r.Log, "dropUser") != 1 || count(r.Log, "dropRole") != 1 {
		t.Errorf("the second undo must do nothing: %v", r.Log)
	}
}

func TestMongoGrantScriptRunsTwice(t *testing.T) {
	s := dbhealth.MongoGrantScript("unravis_ro", "AuditDb")
	r := runNode(t, s, s)
	if r.Failed != "" || len(r.Users) != 1 || count(r.Log, "createUser") != 1 || count(r.Log, "updateUser") != 1 {
		t.Fatalf("failed=%q users=%v log=%v", r.Failed, r.Users, r.Log)
	}
}

func TestMongoProfilerScriptsRunTwice(t *testing.T) {
	g := dbhealth.MongoProfilerGuide("AuditDb")
	r := runNode(t, g.SwitchOn, g.SwitchOn)
	if r.Failed != "" || r.Profile.Was != 1 || !r.Profile.Collection {
		t.Fatalf("switch on twice: failed=%q profile=%+v log=%v", r.Failed, r.Profile, r.Log)
	}
	if count(r.Log, "profile.drop") != 1 || count(r.Log, "createCollection") != 1 {
		t.Errorf("a second switch-on must leave the records alone: %v", r.Log)
	}
	r = runNode(t, g.SwitchOn, g.SwitchOff, g.SwitchOff, g.SwitchOn, g.Check)
	if r.Failed != "" || r.Profile.Was != 1 {
		t.Fatalf("on, off, off, on: failed=%q profile=%+v log=%v", r.Failed, r.Profile, r.Log)
	}
}

// The web flow (blackboxRedisFlow.ts) splits the Redis script on this exact line, and the Mongo undo part is cut on its
// line too, so the idempotency wording must never change these markers.
func TestUndoMarkersStayExact(t *testing.T) {
	if !strings.Contains(blackbox.RedisAclScript(), "\nTo take the user away again:\n") {
		t.Error("Redis undo marker changed: the web flow splits on it")
	}
	if !strings.Contains(blackbox.MongoAclScript(), "\nTo take them away again:\n") {
		t.Error("Mongo undo marker changed")
	}
}

// WO17-F02: a quoted "pwd" key ("pwd": "secret", JSON style) was not read, so a literal password in that form passed the lint.
func TestMongoQuotedPwdKey(t *testing.T) {
	bad := `if (db.getUser("u")) { } else { db.createUser({"user": "u", "pwd": "secret", "roles": []}) }`
	if len(scriptlint.Mongo(bad)) == 0 {
		t.Errorf("the lint accepted %q", bad)
	}
	good := `if (db.getUser("u")) { } else { db.createUser({"user": "u", "pwd": passwordPrompt(), "roles": []}) }`
	if b := scriptlint.Mongo(good); len(b) != 0 {
		t.Errorf("the lint refused %q: %v", good, b)
	}
}
