package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// WO19-F02: a server added by its IPv6 address with a Blackbox read key saves the key under a bracketed address.
// Before the fix the port was glued on ("2001:db8::5:7790"), which does not parse, and the add answered "blackbox-key".
func TestServerAddedByIPv6AddressSavesItsBlackboxKey(t *testing.T) {
	s := newSrvEnv(t, true)
	body := jb(map[string]any{"name": "db-6", "host": "2001:db8::5", "port": 22, "user": "audit", "os": "windows", "auth": "password",
		"secret": srvSecretSentinel, "transports": []string{"ssh", "blackbox-http"}, "folders": map[string][]string{"iis": {`C:\inetpub\logs`}},
		"blackboxKey": "read-key-for-the-review-test-0123456789"})
	res := s.e.json(http.MethodPost, "/api/servers", body)
	if res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	list, err := s.bbs.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("saved Blackboxes = %v, %v; want one", list, err)
	}
	if !strings.Contains(list[0].Location, "[2001:db8::5]:7790") {
		t.Fatalf("saved location = %q, want the bracketed IPv6 address with port 7790", list[0].Location)
	}
}

// WO19-F03: a read that panics leaves no flight behind, so the next request for the same window reads again instead of waiting on a
// flight nobody will finish until its own time runs out.
func TestBlackboxLaneCachePanicLeavesNoFlight(t *testing.T) {
	c := &bbLaneCache{}
	key := bbLaneKey{entry: "bb-panic", start: 1, end: 2}
	func() {
		defer func() { _ = recover() }()
		c.run(context.Background(), key, func() (bbLaneRead, bool) { panic("read failed") })
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	reads := 0
	if _, ok := c.run(ctx, key, func() (bbLaneRead, bool) { reads++; return bbLaneRead{cadence: 15}, true }); !ok || reads != 1 {
		t.Fatalf("after a panicked read: ok %v, reads %d; want the window read again at once", ok, reads)
	}

	// Requests already waiting on a read that panics are released with "no read", not left until their own time runs out.
	c = &bbLaneCache{}
	entered, release := make(chan struct{}), make(chan struct{})
	go func() {
		defer func() { _ = recover() }()
		c.run(context.Background(), key, func() (bbLaneRead, bool) { close(entered); <-release; panic("read failed") })
	}()
	<-entered
	waited := laneCacheWaiter(c, key)
	time.Sleep(50 * time.Millisecond) // let the waiter reach the flight
	close(release)
	select {
	case r := <-waited:
		if r.ok && !r.read {
			t.Errorf("a waiter on a panicked read got ok %v without reading itself", r.ok)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a request waiting on a read that panicked was not released")
	}

	// A panic while the finished read is kept (c.mu held) neither hangs that request nor leaves c.mu locked or the waiters waiting.
	var armed atomic.Bool
	c = &bbLaneCache{now: func() time.Time {
		if armed.Load() {
			panic("clock failed") // armed once the waiter waits: the next call is the one inside pushLocked
		}
		return time.Unix(1_700_000_000, 0)
	}}
	entered, release = make(chan struct{}), make(chan struct{})
	first := make(chan any, 1)
	go func() {
		defer func() { first <- recover() }()
		c.run(context.Background(), key, func() (bbLaneRead, bool) { close(entered); <-release; return bbLaneRead{cadence: 15}, true })
	}()
	<-entered
	waited = laneCacheWaiter(c, key)
	time.Sleep(50 * time.Millisecond)
	armed.Store(true)
	close(release)
	select {
	case p := <-first:
		if p == nil {
			t.Error("the store did not panic; the test no longer covers the case")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a panic while keeping the read hung the request")
	}
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
		t.Fatal("a request waiting on the read was not released after the store panicked")
	}
	if !c.mu.TryLock() {
		t.Fatal("c.mu was left locked after the store panicked")
	}
	c.mu.Unlock()
}

type laneCacheWaited struct{ ok, read bool }

// laneCacheWaiter asks c for key in the background, as a second request for the same window does; it reports whether it got a read and
// whether it had to read itself.
func laneCacheWaiter(c *bbLaneCache, key bbLaneKey) <-chan laneCacheWaited {
	out := make(chan laneCacheWaited, 1)
	go func() {
		defer func() { _ = recover() }()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var r laneCacheWaited
		_, r.ok = c.run(ctx, key, func() (bbLaneRead, bool) { r.read = true; return bbLaneRead{}, false })
		out <- r
	}()
	return out
}

// WO19-F04: a password with a "/" or "?" must not end up as the "server" a lane day is fingerprinted by: the fingerprint is the host's.
func TestServerPrintIgnoresAPasswordWithASlash(t *testing.T) {
	want := serverPrint("mongodb://db1.example.test:27017/app")
	for _, uri := range []string{
		"mongodb://audit:pa/ss@db1.example.test:27017/app",
		"mongodb://audit:pa?ss@db1.example.test:27017/app",
		"mongodb://audit:plain@db1.example.test:27017/app",
	} {
		if got := serverPrint(uri); got != want {
			t.Errorf("serverPrint(%q) = %q, want %q (the host's fingerprint)", uri, got, want)
		}
	}
	if serverPrint(`SQL01\INST`) == "" || serverPrint(`SQL01\INST`) != serverPrint(`sql01\inst`) {
		t.Error("a SQL Server name must keep its case-blind fingerprint")
	}
}

// WO19-F06: a host list whose last host has no port, with an "@" later in the address, has no login. Its fingerprint stays the one develop
// gave it (the host list's), so stored lane days keep matching and two clusters never share "corp" or "y" as their server.
func TestServerPrintKeepsAHostListWithALaterAt(t *testing.T) {
	const developPrint = "8b7e3ada" // serverPrint of these addresses on develop, before addressOnly was used
	for _, uri := range []string{
		"mongodb://h1:27017,h2/app?appName=me@corp",
		"mongodb://h1:27017,h2/app/x@y",
		"mongodb://h1:27017,h2",
	} {
		if got := serverPrint(uri); got != developPrint {
			t.Errorf("serverPrint(%q) = %q, want develop's %q", uri, got, developPrint)
		}
		if got := addressOnly(uri); got != uri {
			t.Errorf("addressOnly(%q) = %q, want it kept whole (no login)", uri, got)
		}
	}
	for _, uri := range []string{"mongodb://h1/app/x@y", "mongodb://h1,h2/app/x@y", "mongodb://h1:27017,h2:27018,h3/app?appName=a@b"} {
		if got := addressOnly(uri); got != uri {
			t.Errorf("addressOnly(%q) = %q, want it kept whole (no login)", uri, got)
		}
	}
	// Real logins still lose their password (BL-036), a password of digits included, and still fingerprint as the host.
	host := serverPrint("mongodb://h1:27017,h2/app")
	for _, tc := range []struct{ in, want, secret string }{
		{"mongodb://user:pa/ss/x@h1:27017,h2/app", "mongodb://h1:27017,h2/app", "pa/ss"},
		{"mongodb://user:pw?x@h1:27017,h2/app", "mongodb://h1:27017,h2/app", "pw?x"},
		{"mongodb://user:12/34/56@h1:27017,h2/app", "mongodb://h1:27017,h2/app", "12/34"},
		{"mongodb://user:p,w/x/y@h1:27017,h2/app", "mongodb://h1:27017,h2/app", "p,w"},
	} {
		got := addressOnly(tc.in)
		if got != tc.want || strings.Contains(got, tc.secret) {
			t.Errorf("addressOnly(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if p := serverPrint(tc.in); p != host {
			t.Errorf("serverPrint(%q) = %q, want the host list's %q", tc.in, p, host)
		}
	}
}

// WO19-F05: on Windows a pulled-file name may not reach a job's bookkeeping file through a stream name or trailing dots and spaces.
func TestPulledFileNameWindowsAliases(t *testing.T) {
	for _, name := range []string{"u_ex1.log.part:$DATA", "u_ex1.log.part.", "u_ex1.log.part ", "a.log:Zone.Identifier"} {
		if !windowsAliasName("windows", name) {
			t.Errorf("%q is served on Windows; it opens another file", name)
		}
		if windowsAliasName("linux", name) {
			t.Errorf("%q is refused off Windows, where it is an ordinary name", name)
		}
	}
	for _, name := range []string{"u_ex1.log", "errors 2026.log", "trace.xel"} {
		if windowsAliasName("windows", name) {
			t.Errorf("%q, an ordinary pulled file, is refused", name)
		}
	}
}

// WO19-F07: on Windows only a name the job folder really lists is served, so an 8.3 short name ("U_EX1L~1.PAR"), a stream or trailing dots
// and spaces cannot open a bookkeeping file. The rule compares names case-blind, as Windows does, and reads nothing off Windows.
func TestPulledFileMustBeAListedName(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"u_ex1.log", "u_ex1.log.part"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"u_ex1.log", "U_EX1.LOG"} {
		if !listedName("windows", dir, name) {
			t.Errorf("%q, a listed pulled file, is refused", name)
		}
	}
	for _, name := range []string{"U_EX1L~1.PAR", "U_EX1~1.LOG", "u_ex1.log.part:$DATA", "u_ex1.log.", "u_ex1.log "} {
		if listedName("windows", dir, name) {
			t.Errorf("%q is served on Windows, where it opens another name", name)
		}
		if !listedName("linux", dir, name) {
			t.Errorf("%q is refused off Windows, where a name opens only as itself", name)
		}
	}
	if listedName("windows", filepath.Join(dir, "missing"), "u_ex1.log") {
		t.Error("a name in a folder that cannot be read is served")
	}
}
