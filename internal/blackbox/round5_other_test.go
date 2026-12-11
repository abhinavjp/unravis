//go:build !windows

package blackbox

import (
	"errors"
	"testing"
)

// F: off Windows the two richer seams refuse, like every other SQL seam.
func TestOffWindowsRicherSeamsRefuse(t *testing.T) {
	if w, err := (OSEnv{}).VerifyAdminOnlyFileWithWarnings("x"); !errors.Is(err, errNoService) || w != nil {
		t.Fatalf("VerifyAdminOnlyFileWithWarnings = %v, %v", w, err)
	}
	if w, err := (OSEnv{}).SecureSQLDirWithWarnings("x", "y", true); !errors.Is(err, errNoService) || w != nil {
		t.Fatalf("SecureSQLDirWithWarnings = %v, %v", w, err)
	}
}
