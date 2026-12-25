package ops

import (
	"testing"
	"time"
)

func TestParseHistoryWindowLimits(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		from, to string
		ok       bool
	}{
		{"24h", "2026-12-19T00:00:00Z", "2026-12-20T00:00:00Z", true},
		{"36h", "2026-12-18T12:00:00Z", "2026-12-20T00:00:00Z", true},
		{"7d exactly", "2026-12-12T00:00:00Z", "2026-12-19T00:00:00Z", true},
		{"7d and a second", "2026-12-11T23:59:59Z", "2026-12-19T00:00:00Z", false},
		{"8d", "2026-12-11T00:00:00Z", "2026-12-19T00:00:00Z", false},
		{"future end", "2026-12-20T00:00:00Z", "2026-12-21T00:00:00Z", false},
		{"offset zone", "2026-12-18T14:00:00+02:00", "2026-12-20T00:00:00Z", true},
		{"no zone", "2026-12-18T12:00:00", "2026-12-20T00:00:00Z", false},
		{"equal", "2026-12-19T00:00:00Z", "2026-12-19T00:00:00Z", false},
	}
	for _, c := range cases {
		w, e := parseHistoryWindowAt(c.from, c.to, now)
		if (e == nil) != c.ok {
			t.Errorf("%s: ok=%v err=%v", c.name, c.ok, e)
		}
		if e == nil && (w.From.Location() != time.UTC || w.To.Location() != time.UTC) {
			t.Errorf("%s: not UTC", c.name)
		}
	}
	// The plain window is unchanged: 36 h is still refused there.
	if _, e := parseWindowAt("2026-12-18T12:00:00Z", "2026-12-20T00:00:00Z", false, now); e == nil {
		t.Error("ParseWindow must still refuse 36 h")
	}
}
