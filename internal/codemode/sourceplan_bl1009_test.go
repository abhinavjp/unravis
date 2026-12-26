package codemode

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
)

// BL-1009 D-5: a script that names more than 8 sources gets the groups, can loop over them, and nothing is queried by the refused call.
func TestBL1009ScriptGetsTheSourcePlan(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the worker")
	}
	sources := make([]audit.Source, 9)
	for i := range sources {
		sources[i] = audit.Source{ID: fmt.Sprintf("src-%d", i), Label: fmt.Sprintf("Portal %d", i)}
	}
	dash := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/sources" {
			t.Errorf("a planned call reached %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(sources)
	})
	e := newEnv(t, nil)
	e.hosts = DashboardHosts(dash, testToken)
	e.realWorker(t)
	res := e.run(`const sourceIds = (await unravis.audit_list_sources({})).sources.map((s) => s.id).concat("10.1.2.3");
		const a = await unravis.audit_get_activity({sourceIds, start: "2026-12-01T09:00:00Z", end: "2026-12-01T10:00:00Z"});
		return {code: a.error.code, sizes: a.error.plan.groups.map((g) => g.length), last: a.error.plan.groups[1][0], issue: a.error.plan.issues[0].code, ip: a.error.plan.issues[0].name === "10.1.2.3"}`)
	if res.Status != casestore.RunOK {
		t.Fatalf("%s %+v", res.Result, res.Error)
	}
	var got map[string]any
	_ = json.Unmarshal(res.Result, &got)
	if fmt.Sprint(got) != "map[code:invalid_arguments ip:false issue:unknown-name last:src-8 sizes:[8 1]]" {
		t.Errorf("%v", got)
	}
}
