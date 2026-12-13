package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// GAP-07: cases_lanes against a fake dashboard that records the requests. The real route runs in internal/clisrv/cases_lanes_test.go.

type clFake struct {
	srv    *httptest.Server
	mu     sync.Mutex
	hits   []string
	bodies []string
	status int
	answer string
}

func newClFake(t *testing.T) *clFake {
	f := &clFake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.hits = append(f.hits, r.Method+" "+r.URL.RequestURI())
		f.bodies = append(f.bodies, string(raw))
		status, answer := f.status, f.answer
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"error":"PLANTED-ERR","reason":"case-locked"}`)
			return
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *clFake) bridge() *Bridge {
	b := newBridge(fixed(f.srv.URL), f.srv.Client())
	b.cs = &csLimit{}
	return b
}

const clAnswer = `{"caseId":"aaaaaaaaaaaaaaaaaaaaaaaaab","asOf":"2026-12-13T10:00:00Z",
"window":{"start":"2026-12-03T06:00:00Z","end":"2026-12-03T07:00:00Z","axisStart":"2026-12-03T06:00:00Z","axisEnd":"2026-12-03T07:00:00Z","bucketSeconds":60,"buckets":60},
"warnings":[],"sources":[],"sourceStates":[],
"lanes":[{"key":"iis","label":"IIS","state":"out-of-range","origin":"case","asOf":"2026-12-13T10:00:00Z","complete":true,"scanned":0,"consistency":"stored-as-of",
"sources":[{"sourceId":"cs_1","label":"u_ex.log"}],"buckets":[{"start":"2026-12-03T06:00:00Z","end":"2026-12-03T06:01:00Z","count":0,"clipped":false,"complete":true}],
"events":[{"evidenceId":"PLANTED-EVENT","text":"PLANTED-EVENT-TEXT"}],
"importedFrom":"2026-12-01T06:00:00Z","importedTo":"2026-12-01T08:00:00Z"}]}`

func TestCasesLanesRefusesBadArgumentsBeforeAnyRequest(t *testing.T) {
	f := newClFake(t)
	b := f.bridge()
	for _, a := range []string{`{}`, `{"id":"../x"}`, `{"id":"` + csTestID + `","from":"2026-12-03T06:00:00Z"}`,
		`{"id":"` + csTestID + `","from":"2026-12-03T07:00:00Z","to":"2026-12-03T06:00:00Z"}`,
		`{"id":"` + csTestID + `","from":"2026-12-03T06:00:00Z","to":"2026-12-03T06:00:10Z"}`,
		`{"id":"` + csTestID + `","from":"2026-01-01T00:00:00Z","to":"2026-12-01T00:00:00Z"}`,
		`{"id":"` + csTestID + `","sources":["a b"]}`,
		`{"id":"` + csTestID + `","sources":["1","2","3","4","5","6","7","8","9"]}`,
		`{"id":"` + csTestID + `","extra":1}`} {
		if _, err := b.call(context.Background(), "cases_lanes", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	if len(f.hits) != 0 {
		t.Fatalf("requests were made: %v", f.hits)
	}
}

func TestCasesLanesProjectsTheRouteAndLeaksNoEvents(t *testing.T) {
	f := newClFake(t)
	f.answer = clAnswer
	b := f.bridge()
	got, err := b.call(context.Background(), "cases_lanes", json.RawMessage(`{"id":"`+csTestID+`","from":"2026-12-03T06:00:00Z","to":"2026-12-03T07:00:00Z","sources":["cs_1","cs_1"]}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if strings.Contains(s, "PLANTED") {
		t.Errorf("event text got through: %s", s)
	}
	if len(f.hits) != 1 || f.hits[0] != "POST /api/cases/"+csTestID+"/tracing" {
		t.Errorf("hits %v", f.hits)
	}
	if !strings.Contains(f.bodies[0], `"sourceIds":["cs_1"]`) {
		t.Errorf("sources are listed once: %s", f.bodies[0])
	}
	if !strings.Contains(s, "1 Dec 2026") || !strings.Contains(s, `"state":"out-of-range"`) {
		t.Errorf("the out-of-range reason must say where the files are: %s", s)
	}
}

func TestCasesLanesDefaultsToTheLastHourAndSaysSo(t *testing.T) {
	f := newClFake(t)
	f.answer = clAnswer
	got, err := f.bridge().call(context.Background(), "cases_lanes", json.RawMessage(`{"id":"`+csTestID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if !strings.Contains(string(raw), `"defaulted":true`) {
		t.Errorf("%s", raw)
	}
}

func TestCasesLanesFailuresAreFixedWordsAndScopedBridgeRefuses(t *testing.T) {
	f := newClFake(t)
	f.status = 423
	_, err := f.bridge().call(context.Background(), "cases_lanes", json.RawMessage(`{"id":"`+csTestID+`"}`))
	if err == nil || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("a locked case: %v", err)
	}
	g := newClFake(t)
	b := newBridge(fixed(g.srv.URL), g.srv.Client(), WithSources([]string{"s1"}))
	b.cs = &csLimit{}
	_, err = b.call(context.Background(), "cases_lanes", json.RawMessage(`{"id":"`+csTestID+`"}`))
	var ce *CodedError
	if !errors.As(err, &ce) || ce.Wire != WirePermissionRequired {
		t.Errorf("scoped bridge: %v", err)
	}
	if len(g.hits) != 0 {
		t.Errorf("requests: %v", g.hits)
	}
}
