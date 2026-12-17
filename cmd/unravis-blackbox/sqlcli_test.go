package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// fakeSQLSvc is a service manager that records the spec Create was given, so the
// tests can prove the SQL service keeps its virtual account and unrestricted
// SID. (internal/setup's bbSvc adapter drops both; the CLI must not use it.)
type fakeSQLSvc struct {
	*memSvc
	spec blackbox.ServiceSpec
}

func (f *fakeSQLSvc) Create(spec blackbox.ServiceSpec) error {
	f.spec = spec
	return f.memSvc.Create(spec)
}

// fakeSQLDirEnv records the SQL data folder lock and the launch-access grant
// instead of applying real ACLs.
type fakeSQLDirEnv struct {
	*memEnv
	locked  []string // "dir sid" of every SecureSQLDir call
	granted []string // "exe config sid" of every GrantSQLLaunchAccess call
}

func (e *fakeSQLDirEnv) SecureSQLDir(dir, sid string) error {
	e.locked = append(e.locked, dir+" "+sid)
	return nil
}

// GrantSQLLaunchAccess records the least-privilege launch grant (W7-01). The
// real implementation gives the service SID read/execute on the program and read
// on the settings; the fake only records it, so tests can assert it happened.
func (e *fakeSQLDirEnv) GrantSQLLaunchAccess(exe, config, sid string) error {
	e.granted = append(e.granted, exe+" "+config+" "+sid)
	return nil
}

// fakeElev records every call of the elevate helper. The SQL commands must
// never reach it: the owner runs the grant in SSMS, not the app (C14).
type fakeElev struct{ calls [][]string }

func (f *fakeElev) Run(_ context.Context, exe string, args []string, _ bool) ([]byte, error) {
	f.calls = append(f.calls, append([]string{exe}, args...))
	return nil, nil
}

// fakeSQLRun is the fake SQL runner/executor: it records calls and never runs
// SQL. install-sql and remove-sql must not reach it at all.
type fakeSQLRun struct {
	calls int
	opts  sqlRunOptions
}

func (f *fakeSQLRun) run(_ context.Context, o sqlRunOptions) error {
	f.calls++
	f.opts = o
	return nil
}

type sqlRig struct {
	*rig
	svc      *fakeSQLSvc
	env      *fakeSQLDirEnv
	elev     *fakeElev
	runner   *fakeSQLRun
	hostRuns int // calls of hostRun, the only code that starts the HTTP status page
}

// newSQLRig installs the host Blackbox first (so the SQL commands read real
// installed settings), then swaps in the SQL fakes.
func newSQLRig(t *testing.T) *sqlRig {
	t.Helper()
	// The host install comes from a settings file with a log folder of this PC (the default C:\inetpub path is not a full path on Linux).
	return wireSQLRig(installedRig(t))
}

// wireSQLRig puts the SQL fakes on a rig that already has the host installed.
func wireSQLRig(r *rig) *sqlRig {
	g := &sqlRig{rig: r, svc: &fakeSQLSvc{memSvc: &memSvc{}}, env: &fakeSQLDirEnv{memEnv: r.env}, elev: &fakeElev{}, runner: &fakeSQLRun{}}
	r.d.sqlMgr = &blackbox.SQLManager{Svc: g.svc, Env: g.env}
	r.d.elev = g.elev
	r.d.sqlRun = g.runner.run
	// The SQL service refuses to start without a reader (BL-140 PR 7); the settings are an ordinary file here.
	r.d.readSettings = os.ReadFile
	r.d.hostRun = func(context.Context, blackbox.HostOptions) error { g.hostRuns++; return nil }
	r.d.sqlSampleCheck = func(string, time.Time) bool { return true }
	return g
}

// install-sql prints the owner-run grant and executes nothing: no SQL, no
// elevate helper, no host recorder. The grant never lands in blackbox.json.
func TestGrantScriptPrintedNotExecuted(t *testing.T) {
	g := newSQLRig(t)
	c, out, errs := g.do("install-sql")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	for _, must := range []string{
		`CREATE LOGIN [NT SERVICE\UnravisBlackboxSql] FROM WINDOWS WITH DEFAULT_DATABASE=master;`,
		`GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\UnravisBlackboxSql];`,
		"Run in SSMS as an admin",
	} {
		if !strings.Contains(out, must) {
			t.Fatalf("install-sql output lacks %q:\n%s", must, out)
		}
	}
	if g.runner.calls != 0 {
		t.Fatalf("install-sql executed SQL (%d runner calls)", g.runner.calls)
	}
	if len(g.elev.calls) != 0 {
		t.Fatalf("install-sql used the elevate helper: %v", g.elev.calls)
	}
	if g.hostRuns != 0 {
		t.Fatal("install-sql started the host recorder")
	}
	// The grant is printed, never stored: not in the settings, not on the
	// service command line, and no password anywhere. (Statement tokens, not
	// bare words: the temp folder path embeds the test name.)
	cfg, err := os.ReadFile(filepath.Join(g.env.prog, defaultConfigName))
	if err != nil {
		t.Fatal(err)
	}
	var cfgMap map[string]any
	if err := json.Unmarshal(cfg, &cfgMap); err != nil {
		t.Fatal(err)
	}
	for k := range cfgMap {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "password") || strings.Contains(lk, "pwd") || strings.Contains(lk, "secret") {
			t.Fatalf("blackbox.json holds a credential field %q", k)
		}
	}
	for _, bad := range []string{"CREATE LOGIN", "GRANT VIEW SERVER"} {
		if strings.Contains(strings.ToUpper(string(cfg)), bad) {
			t.Fatalf("blackbox.json holds the grant text %q", bad)
		}
	}
	for _, a := range g.svc.spec.Args {
		la := strings.ToLower(a)
		if strings.Contains(la, "grant view") || strings.Contains(la, "create login") {
			t.Fatalf("a grant on the service command line: %q", a)
		}
	}
	// JSON mode carries the same script as a field, still nothing executed.
	g2 := newSQLRig(t)
	c2, out2, _ := g2.do("install-sql", "--json")
	got := jsonAnswer(t, out2)
	if c2 != 0 || got["ok"] != true || !strings.Contains(got["grantScript"].(string), "CREATE LOGIN") {
		t.Fatalf("%d %v", c2, got)
	}
	if g2.runner.calls != 0 || len(g2.elev.calls) != 0 {
		t.Fatal("the JSON path executed something")
	}
}

// remove-sql prints the owner-run revoke script and executes nothing.
func TestRevokeScriptPrinted(t *testing.T) {
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	c, out, errs := g.do("remove-sql", "--confirm-name", "box-1")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	for _, must := range []string{
		`REVOKE VIEW SERVER PERFORMANCE STATE FROM [NT SERVICE\UnravisBlackboxSql];`,
		`-- REVOKE VIEW SERVER STATE FROM [NT SERVICE\UnravisBlackboxSql];`,
		`DROP LOGIN [NT SERVICE\UnravisBlackboxSql];`,
	} {
		if !strings.Contains(out, must) {
			t.Fatalf("remove-sql output lacks %q:\n%s", must, out)
		}
	}
	if g.runner.calls != 0 || len(g.elev.calls) != 0 {
		t.Fatalf("remove-sql executed something: %d %v", g.runner.calls, g.elev.calls)
	}
	if g.svc.state != blackbox.SvcNotInstalled {
		t.Fatalf("the SQL service was not removed: %s", g.svc.state)
	}
	// The SQL data stays; only the service goes.
	if _, err := os.Stat(blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))); err != nil {
		t.Fatalf("the SQL data was deleted without being asked: %v", err)
	}
}

// The sql-service mode runs the SQL runner and never the host recorder: no
// HTTP server is built in this mode (the fake runner records what it got).
func TestSQLServiceModeNoHTTP(t *testing.T) {
	g := newSQLRig(t)
	c, out, errs := g.do("sql-service")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if g.runner.calls != 1 {
		t.Fatalf("the SQL runner ran %d times, want 1", g.runner.calls)
	}
	if g.hostRuns != 0 {
		t.Fatal("sql-service started the host recorder, which builds the HTTP status page")
	}
	if len(g.elev.calls) != 0 {
		t.Fatalf("sql-service used the elevate helper: %v", g.elev.calls)
	}
	wantDir := blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))
	if g.runner.opts.Dir != wantDir {
		t.Fatalf("runner dir %q, want the locked SQL folder %q", g.runner.opts.Dir, wantDir)
	}
	if g.runner.opts.Config.Name != "box-1" {
		t.Fatalf("runner config %+v", g.runner.opts.Config)
	}
}

// The elevate helper is never invoked to run SQL or a grant, and the service
// command line carries no secret and no grant text.
func TestInstallSQLNoElevateGrant(t *testing.T) {
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if c, out, errs := g.do("remove-sql", "--confirm-name", "box-1"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if len(g.elev.calls) != 0 {
		t.Fatalf("the elevate helper was invoked: %v", g.elev.calls)
	}
	if g.runner.calls != 0 {
		t.Fatalf("SQL was executed: %d runner calls", g.runner.calls)
	}
	args := strings.ToLower(strings.Join(g.svc.spec.Args, " "))
	for _, bad := range []string{"password", "pwd", "secret", "grant view", "revoke view", "create login", "sqlcmd"} {
		if strings.Contains(args, bad) {
			t.Fatalf("a secret or a grant on the service command line: %q", args)
		}
	}
}

// The grant text holds only the allowed statements: CREATE LOGIN and GRANT of
// the performance-state right, plus comments. The revoke text holds only
// REVOKE and DROP LOGIN. Nothing else may ever be printed as a "grant".
func TestGrantScriptLint(t *testing.T) {
	for _, line := range strings.Split(grantScript, "\n") {
		l := strings.ToUpper(strings.TrimSpace(line))
		if l == "" || strings.HasPrefix(l, "--") {
			continue
		}
		if !strings.HasPrefix(l, "IF NOT EXISTS (SELECT 1 FROM SYS.SERVER_PRINCIPALS WHERE NAME = N'NT SERVICE\\UNRAVISBLACKBOXSQL')") &&
			!strings.HasPrefix(l, "CREATE LOGIN [NT SERVICE\\UNRAVISBLACKBOXSQL] FROM WINDOWS") &&
			!strings.HasPrefix(l, "GRANT VIEW SERVER PERFORMANCE STATE TO ") &&
			!strings.HasPrefix(l, "GRANT VIEW SERVER STATE TO ") &&
			!strings.HasPrefix(l, "GRANT VIEW ANY DATABASE TO ") {
			t.Fatalf("grant script line is not an allowed statement: %q", line)
		}
	}
	for _, bad := range []string{"INSERT", "UPDATE", "DELETE", "EXEC", "ALTER", "DROP", "TRUNCATE", "MERGE", "DENY", "XP_CMDSHELL", "SP_", "PASSWORD", "WITH LOGIN"} {
		if strings.Contains(strings.ToUpper(grantScript), bad) {
			t.Fatalf("grant script contains %q", bad)
		}
	}
	if !strings.Contains(grantScript, "["+blackbox.SQLServiceAccount+"]") {
		t.Fatalf("grant script does not name the virtual account %s", blackbox.SQLServiceAccount)
	}
	for _, line := range strings.Split(revokeScript, "\n") {
		l := strings.ToUpper(strings.TrimSpace(line))
		if l == "" || strings.HasPrefix(l, "--") {
			continue
		}
		if !strings.HasPrefix(l, "IF EXISTS (SELECT 1 FROM SYS.SERVER_PRINCIPALS WHERE NAME = N'NT SERVICE\\UNRAVISBLACKBOXSQL')") &&
			l != "BEGIN" && l != "END;" &&
			!strings.HasPrefix(l, "REVOKE VIEW SERVER PERFORMANCE STATE FROM ") &&
			!strings.HasPrefix(l, "REVOKE VIEW ANY DATABASE FROM ") &&
			!strings.HasPrefix(l, "DROP LOGIN [NT SERVICE\\UNRAVISBLACKBOXSQL]") {
			t.Fatalf("revoke script line is not an allowed statement: %q", line)
		}
	}
	// The grant must name every right the samplers actually need, and each one
	// must stay inside the C8 ceiling's allowed set {CONNECT SQL, VIEW ANY
	// DATABASE, VIEW SERVER STATE, VIEW SERVER PERFORMANCE STATE}. Without VIEW
	// ANY DATABASE the per-file statistics (BL-119) answer for the system
	// databases only, so a login that satisfies the ceiling can still be
	// under-granted for a sample - which is why the grant is pinned here and
	// not left to the reader of the doc.
	for _, need := range []string{"GRANT VIEW SERVER PERFORMANCE STATE TO [NT SERVICE\\UnravisBlackboxSql];",
		"GRANT VIEW ANY DATABASE TO [NT SERVICE\\UnravisBlackboxSql];"} {
		if !strings.Contains(grantScript, need) {
			t.Errorf("the grant script is missing %q", need)
		}
	}
	for _, outside := range []string{"CONTROL SERVER", "ALTER TRACE", "VIEW DEFINITION"} {
		if strings.Contains(strings.ToUpper(grantScript), strings.ToUpper(outside)) {
			t.Errorf("the grant asks for %q, which is outside the C8 ceiling", outside)
		}
	}
	// The revoke covers both SQL generations: the performance-state right and a
	// commented VIEW SERVER STATE alternative for SQL 2019 and older (BBX-5-02).
	if !strings.Contains(revokeScript, "-- REVOKE VIEW SERVER STATE FROM ") {
		t.Fatal("the revoke does not offer the SQL 2019-and-older VIEW SERVER STATE alternative")
	}
}

// Review-pinned: the created SQL service spec carries the virtual account and
// the unrestricted SID, and the real CLI wires SQLManager to blackbox.WinService
// DIRECTLY — never through internal/setup's bbSvc adapter, which drops both.
func TestInstallSQLSpecAccountAndSID(t *testing.T) {
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	spec := g.svc.spec
	if spec.Name != blackbox.SQLServiceName {
		t.Fatalf("service name %q", spec.Name)
	}
	if spec.Account != `NT SERVICE\UnravisBlackboxSql` {
		t.Fatalf("the SQL service runs as %q, want the virtual account", spec.Account)
	}
	if spec.Account != blackbox.SQLServiceAccount {
		t.Fatalf("account %q drifted from blackbox.SQLServiceAccount %q", spec.Account, blackbox.SQLServiceAccount)
	}
	if !spec.SIDUnrestricted {
		t.Fatal("SIDUnrestricted is off: the service could not use the SID its data folder grants")
	}
	if len(g.env.locked) != 1 || !strings.HasPrefix(g.env.locked[0], blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))+" S-1-5-80-") {
		t.Fatalf("the SQL folder was not locked to the service SID: %v", g.env.locked)
	}
	// The default install binds the service to the installed config it validated.
	wantArgs := []string{"sql-service", "--config", filepath.Join(g.env.prog, defaultConfigName)}
	if !reflect.DeepEqual(spec.Args, wantArgs) {
		t.Fatalf("service args %v, want the installed config %v", spec.Args, wantArgs)
	}
	// The real deps wire the Windows service manager directly (both platforms).
	if _, ok := realDeps().sqlMgr.Svc.(blackbox.WinService); !ok {
		t.Fatalf("SQLManager is wired to %T, want blackbox.WinService (the bbSvc adapter drops Account/SIDUnrestricted)", realDeps().sqlMgr.Svc)
	}
}

// install-sql --config <other> registers the service against that EXACT config
// and locks the SQL folder of that config — never the default installed copy.
// The service must not read a folder that was never locked (BBX-5-02 fix).
func TestInstallSQLConfigPathBoundToService(t *testing.T) {
	g := newSQLRig(t)
	// A second, non-default config with its own recordings folder.
	otherFolder := filepath.Join(g.dir, "other-rec")
	other := localDefault(t)
	other.Name = "box-1"
	other.Folder = otherFolder
	otherPath := filepath.Join(g.dir, "other-blackbox.json")
	if err := blackbox.SaveConfig(otherPath, other, false); err != nil {
		t.Fatal(err)
	}
	c, out, errs := g.do("install-sql", "--config", otherPath)
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	// The service is registered against the exact config that was validated.
	want := []string{"sql-service", "--config", otherPath}
	if !reflect.DeepEqual(g.svc.spec.Args, want) {
		t.Fatalf("service args %v, want %v", g.svc.spec.Args, want)
	}
	// The locked folder is the SQL folder of THAT config, not the default one.
	if len(g.env.locked) != 1 || !strings.HasPrefix(g.env.locked[0], blackbox.SQLDataDir(otherFolder)+" S-1-5-80-") {
		t.Fatalf("the SQL folder of the given config was not locked: %v", g.env.locked)
	}
	if strings.Contains(g.env.locked[0], blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))) {
		t.Fatal("the default folder was locked instead of the given config's folder")
	}
	// Nothing executed: no SQL, no elevate helper, no host recorder.
	if g.runner.calls != 0 || len(g.elev.calls) != 0 || g.hostRuns != 0 {
		t.Fatalf("install-sql executed something: %d %v %d", g.runner.calls, g.elev.calls, g.hostRuns)
	}
}

// Every SQL command failure answers with a fixed reason code AND a fixed
// sentence — never the underlying error text, which can carry paths and
// configuration/parser prose (W8-07).
func TestSQLCommandsFixedReasons(t *testing.T) {
	// No installed Blackbox: install-sql says not-installed.
	r := newRig(t)
	r.d.sqlMgr = &blackbox.SQLManager{Svc: &fakeSQLSvc{memSvc: &memSvc{}}, Env: &fakeSQLDirEnv{memEnv: r.env}}
	c, out, _ := r.do("install-sql", "--json")
	if got := jsonAnswer(t, out); c != exitFail || got["reason"] != "not-installed" {
		t.Fatalf("%d %v", c, got)
	}
	g := newSQLRig(t)
	// Wrong confirmation: nothing is touched.
	c, out, _ = g.do("remove-sql", "--json", "--confirm-name", "typo")
	if got := jsonAnswer(t, out); c != exitFail || got["reason"] != "confirm-name" {
		t.Fatalf("%d %v", c, got)
	}
	if g.svc.state != blackbox.SvcNotInstalled || len(g.svc.calls) != 0 {
		t.Fatalf("remove-sql touched the machine on a wrong name: %v", g.svc.calls)
	}
	// No SQL service installed: not-installed.
	c, out, _ = g.do("remove-sql", "--json", "--confirm-name", "box-1")
	if got := jsonAnswer(t, out); c != exitFail || got["reason"] != "not-installed" {
		t.Fatalf("%d %v", c, got)
	}
	// No administrator rights: no-admin, nothing changed.
	g.env.admin = false
	c, out, _ = g.do("install-sql", "--json")
	if got := jsonAnswer(t, out); c != exitFail || got["reason"] != "no-admin" {
		t.Fatalf("%d %v", c, got)
	}
	if len(g.svc.calls) != 0 {
		t.Fatalf("install-sql changed the machine without admin rights: %v", g.svc.calls)
	}
}

// TestSQLAnswersNeverLeakErrorText (W8-07): a failure whose underlying error
// names a path and carries parser text still answers with the fixed sentence
// only, in both --json and terminal form.
func TestSQLAnswersNeverLeakErrorText(t *testing.T) {
	g := newSQLRig(t)
	broken := filepath.Join(g.dir, "broken-config.json")
	if err := os.WriteFile(broken, []byte(`{"keepDays": `), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"remove-sql", "--json", "--config", broken, "--confirm-name", "box-1"},
		{"enable-sql", "--json", "--config", broken},
		{"install-sql", "--json", "--config", broken},
	} {
		c, out, _ := g.do(args...)
		got := jsonAnswer(t, out)
		if c != exitFail {
			t.Fatalf("%v: %d %v", args, c, got)
		}
		msg, _ := got["message"].(string)
		if strings.Contains(msg, g.dir) || strings.Contains(msg, "broken-config") ||
			strings.Contains(msg, "keepDays") || strings.Contains(msg, "unexpected end") {
			t.Fatalf("%v: the answer leaked error text: %q", args, msg)
		}
	}
	// Terminal form is redacted too.
	c, _, errs := g.do("enable-sql", "--config", broken)
	if c != exitFail || strings.Contains(errs, g.dir) || strings.Contains(errs, "keepDays") {
		t.Fatalf("terminal answer leaked: %d %q", c, errs)
	}
}

// TestInstallSQLStoppedThenEnable (W8-03): install-sql creates the service
// STOPPED and prints the grant plus the activation step; enable-sql is the
// administrator-only owner activation that starts it. Nothing runs SQL.
func TestInstallSQLStoppedThenEnable(t *testing.T) {
	g := newSQLRig(t)
	c, out, errs := g.do("install-sql")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if g.svc.state != blackbox.SvcStopped {
		t.Fatalf("install-sql left the service %s, want stopped", g.svc.state)
	}
	if !strings.Contains(out, "enable-sql") || !strings.Contains(out, "stopped") {
		t.Fatalf("install-sql does not explain the activation step:\n%s", out)
	}
	if g.runner.calls != 0 || len(g.elev.calls) != 0 {
		t.Fatal("install-sql executed something")
	}
	// enable-sql activates: the service runs, still no SQL executed by the app.
	c, out, errs = g.do("enable-sql")
	if c != 0 {
		t.Fatalf("enable-sql: %d %s %s", c, out, errs)
	}
	if g.svc.state != blackbox.SvcRunning {
		t.Fatalf("enable-sql left the service %s", g.svc.state)
	}
	if g.runner.calls != 0 || len(g.elev.calls) != 0 || g.hostRuns != 0 {
		t.Fatal("enable-sql executed SQL or started the host")
	}
	// enable-sql without admin rights changes nothing.
	g2 := newSQLRig(t)
	if c, out, errs := g2.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	g2.env.admin = false
	c, out, _ = g2.do("enable-sql", "--json")
	if got := jsonAnswer(t, out); c != exitFail || got["reason"] != "no-admin" {
		t.Fatalf("%d %v", c, got)
	}
	if g2.svc.state != blackbox.SvcStopped {
		t.Fatalf("enable-sql started without admin: %s", g2.svc.state)
	}
}

// TestInstallSQLRelativeConfigBecomesAbsolute (W8-09): a relative --config is
// resolved against the installer's working directory and registered as an
// absolute path, so the SCM startup (a different working directory) opens the
// SAME file.
func TestInstallSQLRelativeConfigBecomesAbsolute(t *testing.T) {
	g := newSQLRig(t)
	otherFolder := filepath.Join(g.dir, "other-rec")
	other := localDefault(t)
	other.Name = "box-1"
	other.Folder = otherFolder
	if err := blackbox.SaveConfig(filepath.Join(g.dir, "rel-blackbox.json"), other, false); err != nil {
		t.Fatal(err)
	}
	// Install from a staging directory with a RELATIVE config path.
	t.Chdir(g.dir)
	c, out, errs := g.do("install-sql", "--config", "rel-blackbox.json")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	want := filepath.Join(g.dir, "rel-blackbox.json")
	if len(g.svc.spec.Args) != 3 || g.svc.spec.Args[2] != want || !filepath.IsAbs(g.svc.spec.Args[2]) {
		t.Fatalf("service args %v, want the absolute config %q", g.svc.spec.Args, want)
	}
	// From a DIFFERENT working directory, the registered path still opens the
	// same validated file.
	t.Chdir(t.TempDir())
	cfg, err := blackbox.LoadConfig(g.svc.spec.Args[2])
	if err != nil || cfg.Folder != otherFolder {
		t.Fatalf("the registered config resolves differently: %+v %v", cfg, err)
	}
}
