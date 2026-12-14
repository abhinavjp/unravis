package server

import (
	"context"
	"net/http"
	"strings"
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
