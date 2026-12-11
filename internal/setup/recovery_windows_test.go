//go:build windows

package setup

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc/mgr"
)

type fakeSetupRecovery struct {
	actions  []mgr.RecoveryAction
	reset    uint32
	nonCrash bool
	setErr   error
}

func (f *fakeSetupRecovery) SetRecoveryActions(a []mgr.RecoveryAction, reset uint32) error {
	f.actions, f.reset = a, reset
	return f.setErr
}

func (f *fakeSetupRecovery) SetRecoveryActionsOnNonCrashFailures(b bool) error {
	f.nonCrash = b
	return nil
}

// Test 6: Create sets recovery actions and the non-crash flag for every service.
func TestSetupRecoverySetsActionsAndNonCrashFlag(t *testing.T) {
	f := &fakeSetupRecovery{}
	if err := setSetupRecovery(f); err != nil {
		t.Fatal(err)
	}
	if !f.nonCrash {
		t.Fatal("SetRecoveryActionsOnNonCrashFailures(true) was not called")
	}
	if len(f.actions) != 3 || f.reset != 86400 {
		t.Fatalf("actions=%+v reset=%d", f.actions, f.reset)
	}
	wantDelays := []time.Duration{5 * time.Second, 15 * time.Second, 60 * time.Second}
	for i, a := range f.actions {
		if a.Type != mgr.ServiceRestart || a.Delay != wantDelays[i] {
			t.Fatalf("action[%d] = %+v, want restart delay %s", i, a, wantDelays[i])
		}
	}

	f2 := &fakeSetupRecovery{setErr: errors.New("denied")}
	if err := setSetupRecovery(f2); err == nil || f2.nonCrash {
		t.Fatal("expected error and no non-crash flag when SetRecoveryActions fails")
	}
}
