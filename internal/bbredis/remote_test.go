package bbredis

import (
	"net"
	"net/netip"
	"testing"
	"time"
)

// BL-1196: the real remote dial refuses this machine, and a plain connection goes to the pinned address, not the name.
func TestDialRemoteUsesThePinnedAddressAndRefusesThisMachine(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	port := ln.Addr().(*net.TCPAddr).Port
	// Through a name that means this machine: refused on the address reached.
	e := Endpoint{Host: "localhost", Port: port, TLS: TLSSettings{Mode: TLSModeSystem, ServerName: "localhost"}}
	if c, err := DialRemote(e, time.Second); err == nil {
		_ = c.Close()
		t.Fatal("a remote dial reached this machine")
	}
	old := RemoteAddrAllowed
	defer func() { RemoteAddrAllowed = old }()
	var reached netip.Addr
	RemoteAddrAllowed = func(a netip.Addr) bool { reached = a; return false }
	_, _ = DialRemote(Endpoint{Host: "name-that-does-not-resolve.invalid", Port: port, IP: "10.1.2.3"}, 50*time.Millisecond)
	if reached != netip.MustParseAddr("10.1.2.3") {
		t.Fatalf("dialled %v, want the pinned address", reached)
	}
}
