package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-811: config set probe.port / probe.instance / probe.serverCertificate through the CLI, the SQL restart that makes them take effect,
// and the failure reason in sql-status.

// portableSQLRig is newSQLRig with a host install that is valid on any OS: the settings carry a log folder of the test machine, not the
// Windows default C:\inetpub\logs\LogFiles, which Linux does not accept as a full path.
func portableSQLRig(t *testing.T) *sqlRig {
	t.Helper()
	return wireSQLRig(installedRig(t))
}

// runningSQLRig is a SQL rig with the SQL service installed and running, the service call log cleared.
func runningSQLRig(t *testing.T) *sqlRig {
	t.Helper()
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("install-sql: %d %s %s", c, out, errs)
	}
	if c, out, errs := g.do("enable-sql"); c != 0 {
		t.Fatalf("enable-sql: %d %s %s", c, out, errs)
	}
	if g.svc.state != blackbox.SvcRunning {
		t.Fatalf("the SQL service is %s", g.svc.state)
	}
	g.svc.calls = nil
	return g
}

func installedProbe(t *testing.T, g *sqlRig) blackbox.Probe {
	t.Helper()
	cfg, err := blackbox.LoadConfig(filepath.Join(g.env.prog, defaultConfigName))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Probe
}

func TestConfigSetProbePortRestartsARunningSQLServiceAndRollsBack(t *testing.T) {
	g := runningSQLRig(t)
	c, out, errs := g.do("config", "set", "probe.port", "1655", "--json")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	ans := jsonAnswer(t, out)
	if ans["ok"] != true || ans["sqlRestarted"] != true || !strings.Contains(ans["sqlNote"].(string), "restarted") {
		t.Fatalf("%v", ans)
	}
	if strings.Join(g.svc.calls, ",") != "stop,start" {
		t.Fatalf("the SQL service calls were %v", g.svc.calls)
	}
	if p := installedProbe(t, g); p.Port != 1655 || p.Enabled {
		t.Fatalf("%+v", p)
	}
	// It is in the audited history, and the plain-words line is shown in text mode too.
	if c, out, _ := g.do("config", "history", "--json"); c != 0 || !strings.Contains(out, "probe.port 1655") || !strings.Contains(out, `"verified":true`) {
		t.Fatalf("history: %d %s", c, out)
	}
	g.svc.calls = nil
	c, out, errs = g.do("config", "rollback", "--json")
	if c != 0 {
		t.Fatalf("rollback: %d %s %s", c, out, errs)
	}
	ans = jsonAnswer(t, out)
	if ans["sqlRestarted"] != true || strings.Join(g.svc.calls, ",") != "stop,start" {
		t.Fatalf("a rollback that changes the reach must restart SQL: %v %v", ans, g.svc.calls)
	}
	if p := installedProbe(t, g); p.Port != 0 {
		t.Fatalf("the port came back: %+v", p)
	}
	// A rollback that does not touch the reach leaves SQL alone.
	if c, out, errs := g.do("config", "set", "web.iis", "off", "--json"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	g.svc.calls = nil
	if c, out, errs := g.do("config", "rollback", "--json"); c != 0 || strings.Contains(out, "sqlRestarted") {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if len(g.svc.calls) != 0 {
		t.Fatalf("an unrelated rollback touched SQL: %v", g.svc.calls)
	}
}

func TestConfigSetProbeLeavesAStoppedSQLServiceAlone(t *testing.T) {
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	c, out, errs := g.do("config", "set", "probe.instance", "SQLB", "--json")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	ans := jsonAnswer(t, out)
	if ans["sqlRestarted"] != false || !strings.Contains(ans["sqlNote"].(string), "not running") {
		t.Fatalf("%v", ans)
	}
	for _, call := range g.svc.calls {
		if call == "start" || call == "stop" {
			t.Fatalf("a stopped SQL service was touched: %v", g.svc.calls)
		}
	}
	if p := installedProbe(t, g); p.Instance != "SQLB" || p.Port != 0 {
		t.Fatalf("%+v", p)
	}
	// Text mode carries the same note.
	if c, out, _ := g.do("config", "set", "probe.instance", "clear"); c != 0 || !strings.Contains(out, "not running") {
		t.Fatalf("%d %s", c, out)
	}
}

func TestConfigSetProbeWithoutASQLManagerStillWorks(t *testing.T) {
	r := installedRig(t)
	for _, args := range [][]string{
		{"config", "set", "probe.port", "1655", "--json"},
		{"config", "set", "probe.port", "clear", "--json"},
		{"config", "set", "probe.instance", "SQLB", "--json"},
		{"config", "set", "probe.instance", "clear", "--json"},
	} {
		c, out, errs := r.do(args...)
		if c != 0 || !strings.Contains(out, `"ok":true`) || strings.Contains(out, "sqlRestarted\":true") {
			t.Fatalf("%v: %d %s %s", args, c, out, errs)
		}
	}
}

func TestConfigSetProbeRefusals(t *testing.T) {
	r := installedRig(t)
	for name, args := range map[string][]string{
		"port zero":           {"config", "set", "probe.port", "0"},
		"port too big":        {"config", "set", "probe.port", "65536"},
		"port not a number":   {"config", "set", "probe.port", "abc"},
		"port with --every":   {"config", "set", "probe.port", "1655", "--every", "5m"},
		"missing value":       {"config", "set", "probe.port"},
		"extra word":          {"config", "set", "probe.port", "1655", "1656"},
		"unknown probe word":  {"config", "set", "probe.host", "other"},
		"certificate path":    {"config", "set", "probe.serverCertificate", "C:/x.pem"},
		"certificate on":      {"config", "set", "probe.serverCertificate", "on"},
		"instance default":    {"config", "set", "probe.instance", "default"},
		"instance with slash": {"config", "set", "probe.instance", "a/b"},
		"instance too long":   {"config", "set", "probe.instance", strings.Repeat("a", 17)},
	} {
		c, out, errs := r.do(append(args, "--json")...)
		if c == 0 || strings.Contains(out, `"ok":true`) {
			t.Errorf("%s was accepted: %d %s %s", name, c, out, errs)
		}
	}
	// Nothing changed, and nothing refused reached the history.
	if c, out, _ := r.do("config", "history", "--json"); c != 0 || strings.Contains(out, `"seq"`) {
		t.Errorf("history after refusals: %d %s", c, out)
	}
}

func TestConfigSetProbeCertificatePinsOnlyTheFetchedFile(t *testing.T) {
	r := installedRig(t)
	folder := filepath.Join(r.dir, "rec")
	// Before sql-fetch-cert there is nothing to pin.
	if c, out, _ := r.do("config", "set", "probe.serverCertificate", "fetched", "--json"); c == 0 || strings.Contains(out, `"ok":true`) {
		t.Fatalf("pinned a file that is not there: %d %s", c, out)
	}
	_, der := testCert(t, time.Now().Add(time.Hour))
	if err := os.MkdirAll(blackbox.SQLDataDir(folder), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blackbox.FetchedCertPath(folder), der, 0o600); err != nil {
		t.Fatal(err)
	}
	if c, out, errs := r.do("config", "set", "probe.serverCertificate", "fetched", "--json"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	cfg, err := blackbox.LoadConfig(filepath.Join(r.env.prog, defaultConfigName))
	if err != nil || cfg.Probe.ServerCertificate != blackbox.FetchedCertPath(folder) {
		t.Fatalf("%v %+v", err, cfg.Probe)
	}
	if c, out, _ := r.do("config", "set", "probe.serverCertificate", "off", "--json"); c != 0 || !strings.Contains(out, `"ok":true`) {
		t.Fatalf("%d %s", c, out)
	}
}

func TestSQLStatusShowsTheLastFailedConnectReason(t *testing.T) {
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if c, out, errs := g.do("enable-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	dir := blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		p := filepath.Join(dir, "status.json")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		now := g.d.now()
		if err := os.Chtimes(p, now, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, reason := range []string{"connect", "tls", "login", "timeout", "query", "rights", "other"} {
		write(`{"enabled":true,"state":"backing-off","failures":3,"reason":"` + reason + `"}`)
		c, out, errs := g.do("sql-status")
		if c != 0 || !strings.Contains(out, "Last failed connect: "+reason+". ") {
			t.Fatalf("%s text: %d %s %s", reason, c, out, errs)
		}
		c, out, _ = g.do("sql-status", "--json")
		ans := jsonAnswer(t, out)
		sql, _ := ans["sql"].(map[string]any)
		if c != 0 || sql["reason"] != reason {
			t.Fatalf("%s json: %d %s", reason, c, out)
		}
		// The reason is on the command's answer, never inside the four-field runner status.
		if runner, _ := sql["runner"].(map[string]any); runner["reason"] != nil {
			t.Fatalf("the reason leaked into the runner status: %v", runner)
		}
	}
	// An old status.json without the field, free text and a healthy state all print no reason line.
	for _, text := range []string{
		`{"enabled":true,"state":"backing-off","failures":3}`,
		`{"enabled":true,"state":"backing-off","failures":3,"reason":"Login failed for user sa"}`,
		`{"enabled":true,"state":"on","failures":0,"reason":"tls"}`,
	} {
		write(text)
		c, out, _ := g.do("sql-status")
		if c != 0 || strings.Contains(out, "Last failed connect") {
			t.Fatalf("%s: %d %s", text, c, out)
		}
		if _, out, _ := g.do("sql-status", "--json"); strings.Contains(out, `"reason"`) {
			t.Fatalf("%s: json carries a reason: %s", text, out)
		}
	}
}

func TestSQLStatusShowsTheLastFailureLineAndTheDeniedReason(t *testing.T) {
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if c, out, errs := g.do("enable-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	dir := blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "status.json")
	at := g.d.now().UTC().Add(-time.Minute).Format(time.RFC3339)
	write := func(text string) {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		now := g.d.now()
		if err := os.Chtimes(p, now, now); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"enabled":false,"state":"denied","failures":1,"reason":"rights","code":"too-many-rights","failedAt":"` + at + `"}`)
	c, out, errs := g.do("sql-status")
	if c != 0 || !strings.Contains(out, "latched itself off (reason rights)") || !strings.Contains(out, "last failure: too-many-rights, reason rights, "+at) || !strings.Contains(out, "Run this grant in SSMS") {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	c, out, _ = g.do("sql-status", "--json")
	sql, _ := jsonAnswer(t, out)["sql"].(map[string]any)
	if c != 0 || sql["code"] != "too-many-rights" || sql["failedAt"] != at {
		t.Fatalf("%d %s", c, out)
	}
	write(`{"enabled":false,"state":"denied","failures":1}`)
	c, out, _ = g.do("sql-status")
	if c != 0 || !strings.Contains(out, "no reason saved") || strings.Contains(out, "last failure:") || !strings.Contains(out, "Run this grant in SSMS") {
		t.Fatalf("%d %s", c, out)
	}
}
