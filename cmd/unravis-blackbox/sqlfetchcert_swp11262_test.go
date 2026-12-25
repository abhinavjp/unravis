package main

import (
	"errors"
	"net"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// SWP-1126-2 review: sql-fetch-cert gives the listener-owner check the time its dial began, not the time of the check, so a
// process that started while the connection was being made is refused.
func TestSWP11262FetchCertGivesTheCheckItsDialStart(t *testing.T) {
	cert, _ := testCert(t, time.Now().Add(time.Hour))
	f := startFakeTDS(t, "ok", cert)
	var since, checkAt time.Time
	fakeSQLFetchListener(t, func(_ net.Conn, _ int, dialStart time.Time) error {
		since, checkAt = dialStart, time.Now()
		return errors.New("not a service")
	})
	g, _ := fetchRig(t, func(p *blackbox.Probe) { p.Port = f.port() })
	before := time.Now()
	if c, out, errs := g.do("sql-fetch-cert", "--json"); c == 0 {
		t.Fatalf("a refused owner must fail the fetch: %s%s", out, errs)
	}
	<-f.done
	if since.IsZero() || since.Before(before) || since.After(checkAt) {
		t.Fatalf("dial start %v must lie between the call (%v) and the check (%v)", since, before, checkAt)
	}
}
