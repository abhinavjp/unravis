//go:build windows

package blackbox

import (
	"testing"

	"golang.org/x/sys/windows/svc/mgr"
)

// Repair changes the start type only when the service is Disabled; Manual and Automatic are left alone.
func TestNeedsStartChange(t *testing.T) {
	cases := []struct {
		name      string
		startType uint32
		want      bool
	}{
		{"disabled", mgr.StartDisabled, true},
		{"manual", mgr.StartManual, false},
		{"automatic", mgr.StartAutomatic, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsStartChange(tc.startType); got != tc.want {
				t.Fatalf("needsStartChange(%d) = %v, want %v", tc.startType, got, tc.want)
			}
		})
	}
}
