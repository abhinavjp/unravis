package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// cases_plan only answers a command line: it needs no app and no store, and it takes no path and no key (BL-954).
func TestCasesPlan(t *testing.T) {
	id := strings.Repeat("a", 26)
	b := &Bridge{}
	for args, want := range map[string]string{
		`{"action":"close","id":"` + id + `"}`:   "unravis cases close " + id,
		`{"action":"reopen","id":"` + id + `"}`:  "unravis cases reopen " + id,
		`{"action":"create","title":"Slow run"}`: `unravis cases create "Slow run"`,
		`{"action":"import","id":"` + id + `"}`:  "unravis import run " + id,
	} {
		out, err := b.casesPlan(context.Background(), json.RawMessage(args))
		raw, _ := json.Marshal(out)
		var got struct {
			Applied bool   `json:"applied"`
			Command string `json:"command"`
		}
		_ = json.Unmarshal(raw, &got)
		if err != nil || got.Applied || !strings.HasPrefix(got.Command, want) {
			t.Errorf("%s: %s %v", args, raw, err)
		}
	}
	for _, args := range []string{`{}`, `{"action":"erase","id":"` + id + `"}`, `{"action":"close"}`, `{"action":"import","id":"` + id + `","path":"x"}`, `{"action":"close","id":"` + id + `","key":"k"}`} {
		if out, err := b.casesPlan(context.Background(), json.RawMessage(args)); err == nil {
			t.Errorf("%s was accepted: %v", args, out)
		}
	}
	out, _ := b.casesPlan(context.Background(), json.RawMessage(`{"action":"create","title":"a\"; rm -rf /; \""}`))
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "rm -rf") {
		t.Errorf("an unsafe title reached the command: %s", raw)
	}
}
