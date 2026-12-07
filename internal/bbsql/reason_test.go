package bbsql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

// reason_test.go pins the BL-811 failure reason: a closed set of words, mapped
// from the C10 codes, phase-aware, never carrying driver text.

func TestReasonOfRepresentativeErrors(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		connect bool
		want    string
	}{
		{"nil is no reason", nil, true, ""},
		{"refused", errors.New("unable to open tcp connection with host 'localhost:1433': dial tcp 127.0.0.1:1433: connectex: No connection could be made because the target machine actively refused it."), true, ReasonConnect},
		{"connection refused (go text)", errors.New("dial tcp 127.0.0.1:1655: connect: connection refused"), true, ReasonConnect},
		{"unreachable", errors.New("network is unreachable"), true, ReasonConnect},
		{"no such host", errors.New("lookup nope: no such host"), true, ReasonConnect},
		{"self-signed certificate", errors.New("TLS Handshake failed: tls: failed to verify certificate: x509: certificate signed by unknown authority"), true, ReasonTLS},
		{"pinned cert mismatch", errors.New("TLS Handshake failed: certificate pin mismatch"), true, ReasonTLS},
		{"encryption not supported", errors.New("Server does not support encryption"), true, ReasonTLS},
		{"login failed text", errors.New("login error: Login failed for user 'CORP\\svc'."), true, ReasonLogin},
		{"login failed number", mssql.Error{Number: 18456, Message: "Login failed for user"}, true, ReasonLogin},
		{"cannot open database", mssql.Error{Number: 4060, Message: "Cannot open database"}, true, ReasonLogin},
		{"dial timeout", errors.New("dial tcp 127.0.0.1:1655: i/o timeout"), true, ReasonTimeout},
		{"tls handshake timeout is a silent server, not a bad cert", errors.New("tls: handshake timeout"), true, ReasonTimeout},
		{"deadline exceeded", context.DeadlineExceeded, true, ReasonTimeout},
		{"driver timeout number", mssql.Error{Number: -2, Message: "Timeout expired"}, true, ReasonTimeout},
		{"permission is not login", mssql.Error{Number: 229, Message: "The SELECT permission was denied"}, true, ReasonRights},
		{"unknown text", errors.New("something odd"), true, ReasonOther},
		{"fixed query-failed", &Error{CodeQuery, "x"}, false, ReasonQuery},
		{"fixed query-timeout", &Error{CodeTimeout, "x"}, false, ReasonQuery},
		{"fixed tls in a query", &Error{CodeTLS, "x"}, false, ReasonTLS},
		{"too many rights", ErrTooManyRights, false, ReasonRights},
		// The owner's rule (limit load, not duration): a slow or silent server
		// after the connection was open is never reported as a connect
		// "timeout" or "connect" failure.
		{"read timeout after connect", errors.New("read tcp 127.0.0.1:50000->127.0.0.1:1655: i/o timeout"), false, ReasonQuery},
		{"dropped after connect", errors.New("write tcp: connection refused"), false, ReasonQuery},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ReasonOf(c.err, c.connect)
			if got != c.want {
				t.Fatalf("ReasonOf = %q, want %q", got, c.want)
			}
			if got != "" && !ValidReason(got) {
				t.Fatalf("%q is outside the closed set", got)
			}
		})
	}
}

func TestReasonSetIsClosed(t *testing.T) {
	want := []string{"connect", "tls", "login", "timeout", "query", "rights", "other"}
	if strings.Join(FailReasons, ",") != strings.Join(want, ",") {
		t.Fatalf("FailReasons = %v, want %v", FailReasons, want)
	}
	for _, ok := range want {
		if !ValidReason(ok) {
			t.Errorf("ValidReason(%q) = false", ok)
		}
	}
	for _, bad := range []string{"", "Connect", "login-failed", "CORP\\svc", "connect ", "refused"} {
		if ValidReason(bad) {
			t.Errorf("ValidReason(%q) = true", bad)
		}
	}
}

// TestEveryCodeHasAReason fails when a Code* constant is added to the package
// without a word in reasonByCode, and when the table names a code that no
// longer exists.
func TestEveryCodeHasAReason(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	codes := map[string]string{}
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, n := range vs.Names {
					if !strings.HasPrefix(n.Name, "Code") || i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					v, _ := strconv.Unquote(lit.Value)
					codes[n.Name] = v
				}
			}
		}
	}
	if len(codes) < 15 {
		t.Fatalf("found only %d Code constants; the parser walk is broken", len(codes))
	}
	seen := map[string]bool{}
	for name, v := range codes {
		r, ok := reasonByCode[v]
		if !ok {
			t.Errorf("%s (%q) has no entry in reasonByCode", name, v)
			continue
		}
		if !ValidReason(r) {
			t.Errorf("%s maps to %q, outside the closed set", name, r)
		}
		seen[v] = true
	}
	for v := range reasonByCode {
		if !seen[v] {
			t.Errorf("reasonByCode has %q, which is no Code constant", v)
		}
	}
}

func TestReasonNeverCarriesDriverText(t *testing.T) {
	raw := errors.New(`Login failed for user 'CORP\svc-blackbox' on server BG-SRV-UK-01 password hunter2`)
	got := ReasonOf(raw, true)
	for _, secret := range []string{"CORP", "svc-blackbox", "BG-SRV", "hunter2"} {
		if strings.Contains(got, secret) {
			t.Fatalf("reason %q leaks %q", got, secret)
		}
	}
	if !ValidReason(got) {
		t.Fatalf("reason %q outside the closed set", got)
	}
}

// failedConnectRunner returns a runner whose connect fails with err.
func failedConnectRunner(t *testing.T, now time.Time, err error) *Runner {
	t.Helper()
	r := newFakeRunner(t, nil, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
	r.Connect = func(ConnConfig) (Queryer, func() error, error) { return nil, nil, err }
	return r
}

func statusReason(t *testing.T, dir string) (StatusDoc, map[string]json.RawMessage) {
	t.Helper()
	data, rerr := os.ReadFile(StatusPath(dir))
	if rerr != nil {
		t.Fatal(rerr)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	return readStatusRaw(t, dir), raw
}

func TestFailedConnectWritesReasonToStatus(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	cases := map[string]struct {
		err  error
		want string
	}{
		"connect": {errors.New("dial tcp 127.0.0.1:1433: connection refused"), ReasonConnect},
		"tls":     {errors.New("tls: failed to verify certificate: x509: certificate signed by unknown authority"), ReasonTLS},
		"login":   {errors.New("Login failed for user 'CORP\\svc'"), ReasonLogin},
		"timeout": {errors.New("dial tcp 127.0.0.1:1655: i/o timeout"), ReasonTimeout},
		"other":   {errors.New("something odd"), ReasonOther},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := failedConnectRunner(t, now, c.err)
			if err := r.Tick(now); err == nil {
				t.Fatal("tick succeeded")
			}
			doc, raw := statusReason(t, r.Dir)
			if doc.Reason != c.want {
				t.Fatalf("status reason = %q, want %q", doc.Reason, c.want)
			}
			for k := range raw {
				switch k {
				case "enabled", "state", "lastOK", "failures", "reason", "code", "failedAt":
				default:
					t.Errorf("status has an unexpected key %q", k)
				}
			}
			data, _ := os.ReadFile(StatusPath(r.Dir))
			for _, secret := range []string{"CORP", "svc", "x509", "refused"} {
				if strings.Contains(string(data), secret) {
					t.Errorf("status.json leaks %q: %s", secret, data)
				}
			}
		})
	}
}

func TestSuccessClearsReasonAndOmitsTheKey(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{}}
	ceilingOK(q)
	q.replies[Statements["bb:waits"]] = fakeWaitRows(1)
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
	fail := true
	r.Connect = func(ConnConfig) (Queryer, func() error, error) {
		if fail {
			return nil, nil, errors.New("dial tcp 127.0.0.1:1433: connection refused")
		}
		return q, func() error { return nil }, nil
	}
	if err := r.Tick(now); err == nil {
		t.Fatal("first tick should fail")
	}
	if doc, _ := statusReason(t, r.Dir); doc.Reason != ReasonConnect {
		t.Fatalf("reason after failure = %q", doc.Reason)
	}
	fail = false
	later := now.Add(10 * time.Minute)
	r.Now = func() time.Time { return later }
	if err := r.Tick(later); err != nil {
		t.Fatalf("recovery tick: %v", err)
	}
	doc, raw := statusReason(t, r.Dir)
	if doc.Reason != "" {
		t.Fatalf("reason after success = %q, want none", doc.Reason)
	}
	if _, has := raw["reason"]; has {
		t.Fatal("status.json still has a reason key after success")
	}
}

// A failure after the connection was open is "query", never "connect" or
// "timeout" (limit load, not duration).
func TestFailureAfterConnectIsQueryReason(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{}}
	q.errFor = func(text string) error {
		if text == Statements["bb:waits"] {
			return errors.New("read tcp 127.0.0.1:50000->127.0.0.1:1655: i/o timeout")
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
	if err := r.Tick(now); err == nil {
		t.Fatal("tick succeeded")
	}
	if doc, _ := statusReason(t, r.Dir); doc.Reason != ReasonQuery {
		t.Fatalf("reason = %q, want %q", doc.Reason, ReasonQuery)
	}
}

// An older status.json has no reason and must still read, strictly.
func TestOldStatusWithoutReasonStillReads(t *testing.T) {
	dir := t.TempDir()
	old := `{"enabled":true,"state":"ok","lastOK":"2026-03-04T09:00:00Z","failures":0}`
	if err := os.WriteFile(StatusPath(dir), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	doc := readStatusRaw(t, dir)
	if doc.Reason != "" || !doc.Enabled || doc.State != "ok" {
		t.Fatalf("old doc read as %+v", doc)
	}
}

// A restart keeps the reason an earlier run left while failures remain, and
// ignores a word outside the closed set.
func TestReasonSurvivesRestartOnlyWhenValid(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	for name, c := range map[string]struct{ file, want string }{
		"valid":      {`{"enabled":false,"state":"auto-off","failures":10,"reason":"tls"}`, ReasonTLS},
		"invalid":    {`{"enabled":false,"state":"auto-off","failures":10,"reason":"CORP\\svc"}`, ""},
		"no reason":  {`{"enabled":false,"state":"auto-off","failures":10}`, ""},
		"unreadable": {`not json`, ""},
		"oversize":   {`{"reason":"tls","pad":"` + strings.Repeat("x", 5000) + `"}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "sql")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(StatusPath(dir), []byte(c.file), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Save(filepath.Join(dir, "state.json"), State{Interval: MaxInterval, Failures: 10, AutoOff: true, State: StateAutoOff}); err != nil {
				t.Fatal(err)
			}
			r := NewRunner(dir, ConnConfig{})
			r.Now = func() time.Time { return now }
			if err := r.Tick(now); err != nil {
				t.Fatalf("auto-off tick: %v", err)
			}
			if doc, _ := statusReason(t, dir); doc.Reason != c.want {
				t.Fatalf("reason = %q, want %q", doc.Reason, c.want)
			}
		})
	}
	_ = fmt.Sprint
}

// A rights-ceiling failure is "rights" whatever its public code, unless the code says login or a timeout.
func TestReasonOfRights(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"permission", &Error{CodePermission, "x"}, ReasonRights},
		{"too many rights", ErrTooManyRights, ReasonRights},
		{"unreadable proof keeps its origin", &ceilingError{&Error{CodeFailed, "x"}}, ReasonRights},
		{"login in the ceiling stays login", &ceilingError{&Error{CodeLoginFailed, "x"}}, ReasonLogin},
		{"query timeout in the ceiling stays query", &ceilingError{&Error{CodeTimeout, "x"}}, ReasonQuery},
		{"connect timeout in the ceiling stays timeout", &ceilingError{&Error{CodeConnectTimeout, "x"}}, ReasonTimeout},
	}
	for _, c := range cases {
		if got := ReasonOf(c.err, true); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFailureWritesCodeAndTimeAndSuccessClearsThem(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	r := failedConnectRunner(t, now, mssql.Error{Number: 18456, Message: "Login failed for user 'CORP-svc'"})
	if err := r.Tick(now); err == nil {
		t.Fatal("tick succeeded")
	}
	doc, _ := statusReason(t, r.Dir)
	if doc.Reason != ReasonLogin || doc.Code != CodeLoginFailed || doc.FailedAt == nil || !doc.FailedAt.Equal(now) {
		t.Fatalf("%+v", doc)
	}
	if data, _ := os.ReadFile(StatusPath(r.Dir)); strings.Contains(string(data), "CORP") {
		t.Fatalf("raw text in status: %s", data)
	}
}

func TestSuccessClearsCodeAndTime(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{}}
	ceilingOK(q)
	q.replies[Statements["bb:waits"]] = fakeWaitRows(1)
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
	fail := true
	r.Connect = func(ConnConfig) (Queryer, func() error, error) {
		if fail {
			return nil, nil, errors.New("dial tcp 127.0.0.1:1433: connection refused")
		}
		return q, func() error { return nil }, nil
	}
	_ = r.Tick(now)
	fail = false
	later := now.Add(10 * time.Minute)
	r.Now = func() time.Time { return later }
	if err := r.Tick(later); err != nil {
		t.Fatal(err)
	}
	_, raw := statusReason(t, r.Dir)
	for _, k := range []string{"reason", "code", "failedAt"} {
		if _, has := raw[k]; has {
			t.Errorf("%s still present after success", k)
		}
	}
}

// A restart keeps a valid code and time and drops invalid ones.
func TestCodeAndTimeSurviveRestartOnlyWhenValid(t *testing.T) {
	now := time.Now().UTC()
	good := now.Add(-time.Hour).Format(time.RFC3339)
	future := now.Add(time.Hour).Format(time.RFC3339)
	for name, c := range map[string]struct {
		file, code string
		hasTime    bool
	}{
		"valid":     {`{"enabled":false,"state":"auto-off","failures":10,"code":"permission","failedAt":"` + good + `"}`, "permission", true},
		"bad code":  {`{"enabled":false,"state":"auto-off","failures":10,"code":"CORP-svc","failedAt":"` + good + `"}`, "", true},
		"future":    {`{"enabled":false,"state":"auto-off","failures":10,"code":"permission","failedAt":"` + future + `"}`, "permission", false},
		"bad time":  {`{"enabled":false,"state":"auto-off","failures":10,"failedAt":"yesterday"}`, "", false},
		"no fields": {`{"enabled":false,"state":"auto-off","failures":10}`, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "sql")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(StatusPath(dir), []byte(c.file), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Save(filepath.Join(dir, "state.json"), State{Interval: MaxInterval, Failures: 10, AutoOff: true, State: StateAutoOff}); err != nil {
				t.Fatal(err)
			}
			r := NewRunner(dir, ConnConfig{})
			r.Now = func() time.Time { return now }
			if err := r.Tick(now); err != nil {
				t.Fatal(err)
			}
			doc, _ := statusReason(t, dir)
			if doc.Code != c.code || (doc.FailedAt != nil) != c.hasTime {
				t.Fatalf("%+v", doc)
			}
		})
	}
}
