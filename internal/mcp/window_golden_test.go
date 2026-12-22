package mcp

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/timewin"
	"api-audit-explorer/internal/timewin/timewintest"
)

func TestWindowGoldenSharedFixture(t *testing.T) {
	_, cases := timewintest.LoadGolden(t, "../timewin/testdata/golden.json")
	b := &Bridge{}
	for _, c := range cases {
		_, _, e1 := bbParseWindow(c.From, c.To)
		if (e1 == nil) != c.OK {
			t.Errorf("blackbox %s: err=%v want ok=%v", c.Name, e1, c.OK)
		}
		_, e2 := b.clParseWindow(c.From, c.To)
		if (e2 == nil) != c.OK {
			t.Errorf("cases %s: err=%v want ok=%v", c.Name, e2, c.OK)
		}
	}
}

func TestWindowDescriptionsCarryTheRule(t *testing.T) {
	if !strings.Contains(timewin.Rule, "start is included") {
		t.Fatal("rule text")
	}
	for _, d := range []string{bbStampDescription("Start"), clFromDescription} {
		if !strings.Contains(d, timewin.Rule) {
			t.Errorf("description lacks the rule: %.60s", d)
		}
	}
}
