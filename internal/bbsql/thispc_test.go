package bbsql

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
)

// fakeThisPC makes the shared "this PC" rule answer true for exactly the given hosts, and puts it back afterwards.
func fakeThisPC(t *testing.T, own ...string) {
	t.Helper()
	old := thisMachineHost
	t.Cleanup(func() { thisMachineHost = old })
	thisMachineHost = func(h string) bool {
		for _, o := range own {
			if strings.EqualFold(o, h) {
				return true
			}
		}
		return false
	}
}

// BBC-12/14: this PC's own name, FQDN and own address count as local; nothing else does.
func TestCheckLocalTargetOwnNames(t *testing.T) {
	fakeThisPC(t, "pcname", "pcname.corp.example", "192.168.1.20", "127.0.0.2", "10.0.0.9;x")
	for _, s := range []string{
		"pcname", "PCNAME", "pcname.corp.example", "192.168.1.20", `pcname\SQL1`, "lpc:pcname", `lpc:pcname\SQL1`, "  pcname  ",
	} {
		if err := CheckLocalTarget(s); err != nil {
			t.Errorf("CheckLocalTarget(%q) = %v; want accept", s, err)
		}
	}
	for _, s := range []string{
		"otherpc", "192.168.1.21", "pcname.evil.com", "pcname,1433", "pcname:1433", "pcname;encrypt=false", `pcname\`,
		"127.0.0.2",  // loopback other than 127.0.0.1 stays refused, even when the rule says yes
		"10.0.0.9;x", // never reaches the rule: not a plain host name
	} {
		err := CheckLocalTarget(s)
		var e *Error
		if err == nil || !errors.As(err, &e) || e.Code != CodeRemoteTarget {
			t.Errorf("CheckLocalTarget(%q) = %v; want remote-target", s, err)
		}
	}
}

func TestCheckTargetOwnNameWithoutLogin(t *testing.T) {
	fakeThisPC(t, "pcname")
	if err := CheckTarget(ConnConfig{Server: "pcname"}); err != nil {
		t.Errorf("own name with Windows sign-in: %v", err)
	}
	if err := CheckTarget(ConnConfig{Server: "otherpc"}); err == nil {
		t.Error("another PC without a login was accepted")
	}
	if remoteWithLogin(ConnConfig{Server: "pcname", Login: &Login{"u", "p"}}) {
		t.Error("own name with a login was treated as remote")
	}
}

func TestThisPCServer(t *testing.T) {
	fakeThisPC(t, "pcname")
	for s, want := range map[string]bool{
		"(local)": true, "pcname": true, "pcname,1433": true, "pcname:1433": true, `pcname\INST`: true, "localhost,1433": true,
		"otherpc": false, "otherpc,1433": false, "pcname,0": false, "pcname,70000": false, `pcname\INST,1433`: false, "": false,
		"2001:db8::1": false,
	} {
		if got := ThisPCServer(s); got != want {
			t.Errorf("ThisPCServer(%q) = %v; want %v", s, got, want)
		}
	}
}

// The dial keeps refusing anything that is not this machine, and accepts the machine's own non-loopback address.
func TestDialerOwnAddress(t *testing.T) {
	fakeThisPC(t, "192.168.1.20")
	oldLookup := lookupIP
	t.Cleanup(func() { lookupIP = oldLookup })
	answers := map[string][]string{"pcname": {"192.168.1.20"}, "mixed": {"192.168.1.20", "10.9.9.9"}, "other": {"10.9.9.9"}, "v6": {"fe80::1"}}
	lookupIP = func(_ context.Context, host string) ([]net.IPAddr, error) {
		var out []net.IPAddr
		for _, a := range answers[host] {
			out = append(out, net.IPAddr{IP: net.ParseIP(a)})
		}
		return out, nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // an allowed address then fails at the dial itself (cancelled), never on the network
	for addr, refused := range map[string]bool{
		"pcname:1433": false, "192.168.1.20:1433": false, "127.0.0.1:1433": false,
		"mixed:1433": true, "other:1433": true, "10.9.9.9:1433": true, "v6:1433": true,
	} {
		_, err := loopbackDialer{}.DialContext(ctx, "tcp", addr)
		if refused != errors.Is(err, errNotLoopback) {
			t.Errorf("%s: refused=%v, err=%v", addr, errors.Is(err, errNotLoopback), err)
		}
	}
}

// BBC-06: the certificate check can be skipped only for this PC.
func TestTrustServerCertificateThisPCOnly(t *testing.T) {
	fakeThisPC(t, "pcname")
	login := Login{"u", "p"}
	for _, c := range []struct {
		server string
		ok     bool
	}{{"(local)", true}, {"pcname", true}, {`localhost\SQL1`, true}, {"pcname,1433", true}, {"sql01", false}, {"10.1.2.3", false}, {"sql01,1433", false}} {
		err := CheckTarget(ConnConfig{Server: c.server, Login: &login, TrustServerCertificate: true})
		verr := StoredLogin{Server: c.server, Login: login, TrustServerCertificate: true}.Validate()
		if c.ok && (err != nil || verr != nil) {
			t.Errorf("%q: CheckTarget=%v Validate=%v; want accept", c.server, err, verr)
		}
		if !c.ok {
			for _, got := range []error{err, verr} {
				var e *Error
				if !errors.As(got, &e) || e.Code != CodeTrustNotThisPC || e.Message != "Skipping the certificate check is only allowed for SQL Server on this PC." {
					t.Errorf("%q: %v; want the trust refusal", c.server, got)
				}
			}
			if _, err := connDSN(ConnConfig{Server: c.server, Login: &login, TrustServerCertificate: true}); err == nil {
				t.Errorf("%q: connDSN built a trusting DSN for another PC", c.server)
			}
		}
	}
	// The same remote server without the skip is still fine.
	if err := (StoredLogin{Server: "sql01", Login: login}).Validate(); err != nil {
		t.Errorf("remote without the skip: %v", err)
	}
}
