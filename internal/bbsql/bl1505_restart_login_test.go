package bbsql

import (
	"errors"
	"fmt"
	"testing"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

// BL-1505: while SQL Server starts, stops or is being patched it refuses logins with messages that begin "Login failed" although the
// login itself is fine. Those refusals must be retried like any outage, never latched like a revoked login.
func TestBL1505ServerNotReadyIsNotALoginFailure(t *testing.T) {
	for name, err := range map[string]error{
		"script upgrade mode": mssql.Error{Number: 18401, Message: `Login failed for user 'NT SERVICE\x'. Reason: Server is in script upgrade mode. Only administrator can connect at this time.`},
		"single user mode":    mssql.Error{Number: 18461, Message: `Login failed for user 'x'. Reason: Server is in single user mode. Only one administrator can connect at this time.`},
		"admins only":         mssql.Error{Number: 18451, Message: `Login failed for user 'x'. Only administrators may connect at this time.`},
		"shutting down":       mssql.Error{Number: 6005, Message: `SHUTDOWN is in progress.`},
		"shutdown login":      mssql.Error{Number: 18456, State: 13, Message: `Login failed for user 'x'.`},
		"paused":              mssql.Error{Number: 17142, Message: `SQL Server service has been paused. No new connections will be allowed.`},
		"default db":          mssql.Error{Number: 4064, Message: `Cannot open user default database. Login failed.`},
		"db recovering":       mssql.Error{Number: 18456, State: 38, Message: `Login failed for user 'x'.`},
		"wrapped":             fmt.Errorf("open: %w", mssql.Error{Number: 18401, Message: `Login failed for user 'x'.`}),
	} {
		if c := Classify(err).Code; c == CodeLoginFailed || c == CodePermission {
			t.Errorf("%s: code %q, want one that is retried", name, c)
		}
	}
	// A refused password stays a login failure.
	if c := Classify(mssql.Error{Number: 18456, State: 8, Message: `Login failed for user 'x'.`}).Code; c != CodeLoginFailed {
		t.Errorf("wrong password: code %q, want %q", c, CodeLoginFailed)
	}
}

func TestBL1505RecorderResumesAfterSQLServerRestart(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 15, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
	up := r.Connect
	r.Connect = func(ConnConfig) (Queryer, func() error, error) {
		return nil, nil, mssql.Error{Number: 18401, Message: `Login failed for user 'x'. Reason: Server is in script upgrade mode. Only administrator can connect at this time.`}
	}
	var e *Error
	if err := r.Tick(now); !errors.As(err, &e) {
		t.Fatalf("tick error = %v, want a fixed error", err)
	}
	if st := r.CurrentState(); st.AutoOff || st.State != StateBackingOff {
		t.Fatalf("state = %+v, want backing off: a server that is starting must be retried", st)
	}
	r.Connect = up
	if err := r.Tick(now.Add(time.Minute)); err != nil {
		t.Fatalf("tick after the server is back: %v", err)
	}
	if st := r.CurrentState(); st.AutoOff || st.State != StateOn {
		t.Fatalf("state = %+v, want on", st)
	}
}
