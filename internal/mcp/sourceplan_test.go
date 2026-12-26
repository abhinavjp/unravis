package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
)

// BL-1009 D-5: a call with more than 8 sources is planned, never run. planDashboard answers only the list of connected sources; any other
// request is a query and fails the test.
func planDashboard(t *testing.T, sources []audit.Source) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/sources" || r.Method != http.MethodGet {
			t.Errorf("a planned call reached %s %s", r.Method, r.URL.Path)
			http.Error(w, "no", http.StatusTeapot)
			return
		}
		_ = json.NewEncoder(w).Encode(sources)
	}
}

func planSourceSet(n int) (ids []string, sources []audit.Source) {
	for i := range n {
		id := fmt.Sprintf("src-%02d", i)
		ids = append(ids, id)
		sources = append(sources, audit.Source{ID: id, Label: fmt.Sprintf("Portal %d", i), Database: "db", Collection: "audit"})
	}
	return ids, sources
}

const (
	planWindow  = `"start":"2026-12-01T09:00:00Z","end":"2026-12-01T10:00:00Z"`
	planCompare = `"baselineStart":"2026-11-30T09:00:00Z","baselineEnd":"2026-11-30T10:00:00Z","kind":"all","outcome":"all","metric":"total","bucketSeconds":0`
)

// planCall is a valid call of the tool but for how many sources it names.
func planCall(tool string, ids []string) json.RawMessage {
	list, _ := json.Marshal(ids)
	args := `"sourceIds":` + string(list) + `,` + planWindow
	switch tool {
	case "audit_compare":
		return json.RawMessage(`{"query":{` + args + `,` + planCompare + `}}`)
	case "audit_get_endpoint_daily":
		return json.RawMessage(`{` + args + `,"operation":"Payroll.Run"}`)
	}
	return json.RawMessage(`{` + args + `}`)
}

type planEnvelope struct {
	Error struct {
		Code      string           `json:"code"`
		Message   string           `json:"message"`
		Action    string           `json:"action"`
		Retryable bool             `json:"retryable"`
		Plan      *audit.BatchPlan `json:"plan"`
	} `json:"error"`
}

func planAnswer(t *testing.T, b *Bridge, tool string, args json.RawMessage) (planEnvelope, string) {
	t.Helper()
	body, isErr := b.CallEnvelope(context.Background(), tool, args)
	var env planEnvelope
	if !isErr || json.Unmarshal(body, &env) != nil {
		t.Fatalf("%s: isError %v, %s", tool, isErr, body)
	}
	return env, string(body)
}

func TestBL1009PlanInsteadOfARead(t *testing.T) {
	ids, sources := planSourceSet(19)
	b := NewLocal(planDashboard(t, sources), testSessionToken)
	want := [][]string{ids[:8], ids[8:16], ids[16:19]}
	for tool := range sourcePlanTools {
		env, body := planAnswer(t, b, tool, planCall(tool, ids))
		e := env.Error
		if e.Code != WireInvalidArguments || e.Retryable || e.Action != sourcePlanAction || e.Plan == nil || !reflect.DeepEqual(e.Plan.Batches, want) || !strings.Contains(body, `"issues":[]`) {
			t.Errorf("%s: %s", tool, body)
		}
		for _, words := range []string{"19 audit sources", "at most 8", "nothing was read", "rates and ratios are not added across groups"} {
			if !strings.Contains(e.Message, words) {
				t.Errorf("%s: the message lacks %q: %s", tool, words, e.Message)
			}
		}
		if len(e.Message) >= maxErrorMessage {
			t.Errorf("%s: the message is cut", tool)
		}
	}
	// every tool that takes sourceIds plans, and says so in its schema
	for _, def := range Catalog() {
		raw, _ := json.Marshal(def["inputSchema"])
		if name := def["name"].(string); strings.Contains(string(raw), `"sourceIds"`) != sourcePlanTools[name] {
			t.Errorf("%s: takes sourceIds and plans do not agree", name)
		}
	}
}

func TestBL1009PlanNamesAndIssues(t *testing.T) {
	_, sources := planSourceSet(10)
	sources[8].Label, sources[9].Label = "Shared", "Shared"
	b := NewLocal(planDashboard(t, sources), testSessionToken)
	names := []string{"src-03", " PORTAL 1 ", "src-03", "shared", "nobody\u0007\u202e" + strings.Repeat("x", 5000), "src-00", "src-02", "src-04", "src-05", ""}
	env, _ := planAnswer(t, b, "audit_compare", planCall("audit_compare", names))
	p := env.Error.Plan
	if p == nil || !reflect.DeepEqual(p.Batches, [][]string{{"src-03", "src-01", "src-00", "src-02", "src-04", "src-05"}}) || len(p.Issues) != 3 {
		t.Fatalf("%+v", env.Error)
	}
	if p.Issues[0] != (audit.BatchIssue{Position: 3, Name: "shared", Code: "ambiguous-name"}) || p.Issues[1].Position != 4 || p.Issues[1].Code != "unknown-name" || p.Issues[2].Position != 9 {
		t.Errorf("%+v", p.Issues)
	}
	if n := p.Issues[1].Name; !strings.HasPrefix(n, "nobodyxxx") || len(n) > patMaxName {
		t.Errorf("the name was not cleaned and cut: %d bytes, %.20q", len(n), n)
	}
	if !strings.Contains(env.Error.Message, "left out (not connected now, or a label two sources share): 3; at most 8 sources can be connected") {
		t.Error(env.Error.Message)
	}
	if len(env.Error.Message) >= maxErrorMessage {
		t.Errorf("the message is cut: %s", env.Error.Message)
	}
	// nothing usable: no groups, and no advice to run them
	env, body := planAnswer(t, b, "audit_compare", planCall("audit_compare", strings.Split("a b c d e f g h i", " ")))
	if !strings.Contains(body, `"groups":[]`) || strings.Contains(env.Error.Message, "Run one call") || len(env.Error.Plan.Issues) != 9 {
		t.Error(body)
	}
}

// A host's bridge plans from its own grant only: a source outside it reads exactly like a name that does not exist, by id and by label, and a
// label shared with a source outside is not ambiguous (that would say the other one exists).
func TestBL1009PlanStaysInTheGrant(t *testing.T) {
	ids, sources := planSourceSet(12)
	sources[11].ID, sources[11].Label = "secret-source", "Portal 0"
	b := NewLocal(planDashboard(t, sources), testSessionToken, WithSources(ids[:9]))
	ask := func(x, y string) (planEnvelope, string) {
		return planAnswer(t, b, "audit_compare", planCall("audit_compare", append([]string{"Portal 0", x, y}, ids[1:9]...)))
	}
	env, real := ask("secret-source", "Portal 10")
	_, invented := ask("secret-sourcf", "Portal 77")
	if got := strings.NewReplacer("secret-source", "secret-sourcf", "Portal 10", "Portal 77").Replace(real); got != invented {
		t.Errorf("a source outside the grant answers unlike one that does not exist:\n%s\n%s", real, invented)
	}
	if !reflect.DeepEqual(env.Error.Plan.Batches, [][]string{ids[:8], {ids[8]}}) || len(env.Error.Plan.Issues) != 2 {
		t.Errorf("%+v", env.Error.Plan)
	}
	if _, body := ask("nobody", "nothing"); strings.Contains(body, "secret") || strings.Contains(body, "src-09") || strings.Contains(body, "src-10") {
		t.Errorf("the plan names a source outside the grant: %s", body)
	}
	// an empty grant reaches nothing
	none := NewLocal(planDashboard(t, sources), testSessionToken, WithSources(nil))
	if env, _ := planAnswer(t, none, "audit_get_activity", planCall("audit_get_activity", ids[:9])); len(env.Error.Plan.Batches) != 0 {
		t.Errorf("%+v", env.Error.Plan)
	}
	// tools a grant may not use stay refused, with no plan
	if env, _ := planAnswer(t, b, "audit_get_patterns", planCall("audit_get_patterns", ids[:9])); env.Error.Code != WirePermissionRequired || env.Error.Plan != nil {
		t.Errorf("%+v", env.Error)
	}
}

func TestBL1009PlanBounds(t *testing.T) {
	ids, sources := planSourceSet(41)
	b := NewLocal(planDashboard(t, sources), testSessionToken)
	env, _ := planAnswer(t, b, "audit_compare", planCall("audit_compare", ids))
	if env.Error.Message != "Give between 1 and 40 sources at a time; split the list." || env.Error.Plan != nil {
		t.Errorf("41: %+v", env.Error)
	}
	if env, _ = planAnswer(t, b, "audit_compare", planCall("audit_compare", ids[:40])); len(env.Error.Plan.Batches) != 5 {
		t.Errorf("40: %+v", env.Error)
	}
	if env, body := planAnswer(t, b, "audit_compare", planCall("audit_compare", nil)); env.Error.Message != "invalid input: sourceIds must contain 1 to 8 sources" || strings.Contains(body, `"plan"`) {
		t.Errorf("none: %s", body)
	}
	// a record is in one source: no groups to run
	list, _ := json.Marshal(ids[:9])
	if env, _ = planAnswer(t, b, "audit_get_stall_minutes", json.RawMessage(`{"sourceIds":`+string(list)+`,"aroundRecordId":"0123456789abcdef01234567"}`)); env.Error.Plan != nil {
		t.Errorf("aroundRecordId: %+v", env.Error)
	}
	// eight go to the query as before, in the order given
	var asked []string
	srv := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		var q audit.Query
		if json.NewDecoder(r.Body).Decode(&q) != nil || !reflect.DeepEqual(q.SourceIDs, ids[:8]) {
			t.Errorf("asked for %v", q.SourceIDs)
		}
		http.Error(w, "busy", http.StatusTooManyRequests)
	})
	if env, _ = planAnswer(t, NewLocal(srv, testSessionToken), "audit_compare", planCall("audit_compare", ids[:8])); env.Error.Plan != nil || !reflect.DeepEqual(asked, []string{"/api/analyze"}) {
		t.Errorf("eight: %+v %v", env.Error, asked)
	}
}

// When the list of sources cannot be read (the app is locked or gone) the call says that, with no plan made of guesses.
func TestBL1009PlanWithoutASourceList(t *testing.T) {
	srv := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "locked", http.StatusLocked) })
	ids, _ := planSourceSet(9)
	_, err := NewLocal(srv, testSessionToken).Call(context.Background(), "audit_compare", planCall("audit_compare", ids))
	var ce *CodedError
	if !errors.As(err, &ce) || ce.Code != CodeLocked || ce.Plan != nil {
		t.Errorf("%v", err)
	}
}
