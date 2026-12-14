package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// GAP-33 (BL-1063): cases_health against a fake dashboard. The real routes run in internal/clisrv/cases_health_test.go.

const chHealthAnswer = `{"runs":[
{"id":7,"at":"2026-12-02T10:00:00Z","kind":"sql","label":"Prod SQL","status":"warn","report":{"kind":"sql","label":"Prod SQL","database":"PLANTED-DB","version":"16.0","overall":"warn",
"findings":[{"id":"mem","title":"Memory","status":"warn","summary":"Page life is low.","why":"Pages leave the cache fast.","columns":["PLANTED-COL"],"rows":[["PLANTED-CELL"]]},
{"id":"io","title":"Disk latency","status":"ok","summary":"Fine."}]}},
{"id":6,"at":"2026-12-01T10:00:00Z","kind":"mongo","label":"Mongo","status":"ok","report":{"overall":"ok","findings":[]}}]}`

const chVerifyAnswer = `{"kind":"verify","state":"failed","phase":"checking","percent":40,"reason":"The copy did not match.","error":"PLANTED-ERR","name":"PLANTED-NAME.unravis","folder":"C:\\PLANTED-FOLDER","bytes":99,"verified":false}`

func chArgs(extra string) json.RawMessage {
	return json.RawMessage(`{"id":"` + csTestID + `"` + extra + `}`)
}

func TestCasesHealthRefusesBadArgumentsBeforeAnyRequest(t *testing.T) {
	f := newClFake(t)
	b := f.bridge()
	for _, a := range []string{`{}`, `{"id":"../x"}`, string(chArgs(`,"view":"run"`)), string(chArgs(`,"extra":1`))} {
		if _, err := b.call(context.Background(), "cases_health", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	if len(f.hits) != 0 {
		t.Fatalf("requests were made: %v", f.hits)
	}
}

func TestCasesHealthListsRunsWithoutTablesAndHostText(t *testing.T) {
	f := newClFake(t)
	f.answer = chHealthAnswer
	got, err := f.bridge().call(context.Background(), "cases_health", chArgs(``))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if len(f.hits) != 1 || f.hits[0] != "GET /api/cases/"+csTestID+"/health" {
		t.Errorf("hits %v", f.hits)
	}
	for _, bad := range []string{"PLANTED-DB", "PLANTED-COL", "PLANTED-CELL", `"report"`} {
		if strings.Contains(s, bad) {
			t.Errorf("%s leaked: %s", bad, s)
		}
	}
	if strings.Index(s, "Prod SQL") > strings.Index(s, `"label":"Mongo"`) || !strings.Contains(s, `"title":"Memory"`) || !strings.Contains(s, `"warn":1`) || !strings.Contains(s, `"view":"health"`) {
		t.Errorf("answer %s", s)
	}
}

func TestCasesHealthEmptyIsNotHealthy(t *testing.T) {
	f := newClFake(t)
	f.answer = `{"runs":[]}`
	got, err := f.bridge().call(context.Background(), "cases_health", chArgs(`,"view":"health"`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if !strings.Contains(string(raw), `"runs":[]`) || !strings.Contains(string(raw), "not the same as healthy") {
		t.Errorf("answer %s", raw)
	}
}

func TestCasesHealthVerifyStateDropsFoldersAndNames(t *testing.T) {
	f := newClFake(t)
	f.answer = chVerifyAnswer
	got, err := f.bridge().call(context.Background(), "cases_health", chArgs(`,"view":"verify"`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if len(f.hits) != 1 || f.hits[0] != "GET /api/cases/"+csTestID+"/verify" {
		t.Errorf("hits %v", f.hits)
	}
	for _, bad := range []string{"PLANTED"} {
		if strings.Contains(s, bad) {
			t.Errorf("%s leaked: %s", bad, s)
		}
	}
	if !strings.Contains(s, `"state":"failed"`) || !strings.Contains(s, `"percent":40`) || !strings.Contains(s, "did not match") || !strings.Contains(s, `"verified":false`) {
		t.Errorf("answer %s", s)
	}
}

func TestCasesHealthLockedCaseAndScopedBridge(t *testing.T) {
	f := newClFake(t)
	f.status = 423
	if _, err := f.bridge().call(context.Background(), "cases_health", chArgs(``)); err == nil || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("a locked case: %v", err)
	}
	f2 := newClFake(t)
	b := f2.bridge()
	b.scoped = true
	if _, err := b.call(context.Background(), "cases_health", chArgs(``)); err == nil || len(f2.hits) != 0 {
		t.Errorf("a scoped bridge reached the app: %v %v", err, f2.hits)
	}
}
