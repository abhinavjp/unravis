package bbsql

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// latchedRunner saves the ten-failure latch an older build wrote, with its last
// cause in status.json, then starts a runner on it as a restarted service does.
func latchedRunner(t *testing.T, st State, reason, code string, failedAt, now time.Time) (*Runner, *int) {
	t.Helper()
	dir := t.TempDir()
	if err := Save(filepath.Join(dir, "state.json"), st); err != nil {
		t.Fatal(err)
	}
	if err := writeStatusWithSync(dir, StatusDoc{State: st.State, Failures: st.Failures, Reason: reason, Code: code, FailedAt: &failedAt}, nil); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return now }
	r.Mono = func() time.Duration { return time.Minute } // just restarted
	dials := 0
	r.Connect = func(ConnConfig) (Queryer, func() error, error) {
		dials++
		return nil, nil, errors.New("dial tcp: connection refused")
	}
	return r, &dials
}

func tenFailures() State {
	return State{Interval: MaxInterval, Failures: AutoOffFailures, AutoOff: true, State: StateAutoOff}
}

func TestConnectionLatchRearmsAfterTheWait(t *testing.T) {
	now := time.Now().UTC().Add(-time.Minute)
	for _, c := range []struct{ reason, code string }{
		{ReasonConnect, CodeConnect}, {ReasonConnect, CodeNetwork}, {ReasonTimeout, CodeConnectTimeout},
	} {
		r, dials := latchedRunner(t, tenFailures(), c.reason, c.code, now.Add(-RearmAfter+time.Minute), now)
		_ = r.Tick(now)
		if *dials != 0 || !r.CurrentState().AutoOff {
			t.Fatalf("%s: tried before the wait ended", c.code)
		}
		now2 := now.Add(time.Minute)
		r.Now = func() time.Time { return now2 }
		_ = r.Tick(now2)
		if *dials != 1 {
			t.Fatalf("%s: dials = %d, want 1", c.code, *dials)
		}
		// The next start reads ordinary back-off, not a latch.
		st, err := Load(filepath.Join(r.Dir, "state.json"))
		if err != nil || st.AutoOff || st.State != StateBackingOff || !st.LongTrouble() {
			t.Fatalf("%s: saved state %+v, %v", c.code, st, err)
		}
	}
}

func TestOtherLatchesStayOwnerOnly(t *testing.T) {
	now := time.Now().UTC()
	long := now.Add(-30 * 24 * time.Hour)
	unarmed := NewState()
	unarmed.AutoOff, unarmed.State = true, StateAutoOff
	denied := tenFailures()
	denied.State = StateDenied
	for name, c := range map[string]struct {
		st           State
		reason, code string
	}{
		"login":           {tenFailures(), ReasonLogin, CodeLoginFailed},
		"database":        {tenFailures(), ReasonLogin, CodeDatabase},
		"permission":      {tenFailures(), ReasonRights, CodePermission},
		"too many rights": {tenFailures(), ReasonRights, CodeTooManyRights},
		"denied":          {denied, ReasonConnect, CodeNetwork},
		"query":           {tenFailures(), ReasonQuery, CodeQuery},
		"query budget":    {tenFailures(), ReasonQuery, CodeTimeout},
		"certificate":     {tenFailures(), ReasonTLS, CodeTLS},
		"unknown":         {tenFailures(), ReasonOther, CodeFailed},
		"no saved cause":  {tenFailures(), "", ""},
		"never turned on": {unarmed, ReasonConnect, CodeNetwork},
	} {
		r, dials := latchedRunner(t, c.st, c.reason, c.code, long, now)
		for range 2 { // the second round is a service restart
			r.Mono = func() time.Duration { return 48 * time.Hour }
			_ = r.Tick(now)
			if *dials != 0 || !r.CurrentState().AutoOff {
				t.Fatalf("%s: re-armed", name)
			}
			next := NewRunner(r.Dir, ConnConfig{})
			next.Now, next.Connect = r.Now, r.Connect
			r = next
		}
	}
}
