package bbsql

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestTooManyRightsIsAWarningAndRecordingContinues: a login with more rights
// than needed is a warning, never a refusal. The recorder only reads, so the
// tick succeeds, nothing latches and the sampler statements are still sent.
func TestTooManyRightsIsAWarningAndRecordingContinues(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	q.errFor = func(text string) error {
		if text == Statements["bb:ceiling_role"] {
			return classified(CodeTooManyRights)
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})
	var logs []string
	r.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }

	if err := r.Tick(now); err != nil {
		t.Fatalf("tick with a wide-rights login = %v, want nil (warning only)", err)
	}
	st := r.CurrentState()
	if st.AutoOff || st.State == StateDenied {
		t.Errorf("state = %+v, want not auto-off and not denied", st)
	}
	if got := q.countID("bb:waits"); got != 1 {
		t.Errorf("waits statement sent %d times, want 1", got)
	}
	status := readStatusRaw(t, r.Dir)
	if !status.Enabled || status.State == StateDenied {
		t.Errorf("status = %+v, want enabled and not denied", status)
	}

	// The warning may be logged, but only as the fixed sentence: no role
	// names, no login name, no secret.
	warned := false
	for _, line := range logs {
		if strings.Contains(line, "wide-rights") {
			warned = true
		}
		for _, bad := range append([]string{"svc-blackbox", "password", "secret", "CORP"}, ceilingRoleNames...) {
			if strings.Contains(strings.ToLower(line), strings.ToLower(bad)) {
				t.Errorf("log line %q leaks %q", line, bad)
			}
		}
	}
	if !warned {
		t.Errorf("no wide-rights warning logged: %q", logs)
	}

	// No latch: a later tick still records.
	if err := r.Tick(now.Add(BaseInterval)); err != nil {
		t.Fatalf("second tick = %v, want nil", err)
	}
	if got := q.countID("bb:waits"); got < 2 {
		t.Errorf("waits statement sent %d times after the second tick, want at least 2", got)
	}
	if st := r.CurrentState(); st.AutoOff || st.State == StateDenied {
		t.Errorf("state after second tick = %+v, want not auto-off and not denied", st)
	}
}
