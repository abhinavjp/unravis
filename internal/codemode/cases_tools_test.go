package codemode

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/mcpsrv"
)

// BL-951 part 2: cases_list and cases_show in Code mode. A script run by the person (the command line) reaches them through the same
// bridge code as the stdio tool; a run for an AI host with a grant never does, because no tier lists them.

func TestCasesToolsAreRefusedToAHostGrantRun(t *testing.T) {
	for _, tier := range []string{mcpsrv.TierAggregate, mcpsrv.TierEvidence} {
		for tool, args := range map[string]map[string]any{"cases_list": {}, "cases_show": {"id": "aaaaaaaaaaaaaaaaaaaaaaaaab"}} {
			var answer json.RawMessage
			script, finished := scriptThatFinishes(func(w *fakeWorker) {
				answer, _ = w.Call(tool, args)
				w.done(1)
			})
			e, res := tierRun(t, tier, false, script)
			finished(t)
			e.wantStatus(res, casestore.RunError, CodeBadFrame)
			if len(answer) != 0 {
				t.Errorf("%s %s: a grant run was answered: %.200s", tier, tool, answer)
			}
			if rows := e.calls(res.RunID); len(rows) != 1 || rows[0].Tool != tool || rows[0].Status != casestore.CallDenied {
				t.Errorf("%s %s: rows %+v", tier, tool, rows)
			}
		}
	}
}

// What the script is told is what a direct tool call is told: the demo dashboard has no case store, so both get the same fixed refusal,
// which proves the call went to the case route and came back through the tool's own error text.
func TestCasesToolsInACliRunMatchTheDirectTool(t *testing.T) {
	var list, show json.RawMessage
	e := newEnv(t, func(w *fakeWorker) {
		list, _ = w.Call("cases_list", map[string]any{})
		show, _ = w.Call("cases_show", map[string]any{"id": "aaaaaaaaaaaaaaaaaaaaaaaaab"})
		w.done(map[string]any{"ok": true})
	})
	res := e.run(`const l = await unravis.cases_list({}); return l`)
	e.wantStatus(res, casestore.RunOK, "")
	direct := mcp.NewLocal(e.handler, testToken, mcp.WithIdentifiers(false))
	for tool, got := range map[string]json.RawMessage{"cases_list": list, "cases_show": show} {
		args := json.RawMessage(`{}`)
		if tool == "cases_show" {
			args = json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaab"}`)
		}
		want, isErr := direct.CallEnvelope(context.Background(), tool, args)
		if !isErr || !strings.Contains(string(want), "Cases are not available") {
			t.Fatalf("%s direct: %v %s", tool, isErr, want)
		}
		if len(got) == 0 || normalize(got) != normalize(want) {
			t.Errorf("%s: the script was told something else than the direct call:\n%.400s\n%.400s", tool, got, want)
		}
	}
}
