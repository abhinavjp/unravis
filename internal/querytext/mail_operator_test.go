package querytext

import (
	"strings"
	"testing"
)

// An operator before a variable is not a mail address.
func TestScrubKeepsOperatorBeforeVariable(t *testing.T) {
	if out := Scrub("SELECT Total-@t.Amount FROM t", MaxMaxChars); !strings.Contains(out, "Total") {
		t.Errorf("over-masked: %q", out)
	}
}
