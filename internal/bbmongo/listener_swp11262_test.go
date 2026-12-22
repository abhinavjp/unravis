package bbmongo

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"
)

// SWP-1126-2 review: the Mongo dialer gives the listener-owner check the time its dial began (before the TCP dial was
// entered), not the time of the check, so a process that started while the connection was being made is refused.
func TestSWP11262MongoDialerGivesTheCheckItsDialStart(t *testing.T) {
	port, _ := countingServer(t)
	var since, dialAt time.Time
	withListenerCheck(t, func(_ net.Conn, _ int, dialStart time.Time) error {
		since = dialStart
		return errors.New("not a service")
	})
	d := newDialer()
	real := d.dial
	d.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialAt = time.Now()
		return real(ctx, network, addr)
	}
	before := time.Now()
	if _, err := d.DialContext(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); !IsUntrusted(err) {
		t.Fatalf("err = %v, want an untrusted listener", err)
	}
	if since.IsZero() || since.Before(before) || since.After(dialAt) {
		t.Fatalf("dial start %v must lie between the call (%v) and the TCP dial (%v)", since, before, dialAt)
	}
}
