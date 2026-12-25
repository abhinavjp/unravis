package ops

import (
	"testing"

	"api-audit-explorer/internal/timewin/timewintest"
)

func TestWindowGoldenSharedFixture(t *testing.T) {
	now, cases := timewintest.LoadGolden(t, "../timewin/testdata/golden.json")
	for _, c := range cases {
		_, e := parseWindowAt(c.From, c.To, false, now)
		if (e == nil) != c.OK {
			t.Errorf("ops %s: err=%v want ok=%v", c.Name, e, c.OK)
		}
	}
}
