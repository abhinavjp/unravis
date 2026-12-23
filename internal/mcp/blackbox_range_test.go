package mcp

import (
	"testing"
	"time"
)

func TestBlackboxSeriesRangeHasNoWindowCap(t *testing.T) {
	if _, _, err := bbParseRange("2026-09-01T00:00:00Z", "2026-12-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"2026-12-02T00:00:00Z", "2026-12-01T00:00:00Z"}, {"1969-01-01T00:00:00Z", "2026-12-01T00:00:00Z"}} {
		if _, _, err := bbParseRange(c[0], c[1]); err == nil {
			t.Fatal(c)
		}
	}
}

func TestBlackboxSeriesSaysWhatWasNotRead(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	covered, oldest := start.AddDate(0, 2, 0), start.AddDate(0, 1, 0)
	in := &bbSeriesIn{Start: start, End: start.AddDate(0, 3, 0), CoveredFrom: &covered, OldestSaved: &oldest, KeepDays: 30}
	out := map[string]any{}
	bbRangeFields(out, in)
	next, ok := out["next"].(map[string]any)
	if !ok || next["end"] != covered.Format(time.RFC3339Nano) || out["warning"] == nil {
		t.Fatal(out)
	}
	in.Start, in.CoveredFrom = covered, &covered
	out = map[string]any{}
	bbRangeFields(out, in)
	if out["next"] != nil || out["warning"] != nil {
		t.Fatal(out)
	}
}

func TestBBParseRangeRefusesAFutureStart(t *testing.T) {
	start := time.Now().Add(time.Hour).UTC()
	_, _, err := bbParseRange(start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339))
	if err == nil {
		t.Fatal("a start in the future was accepted")
	}
}
