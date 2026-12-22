package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// BL-1070: what the two tools send. The access check sends the saved id and nothing else (no password, server or login), the grant script sends
// the kind, the version and the names as the query of the grant route, and a refused input reaches nothing. The saved list carries a planted
// password the real dashboard never sends, so a leak through a decode struct would show.
func TestBL1070ToolsSendOnlyTheSavedIDAndTheQuery(t *testing.T) {
	var mu sync.Mutex
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		hits = append(hits, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "GET /api/sql-connections":
			_, _ = io.WriteString(w, `[{"id":"sql-1","label":"Prod SQL","host":"sql1.corp","username":"ro","password":"`+bbcPlantedSQL+`"}]`)
		case "POST /api/sql-connections/access":
			_, _ = io.WriteString(w, `{"reached":true,"version":"16.0","verdict":"ready","ready":true,"checks":[{"id":"connect","state":"passed","label":"Reach the server and sign in","detail":"Connected."}],"writableDatabases":2,"writableNames":["Payroll","HR"]}`)
		case "GET /api/grant-scripts":
			_, _ = io.WriteString(w, `{"kind":"sql","version":"2019","script":"GRANT VIEW SERVER STATE TO [bb];","checks":{"server":{"permission":"VIEW SERVER STATE","script":"GRANT VIEW SERVER STATE TO [bb];"}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	clock := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	b := newBridge(fixed(srv.URL), srv.Client(), WithClock(func() time.Time { clock = clock.Add(time.Minute); return clock }))
	b.bb = &bbState{}

	got, err := b.Call(context.Background(), "connections_check_access", json.RawMessage(`{"connection":"prod sql"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), bbcPlantedSQL) || strings.Contains(string(raw), "Payroll") || !strings.Contains(string(raw), `"writableDatabases":2`) {
		t.Errorf("answer: %s", raw)
	}
	if _, err := b.Call(context.Background(), "connections_grant_script", json.RawMessage(`{"kind":"sql","version":"2019","login":"bb","database":"Audit Db"}`)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"kind":"oracle"}`, `{"kind":"mongo","version":"2022"}`, `{"kind":"mongo-profiler","login":"x"}`, `{"kind":"sql","version":"2017"}`, `{"kind":"sql","password":"x"}`} {
		if _, err := b.Call(context.Background(), "connections_grant_script", json.RawMessage(bad)); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{
		"GET /api/sql-connections ",
		`POST /api/sql-connections/access {"savedId":"sql-1"}`,
		"GET /api/grant-scripts?database=Audit+Db&kind=sql&login=bb&version=2019 ",
	}
	if strings.Join(hits, "\n") != strings.Join(want, "\n") {
		t.Errorf("requests:\n%s\nwant:\n%s", strings.Join(hits, "\n"), strings.Join(want, "\n"))
	}
}
