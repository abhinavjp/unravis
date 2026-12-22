package bbmongo

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"
)

// fakeMachine fakes the name service and this machine's interfaces for one test.
func fakeMachine(t *testing.T, dns map[string][]string, own []string) {
	t.Helper()
	oldLookup, oldOwn := lookupIP, ownAddrs
	t.Cleanup(func() { lookupIP, ownAddrs = oldLookup, oldOwn })
	lookupIP = func(_ context.Context, host string) ([]net.IPAddr, error) {
		ips, ok := dns[host]
		if !ok {
			return nil, errors.New("no such host")
		}
		out := make([]net.IPAddr, 0, len(ips))
		for _, s := range ips {
			out = append(out, net.IPAddr{IP: net.ParseIP(s)})
		}
		return out, nil
	}
	ownAddrs = func() ([]netip.Addr, error) {
		out := make([]netip.Addr, 0, len(own))
		for _, s := range own {
			out = append(out, netip.MustParseAddr(s))
		}
		return out, nil
	}
}

// BL-1040: the Blackbox accepts this machine's own host name, full name and IP addresses for Mongo.
func TestBL1040ThisMachineOwnNames(t *testing.T) {
	fakeMachine(t, map[string][]string{
		"uk-01":                          {"10.1.2.3"},
		"uk-01-mongo.brainpayroll.co.uk": {"10.1.2.3"},
		"two-own":                        {"10.1.2.3", "192.168.1.5"},
		"remote.example.com":             {"203.0.113.9"},
		"mixed.example.com":              {"10.1.2.3", "203.0.113.9"},
		"mixed-v6.example.com":           {"10.1.2.3", "2001:db8::1"},
		"v6only.example.com":             {"2001:db8::1", "::1"},
		"loopname":                       {"127.0.0.1"},
		"empty":                          {},
	}, []string{"10.1.2.3", "192.168.1.5", "fe80::1"})
	cases := []struct {
		name, host string
		want       bool
	}{
		{"own host name", "uk-01", true},
		{"own FQDN", "uk-01-mongo.brainpayroll.co.uk", true},
		{"name with two own addresses", "two-own", true},
		{"name for loopback", "loopname", true},
		{"own interface IP", "10.1.2.3", true},
		{"loopback literal", "127.0.0.1", true},
		{"other loopback literal", "127.5.5.5", true},
		{"localhost", "localhost", true},
		{"LOCALHOST", "LocalHost", true},
		{"remote host", "remote.example.com", false},
		{"remote IP literal", "203.0.113.9", false},
		{"mixed own and remote", "mixed.example.com", false},
		{"own plus remote IPv6 only drops the IPv6", "mixed-v6.example.com", true},
		{"IPv6 only", "v6only.example.com", false},
		{"IPv6 loopback literal", "::1", false},
		{"IPv6 own literal", "fe80::1", false},
		{"lookup error", "nonexistent", false},
		{"no result", "empty", false},
		{"empty host", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, ok := ThisMachine(context.Background(), c.host); ok != c.want {
				t.Fatalf("ThisMachine(%q) ok = %v, want %v", c.host, ok, c.want)
			}
			if got := ThisMachineHost(c.host); got != c.want {
				t.Fatalf("ThisMachineHost(%q) = %v, want %v", c.host, got, c.want)
			}
		})
	}
}

func TestBL1040ThisMachineReturnsSortedUniqueIPv4(t *testing.T) {
	fakeMachine(t, map[string][]string{"n": {"192.168.1.5", "10.1.2.3", "192.168.1.5", "2001:db8::1"}}, []string{"10.1.2.3", "192.168.1.5"})
	ips, ok := ThisMachine(context.Background(), "n")
	if !ok || len(ips) != 2 || ips[0].String() != "10.1.2.3" || ips[1].String() != "192.168.1.5" {
		t.Fatalf("ips = %v ok = %v", ips, ok)
	}
}

func TestBL1040InterfaceListFailureLeavesOnlyLoopback(t *testing.T) {
	fakeMachine(t, map[string][]string{"uk-01": {"10.1.2.3"}, "lo": {"127.0.0.1"}}, nil)
	ownAddrs = func() ([]netip.Addr, error) { return nil, errors.New("no interfaces") }
	for host, want := range map[string]bool{"uk-01": false, "10.1.2.3": false, "lo": true, "127.0.0.1": true, "localhost": true} {
		if _, ok := ThisMachine(context.Background(), host); ok != want {
			t.Errorf("%s: ok = %v, want %v", host, ok, want)
		}
	}
}

// The dialer refuses a name that resolves remote at dial time (nothing is dialled, the login is never sent) and dials the
// checked literal IP, not the name, for a local one.
func TestBL1040DialerChecksTheNameAndDialsTheLiteral(t *testing.T) {
	port, got := countingServer(t)
	p := strconv.Itoa(port)
	fakeMachine(t, map[string][]string{"uk-01-mongo": {"127.0.0.1"}, "moved": {"203.0.113.9"}, "mixed": {"127.0.0.1", "203.0.113.9"}}, nil)
	checked := 0
	withListenerCheck(t, func(net.Conn, int, time.Time) error { checked++; return nil })

	d := newDialer()
	for _, host := range []string{"moved", "mixed", "203.0.113.9"} {
		conn, err := d.DialContext(context.Background(), "tcp", net.JoinHostPort(host, p))
		if conn != nil || !IsUntrusted(err) || !d.untrusted.Load() {
			t.Fatalf("%s: conn=%v err=%v flag=%v, want a refusal that wraps ErrUntrustedListener", host, conn, err, d.untrusted.Load())
		}
	}
	if checked != 0 || got.Load() != 0 {
		t.Fatalf("a remote name was dialled: listener checks %d, bytes %d", checked, got.Load())
	}

	// The name stops resolving after the first answer: the dial still uses the literal that was checked.
	calls := 0
	lookupIP = func(context.Context, string) ([]net.IPAddr, error) {
		calls++
		if calls > 1 {
			return []net.IPAddr{{IP: net.ParseIP("203.0.113.9")}}, nil
		}
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	}
	conn, err := d.DialContext(context.Background(), "tcp", net.JoinHostPort("uk-01-mongo", p))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if host, _, _ := net.SplitHostPort(conn.RemoteAddr().String()); host != "127.0.0.1" || calls != 1 || checked != 1 || d.untrusted.Load() {
		t.Fatalf("remote %s lookups %d checks %d flag %v", conn.RemoteAddr(), calls, checked, d.untrusted.Load())
	}
}

// BL-1040 review: loopback is tried first, and addresses no program accepts a login on are never "this machine".
func TestBL1040LoopbackFirstAndNeverUnspecifiedOrLinkLocal(t *testing.T) {
	fakeMachine(t, map[string][]string{"both": {"10.1.2.3", "127.0.0.1"}, "zero": {"0.0.0.0"}, "apipa": {"169.254.7.7"}}, []string{"10.1.2.3", "0.0.0.0", "169.254.7.7", "224.0.0.1"})
	ips, ok := ThisMachine(context.Background(), "both")
	if !ok || len(ips) != 2 || ips[0].String() != "127.0.0.1" {
		t.Fatalf("ips = %v ok = %v, want loopback first", ips, ok)
	}
	for _, host := range []string{"zero", "apipa", "0.0.0.0", "169.254.7.7", "224.0.0.1", "255.255.255.255", "::ffff:127.0.0.1", "::1", "127.1"} {
		if _, ok := ThisMachine(context.Background(), host); ok {
			t.Errorf("%s was accepted as this machine", host)
		}
	}
}
