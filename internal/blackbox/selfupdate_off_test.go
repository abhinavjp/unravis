package blackbox

import (
	"strings"
	"testing"
)

// BL-763: a service with no updater says why in /status, in fixed words only.
func TestUpdateOffStatus(t *testing.T) {
	_, off := NewServiceUpdater(Config{AutoUpdate: &AutoUpdate{Mode: UpdateOff}}, "1.0.0", "x", nil)
	_, dev := NewServiceUpdater(Config{}, "not a version", "x", nil)
	for err, want := range map[error]string{off: OffTurnedOff, dev: OffDevBuild} {
		s := UpdateOffStatus("off", err)()
		if s.State != "off" || s.Reason != want || s.Result != OffReasonWords(want) || s.Result == "" {
			t.Errorf("%v: got %+v, want reason %q", err, s, want)
		}
	}
	for _, c := range []struct {
		err  error
		want string
	}{{errUpdateNoKeys, OffNoKeys}, {nil, OffNotStarted}} {
		if s := UpdateOffStatus("auto", c.err)(); s.Reason != c.want || strings.Contains(s.Result, `\`) {
			t.Errorf("%v: got %+v, want reason %q", c.err, s, c.want)
		}
	}
	if OffReasonWords("C:/secret") != "" {
		t.Error("an unknown reason gave words")
	}
}
