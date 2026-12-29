//go:build windows

package keeperwire

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/wintoken"
)

// TestCallerElevatedNeedsBothAndFailsClosed is the keeper's decision (BL-751): the elevation flag alone is not enough.
func TestCallerElevatedNeedsBothAndFailsClosed(t *testing.T) {
	const medium, system uint32 = 0x2000, 0x4000
	boom := errors.New("no level")
	cases := []struct {
		name     string
		elevated bool
		rid      uint32
		err      error
		want     bool
	}{
		{"elevated at High", true, integrityHigh, nil, true},
		{"elevated at System", true, system, nil, true},
		{"elevated flag but Medium level", true, medium, nil, false},
		{"elevated flag but level unreadable", true, integrityHigh, boom, false},
		{"elevated flag but level zero", true, 0, nil, false},
		{"not elevated at High", false, integrityHigh, nil, false},
		{"not elevated at Medium", false, medium, nil, false},
		{"not elevated, level unreadable", false, 0, boom, false},
	}
	for _, c := range cases {
		if got := callerElevated(c.elevated, c.rid, c.err); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestTokenIntegrityRIDReadsTheRealToken reads this test process's own token (no elevation needed): an elevated process is at High or
// above, an ordinary one is below High.
func TestTokenIntegrityRIDReadsTheRealToken(t *testing.T) {
	tok := windows.GetCurrentProcessToken()
	rid, err := wintoken.IntegrityRID(tok)
	if err != nil {
		t.Fatal(err)
	}
	if rid == 0 {
		t.Fatal("integrity level 0")
	}
	if tok.IsElevated() && rid < integrityHigh {
		t.Fatalf("elevated process reads level 0x%x, below High", rid)
	}
	if !tok.IsElevated() && rid >= integrityHigh {
		t.Fatalf("non-elevated process reads level 0x%x, High or above", rid)
	}
	if got := callerElevated(tok.IsElevated(), rid, nil); got != tok.IsElevated() {
		t.Fatalf("callerElevated=%v for a token whose elevation flag is %v", got, tok.IsElevated())
	}
}
