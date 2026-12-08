package main

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
)

const (
	apTestPipe   = `\\.\pipe\unravis-bb-0123456789abcdef0123456789abcdef`
	apTestNonce  = "fedcba9876543210fedcba9876543210"
	apTestUser   = "appuser-LEAK"
	apTestSecret = "app-SECRET-LEAK" //nolint:gosec // G101: a planted test value for the leak test
)

// appServer plays Unravis: the program that serves the pipe. said is what the helper sent first; it then sends reply (if any).
type appServer struct {
	mu    sync.Mutex
	said  string
	reply string
	hold  time.Duration
}

// apDial returns a dial seam whose far end is the scripted app, with the given server process id and session.
func apDial(srv *appServer, pid, session uint32) func(context.Context, string) (appPipeConn, error) {
	return func(_ context.Context, _ string) (appPipeConn, error) {
		helperEnd, appEnd := net.Pipe()
		go func() {
			defer func() { _ = appEnd.Close() }()
			_ = appEnd.SetDeadline(time.Now().Add(5 * time.Second))
			line := make([]byte, 0, 64)
			one := make([]byte, 1)
			for {
				n, err := appEnd.Read(one)
				if n == 1 {
					if one[0] == '\n' {
						break
					}
					line = append(line, one[0])
				}
				if err != nil {
					return
				}
			}
			srv.mu.Lock()
			srv.said = string(line)
			reply, hold := srv.reply, srv.hold
			srv.mu.Unlock()
			if hold > 0 {
				time.Sleep(hold)
			}
			if reply != "" {
				_, _ = io.WriteString(appEnd, reply)
			}
		}()
		return appPipeConn{Conn: helperEnd, ServerPID: pid, ServerSession: session}, nil
	}
}

func apGoodDoc(kind string) string {
	return `{"nonce":"` + apTestNonce + `","v":1,"kind":"` + kind + `","user":"` + apTestUser + `","password":"` + apTestSecret + `"}`
}

func apUse(t *testing.T, dial func(context.Context, string) (appPipeConn, error), parent, session uint32) {
	t.Helper()
	oldDial, oldOwn, oldDeadline := dialAppPipe, ownParent, appPipeDeadline
	dialAppPipe = dial
	ownParent = func() (uint32, uint32, error) { return parent, session, nil }
	appPipeDeadline = 5 * time.Second
	t.Cleanup(func() { dialAppPipe, ownParent, appPipeDeadline = oldDial, oldOwn, oldDeadline })
}

func TestFetchAppPipeTakesTheLoginFromTheParentAndSaysTheNonceFirst(t *testing.T) {
	for _, kind := range []string{"mongo", "redis"} {
		srv := &appServer{reply: apGoodDoc(kind)}
		apUse(t, apDial(srv, 4242, 1), 4242, 1)
		doc, err := fetchAppPipe(t.Context(), apTestPipe, apTestNonce, kind)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if srv.said != apTestNonce {
			t.Errorf("the first line was %q", srv.said)
		}
		if strings.Contains(string(doc), "nonce") || !strings.Contains(string(doc), `"kind":"`+kind+`"`) || !strings.Contains(string(doc), apTestSecret) {
			t.Errorf("%s: document %s", kind, doc)
		}
		if kind == "mongo" {
			u, p, reason := parseMongoCredential(doc, true)
			if reason != "" || u != apTestUser || p != apTestSecret {
				t.Errorf("the existing parser refused it: %q", reason)
			}
		}
	}
}

func TestFetchAppPipeRefusesEveryBadCaseWithOneErrorAndSaysNothingToAWrongServer(t *testing.T) {
	long := `{"nonce":"` + apTestNonce + `","v":1,"kind":"mongo","user":"u","password":"` + strings.Repeat("p", appPipeMaxBytes) + `"}`
	cases := []struct {
		name          string
		pipe, nonce   string
		reply         string
		pid, session  uint32
		saysNothing   bool
		hold          time.Duration
		shortDeadline bool
	}{
		{name: "bad pipe name", pipe: `\\.\pipe\UnravisKeeper`, nonce: apTestNonce, pid: 4242, session: 1, saysNothing: true},
		{name: "a path in the name", pipe: `\\.\pipe\unravis-bb-0123456789abcdef0123456789abcdef\x`, nonce: apTestNonce, pid: 4242, session: 1, saysNothing: true},
		{name: "upper case hex", pipe: strings.ToUpper(apTestPipe[:9]) + apTestPipe[9:], nonce: apTestNonce, pid: 4242, session: 1, saysNothing: true},
		{name: "bad nonce", pipe: apTestPipe, nonce: "xyz", pid: 4242, session: 1, saysNothing: true},
		{name: "wrong server pid", pipe: apTestPipe, nonce: apTestNonce, reply: apGoodDoc("mongo"), pid: 31337, session: 1, saysNothing: true},
		{name: "wrong server session", pipe: apTestPipe, nonce: apTestNonce, reply: apGoodDoc("mongo"), pid: 4242, session: 9, saysNothing: true},
		{name: "over-long message", pipe: apTestPipe, nonce: apTestNonce, reply: long, pid: 4242, session: 1},
		{name: "unknown field", pipe: apTestPipe, nonce: apTestNonce, pid: 4242, session: 1,
			reply: strings.Replace(apGoodDoc("mongo"), `"v":1`, `"v":1,"extra":"x"`, 1)},
		{name: "two objects", pipe: apTestPipe, nonce: apTestNonce, pid: 4242, session: 1, reply: apGoodDoc("mongo") + apGoodDoc("mongo")},
		{name: "wrong nonce in the message", pipe: apTestPipe, nonce: apTestNonce, pid: 4242, session: 1,
			reply: strings.Replace(apGoodDoc("mongo"), apTestNonce, strings.Repeat("0", 32), 1)},
		{name: "wrong kind", pipe: apTestPipe, nonce: apTestNonce, pid: 4242, session: 1, reply: apGoodDoc("redis")},
		{name: "not JSON", pipe: apTestPipe, nonce: apTestNonce, pid: 4242, session: 1, reply: "hello " + apTestSecret},
		{name: "late message", pipe: apTestPipe, nonce: apTestNonce, pid: 4242, session: 1, reply: apGoodDoc("mongo"), hold: 2 * time.Second, shortDeadline: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := &appServer{reply: c.reply, hold: c.hold}
			apUse(t, apDial(srv, c.pid, c.session), 4242, 1)
			if c.shortDeadline {
				appPipeDeadline = 200 * time.Millisecond
			}
			doc, err := fetchAppPipe(t.Context(), c.pipe, c.nonce, "mongo")
			if !errors.Is(err, errHandover) || doc != nil {
				t.Fatalf("err %v doc %q", err, doc)
			}
			if strings.Contains(err.Error(), apTestSecret) || strings.Contains(err.Error(), apTestNonce) {
				t.Errorf("the error holds a secret: %v", err)
			}
			srv.mu.Lock()
			said := srv.said
			srv.mu.Unlock()
			if c.saysNothing && said != "" {
				t.Errorf("the helper said %q to a server it should not trust", said)
			}
		})
	}
}

func TestAppPipeUsageRefusesBothPipeFlagsAndHalfPairs(t *testing.T) {
	ok := func(cmd, ap, n, kp, sh string, cs bool) bool { return appPipeUsage(cmd, ap, n, kp, sh, cs) == "" }
	if !ok("set-mongo-credentials", apTestPipe, apTestNonce, "", "", false) || !ok("set-redis-password", apTestPipe, apTestNonce, "", "", false) || !ok("setup-sql", "", "", "", "", false) {
		t.Error("a good command line was refused")
	}
	for name, bad := range map[string]bool{
		"both pipes":        ok("set-mongo-credentials", apTestPipe, apTestNonce, `\\.\pipe\UnravisKeeper`, "", false),
		"handover id":       ok("set-redis-password", apTestPipe, apTestNonce, "", strings.Repeat("a", 32), false),
		"stdin":             ok("set-redis-password", apTestPipe, apTestNonce, "", "", true),
		"no nonce":          ok("set-mongo-credentials", apTestPipe, "", "", "", false),
		"no pipe":           ok("set-mongo-credentials", "", apTestNonce, "", "", false),
		"another command":   ok("setup-sql", apTestPipe, apTestNonce, "", "", false),
		"clear-redis":       ok("clear-redis-password", apTestPipe, apTestNonce, "", "", false),
		"nonce on its own":  ok("set-redis-password", "", apTestNonce, "", "", false),
		"pipe on its own":   ok("set-redis-password", apTestPipe, "", "", "", false),
		"keeper with nonce": ok("set-redis-password", apTestPipe, apTestNonce, "x", "", false),
	} {
		if bad {
			t.Errorf("%s was accepted", name)
		}
	}
	if msg := appPipeUsage("set-redis-password", apTestPipe, apTestNonce, "x", "", false); strings.Contains(msg, apTestPipe) || strings.Contains(msg, apTestNonce) {
		t.Errorf("the usage message repeats a value: %s", msg)
	}
}

func TestSourceValidWithAppPipeNeverMixesSources(t *testing.T) {
	if !(mongoSource{AppPipe: apTestPipe, Nonce: apTestNonce}).valid() || !(redisSource{AppPipe: apTestPipe, Nonce: apTestNonce}).valid() {
		t.Error("a good app source was refused")
	}
	for _, bad := range []mongoSource{
		{AppPipe: apTestPipe},
		{Nonce: apTestNonce},
		{AppPipe: apTestPipe, Nonce: apTestNonce, CredStdin: true},
		{AppPipe: apTestPipe, Nonce: apTestNonce, Pipe: `\\.\pipe\UnravisKeeper`},
		{AppPipe: apTestPipe, Nonce: apTestNonce, HandoverID: apTestNonce},
		{AppPipe: `\\.\pipe\other`, Nonce: apTestNonce},
	} {
		if bad.valid() {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

// The login a pipe carries is never in what the program prints: a fetch that works and one that fails both keep the user, the password,
// the pipe name and the nonce out of standard output and error, and a fetch that works is sealed like any other.
func TestSetRedisPasswordFromAppPipeSealsItAndNeverPrintsAnything(t *testing.T) {
	r, path, dir := redisRig(t, "")
	var gotPipe, gotNonce, gotKind, tested string
	r.d.appHandover = func(_ context.Context, pipe, nonce, kind string) ([]byte, error) {
		gotPipe, gotNonce, gotKind = pipe, nonce, kind
		return []byte(`{"v":1,"kind":"redis","user":"` + apTestUser + `","password":"` + apTestSecret + `"}`), nil
	}
	r.d.redisCheck = func(_ int, u, p string) error { tested = u + "/" + p; return nil }
	c, out, errs := r.do("set-redis-password", "--config", path, "--json", "--app-pipe", apTestPipe, "--handover-nonce", apTestNonce)
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if gotPipe != apTestPipe || gotNonce != apTestNonce || gotKind != "redis" || tested != apTestUser+"/"+apTestSecret {
		t.Errorf("fetch %q %q %q, tested %q", gotPipe, gotNonce, gotKind, tested)
	}
	if !bbredis.HasPassword(dir) {
		t.Error("nothing was sealed")
	}
	for _, secret := range []string{apTestSecret, apTestUser, apTestNonce, apTestPipe} {
		if strings.Contains(out+errs, secret) {
			t.Errorf("%q reached the output: %s %s", secret, out, errs)
		}
	}

	// A fetch that fails: the one fixed reason, nothing tested, nothing printed.
	r2, path2, dir2 := redisRig(t, "")
	r2.d.appHandover = func(context.Context, string, string, string) ([]byte, error) {
		return nil, errors.New(apTestSecret + apTestNonce)
	}
	r2.d.redisCheck = func(int, string, string) error { t.Error("a login was tested after a failed hand-over"); return nil }
	c, out, errs = r2.do("set-redis-password", "--config", path2, "--json", "--app-pipe", apTestPipe, "--handover-nonce", apTestNonce)
	if c == 0 || !strings.Contains(out, `"reason":"`+reasonLoginHandover+`"`) || bbredis.HasPassword(dir2) {
		t.Errorf("%d %s %s", c, out, errs)
	}
	for _, secret := range []string{apTestSecret, apTestNonce, apTestPipe} {
		if strings.Contains(out+errs, secret) {
			t.Errorf("%q reached the output: %s %s", secret, out, errs)
		}
	}

	// Both pipe flags is a usage error and nothing is fetched.
	r3, path3, _ := redisRig(t, "")
	r3.d.appHandover = func(context.Context, string, string, string) ([]byte, error) {
		t.Error("fetched with both pipe flags")
		return nil, errHandover
	}
	c, out, errs = r3.do("set-redis-password", "--config", path3, "--json", "--app-pipe", apTestPipe, "--handover-nonce", apTestNonce,
		"--keeper-pipe", `\\.\pipe\UnravisKeeper`, "--secret-handover", strings.Repeat("a", 32))
	if c != exitUsage || strings.Contains(out+errs, apTestNonce) {
		t.Errorf("%d %s %s", c, out, errs)
	}
}
