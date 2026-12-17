package server

import (
	"errors"
	"testing"

	"api-audit-explorer/internal/sampler"
)

// WO-17: a user stop whose last batch then failed to import reports the error, as a write error does; a clean user stop reports none.
func TestSamplerStopReasonUserStopWithFailedLastBatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		st   sampler.Status
		shut bool
		want string
	}{
		{"clean user stop", sampler.Status{Stop: sampler.StopUser}, false, ""},
		{"last batch failed", sampler.Status{Stop: sampler.StopUser, Err: errors.New("import failed")}, false, "error"},
		{"last batch found the case closed", sampler.Status{Stop: sampler.StopUser, Err: errors.New("case shut")}, true, stopCaseClosed},
		{"write error", sampler.Status{Stop: sampler.StopWriteError, Err: errors.New("x")}, false, "error"},
	} {
		r := &samplerRun{caseShut: tc.shut}
		if got := r.stopReason(tc.st); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
