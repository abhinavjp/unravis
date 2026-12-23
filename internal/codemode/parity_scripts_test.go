package codemode

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"api-audit-explorer/internal/capdata"
	"api-audit-explorer/internal/casestore"
)

// scriptStart is what every script below begins with: one demo source, the last three hours and the same hours a day before.
const scriptStart = `const at = (h) => new Date(%d - h * 3600e3).toISOString();
const need = (ok, what) => { if (!ok) throw new Error("missing: " + what); };
const ids = (await unravis.audit_list_sources({})).sources.map((s) => s.id).slice(0, 1);
const range = {sourceIds: ids, start: at(3), end: at(0)};
const query = {...range, baselineStart: at(27), baselineEnd: at(24), kind: "all", outcome: "all", metric: "total", bucketSeconds: 0};
const compare = async (more) => { const c = await unravis.audit_compare({query, limit: 5, ...more}); need(!c.error, JSON.stringify(c.error)); return c; };
const good = (a) => { need(!a.error, JSON.stringify(a.error)); return a; };
`

// The parity items of the comparison screen, each used by a real script in the real worker over the demo data. It proves that a script can
// reach them and use the answer; whether the figures are right is tested where they are computed.
func TestParityFunctionsInRealScripts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the worker")
	}
	e := newEnv(t, nil)
	e.realWorker(t)
	for _, c := range []struct{ item, code string }{
		{"BL-1047 rank by extra waiting", `const c = await compare({sort: "impact"});
			need(c.groups.length > 1, "groups"); need(c.sort === "impact", "the sort in the answer, got " + JSON.stringify(c.sort));`},
		{"BL-1050 the whole comparison", `const c = await compare({});
			for (const k of ["overview", "rollups", "loadWindows", "requestVolume", "timings", "warnings"]) need(k in c, k);`},
		{"BL-1075 patterns", `const p = good(await unravis.audit_get_patterns({...range, start: at(24)}));
			for (const k of ["stalls", "episodes", "volleys", "onsetMinutes", "idleGaps", "stepChange"]) need(k in p, k);`},
		{"BL-1052 timeline with load", `const c = await compare({});
			const t = good(await unravis.audit_get_timeline({resultId: c.resultId, apiKey: c.groups[0].key}));
			need("loadCorrelation" in t, "loadCorrelation"); need("loadReading" in t, "loadReading");`},
		{"BL-1053 oldest incomplete requests of every API", `const c = await compare({});
			good(await unravis.audit_get_requests({resultId: c.resultId, state: "incomplete", order: "oldest", limit: 5}));
			good(await unravis.audit_get_requests({resultId: c.resultId, apiKey: c.groups[0].key, limit: 5}));`},
		{"BL-1054 breakdown by hour and size", `const c = await compare({});
			for (const dim of ["hourOfDay", "requestSizeBucket"]) {
				const b = good(await unravis.audit_get_breakdown({resultId: c.resultId, dim, ...(dim === "hourOfDay" ? {zone: "Europe/Paris"} : {})}));
				need(b.dim === dim && b.rows.length > 0, dim);
			}`},
		{"BL-1058 activity and stall minutes", `const a = good(await unravis.audit_get_activity({...range, limit: 2})); need(a.rows.length === 2, "rows");
			good(await unravis.audit_get_stall_minutes({...range, padMinutes: 15}));`},
	} {
		t.Run(c.item, func(t *testing.T) {
			res := e.run(fmt.Sprintf(scriptStart, demoNow.UnixMilli()) + c.code + "\nreturn 'ok'")
			if res.Status != casestore.RunOK || string(res.Result) != `"ok"` {
				t.Fatalf("%s %+v", res.Result, res.Error)
			}
		})
	}
}

// An AI copies the example of a tool. Every audit example that needs no earlier answer and no case must be a request the tool accepts.
func TestToolExamplesAreAccepted(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the worker")
	}
	var doc struct {
		MCP struct {
			Tools []struct {
				Name    string
				Example json.RawMessage
			}
		}
	}
	if err := json.Unmarshal(capdata.JSON(), &doc); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, nil)
	e.realWorker(t)
	tried := 0
	for _, tool := range doc.MCP.Tools {
		var flat bytes.Buffer
		_ = json.Compact(&flat, tool.Example)
		example := strings.NewReplacer("<source-id>", "demo-west", `"payroll-prod"`, `"demo-west"`).Replace(flat.String())
		if !strings.HasPrefix(tool.Name, "audit_") || strings.Contains(example, "<") || strings.Contains(example, `"caseId"`) {
			continue
		}
		tried++
		res := e.run("const a = await unravis." + tool.Name + "(" + example + "); return a.error ?? null")
		if res.Status != casestore.RunOK || string(res.Result) != "null" {
			t.Errorf("%s %s: %s %+v", tool.Name, example, res.Result, res.Error)
		}
	}
	if tried < 5 {
		t.Errorf("only %d examples tried", tried)
	}
}
