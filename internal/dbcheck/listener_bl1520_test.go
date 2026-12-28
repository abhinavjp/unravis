package dbcheck

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

// BL-1520: a password goes to a Redis on this PC only after the owner of the port is proved.
func TestBL1520NoPasswordToAnUnprovenListenerOnThisPC(t *testing.T) {
	old := ListenerCheck
	t.Cleanup(func() { ListenerCheck = old })
	asked := 0
	ListenerCheck = func(conn net.Conn, port int, dialStart time.Time) error {
		asked++
		if conn == nil || port < 1 || dialStart.IsZero() || dialStart.After(time.Now()) {
			t.Errorf("check asked with port %d and dial start %v", port, dialStart)
		}
		return errors.New("not trusted")
	}
	f := newFakeRedis(t, healthy("s3cret-1520"))
	target := f.target()
	target.Password = "s3cret-1520"
	for _, user := range []string{"", "app"} {
		target.Username = user
		res := CheckRedis(context.Background(), target, plainDial)
		if res.OK || res.ReasonCode != ReasonFailed || !strings.Contains(res.Plain, "sent no password") {
			t.Fatalf("answer = %+v", res)
		}
	}
	if got := f.commands(); len(got) != 0 || asked != 2 {
		t.Fatalf("commands %q reached the server, asked %d times", got, asked)
	}
	// Without a password there is no secret to protect.
	target.Username, target.Password = "", ""
	if res := CheckRedis(context.Background(), target, plainDial); res.ReasonCode != ReasonOK || asked != 2 {
		t.Fatalf("no password: %+v, asked %d", res, asked)
	}
}

func TestBL1520OnlyThisPCIsChecked(t *testing.T) {
	old := ownAddrs
	t.Cleanup(func() { ownAddrs = old })
	ownAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("10.0.0.7"), Mask: net.CIDRMask(24, 32)}}, nil
	}
	for ip, want := range map[string]bool{"127.0.0.1": true, "::1": true, "10.0.0.7": true, "::ffff:10.0.0.7": true, "10.0.0.8": false} {
		if got := onThisPC(&net.TCPAddr{IP: net.ParseIP(ip), Port: 6379}); got != want {
			t.Errorf("%s: this PC = %v, want %v", ip, got, want)
		}
	}
	ownAddrs = func() ([]net.Addr, error) { return nil, errors.New("no list") }
	if !onThisPC(&net.TCPAddr{IP: net.ParseIP("10.0.0.8")}) || !onThisPC(nil) {
		t.Error("an address that cannot be judged must be checked")
	}
}
