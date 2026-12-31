// autostart.go: the opt-in "waiting for the grant" state (BL-692, docs/blackbox/SQL-ACCESS-PRECHECK-DESIGN.md). It runs before the
// first tick and never through failPhase: a refused try latches nothing, counts no strike and writes no sample or check-state file.
package bbsql

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// StateWaitingGrant is the state install-sql writes when sql.auto is on. It counts as auto-off everywhere (AutoOff is true).
const StateWaitingGrant = "waiting-grant"

const (
	// GrantTryEvery is the least time between two sign-in tries, across restarts.
	GrantTryEvery = time.Hour
	// GrantWaitFor is how long the service waits before it sets the off latch.
	GrantWaitFor = 7 * 24 * time.Hour
	// grantStatusEvery keeps status.json fresh and notices an enable-sql or the deadline.
	grantStatusEvery = time.Minute
	grantTryLimit    = 30 * time.Second
)

// NewWaitingGrantState is the state install-sql writes for the automatic start.
func NewWaitingGrantState(now time.Time) State {
	return State{Interval: BaseInterval, AutoOff: true, State: StateWaitingGrant, WaitDeadline: now.Add(GrantWaitFor).Unix()}
}

// waitForGrant steps until the wait ends (true) or the service stops (false).
func (r *Runner) waitForGrant(ctx context.Context) bool {
	for {
		if r.grantStep(ctx) {
			return ctx.Err() == nil
		}
		timer := time.NewTimer(grantStatusEvery)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
}

// grantStep does one look: it reports true when the waiting is over, with r.state holding what follows.
func (r *Runner) grantStep(ctx context.Context) (done bool) {
	if !r.stillWaiting() {
		return true
	}
	now := r.now()
	_, lerr := os.Lstat(filepath.Join(r.Dir, LoginFile))
	left := time.Unix(r.state.WaitDeadline, 0).Sub(now)
	// Not opted in, a stored login (never retried: a wrong password can lock it), past the deadline, or a clock far behind it.
	if !r.AutoStart || r.Conn.Login != nil || !errors.Is(lerr, os.ErrNotExist) || left <= 0 || left > GrantWaitFor+time.Hour {
		r.state = State{Interval: BaseInterval, AutoOff: true, State: StateAutoOff}
		r.saveWait()
		return true
	}
	if !r.reasonLoaded {
		r.reasonLoaded = true
		r.lastReason, r.lastCode, r.lastFailedAt = readLastFailure(r.Dir)
	}
	if r.state.WaitLastTry == 0 || now.Sub(time.Unix(r.state.WaitLastTry, 0)) >= GrantTryEvery {
		r.state.WaitLastTry = now.Unix()
		// The time is on disk before the try: a try that cannot be recorded is not made.
		if err := Save(filepath.Join(r.Dir, "state.json"), r.state); err != nil {
			r.logf("grant-wait: %s", codeStateSave)
			return false
		}
		connected, err := r.probeGrant(ctx)
		if ctx.Err() != nil {
			return false
		}
		if !r.stillWaiting() {
			return true
		}
		if err == nil {
			r.state = State{Interval: BaseInterval, State: StateOn, AutoStarted: true}
			r.lastReason, r.lastCode, r.lastFailedAt = "", "", nil
			r.holdStandard()
			r.saveWait()
			return true
		}
		at := now.UTC()
		r.lastReason, r.lastCode, r.lastFailedAt = ReasonOf(err, !connected), Classify(err).Code, &at
		r.logf("grant-wait: %s", r.lastCode)
	}
	if err := r.writeStatus(); err != nil {
		r.logf("grant-wait: status")
	}
	return false
}

// stillWaiting re-reads the state file, so an enable-sql (or an unarm) made meanwhile is never overwritten.
func (r *Runner) stillWaiting() bool {
	disk, err := Load(filepath.Join(r.Dir, "state.json"))
	if err == nil && disk.State == StateWaitingGrant {
		r.state = disk
		return true
	}
	r.state = disk // an unreadable file loads as off
	return false
}

func (r *Runner) saveWait() {
	if err := r.persist(); err != nil {
		r.logf("grant-wait: %s", codeStateSave)
	}
}

// probeGrant signs in once and passes only when the rights proof is clean (a wide or unreadable login never arms) and a
// statement that needs VIEW SERVER [PERFORMANCE] STATE answers. Its rows are discarded.
func (r *Runner) probeGrant(parent context.Context) (connected bool, err error) {
	ctx, cancel := context.WithTimeout(parent, grantTryLimit)
	defer cancel()
	connect := r.ConnectContext
	if connect == nil {
		if r.Connect != nil {
			connect = func(_ context.Context, c ConnConfig) (Queryer, func() error, error) { return r.Connect(c) }
		} else {
			connect = DefaultConnectContext
		}
	}
	q, closeFn, err := connect(ctx, r.Conn)
	if err != nil {
		return false, err
	}
	defer func() { _ = closeFn() }()
	if err := CheckCeiling(ctx, q); err != nil {
		return true, err
	}
	text, ok := Statement("bb:schedulers")
	if !ok {
		return true, errNotAllowed
	}
	_, err = Query(ctx, q, text, ceilingTimeout)
	return true, err
}

// holdStandard keeps an automatically started service on the Standard checks: no extras, no query text, no Query Store.
func (r *Runner) holdStandard() {
	if r.state.AutoStarted {
		r.EnabledExtras, r.QueryTextMaxChars, r.QueryStore = nil, 0, false
	}
}
