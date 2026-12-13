package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// GAP-11: cases_timeline against a fake dashboard that records the requests. The real routes run in internal/clisrv/cases_timeline_test.go.

const ctTracingAnswer = `{"caseId":"aaaaaaaaaaaaaaaaaaaaaaaaab","asOf":"2026-12-13T10:00:00Z",
"window":{"start":"2026-12-03T06:00:00Z","end":"2026-12-03T06:10:00Z","axisStart":"2026-12-03T06:00:00Z","axisEnd":"2026-12-03T06:10:00Z","bucketSeconds":60,"buckets":10},
"warnings":[],"sources":[],"sourceStates":[],
"lanes":[{"key":"iis","label":"IIS","state":"ok","origin":"case","asOf":"2026-12-13T10:00:00Z","complete":true,"scanned":9,"consistency":"stored-as-of",
"sources":[{"sourceId":"cs_1","label":"u_ex.log"}],
"buckets":[{"start":"2026-12-03T06:01:00Z","end":"2026-12-03T06:02:00Z","count":4,"errors":1,"clipped":false,"complete":true},
{"start":"2026-12-03T06:05:00Z","end":"2026-12-03T06:06:00Z","count":5,"clipped":false,"complete":true}],
"events":[{"evidenceId":"PLANTED-EVENT","text":"PLANTED-EVENT-TEXT"}]}]}`

const ctTimelineJSON = `{"enabled":false,"reasonCode":"needs-two-sources","reason":"The timeline needs two sources whose time zone rules are checked.",
"sources":[{"name":"iis","hosts":["h1"],"tzRules":["utc"],"validated":false,"files":1}],"rows":[
{"kind":"audit","time":"2026-12-03T06:01:00Z","end":"2026-12-03T06:01:05Z","intervalId":"i1","source":"audit","wording":"PLANTED-WORDING","label":"Symptom"}],
"unlisted":3,"truncated":false,"intervals":1,"intervalsTruncated":false}`

func ctArgs(extra string) json.RawMessage {
	return json.RawMessage(`{"id":"` + csTestID + `"` + extra + `}`)
}

func TestCasesTimelineRefusesBadArgumentsBeforeAnyRequest(t *testing.T) {
	f := newClFake(t)
	b := f.bridge()
	for _, a := range []string{`{}`, `{"id":"../x"}`, ctArgsStr(`,"view":"nope"`), ctArgsStr(`,"from":"2026-12-03T06:00:00Z"`),
		ctArgsStr(`,"zoom":{"from":3}`), ctArgsStr(`,"zoom":{"from":5,"to":5}`), ctArgsStr(`,"zoom":{"from":-1,"to":5}`),
		ctArgsStr(`,"view":"suspects","zoom":{"from":1,"to":5}`), ctArgsStr(`,"view":"timeline"`), ctArgsStr(`,"extra":1`),
		ctArgsStr(`,"sources":["a b"]`)} {
		if _, err := b.call(context.Background(), "cases_timeline", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	if len(f.hits) != 0 {
		t.Fatalf("requests were made: %v", f.hits)
	}
}

func ctArgsStr(extra string) string { return string(ctArgs(extra)) }

func TestCasesTimelineTracingBarsZoomAndNoEventText(t *testing.T) {
	f := newClFake(t)
	f.answer = ctTracingAnswer
	b := f.bridge()
	got, err := b.call(context.Background(), "cases_timeline", ctArgs(`,"from":"2026-12-03T06:00:00Z","to":"2026-12-03T06:10:00Z"`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if strings.Contains(s, "PLANTED") || len(f.hits) != 1 || f.hits[0] != "POST /api/cases/"+csTestID+"/tracing" {
		t.Errorf("hits %v, answer %s", f.hits, s)
	}
	if !strings.Contains(s, `"index":1`) || !strings.Contains(s, `"index":5`) || !strings.Contains(s, `"view":"tracing"`) {
		t.Errorf("bars %s", s)
	}
	zoomed, err := b.call(context.Background(), "cases_timeline", ctArgs(`,"from":"2026-12-03T06:00:00Z","to":"2026-12-03T06:10:00Z","zoom":{"from":2,"to":6}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(zoomed)
	if strings.Contains(string(raw), `"index":1,`) || !strings.Contains(string(raw), `"index":5`) || !strings.Contains(string(raw), `"bars":10`) {
		t.Errorf("zoomed %s", raw)
	}
	if _, err := b.call(context.Background(), "cases_timeline", ctArgs(`,"from":"2026-12-03T06:00:00Z","to":"2026-12-03T06:10:00Z","zoom":{"from":2,"to":11}`)); err == nil {
		t.Errorf("a zoom past the last bar was accepted")
	}
}

func TestCasesTimelineSuspectsReadsTheSuspectsRoute(t *testing.T) {
	f := newClFake(t)
	slot := 3
	lane := "iis"
	ans := map[string]any{"caseId": csTestID, "asOf": "2026-12-13T10:00:00Z",
		"window": map[string]any{"start": "2026-12-03T06:00:00Z", "end": "2026-12-03T06:10:00Z", "axisStart": "2026-12-03T06:00:00Z", "axisEnd": "2026-12-03T06:10:00Z", "bucketSeconds": 60, "buckets": 10},
		"suspects": []any{map[string]any{"id": "s1", "group": "g", "title": "A tier", "colour": "orange", "result": "consistent", "why": "PLANTED-WHY", "check": "look",
			"evidence": []any{map[string]any{"signal": "x", "role": "must", "value": "yes", "why": "w"}}, "momentSlot": slot, "momentLane": lane, "momentWhat": "count", "overturn": "o", "needs": "n", "order": 1}},
		"ranking": map[string]any{"pinned": []string{}, "top": []string{"s1"}, "rest": []string{}, "ruledOut": []string{}, "anyRanked": true},
		"counts":  map[string]int{"red": 0, "orange": 1, "grey": 0, "green": 0}, "catalogueTotal": 26, "anyLaneRead": true,
		"lanes":    []any{map[string]any{"key": "iis", "label": "IIS", "state": "ok", "total": 9, "why": "", "reasonCode": ""}},
		"warnings": []string{}, "truncated": false}
	raw, _ := json.Marshal(ans)
	f.answer = string(raw)
	got, err := f.bridge().call(context.Background(), "cases_timeline", ctArgs(`,"view":"suspects","from":"2026-12-03T06:00:00Z","to":"2026-12-03T06:10:00Z"`))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(got)
	s := string(out)
	if len(f.hits) != 1 || f.hits[0] != "POST /api/cases/"+csTestID+"/suspects" {
		t.Errorf("hits %v", f.hits)
	}
	for _, want := range []string{`"colour":"orange"`, `"momentAt":"2026-12-03T06:03:00Z"`, `"momentLane":"iis"`, `"orange":1`, `"anyRanked":true`, `"rank":1`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
}

func TestCasesTimelineTimelineViewSaysWhyItIsOff(t *testing.T) {
	f := newClFake(t)
	f.answer = ctTimelineJSON
	got, err := f.bridge().call(context.Background(), "cases_timeline", ctArgs(`,"view":"timeline","sources":["aud1"],"from":"2026-12-03T06:00:00Z","to":"2026-12-03T06:10:00Z"`))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(got)
	s := string(out)
	if len(f.hits) != 1 || f.hits[0] != "POST /api/cases/"+csTestID+"/timeline" || !strings.Contains(f.bodies[0], `"sourceIds":["aud1"]`) || !strings.Contains(f.bodies[0], `"kind":"all"`) {
		t.Errorf("hits %v bodies %v", f.hits, f.bodies)
	}
	if !strings.Contains(s, "time zone rules are checked") || !strings.Contains(s, `"enabled":false`) || !strings.Contains(s, `"unlisted":3`) {
		t.Errorf("%s", s)
	}
}

func TestCasesTimelineFailuresAreFixedWordsAndScopedBridgeRefuses(t *testing.T) {
	f := newClFake(t)
	f.status = 423
	_, err := f.bridge().call(context.Background(), "cases_timeline", ctArgs(`,"view":"suspects"`))
	if err == nil || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("a locked case: %v", err)
	}
	g := newClFake(t)
	b := newBridge(fixed(g.srv.URL), g.srv.Client(), WithSources([]string{"s1"}))
	b.cs = &csLimit{}
	_, err = b.call(context.Background(), "cases_timeline", ctArgs(``))
	var ce *CodedError
	if !errors.As(err, &ce) || ce.Wire != WirePermissionRequired || len(g.hits) != 0 {
		t.Errorf("scoped bridge: %v %v", err, g.hits)
	}
}
