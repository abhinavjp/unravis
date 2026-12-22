package bbmongo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

// BL-1040: a named pin cannot route around the owner check when local interfaces are unreadable.
func TestBL1040PinnedMongoRefusesUnreadableInterfaces(t *testing.T) {
	fakeMachine(t, map[string][]string{"db.example.test": {"10.1.2.3"}}, nil)
	ownAddrs = func() ([]netip.Addr, error) { return nil, errors.New("cannot list interfaces") }
	d := newDialer()
	d.pin = "db.example.test:27017"
	dialed := false
	d.dial = func(context.Context, string, string) (net.Conn, error) {
		dialed = true
		return nil, ErrUnreachable
	}
	if _, err := d.DialContext(t.Context(), "tcp", d.pin); !IsUntrusted(err) || dialed {
		t.Fatalf("pinned dial did not fail closed: err=%v, dialed=%v", err, dialed)
	}
	d.pin = ""
	if _, err := d.DialContext(t.Context(), "tcp", "db.example.test:27017"); !IsUntrusted(err) || dialed {
		t.Fatalf("unpinned refusal changed: err=%v, dialed=%v", err, dialed)
	}
}

// BL-1040: special-use IP literals cannot become remote pins.
func TestBL1040MongoRejectsSpecialUsePins(t *testing.T) {
	for _, address := range []string{"169.254.169.254:27017", "169.254.0.1:27017", "0.0.0.0:27017",
		"224.0.0.1:27017", "255.255.255.255:27017", "[::1]:27017", "[2001:db8::1]:27017", "[::ffff:10.1.2.3]:27017"} {
		if ValidPinnedAddress(address) {
			t.Errorf("%s was accepted as a pin", address)
		}
	}
}

// BL-1040: both types of pins refuse a hostname that would dial a link-local endpoint.
func TestBL1040MongoRejectsLinkLocalLookup(t *testing.T) {
	fakeMachine(t, map[string][]string{"db.example.test": {"169.254.169.254"}}, nil)
	if _, _, err := EndpointForSetup(t.Context(), "db.example.test"); !errors.Is(err, ErrAddressNotLocal) {
		t.Fatalf("acceptance did not reject link-local DNS: %v", err)
	}
	for _, ip := range []netip.Addr{{}, netip.MustParseAddr("169.254.169.254")} {
		d := newDialer()
		d.pin, d.pinIP = "db.example.test:27017", ip
		d.dial = func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("a special-use address reached the dial")
			return nil, ErrUnreachable
		}
		if _, err := d.DialContext(t.Context(), "tcp", d.pin); !IsUntrusted(err) {
			t.Errorf("lookup should fail closed: %v", err)
		}
	}
}

// BL-1040: unverified connections use the accepted IP regardless of lookup order and refuse rebinding.
func TestBL1040MongoIPPinRequiresAMatchingLookup(t *testing.T) {
	const host, accepted, other = "db.example.test", "203.0.113.9", "203.0.113.8"
	dns := map[string][]string{host: {accepted, other}}
	fakeMachine(t, dns, nil)
	_, pinIP, err := EndpointForSetup(t.Context(), host)
	if err != nil || pinIP != accepted {
		t.Fatalf("acceptance chose %q: %v", pinIP, err)
	}
	for _, mode := range []string{TLSModeOff, TLSModeInsecure, TLSModeSystem} {
		dns[host] = []string{other, accepted}
		c := goodCredential()
		c.TLSMode, c.AcceptedRemote = mode, Address(c.Host, c.Port)
		if mode != TLSModeSystem {
			c.AcceptedRemoteIP = pinIP
		}
		d := newDialer()
		var dialed string
		d.dial = func(_ context.Context, _ string, address string) (net.Conn, error) {
			dialed = address
			return nil, ErrUnreachable
		}
		clientOptionsWith(c, d)
		want := accepted + ":27017"
		if mode == TLSModeSystem {
			want = other + ":27017"
		}
		if _, err := d.DialContext(t.Context(), "tcp", c.AcceptedRemote); !errors.Is(err, ErrUnreachable) || dialed != want {
			t.Errorf("%s dialed %q, want %q: %v", mode, dialed, want, err)
		}
		if mode == TLSModeSystem {
			continue
		}
		for _, changed := range [][]string{{other}, {"2001:db8::1"}, nil} {
			dns[host], dialed = changed, ""
			if _, err := d.DialContext(t.Context(), "tcp", c.AcceptedRemote); !IsUntrusted(err) || dialed != "" {
				t.Errorf("%s: dialed %q after lookup changed to %v: %v", mode, dialed, changed, err)
			}
		}
	}
}

// BL-1040: an old unverified pin loads as stored but requires a new acceptance before connecting.
func TestBL1040MongoOldUnverifiedPinCannotConnect(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`{"v":1,"user":"reader","password":"old-secret","host":"db.example.test","port":27017,"authDb":"admin","acceptedRemote":"db.example.test:27017"}`)
	sealed, err := mongoProtector.Protect(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialPath(dir), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	cred, found, err := LoadCredential(dir, mongoProtector)
	if !found || err != nil || cred.RemotePin() == "" {
		t.Fatalf("old credential failed to load: found=%v err=%v", found, err)
	}
	if client, err := NewClient(cred); !IsUntrusted(err) || client != nil {
		if client != nil {
			client.Close(t.Context())
		}
		t.Fatalf("old unverified pin did not fail closed: %v", err)
	}
}

// BL-1040: the real driver routes a mixed-case hostname to the pinned IPv4 literal and checks its local owner.
func TestBL1040MongoMixedCasePinThroughRealDriver(t *testing.T) {
	port, received := countingServer(t)
	fakeMachine(t, map[string][]string{"db.example.test": {"203.0.113.9", "127.0.0.1"}}, nil)
	dir := t.TempDir()
	raw := fmt.Appendf(nil, `{"v":1,"user":"reader","password":"test-secret","host":"Db.Example.Test","port":%d,"authDb":"admin","acceptedRemote":"db.example.test:%d","acceptedRemoteIP":"127.0.0.1"}`, port, port)
	sealed, err := mongoProtector.Protect(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialPath(dir), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	c, found, err := LoadCredential(dir, mongoProtector)
	if !found || err != nil {
		t.Fatalf("could not load the pin: %v", err)
	}
	var checked atomic.Int64
	withListenerCheck(t, func(_ net.Conn, port int, _ time.Time) error {
		checked.Store(int64(port))
		return nil
	})
	d := newDialer()
	realDial := d.dial
	want := Address("127.0.0.1", port)
	var wrongTarget atomic.Bool
	d.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != want {
			wrongTarget.Store(true)
			return nil, ErrUnreachable
		}
		return realDial(ctx, network, address)
	}
	client, err := mongo.Connect(clientOptionsWith(c, d))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	err = client.Ping(ctx, nil)
	if d.untrusted.Load() || wrongTarget.Load() || checked.Load() != int64(port) || received.Load() == 0 {
		t.Fatalf("the real driver did not send its handshake to the checked address: %v", err)
	}
}
