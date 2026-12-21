package server

import (
	"testing"

	"api-audit-explorer/internal/timewin"
	"api-audit-explorer/internal/timewin/timewintest"
)

func TestDiscoverWindowGoldenSharedFixture(t *testing.T) {
	_, cases := timewintest.LoadGolden(t, "../timewin/testdata/golden.json")
	for _, c := range cases {
		f, ok := timewin.ParseStamp(c.From)
		g, ok2 := timewin.ParseStamp(c.To)
		got := false
		if ok && ok2 {
			_, got = cleanWindow(f, g)
		}
		if got != c.OK {
			t.Errorf("discover %s: got %v want %v", c.Name, got, c.OK)
		}
	}
}
