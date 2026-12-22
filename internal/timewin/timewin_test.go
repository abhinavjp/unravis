package timewin

import (
	"testing"
	"time"

	"api-audit-explorer/internal/timewin/timewintest"
)

func TestGolden(t *testing.T) {
	now, cases := timewintest.LoadGolden(t, "testdata/golden.json")
	for _, c := range cases {
		_, _, r := Parse(c.From, c.To, Limits{Max: 24 * time.Hour, FutureSkew: 5 * time.Minute, Now: now})
		if (r == OK) != c.OK {
			t.Errorf("%s: verdict %v, want ok=%v", c.Name, r, c.OK)
		}
	}
}

func TestLimitsAndFuture(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	if _, _, r := Parse("2026-12-21T10:00:00Z", "2026-12-21T12:10:00Z", Limits{FutureSkew: 5 * time.Minute, Now: now}); r != InFuture {
		t.Fatalf("future end: %v", r)
	}
	if _, _, r := Parse("2026-12-21T10:00:00Z", "2026-12-21T10:00:30Z", Limits{Min: time.Minute}); r != TooShort {
		t.Fatalf("short: %v", r)
	}
	if _, _, r := Parse("2026-12-01T10:00:00Z", "2026-12-21T10:00:00Z", Limits{Max: 24 * time.Hour}); r != TooLong {
		t.Fatalf("long: %v", r)
	}
}

func TestContainsHalfOpen(t *testing.T) {
	f := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	to := f.Add(2 * time.Hour)
	if !Contains(f, to, f) || Contains(f, to, to) || Contains(f, to, f.Add(-time.Nanosecond)) {
		t.Fatal("from is in, to is out")
	}
}
