package bbsql

import (
	"context"
	"database/sql/driver"
	"errors"
	"net"
	"testing"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

// orphanConnector dials through the clamped dialer, then stalls past the
// caller's budget the way a context-less prelogin read does, and finally does
// the driver's per-I/O deadline reset on the orphaned socket.
type orphanConnector struct {
	d       mssql.Dialer
	addr    string
	release chan struct{}
	result  chan error
}

func (o orphanConnector) Driver() driver.Driver { return &mssql.Driver{} }

func (o orphanConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c, err := o.d.DialContext(ctx, "tcp", o.addr)
	if err != nil {
		o.result <- err
		return nil, err
	}
	defer func() { _ = c.Close() }()
	<-o.release
	// go-mssqldb moves the deadline to now+timeout before every read.
	if err := c.SetReadDeadline(time.Now().Add(time.Hour)); err != nil {
		o.result <- err
		return nil, err
	}
	_, rerr := c.Read(make([]byte, 1))
	o.result <- rerr
	return nil, rerr
}

// WO03-F02: when the watchdog abandons a connect, the orphaned attempt must
// stay clamped to the absolute connect deadline. Releasing the clamp let the
// driver's per-I/O deadline reset keep the socket alive without bound.
func TestAbandonedConnectStaysClamped(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener: %v", err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		var held []net.Conn // never answered, like a stalled prelogin
		for {
			c, err := ln.Accept()
			if err != nil {
				for _, h := range held {
					_ = h.Close()
				}
				return
			}
			held = append(held, c)
		}
	}()
	o := orphanConnector{addr: ln.Addr().String(), release: make(chan struct{}), result: make(chan error, 1)}
	cc := ceilingConnector{inner: func(_ msdsn.Config, d mssql.Dialer) driver.Connector {
		o.d = d
		return o
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := cc.Connect(ctx); err == nil {
		t.Fatal("connect returned a connection; want the watchdog's timeout")
	}
	close(o.release) // the orphan resumes after the caller has given up
	select {
	case rerr := <-o.result:
		var ne net.Error
		if !errors.As(rerr, &ne) || !ne.Timeout() {
			t.Fatalf("orphaned read ended with %v; want a deadline timeout", rerr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the orphaned connect outlived its absolute deadline: the clamp was released")
	}
}
