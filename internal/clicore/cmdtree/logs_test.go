package cmdtree

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/logread"
)

// logsFixture points the logs commands (and the ops logs verbs) at temp folders holding a planted-secret app log, a keeper audit log
// and an ops audit log, and returns the folders.
type logsFixture struct{ app, keeper, opsAudit, crash string }

const logsPlantedCode = "Wpiej0gqouEbKuZLDk9Xk5Szx8NkFtjG"

func newLogsFixture(t *testing.T) logsFixture {
	t.Helper()
	f := logsFixture{app: t.TempDir(), keeper: t.TempDir(), opsAudit: t.TempDir(), crash: t.TempDir()}
	var b strings.Builder
	for i := 0; i < 30; i++ {
		lvl := "INFO"
		if i%10 == 0 {
			lvl = "ERROR"
		}
		fmt.Fprintf(&b, "time=2026-12-09T10:%02d:00+04:00 level=%s msg=line%02d\n", i, lvl, i)
	}
	b.WriteString("Open with http://127.0.0.1:1/launch?c=" + logsPlantedCode + " password=Hunter7SECRET\n")
	mustWrite(t, filepath.Join(f.app, "unravis.log"), b.String())
	mustWrite(t, filepath.Join(f.keeper, "audit.log"),
		`{"time":"2026-12-09T10:00:00Z","sid":"S-1-5-21-1-2-3-1001","name":"alice","pid":42,"op":"ops.read","record":"rec-id-1","outcome":"refused","reqId":"ops-1","reason":"check 3 image C:\\Users\\alice\\x.exe"}`+"\n")
	mustWrite(t, filepath.Join(f.opsAudit, "ops-audit-20261209.jsonl"),
		`{"seq":1,"time":"2026-12-09T10:00:00Z","verb":"blackbox","args":"--text hunter","callerSid":"S-1-5-18","parentImage":"C:\\Users\\alice\\salt.exe","rows":1,"outcome":"ok"}`+"\n")
	mustWrite(t, filepath.Join(f.crash, "crash-20261208T130308Z-1-go.txt"), "panic: boom\n")
	old := logsEnv
	oldOps := opsLogsEnv
	mk := func() logread.Env {
		return logread.Env{Dirs: map[logread.Kind]string{logread.KindApp: f.app, logread.KindKeeperAudit: f.keeper, logread.KindOpsAudit: f.opsAudit,
			logread.KindCrash: f.crash, logread.KindSetup: filepath.Join(f.app, "none"), logread.KindBlackbox: filepath.Join(f.app, "none")}, Now: time.Now}
	}
	logsEnv = mk
	opsLogsEnv = func() logread.Env {
		e := mk()
		sid, _ := opsCaller()
		e.CallerSystem = sid == "S-1-5-18"
		return e
	}
	t.Cleanup(func() { logsEnv, opsLogsEnv = old, oldOps })
	return f
}

func mustWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func decodeData(t *testing.T, out string) (map[string]any, map[string]any) {
	t.Helper()
	var env map[string]any
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	d, _ := env["data"].(map[string]any)
	m, _ := env["meta"].(map[string]any)
	return d, m
}

func TestLogsTailAndSearchAreScrubbedMarkedAndSecretFree(t *testing.T) {
	newLogsFixture(t)
	for _, args := range [][]string{
		{"logs", "tail", "--kind", "app", "--lines", "500", "--json"},
		{"logs", "search", "--kind", "app", "--text", "launch", "--json"},
		{"logs", "search", "--kind", "app", "--text", "SECRET", "--json"},
		{"logs", "tail", "--kind", "app", "--lines", "1", "--json"},
	} {
		r := run(t, nil, args...)
		if r.code != 0 {
			t.Fatalf("%v: exit %d %s", args, r.code, r.err)
		}
		if strings.Contains(r.out, logsPlantedCode) || strings.Contains(r.out, "Hunter7SECRET") {
			t.Fatalf("%v: a planted secret came out: %s", args, r.out)
		}
		_, meta := decodeData(t, r.out)
		if meta["untrustedText"] != true {
			t.Fatalf("%v: meta.untrustedText is not true: %v", args, meta)
		}
	}
	r := run(t, nil, "logs", "tail", "--kind", "app", "--level", "error", "--json")
	d, _ := decodeData(t, r.out)
	if lines, _ := d["lines"].([]any); len(lines) != 3 {
		t.Fatalf("level error: %v", d["lines"])
	}
}

func TestLogsRefusalsAreFixedSentencesAndExitCodes(t *testing.T) {
	f := newLogsFixture(t)
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"logs", "tail", "--kind", "keeper-audit", "--json"}, 5}, // admin-only: "no such log" on the plain route
		{[]string{"logs", "tail", "--kind", "ops-audit", "--json"}, 5},
		{[]string{"logs", "tail", "--kind", "nope", "--json"}, 5},
		{[]string{"logs", "tail", "--kind", "../../etc/passwd", "--json"}, 5},
		{[]string{"logs", "tail", "--kind", "app", "--lines", "501", "--json"}, 2},
		{[]string{"logs", "tail", "--kind", "app", "--level", "loud", "--json"}, 2},
		{[]string{"logs", "tail", "--kind", "app", "--since", "2026-12-09T10:00:00", "--json"}, 2}, // no zone
		{[]string{"logs", "tail", "--kind", "crash", "--level", "error", "--json"}, 2},
		{[]string{"logs", "tail", "--kind", "app", "--file", "9", "--json"}, 5},
		{[]string{"logs", "search", "--kind", "app", "--text", "a", "--json"}, 2},
		{[]string{"logs", "tail", "--json"}, 2},
	}
	for _, c := range cases {
		r := run(t, nil, c.args...)
		if r.code != c.code {
			t.Errorf("%v: exit %d, want %d (%s%s)", c.args, r.code, c.code, r.out, r.err)
		}
		for _, leak := range []string{f.app, f.keeper, "alice", `C:\Users`} {
			if strings.Contains(r.out+r.err, leak) {
				t.Errorf("%v: the refusal names %q: %s%s", c.args, leak, r.out, r.err)
			}
		}
	}
	// the admin-only kinds are not even listed on the plain route
	r := run(t, nil, "logs", "list", "--json")
	if strings.Contains(r.out, "keeper-audit") || strings.Contains(r.out, "ops-audit") {
		t.Fatalf("the plain list shows an admin-only kind: %s", r.out)
	}
}

func TestOpsLogsServeAdminKindsWithFixedFieldsAndAnAuditLineWithoutTheSearchText(t *testing.T) {
	f := newLogsFixture(t)
	e := newOpsEnv(t)
	_ = f
	r := run(t, nil, "ops", "logs", "tail", "--kind", "keeper-audit", "--json")
	if r.code != 0 {
		t.Fatalf("exit %d %s%s", r.code, r.out, r.err)
	}
	for _, leak := range []string{"alice", "rec-id-1", "x.exe", "S-1-5-21", "check 3", `\"pid\"`, `\"name\"`} {
		if strings.Contains(r.out, leak) {
			t.Fatalf("keeper-audit leaked %q: %s", leak, r.out)
		}
	}
	if !strings.Contains(r.out, `\"caller\":\"account\"`) {
		t.Fatalf("no caller class: %s", r.out)
	}
	r = run(t, nil, "ops", "logs", "tail", "--kind", "ops-audit", "--json")
	if r.code != 0 || strings.Contains(r.out, "hunter") || strings.Contains(r.out, "alice") || !strings.Contains(r.out, "salt.exe") {
		t.Fatalf("ops-audit: %d %s", r.code, r.out)
	}
	r = run(t, nil, "ops", "logs", "search", "--kind", "keeper-audit", "--text", "TopSecretNeedle", "--json")
	if r.code != 0 {
		t.Fatalf("search: %d %s%s", r.code, r.out, r.err)
	}
	for _, rec := range e.records() {
		raw, _ := json.Marshal(rec)
		if strings.Contains(string(raw), "TopSecretNeedle") {
			t.Fatalf("the audit line holds the search text: %s", raw)
		}
	}
	if recs := e.records(); len(recs) < 3 || !strings.Contains(recs[len(recs)-1].Args, "textChars=15") {
		t.Fatalf("audit lines: %+v", recs)
	}
	// a SYSTEM caller (the test caller is S-1-5-18) does not read the per-user logs
	r = run(t, nil, "ops", "logs", "tail", "--kind", "app", "--json")
	if r.code == 0 {
		t.Fatalf("a SYSTEM caller read a per-user log (exit 0)")
	}
}

func TestDiagStatusAndBundleWork(t *testing.T) {
	newLogsFixture(t)
	r := run(t, nil, "diag", "status", "--json")
	if r.code != 0 {
		t.Fatalf("status exit %d %s%s", r.code, r.out, r.err)
	}
	d, _ := decodeData(t, r.out)
	if fs, _ := d["findings"].([]any); len(fs) < 3 {
		t.Fatalf("findings: %v", d["findings"])
	}
	r = run(t, nil, "diag", "bundle", "--lines-per-log", "3", "--json")
	if r.code != 0 || strings.Contains(r.out, logsPlantedCode) || strings.Contains(r.out, "Hunter7SECRET") {
		t.Fatalf("bundle: %d %s", r.code, r.out)
	}
	d, _ = decodeData(t, r.out)
	if tails, _ := d["tails"].(map[string]any); tails["app"] == nil || tails["keeper-audit"] != nil {
		t.Fatalf("tails: %v", d["tails"])
	}
	if r := run(t, nil, "diag", "bundle", "--lines-per-log", "201", "--json"); r.code != 2 {
		t.Fatalf("201 lines per log: exit %d", r.code)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "bundle.json")
	if r := run(t, nil, "diag", "bundle", "-o", "json", "--output-file", out); r.code != 0 {
		t.Fatalf("output file: %d %s%s", r.code, r.out, r.err)
	}
	if b, err := os.ReadFile(out); err != nil || strings.Contains(string(b), "Hunter7SECRET") { //nolint:gosec // G304: the test's own output file
		t.Fatalf("bundle file: %v", err)
	}
}
