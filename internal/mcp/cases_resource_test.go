package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// GAP-24: cases_resource against a fake dashboard that records the requests. The real route runs in internal/clisrv/cases_resource_test.go.

const crAnswer = `{"from":"2026-12-03T06:00:00Z","to":"2026-12-03T07:00:00Z","partial":true,
"hosts":[{"host":"WEB-01","summary":["CPU 91% at its highest"],"coverage":[{"metric":"cpu","fraction":0.5},{"metric":"mem","fraction":7}],
"processes":[{"name":"w3wp","sel":{"cpu":"PLANTED-SELECTOR"}}]}],
"rules":[{"id":"RC1","host":"WEB-01","title":"CPU pressure","wording":"CPU stayed above the limit.","label":"Symptom","thresholds":"over 90% for 5 minutes",
"evidence":["CPU 95% at 06:10"],"episode":{"start":"2026-12-03T06:05:00Z","end":"2026-12-03T06:20:00Z"}}],
"gaps":["No memory reading between 06:30 and 06:40."],
"markers":[{"kind":"restart","edge":"start","host":"WEB-01","t":"2026-12-03T06:45:00Z","text":"The host restarted."}],
"episodes":[{"start":"2026-12-03T06:05:00Z","end":"2026-12-03T06:20:00Z"}]}`

func TestCasesResourceRefusesBadArgumentsBeforeAnyRequest(t *testing.T) {
	f := newClFake(t)
	b := f.bridge()
	for _, a := range []string{`{}`, `{"id":"../x"}`, `{"id":"` + csTestID + `","from":"2026-12-03T06:00:00Z"}`,
		`{"id":"` + csTestID + `","from":"2026-12-03T07:00:00Z","to":"2026-12-03T06:00:00Z"}`,
		`{"id":"` + csTestID + `","episodes":[{"start":"2026-12-03T06:00:00Z"}]}`,
		`{"id":"` + csTestID + `","episodes":[{"start":"2026-12-03T07:00:00Z","end":"2026-12-03T06:00:00Z"}]}`,
		`{"id":"` + csTestID + `","episodes":[{"start":"x","end":"y"}]}`,
		`{"id":"` + csTestID + `","extra":1}`} {
		if _, err := b.call(context.Background(), "cases_resource", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	if len(f.hits) != 0 {
		t.Fatalf("requests were made: %v", f.hits)
	}
}

func TestCasesResourceProjectsTheRouteWithoutSelectorsAndClampsCoverage(t *testing.T) {
	f := newClFake(t)
	f.answer = crAnswer
	got, err := f.bridge().call(context.Background(), "cases_resource", json.RawMessage(`{"id":"`+csTestID+`","from":"2026-12-03T06:00:00Z","to":"2026-12-03T07:00:00Z","episodes":[{"start":"2026-12-03T06:05:00Z","end":"2026-12-03T06:20:00Z"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if strings.Contains(s, "PLANTED") {
		t.Errorf("a series selector came back: %s", s)
	}
	for _, want := range []string{`"ruleId":"RC1"`, `"label":"Symptom"`, `"partial":true`, `"processes":["w3wp"]`, `"fraction":1`, `"kind":"restart"`, `"recordId":"rule:` + csTestID, `"gaps":["No memory reading`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
	want := "GET /api/cases/" + csTestID + "/resource?ep=2026-12-03T06%3A05%3A00Z%2F2026-12-03T06%3A20%3A00Z&from=2026-12-03T06%3A00%3A00Z&to=2026-12-03T07%3A00%3A00Z"
	if len(f.hits) != 1 || f.hits[0] != want {
		t.Errorf("hits %v, want %s", f.hits, want)
	}
}

func TestCasesResourceDefaultsToTheLastHourAndSaysSo(t *testing.T) {
	f := newClFake(t)
	f.answer = crAnswer
	got, err := f.bridge().call(context.Background(), "cases_resource", json.RawMessage(`{"id":"`+csTestID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if !strings.Contains(string(raw), `"defaulted":true`) {
		t.Errorf("%s", raw)
	}
}

func TestCasesResourceCapsRulesAndFailuresAreFixedWordsAndScopedBridgeRefuses(t *testing.T) {
	f := newClFake(t)
	var rules []string
	for i := 0; i < crMaxRules+5; i++ {
		rules = append(rules, `{"id":"RC1","host":"h","title":"t","wording":"w","label":"Symptom","thresholds":"x","evidence":[]}`)
	}
	f.answer = `{"partial":false,"hosts":[],"rules":[` + strings.Join(rules, ",") + `],"gaps":[],"markers":[],"episodes":[]}`
	got, err := f.bridge().call(context.Background(), "cases_resource", json.RawMessage(`{"id":"`+csTestID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var out struct {
		Rules     []json.RawMessage `json:"rules"`
		Truncated bool              `json:"truncated"`
	}
	_ = json.Unmarshal(raw, &out)
	if len(out.Rules) != crMaxRules || !out.Truncated {
		t.Errorf("rules %d truncated %v", len(out.Rules), out.Truncated)
	}
	g := newClFake(t)
	g.status = 423
	if _, err := g.bridge().call(context.Background(), "cases_resource", json.RawMessage(`{"id":"`+csTestID+`"}`)); err == nil || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("a locked case: %v", err)
	}
	h := newClFake(t)
	b := newBridge(fixed(h.srv.URL), h.srv.Client(), WithSources([]string{"s1"}))
	b.cs = &csLimit{}
	_, err = b.call(context.Background(), "cases_resource", json.RawMessage(`{"id":"`+csTestID+`"}`))
	var ce *CodedError
	if !errors.As(err, &ce) || ce.Wire != WirePermissionRequired {
		t.Errorf("scoped bridge: %v", err)
	}
	if len(h.hits) != 0 {
		t.Errorf("requests: %v", h.hits)
	}
}
