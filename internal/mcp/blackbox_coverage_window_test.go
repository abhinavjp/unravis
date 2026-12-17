package mcp

import (
	"testing"
	"time"
)

func TestBL1005CoverageWindowArguments(t *testing.T) {
	if w, err := bbParseCoverageWindow("", "", "", ""); w != nil || err != nil {
		t.Fatalf("no window: %v %v", w, err)
	}
	w, err := bbParseCoverageWindow("2026-12-01T04:00:00+04:00", "2026-12-01T01:00:00Z", "", "")
	if err != nil || !w.From.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || w.CompareFrom != nil {
		t.Fatalf("%+v %v", w, err)
	}
	for _, bad := range [][4]string{
		{"2026-12-01T00:00:00Z", "", "", ""},
		{"", "", "2026-12-01T00:00:00Z", "2026-12-01T01:00:00Z"},
		{"2026-12-01T00:00:00Z", "2026-12-01T01:00:00Z", "2026-12-01T00:00:00Z", ""},
		{"2026-12-01T00:00:00", "2026-12-01T01:00:00Z", "", ""},
	} {
		if _, err := bbParseCoverageWindow(bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}
