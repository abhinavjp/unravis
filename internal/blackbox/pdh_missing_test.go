package blackbox

import (
	"errors"
	"testing"
)

// Only "no such object" and "no such counter" mean a counter set is missing for
// the ASP.NET and CLR groups. A bad counter name can be a typo in our own path and
// must stay a visible error (BL-691 review item 3).
func TestPDHMissingIsOnlyNoObjectAndNoCounter(t *testing.T) {
	cases := []struct {
		code        uint32
		name        string
		wantAbsent  bool
		wantMissing bool
	}{
		{0xC0000BB8, "NO_OBJECT", true, true},
		{0xC0000BB9, "NO_COUNTER", true, true},
		{0xC0000BBF, "NO_COUNTERNAME", true, false},
		{0xC0000BC0, "BAD_COUNTERNAME", true, false},
		{0xC0000BBC, "other status", false, false},
	}
	for _, c := range cases {
		err := &pdhStatusErr{call: "PdhAddEnglishCounter", path: `\X\Y`, code: c.code}
		if got := errors.Is(err, errPDHAbsent); got != c.wantAbsent {
			t.Errorf("%s: Is(errPDHAbsent) = %v, want %v", c.name, got, c.wantAbsent)
		}
		if got := errors.Is(err, errPDHMissing); got != c.wantMissing {
			t.Errorf("%s: Is(errPDHMissing) = %v, want %v", c.name, got, c.wantMissing)
		}
	}
}
