package blackbox

import (
	"path/filepath"
	"strings"
	"testing"
)

// BBC-06: a skipped certificate check on this PC is written to the administrator history: kind, address and mode, nothing else.
func TestAuditLocalCertSkipWritesHistoryLine(t *testing.T) {
	r := newSvcRig(t)
	if err := r.m.AuditLocalCertSkip("sql", `pcname\SQL1`, "trust"); err != nil {
		t.Fatal(err)
	}
	lines, problem, err := ReadAudit(filepath.Join(r.prog, ConfigChangeDir))
	if err != nil || problem != "" || len(lines) != 1 {
		t.Fatalf("history: %v %q %d", err, problem, len(lines))
	}
	l := lines[0]
	if l.Verb != LocalCertSkipAuditEvent || l.Result != "saved" || l.Detail != `source=sql address=pcname\SQL1 mode=trust` {
		t.Fatalf("line: %q %q %q", l.Verb, l.Detail, l.Result)
	}
}

// A busy history uses the service event source once, with the same detail.
func TestAuditLocalCertSkipFallsBackWhenHistoryIsBusy(t *testing.T) {
	r := newSvcRig(t)
	env := &mongoAuditTestEnv{Env: r.env}
	r.m.Env = env
	dir := filepath.Join(r.prog, ConfigChangeDir)
	if err := r.m.prepareChangeDir(dir); err != nil {
		t.Fatal(err)
	}
	release, err := acquireChangeLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	if err := r.m.AuditLocalCertSkip("redis", "127.0.0.1", "insecure"); err != nil {
		t.Fatal(err)
	}
	const want = "certificate check skipped on this PC source=redis address=127.0.0.1 mode=insecure"
	if len(env.events) != 1 || env.events[0] != want {
		t.Fatalf("fallback events: %q", env.events)
	}
	if lines, _, err := ReadAudit(dir); err != nil || len(lines) != 0 {
		t.Fatal("the fallback also wrote to the administrator history")
	}
}

// Only a kind, an address and a mode go in; anything that could carry a login or break the line is refused and nothing is written.
func TestAuditLocalCertSkipRefusesOddInput(t *testing.T) {
	r := newSvcRig(t)
	for _, c := range [][3]string{
		{"", "127.0.0.1", "insecure"}, {"ldap", "127.0.0.1", "insecure"}, {"sql", "127.0.0.1", "off"}, {"sql", "127.0.0.1", ""},
		{"sql", "", "trust"}, {"sql", "sa:secret@pcname", "trust"}, {"sql", "pcname x=1", "trust"}, {"sql", "pcname\nfake=1", "trust"},
		{"sql", strings.Repeat("a", 256), "trust"},
	} {
		if err := r.m.AuditLocalCertSkip(c[0], c[1], c[2]); err == nil {
			t.Errorf("accepted %q", c)
		}
	}
	if lines, _, err := ReadAudit(filepath.Join(r.prog, ConfigChangeDir)); err == nil && len(lines) != 0 {
		t.Errorf("a refused entry was written: %d lines", len(lines))
	}
}

// The real this-PC helper delegates to the Manager, so the line reaches the administrator history file (what makes auditRecorded true).
func TestThisPCAuditLocalCertSkipReachesAdminHistory(t *testing.T) {
	r := newSvcRig(t)
	pc := &ThisPC{Audit: r.m}
	if err := pc.AuditLocalCertSkip("sql", `pcname\SQL1`, "trust"); err != nil {
		t.Fatal(err)
	}
	lines, problem, err := ReadAudit(filepath.Join(r.prog, ConfigChangeDir))
	if err != nil || problem != "" || len(lines) != 1 {
		t.Fatalf("history: %v %q %d", err, problem, len(lines))
	}
	if l := lines[0]; l.Verb != LocalCertSkipAuditEvent || l.Detail != `source=sql address=pcname\SQL1 mode=trust` {
		t.Fatalf("line: %q %q", l.Verb, l.Detail)
	}
}

// Without a Manager the helper says it could not write, so the server keeps the app-side log line.
func TestThisPCAuditLocalCertSkipWithoutManagerFails(t *testing.T) {
	if err := (&ThisPC{}).AuditLocalCertSkip("sql", "pcname", "trust"); err == nil {
		t.Fatal("no Manager, yet no error")
	}
}
