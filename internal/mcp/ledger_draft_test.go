package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// ledger_draft and the new cases_plan actions only answer a command: they need no app and no store, so they cannot write.
func TestBL1071LedgerDraftAndBL1069Plan(t *testing.T) {
	id := strings.Repeat("a", 26)
	b := &Bridge{}
	command := func(tool func(context.Context, json.RawMessage) (any, error), args string) (string, error) {
		out, err := tool(context.Background(), json.RawMessage(args))
		if err != nil {
			return "", err
		}
		m := out.(map[string]any)
		if m["applied"] != false {
			t.Errorf("%s applied", args)
		}
		return m["command"].(string), nil
	}
	for _, c := range []struct {
		tool       func(context.Context, json.RawMessage) (any, error)
		args, want string
	}{
		{b.ledgerDraft, `{"kind":"theory","text":"Pool exhaustion"}`, `unravis ledger add "Pool exhaustion" --yes`},
		{b.ledgerDraft, `{"kind":"theory","text":"a\"; rm -rf /","id":"` + id + `"}`, `unravis ledger add "TEXT" --case ` + id + ` --yes`},
		{b.ledgerDraft, `{"kind":"checklist","text":"Check the pool","id":"` + id + `"}`, `unravis cases checklist add ` + id + ` "Check the pool" --list todo --yes`},
		{b.casesPlan, `{"action":"sampler_set","id":"` + id + `"}`, "unravis cases sampler set " + id + " --interval 15 --yes"},
		{b.casesPlan, `{"action":"sampler_clear","id":"` + id + `"}`, "unravis cases sampler clear " + id + " --yes"},
		{b.casesPlan, `{"action":"environments_set","id":"` + id + `","environments":["production","x$(y)"]}`, `unravis cases environments set ` + id + ` "production" "NAME" --yes`},
		{b.casesPlan, `{"action":"environments_set","id":"` + id + `","environments":[]}`, `unravis cases environments set ` + id + ` --none --yes`},
	} {
		if got, err := command(c.tool, c.args); err != nil || got != c.want {
			t.Errorf("%s: %q %v", c.args, got, err)
		}
	}
	for _, args := range []string{`{"kind":"checklist","text":"x"}`, `{"kind":"theory","text":" "}`, `{"kind":"theory","text":"x","list":"todo"}`, `{"kind":"note","text":"x"}`} {
		if got, err := command(b.ledgerDraft, args); err == nil {
			t.Errorf("%s was accepted: %s", args, got)
		}
	}
	for _, args := range []string{`{"action":"sampler_set","id":"` + id + `","interval":7}`, `{"action":"close","id":"` + id + `","interval":15}`, `{"action":"environments_set","id":"` + id + `"}`} {
		if got, err := command(b.casesPlan, args); err == nil {
			t.Errorf("%s was accepted: %s", args, got)
		}
	}
}
