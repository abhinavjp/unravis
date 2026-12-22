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

// BL-1070 review: each refusal of the access route becomes its own fixed sentence and code. A key keeper that refuses the saved login is
// not "locked", a busy keeper is busy (retry), and a build that cannot check a held login says so instead of "could not be read". Nothing the
// server wrote is repeated: every body carries a marker that must not reach the error.
func TestBL1070AccessRouteFailuresMapToTheirOwnCodes(t *testing.T) {
	const marker = "SERVER-TEXT-7731"
	cases := []struct {
		name, body string
		status     int
		code       string
		want       []string
		not        []string
	}{
		{"400 not checkable", `{"error":"` + marker + `"}`, http.StatusBadRequest, CodeInvalidArguments,
			[]string{"cannot be checked as it is saved"}, nil},
		{"403 keeper refused", `{"error":"` + marker + `","code":"keeper-refused"}`, http.StatusForbidden, CodeBackendUnavailable,
			[]string{"key keeper refused this saved login", "check it in the Unravis app"}, []string{"nlock", "locked"}},
		{"409 keeper busy", `{"error":"` + marker + `","code":"keeper-busy"}`, http.StatusConflict, CodeBusy,
			[]string{"already running", "retry"}, nil},
		{"503 this build cannot check", `{"error":"` + marker + `","code":"keeper-no-access"}`, http.StatusServiceUnavailable, CodeBackendUnavailable,
			[]string{"This Unravis build cannot check a saved login that the key keeper holds"}, []string{"could not be read", "nlock"}},
		{"503 keeper busy with reads", `{"error":"` + marker + `","code":"keeper-audit-busy"}`, http.StatusServiceUnavailable, CodeBusy,
			[]string{"busy", "retry"}, []string{"could not be read"}},
		{"503 keeper stopped", `{"error":"` + marker + `","code":"keeper-stopped"}`, http.StatusServiceUnavailable, CodeBackendUnavailable,
			[]string{"Key Keeper service is not running"}, []string{"could not be read"}},
		{"503 saved list unreadable", `{"error":"` + marker + `"}`, http.StatusServiceUnavailable, CodeBackendUnavailable,
			[]string{"could not be read"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /api/sql-connections":
					_, _ = io.WriteString(w, `[{"id":"sql-1","label":"Prod SQL","host":"sql1.corp","username":"ro"}]`)
				case "POST /api/sql-connections/access":
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(c.status)
					_, _ = io.WriteString(w, c.body)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			t.Cleanup(srv.Close)
			clock := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
			b := newBridge(fixed(srv.URL), srv.Client(), WithClock(func() time.Time { clock = clock.Add(time.Minute); return clock }))
			b.bb = &bbState{}
			_, err := b.Call(context.Background(), "connections_check_access", json.RawMessage(`{"connection":"Prod SQL"}`))
			if err == nil {
				t.Fatal("a refused check answered without an error")
			}
			if Code(err) != c.code {
				t.Errorf("code = %q, want %q (%v)", Code(err), c.code, err)
			}
			msg := err.Error()
			if strings.Contains(msg, marker) {
				t.Errorf("the server's text reached the error: %q", msg)
			}
			for _, w := range c.want {
				if !strings.Contains(msg, w) {
					t.Errorf("error %q lacks %q", msg, w)
				}
			}
			for _, n := range c.not {
				if strings.Contains(msg, n) {
					t.Errorf("error %q has %q", msg, n)
				}
			}
		})
	}
}

// BL-1070 review: the tool and the grant route count a name in the same unit, characters (the input schema's maxLength counts them too), so
// a 256-character name of two-byte letters is sent and a 257-character one is refused before any request.
func TestBL1070GrantNameCountsCharacters(t *testing.T) {
	if err := grantName("login", strings.Repeat("é", grantNameMax)); err != nil {
		t.Errorf("256 characters refused: %v", err)
	}
	err := grantName("login", strings.Repeat("é", grantNameMax+1))
	if Code(err) != CodeInvalidArguments || !strings.Contains(err.Error(), "256 characters") {
		t.Errorf("257 characters: %v", err)
	}
}
