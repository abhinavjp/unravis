package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/dbcheck"
	"api-audit-explorer/internal/dbhealth"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/sqlaccess"
	"api-audit-explorer/internal/sqlconn"
)

const bbCheckPath = "/api/blackbox/check-connection"

// The fake Redis is this test process, which the real Windows owner check refuses (BL-1520).
func init() {
	dbcheck.ListenerCheck = func(net.Conn, int, time.Time) error { return nil }
}

func bbCheckCall(t *testing.T, h http.Handler, body string) (int, dbcheck.Result, string) {
	t.Helper()
	res := request(h, http.MethodPost, bbCheckPath, body, true)
	var out dbcheck.Result
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("answer is not a result: %v %s", err, res.Body)
	}
	return res.Code, out, res.Body.String()
}

func TestCheckConnectionNeedsTheSessionTokenAndAKnownKind(t *testing.T) {
	h := New(&fakeRepository{}, nil, testToken, false)
	if res := request(h, http.MethodPost, bbCheckPath, `{"kind":"sql"}`, false); res.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d", res.Code)
	}
	if res := request(h, http.MethodGet, bbCheckPath, "", true); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %d", res.Code)
	}
	for _, body := range []string{`{"kind":"oracle"}`, `{"kind":""}`, `{"kind":"sql","sqlText":"drop table x"}`} {
		if res := request(h, http.MethodPost, bbCheckPath, body, true); res.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d %s", body, res.Code, res.Body)
		}
	}
}

/* ------------------------------------------------------------------ SQL Server */

// sqlCheckEnv stubs the SQL driver: the saved server name picks what the "driver" says, as the real one would say it.
func sqlCheckEnv(t *testing.T, server string, verdict string) http.Handler {
	t.Helper()
	oldTest, oldAccess := testSQLFn, accessSQLFn
	t.Cleanup(func() { testSQLFn, accessSQLFn = oldTest, oldAccess })
	say := map[string]string{
		"login":   "Login failed for user 'svc_secret' on PRODSQL01",
		"db":      "mssql: Cannot open database \"AuditDB\" requested by the login",
		"cert":    "x509: certificate signed by unknown authority",
		"tls":     "TLS Handshake failed: tls: first record does not look like a TLS handshake",
		"time":    "read tcp 10.1.1.5:1655: i/o timeout",
		"net":     "unable to open tcp connection with host 'PRODSQL01:1655': dial tcp: lookup PRODSQL01: no such host",
		"sspi":    "SSPI: the target principal name is incorrect",
		"strange": "something unheard of",
	}
	testSQLFn = func(_ context.Context, tg dbhealth.SQLTarget) (dbhealth.TestResult, error) {
		if msg, bad := say[tg.Server]; bad {
			return dbhealth.TestResult{}, errors.New(msg)
		}
		return dbhealth.TestResult{Version: "16.0.1000", Databases: []string{"Audit"}}, nil
	}
	accessSQLFn = func(_ context.Context, _ dbhealth.SQLTarget) sqlaccess.Report {
		return sqlaccess.Report{Reached: true, Verdict: verdict, Checks: []sqlaccess.Check{}}
	}
	saved := &fakeSavedSQL{in: sqlconn.Input{Server: server, Auth: "sql", Username: "svc_secret", Password: "stored-pw-77", Database: "AuditDB", Encrypt: "mandatory"}} //nolint:gosec // planted secrets for the leak test
	return New(&fakeRepository{}, nil, testToken, false, WithSQLConnections(saved))
}

func TestCheckSQLOneAnswerPerReasonCode(t *testing.T) {
	for _, c := range []struct {
		server, verdict, want string
	}{
		{"fine", sqlaccess.VerdictReady, dbcheck.ReasonOK},
		{"login", sqlaccess.VerdictReady, dbcheck.ReasonLoginRefused},
		{"db", sqlaccess.VerdictReady, dbcheck.ReasonWrongDatabase},
		{"cert", sqlaccess.VerdictReady, dbcheck.ReasonCertificate},
		{"tls", sqlaccess.VerdictReady, dbcheck.ReasonTLS},
		{"time", sqlaccess.VerdictReady, dbcheck.ReasonTimeout},
		{"net", sqlaccess.VerdictReady, dbcheck.ReasonCannotReach},
		{"sspi", sqlaccess.VerdictReady, dbcheck.ReasonWindowsAuth},
		{"strange", sqlaccess.VerdictReady, dbcheck.ReasonFailed},
		{"fine", sqlaccess.VerdictNeedsGrant, dbcheck.ReasonPermissionMissing},
		{"fine", sqlaccess.VerdictTooMany, dbcheck.ReasonTooManyRights},
	} {
		t.Run(c.server+"/"+c.verdict, func(t *testing.T) {
			h := sqlCheckEnv(t, c.server, c.verdict)
			code, res, raw := bbCheckCall(t, h, `{"kind":"sql","savedId":"saved1"}`)
			if code != http.StatusOK || res.ReasonCode != c.want || res.Kind != "sql" || res.OK != (c.want == dbcheck.ReasonOK) {
				t.Fatalf("got %d %+v, want reason %s", code, res, c.want)
			}
			if res.Plain == "" || res.NextStep.Label == "" || res.NextStep.Action == "" {
				t.Fatalf("incomplete answer: %s", raw)
			}
			if c.want == dbcheck.ReasonOK && res.Version != "16.0.1000" {
				t.Fatalf("version = %q", res.Version)
			}
			// Nothing of the saved login or the driver's text reaches the answer.
			for _, leak := range []string{"stored-pw-77", "svc_secret", "PRODSQL01", "AuditDB", "x509", "10.1.1.5"} {
				if strings.Contains(raw, leak) {
					t.Fatalf("answer leaks %q: %s", leak, raw)
				}
			}
		})
	}
}

func TestCheckSQLUsesTheSavedLoginAndNeverTheBrowsersPassword(t *testing.T) {
	var seen []dbhealth.SQLTarget
	h := sqlCheckEnv(t, "fine", sqlaccess.VerdictReady)
	inner := testSQLFn
	testSQLFn = func(ctx context.Context, tg dbhealth.SQLTarget) (dbhealth.TestResult, error) {
		seen = append(seen, tg)
		return inner(ctx, tg)
	}
	if _, res, _ := bbCheckCall(t, h, `{"kind":"sql","savedId":"saved1"}`); !res.OK {
		t.Fatalf("not ok: %+v", res)
	}
	if len(seen) != 1 || seen[0].Password != "stored-pw-77" || seen[0].Database != "AuditDB" {
		t.Fatalf("driver saw %+v", seen)
	}
	// A password typed into the request is not a field of this endpoint's SQL path and is not used.
	if _, res, _ := bbCheckCall(t, h, `{"kind":"sql","savedId":"saved1","password":"typed"}`); !res.OK || len(seen) != 2 || seen[1].Password != "stored-pw-77" {
		t.Fatalf("typed password reached the SQL driver: %+v", seen)
	}
}

func TestCheckSQLNotSetUp(t *testing.T) {
	h := sqlCheckEnv(t, "fine", sqlaccess.VerdictReady)
	for _, body := range []string{`{"kind":"sql"}`, `{"kind":"sql","savedId":"missing"}`} {
		if code, res, _ := bbCheckCall(t, h, body); code != http.StatusOK || res.ReasonCode != dbcheck.ReasonNotSetUp || res.OK {
			t.Fatalf("%s = %d %+v", body, code, res)
		}
	}
	// A saved entry with no server name.
	empty := New(&fakeRepository{}, nil, testToken, false, WithSQLConnections(&fakeSavedSQL{in: sqlconn.Input{Auth: "windows"}}))
	if _, res, _ := bbCheckCall(t, empty, `{"kind":"sql","savedId":"saved1"}`); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("empty server = %+v", res)
	}
	// No saved connections on this platform.
	none := New(&fakeRepository{}, nil, testToken, false)
	if _, res, _ := bbCheckCall(t, none, `{"kind":"sql","savedId":"saved1"}`); res.ReasonCode != dbcheck.ReasonUnavailable {
		t.Fatalf("no store = %+v", res)
	}
}

func TestCheckTakesOneStepOfTheTestLimitNotOnePerHandlerItCalls(t *testing.T) {
	h := sqlCheckEnv(t, "fine", sqlaccess.VerdictReady)
	for i := 0; i < connectionTestsPerWindow; i++ {
		if code, res, _ := bbCheckCall(t, h, `{"kind":"sql","savedId":"saved1"}`); code != http.StatusOK || !res.OK {
			t.Fatalf("check %d = %d %+v", i+1, code, res)
		}
	}
	code, res, _ := bbCheckCall(t, h, `{"kind":"sql","savedId":"saved1"}`)
	if code != http.StatusTooManyRequests || res.ReasonCode != dbcheck.ReasonTooMany || res.OK {
		t.Fatalf("over the limit = %d %+v", code, res)
	}
}

func TestCheckStopsAtTheBudgetEvenWhenTheDriverHangs(t *testing.T) {
	old := checkBudget
	checkBudget = 250 * time.Millisecond
	t.Cleanup(func() { checkBudget = old })
	release := make(chan struct{})
	entered := make(chan struct{})
	finished := make(chan struct{})
	oldTest := testSQLFn
	// One cleanup, in this order: let the stand-in driver go, wait until it has returned, only then put the real one back (the
	// leaked check goroutine must never overlap the restore).
	t.Cleanup(func() {
		close(release)
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
		}
		testSQLFn = oldTest
	})
	testSQLFn = func(context.Context, dbhealth.SQLTarget) (dbhealth.TestResult, error) {
		close(entered)
		defer close(finished)
		<-release // a driver that never looks at its context
		return dbhealth.TestResult{}, nil
	}
	h := New(&fakeRepository{}, nil, testToken, false, WithSQLConnections(&fakeSavedSQL{in: sqlconn.Input{Server: "fine", Auth: "windows"}}))
	started := time.Now()
	code, res, _ := bbCheckCall(t, h, `{"kind":"sql","savedId":"saved1"}`)
	select {
	case <-entered: // the check goroutine has read the stand-in before anything is restored
	case <-time.After(5 * time.Second):
		t.Fatal("the stand-in driver was never called")
	}
	if code != http.StatusOK || res.ReasonCode != dbcheck.ReasonTimeout || time.Since(started) > 3*time.Second {
		t.Fatalf("hung driver = %d %+v after %v", code, res, time.Since(started))
	}
}

/* ------------------------------------------------------------------ MongoDB */

func mongoCheckEnv(err error) (http.Handler, *connectionTestRepository, *fakeHistory) {
	in := audit.ConnectionInput{URI: "mongodb://db01.corp.example:27017", Username: "reader_secret", Password: "mongo-pw-31", AuthSource: "admin", TLSMode: "system"} //nolint:gosec // planted secrets for the leak test
	repo := &connectionTestRepository{fakeRepository: &fakeRepository{}, err: err, result: audit.ConnectionResult{Databases: []string{"audit"}}}
	saved := &fakeHistory{resolved: in, items: []history.Recent{{ID: "saved-1", URI: in.URI, Username: in.Username, AuthSource: in.AuthSource, TLSMode: in.TLSMode, HasCredentials: true}}}
	return New(repo, nil, testToken, false, WithHistory(saved)), repo, saved
}

func TestCheckMongoOneAnswerPerReasonCode(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{"", dbcheck.ReasonOK},
		{"credentials_rejected", dbcheck.ReasonLoginRefused},
		{"permission_denied", dbcheck.ReasonPermissionMissing},
		{"database_listing_failed", dbcheck.ReasonPermissionMissing},
		{"network_timeout", dbcheck.ReasonTimeout},
		{"connection_refused", dbcheck.ReasonCannotReach},
		{"network_failure", dbcheck.ReasonCannotReach},
		{"dns_failure", dbcheck.ReasonHostNotFound},
		{"tls_failure", dbcheck.ReasonTLS},
		{"handshake_failed", dbcheck.ReasonTLS},
		{"certificate_expired", dbcheck.ReasonCertificate},
		{"certificate_untrusted", dbcheck.ReasonCertificate},
		{"hostname_mismatch", dbcheck.ReasonCertificate},
		{"unsupported_version", dbcheck.ReasonDriverTooOld},
		{"something_new", dbcheck.ReasonFailed},
	} {
		t.Run(c.want+"/"+c.code, func(t *testing.T) {
			var err error
			if c.code != "" {
				err = &audit.ConnectionError{Stage: "connection", Code: c.code, Message: "mongodb://reader_secret:mongo-pw-31@db01.corp.example failed"} //nolint:gosec // planted secrets for the leak test
			}
			h, repo, _ := mongoCheckEnv(err)
			code, res, raw := bbCheckCall(t, h, `{"kind":"mongo","savedId":"saved-1"}`)
			if code != http.StatusOK || res.ReasonCode != c.want || res.Kind != "mongo" || res.OK != (c.want == dbcheck.ReasonOK) {
				t.Fatalf("got %d %+v, want %s", code, res, c.want)
			}
			if repo.calls != 1 || repo.input.Password != "mongo-pw-31" {
				t.Fatalf("the wizard's test saw calls=%d password-set=%v", repo.calls, repo.input.Password != "")
			}
			for _, leak := range []string{"mongo-pw-31", "reader_secret", "db01.corp.example", "mongodb://"} {
				if strings.Contains(raw, leak) {
					t.Fatalf("answer leaks %q: %s", leak, raw)
				}
			}
		})
	}
}

func TestCheckMongoNotSetUpAndUnavailable(t *testing.T) {
	h, repo, saved := mongoCheckEnv(nil)
	for _, body := range []string{`{"kind":"mongo"}`, `{"kind":"mongo","savedId":"nope"}`} {
		if _, res, _ := bbCheckCall(t, h, body); res.ReasonCode != dbcheck.ReasonNotSetUp {
			t.Fatalf("%s = %+v", body, res)
		}
	}
	if repo.calls != 0 {
		t.Fatalf("a missing source reached the database (%d calls)", repo.calls)
	}
	if _, res, _ := bbCheckCall(t, New(&fakeRepository{}, nil, testToken, false), `{"kind":"mongo","savedId":"saved-1"}`); res.ReasonCode != dbcheck.ReasonUnavailable {
		t.Fatalf("no store = %+v", res)
	}
	saved.resolveErr = history.ErrCorrupt
	if _, res, _ := bbCheckCall(t, h, `{"kind":"mongo","savedId":"saved-1"}`); res.ReasonCode != dbcheck.ReasonUnavailable {
		t.Fatalf("corrupt file = %+v", res)
	}
}

/* ------------------------------------------------------------------ Redis */

// wireRedis is a listener that speaks enough RESP to be checked and records every command it receives. The test fails on
// any command that is not PING, INFO, HELLO or AUTH: the proof that the check never writes.
type wireRedis struct {
	ln       net.Listener
	mu       sync.Mutex
	cmds     [][]string
	password string
}

func newWireRedis(t *testing.T, password string) *wireRedis {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	w := &wireRedis{ln: ln, password: password}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go w.serve(c)
		}
	}()
	return w
}

func (w *wireRedis) port() int {
	_, p, _ := net.SplitHostPort(w.ln.Addr().String())
	n, _ := strconv.Atoi(p)
	return n
}

func (w *wireRedis) serve(c net.Conn) {
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	authed := w.password == ""
	for {
		head, err := r.ReadString('\n')
		if err != nil || !strings.HasPrefix(head, "*") {
			return
		}
		n, _ := strconv.Atoi(strings.TrimSpace(head[1:]))
		cmd := make([]string, 0, n)
		for i := 0; i < n; i++ {
			sz, err := r.ReadString('\n')
			if err != nil {
				return
			}
			size, _ := strconv.Atoi(strings.TrimSpace(sz[1:]))
			buf := make([]byte, size+2)
			if _, err := io.ReadFull(r, buf); err != nil {
				return
			}
			cmd = append(cmd, string(buf[:size]))
		}
		w.mu.Lock()
		w.cmds = append(w.cmds, cmd)
		w.mu.Unlock()
		var reply string
		switch strings.ToUpper(cmd[0]) {
		case "AUTH":
			if w.password != "" && cmd[len(cmd)-1] == w.password {
				authed = true
				reply = "+OK\r\n"
			} else {
				reply = "-WRONGPASS invalid username-password pair\r\n"
			}
		case "PING":
			reply = "+PONG\r\n"
			if !authed {
				reply = "-NOAUTH Authentication required.\r\n"
			}
		case "INFO":
			body := "# Server\r\nredis_version:7.2.4\r\nos:Linux\r\n"
			reply = fmt.Sprintf("$%d\r\n%s\r\n", len(body), body)
			if !authed {
				reply = "-NOAUTH Authentication required.\r\n"
			}
		default:
			reply = "-ERR unknown command\r\n"
		}
		if _, err := io.WriteString(c, reply); err != nil {
			return
		}
	}
}

func (w *wireRedis) assertReadOnly(t *testing.T) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.cmds {
		switch strings.ToUpper(c[0]) {
		case "PING", "INFO", "HELLO", "AUTH":
		default:
			t.Fatalf("a command other than PING, INFO, HELLO or AUTH reached Redis: %q", c[0])
		}
	}
}

func redisBody(host string, port int, password string) string {
	b, _ := json.Marshal(checkRequest{Kind: "redis", Host: host, Port: port, Password: password}) //nolint:gosec // test request with a planted password
	return string(b)
}

func TestCheckRedisAnswers(t *testing.T) {
	h := New(&fakeRepository{}, nil, testToken, false)
	open := newWireRedis(t, "")
	locked := newWireRedis(t, "right-pw-55")
	closed := newWireRedis(t, "")
	closedPort := closed.port()
	_ = closed.ln.Close()

	cases := []struct {
		name, body, want string
		wire             *wireRedis
	}{
		{"works", redisBody("127.0.0.1", open.port(), ""), dbcheck.ReasonOK, open},
		{"works with the password", redisBody("127.0.0.1", locked.port(), "right-pw-55"), dbcheck.ReasonOK, locked},
		{"needs a password", redisBody("127.0.0.1", locked.port(), ""), dbcheck.ReasonLoginRefused, locked},
		{"wrong password", redisBody("127.0.0.1", locked.port(), "wrong-pw-55"), dbcheck.ReasonLoginRefused, locked},
		{"nothing listening", redisBody("127.0.0.1", closedPort, ""), dbcheck.ReasonCannotReach, nil},
		{"special address", redisBody("169.254.169.254", 6379, ""), dbcheck.ReasonBlockedAddress, nil},
		{"unspecified address", redisBody("0.0.0.0", 6379, ""), dbcheck.ReasonBlockedAddress, nil},
		{"host with a scheme", redisBody("http://redis01", 6379, ""), dbcheck.ReasonNotSetUp, nil},
		{"no host", redisBody("", 6379, ""), dbcheck.ReasonNotSetUp, nil},
		{"no port", redisBody("127.0.0.1", 0, ""), dbcheck.ReasonNotSetUp, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, res, raw := bbCheckCall(t, h, c.body)
			if code != http.StatusOK || res.ReasonCode != c.want || res.Kind != "redis" || res.OK != (c.want == dbcheck.ReasonOK) {
				t.Fatalf("got %d %+v, want %s", code, res, c.want)
			}
			for _, leak := range []string{"right-pw-55", "wrong-pw-55", "127.0.0.1", "169.254", "Linux"} {
				if strings.Contains(raw, leak) {
					t.Fatalf("answer leaks %q: %s", leak, raw)
				}
			}
			if c.wire != nil {
				c.wire.assertReadOnly(t)
			}
		})
	}
	for _, w := range []*wireRedis{open, locked} {
		w.assertReadOnly(t)
	}
}

func TestCheckRedisHostNotFoundAndTimeout(t *testing.T) {
	h := New(&fakeRepository{}, nil, testToken, false)
	oldLookup, oldDial := probeLookup, probeDial
	t.Cleanup(func() { probeLookup, probeDial = oldLookup, oldDial })
	probeLookup = func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("no such host") }
	if _, res, _ := bbCheckCall(t, h, redisBody("redis01.corp.example", 6379, "")); res.ReasonCode != dbcheck.ReasonHostNotFound {
		t.Fatalf("lookup failure = %+v", res)
	}
	probeLookup = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("169.254.169.254")}, nil
	}
	if _, res, _ := bbCheckCall(t, h, redisBody("redis01.corp.example", 6379, "")); res.ReasonCode != dbcheck.ReasonBlockedAddress {
		t.Fatalf("a name that resolves to a metadata address = %+v", res)
	}
	probeLookup = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("10.9.9.9")}, nil
	}
	old := checkBudget
	checkBudget = 200 * time.Millisecond
	t.Cleanup(func() { checkBudget = old })
	probeDial = func(ctx context.Context, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if _, res, _ := bbCheckCall(t, h, redisBody("redis01.corp.example", 6379, "")); res.ReasonCode != dbcheck.ReasonTimeout {
		t.Fatalf("a dial that hangs = %+v", res)
	}
}

func TestCheckRedisPasswordIsNeverLogged(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h := New(&fakeRepository{}, nil, testToken, false, WithLogger(logger))
	w := newWireRedis(t, "log-me-not-91")
	for _, pw := range []string{"log-me-not-91", "wrong-one-91"} {
		bbCheckCall(t, h, redisBody("127.0.0.1", w.port(), pw))
	}
	out := logs.String()
	if !strings.Contains(out, "blackbox_connection_check") {
		t.Fatalf("the check was not logged: %q", out)
	}
	for _, leak := range []string{"log-me-not-91", "wrong-one-91", "127.0.0.1"} {
		if strings.Contains(out, leak) {
			t.Fatalf("log leaks %q: %s", leak, out)
		}
	}
	w.assertReadOnly(t)
}

func TestCheckRedisInDemoNeverConnects(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	_, res, _ := bbCheckCall(t, h, redisBody("127.0.0.1", 1, ""))
	if !res.OK || res.ReasonCode != dbcheck.ReasonOK {
		t.Fatalf("demo = %+v", res)
	}
}
