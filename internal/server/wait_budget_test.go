package server

import (
	"testing"
	"time"
)

// jobWaitBudget is how long a test waits for a background import job or file scan to end (BL-1189). It was a fixed 10 s, and two
// end-to-end tests failed with "job did not finish" on the owner's PC while a CI agent ran beside them: the job was slow, not stuck.
// A job that never ends still fails the test, at the latest a few seconds before the test binary's own deadline, so the failure
// keeps its own message instead of a timeout panic. A minute, not more: about 70 waits in this package use it, and if every job hung a
// few of them would otherwise use up the CI shard's -timeout before the failures name themselves. A wait always looks once, so a job
// that has ended is never reported as unfinished because the deadline had passed.
const jobWaitBudget = time.Minute

// jobWaitDeadline is when a wait that starts now gives up.
func jobWaitDeadline(t *testing.T) time.Time {
	d := time.Now().Add(jobWaitBudget)
	if dl, ok := t.Deadline(); ok {
		if early := dl.Add(-5 * time.Second); early.Before(d) {
			d = early
		}
	}
	return d
}

func TestBL1189JobWaitsAllowASlowPCButEndBeforeTheTestDeadline(t *testing.T) {
	d := jobWaitDeadline(t)
	if dl, ok := t.Deadline(); ok && !d.Before(dl) {
		t.Fatalf("the wait ends at %v, not before the test deadline %v", d, dl)
	}
	if _, ok := t.Deadline(); !ok && time.Until(d) < jobWaitBudget-time.Second {
		t.Fatalf("without a test deadline the wait must allow %v, got %v", jobWaitBudget, time.Until(d))
	}
	if left := time.Until(d); left <= 10*time.Second {
		if dl, ok := t.Deadline(); !ok || time.Until(dl) > 20*time.Second {
			t.Fatalf("the wait allows only %v, the old fixed 10 s that a busy PC overran", left)
		}
	}
}
