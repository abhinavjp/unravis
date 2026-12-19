package server

import (
	"api-audit-explorer/internal/bbsql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeMachine makes only the machine-name rule of bbsql answer for these names (case does not matter), so the real ThisPCServer shape rules
// (ports, instances, localhost) still apply, as they do in the save path.
func fakeMachine(t *testing.T, names ...string) {
	t.Helper()
	t.Cleanup(bbsql.SetThisMachineHostForTest(func(h string) bool {
		for _, n := range names {
			if strings.EqualFold(n, h) {
				return true
			}
		}
		return false
	}))
}

const sqlThisPCPath = "/api/blackbox/this-pc/sql/this-pc"

// HOTFIX-TRUST (BL-1208): the page asks Go whether a typed SQL server is this PC, with the same rule the save path uses (sqlThisPC, bbsql.ThisPCServer),
// so a name, an alias or an own IP address that Go accepts is never judged another computer by the page.
func TestSQLThisPCAnswersWithTheSaveRule(t *testing.T) {
	fakeMachine(t, "pcname", "pcname.corp.example", "192.168.1.20", "sql-alias")
	b := newBBEnv(t, nil)
	for server, want := range map[string]bool{
		"localhost": true, ".": true, "127.0.0.1": true, "pcname,1433": true, "pcname\\SQLEXPRESS": true,
		"pcname": true, "PCNAME": true, "pcname.corp.example": true,
		"192.168.1.20": true, "sql-alias": true,
		"db01": false, "10.0.0.5": false, "": false, "   ": false,
	} {
		body, _ := json.Marshal(map[string]string{"server": server})
		res := b.post(sqlThisPCPath, string(body))
		if res.Code != http.StatusOK {
			t.Fatalf("%q = %d %s", server, res.Code, res.Body)
		}
		got := strings.TrimSpace(res.Body.String())
		if got != `{"thisPc":`+map[bool]string{true: "true", false: "false"}[want]+`}` {
			t.Errorf("%q: got %s want thisPc=%v", server, got, want)
		}
	}
}

// The answer is one flag: no names, no addresses, nothing of what was typed.
func TestSQLThisPCAnswersOnlyTheFlag(t *testing.T) {
	fakeMachine(t, "pcname")
	b := newBBEnv(t, nil)
	res := b.post(strings.TrimPrefix("POST /api/blackbox/this-pc/sql/this-pc", "POST "), `{"server":"pcname,1433"}`)
	if strings.TrimSpace(res.Body.String()) != `{"thisPc":true}` || strings.Contains(res.Body.String(), "pcname") {
		t.Fatalf("answer = %s", res.Body)
	}
}

func TestSQLThisPCRefusesJunk(t *testing.T) {
	fakeMachine(t, "pcname")
	b := newBBEnv(t, nil)
	for name, body := range map[string]string{
		"not json": `server=pcname`, "unknown field": `{"server":"pcname","extra":1}`, "too long": `{"server":"` + strings.Repeat("a", 500) + `"}`,
		"two values": `{"server":"pcname"}{"server":"x"}`,
	} {
		if res := b.post(sqlThisPCPath, body); res.Code < 400 || res.Code >= 500 {
			t.Errorf("%s: %d %s", name, res.Code, res.Body)
		}
	}
	// A junk string is only "no": it is never resolved as a name and never echoed.
	for _, s := range []string{"x; drop table a", "a b", "https://pcname", "pcname\\u0000", "\\\\\\\\pcname"} {
		res := b.post(sqlThisPCPath, `{"server":"`+s+`"}`)
		if res.Code == http.StatusOK && strings.TrimSpace(res.Body.String()) != `{"thisPc":false}` && s != "pcname\\u0000" {
			t.Errorf("%q: %d %s", s, res.Code, res.Body)
		}
	}
}

func TestSQLThisPCNeedsThePageToken(t *testing.T) {
	fakeMachine(t, "pcname")
	b := newBBEnv(t, nil)
	req := httptest.NewRequest(http.MethodPost, sqlThisPCPath, strings.NewReader(`{"server":"pcname"}`))
	req.Header.Set("Content-Type", "application/json")
	if res := b.e.serve(req); res.Code != http.StatusUnauthorized && res.Code != http.StatusForbidden {
		t.Fatalf("no token = %d", res.Code)
	}
	req = httptest.NewRequest(http.MethodPost, sqlThisPCPath, strings.NewReader(`{"server":"pcname"}`))
	req.Header.Set("X-Audit-Token", testToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://evil.example")
	if res := b.e.serve(req); res.Code != http.StatusForbidden {
		t.Fatalf("foreign origin = %d", res.Code)
	}
	req = httptest.NewRequest(http.MethodGet, sqlThisPCPath, nil)
	req.Header.Set("X-Audit-Token", testToken)
	if res := b.e.serve(req); res.Code != http.StatusMethodNotAllowed && res.Code != http.StatusNotFound {
		t.Fatalf("GET = %d", res.Code)
	}
}

// The answers are rate limited like the neighbouring probes, so the resolver cannot be driven from a page.
func TestSQLThisPCIsRateLimited(t *testing.T) {
	fakeMachine(t, "pcname")
	b := newBBEnv(t, nil)
	limited := false
	for i := 0; i < 200 && !limited; i++ {
		limited = b.post(sqlThisPCPath, `{"server":"pcname"}`).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatal("200 answers in a row were never limited")
	}
}

// Whatever the route calls this PC, Test only and Start recording accept the certificate skip for too, and whatever it calls another computer both
// refuse with the same code: the three read the one rule (HOTFIX-TRUST, BL-1208). The fake machine owns one name, one FQDN, one address and one alias.
func TestSQLThisPCRouteTestOnlyAndStartRecordingAgree(t *testing.T) {
	fakeMachine(t, "pcname", "pcname.corp.example", "192.168.1.20", "sql-alias")
	stubDrivers(t)
	stubAccess(t, readyReport())
	servers := map[string]bool{
		"pcname": true, "pcname.corp.example": true, "192.168.1.20": true, "192.168.1.20,1433": true, "sql-alias": true, "pcname:1433": true,
		"localhost": true, "db01": false, "10.0.0.5": false, "tcp:pcname,1433": false, "pcname\\SQLEXPRESS,1433": false,
	}
	for server, want := range servers {
		healthEnv(t, &fakeSavedSQL{}, func(t *testing.T, e *caseEnv, _ string) {
			b := newBBEnv(t, nil) // a fresh budget for each: both checks share the connection-test limit
			enc, _ := json.Marshal(map[string]string{"server": server})
			answer := b.post(sqlThisPCPath, string(enc))
			if got := strings.Contains(answer.Body.String(), `"thisPc":true`); got != want {
				t.Errorf("%q: route says %v, want %v", server, got, want)
			}
			body := `{"server":` + string(enc[len(`{"server":`):len(enc)-1]) + `,"auth":"sql","username":"u","password":"pw","encrypt":"mandatory","trustServerCertificate":true}`
			test := e.json(http.MethodPost, "/api/sql-connections/test", body)
			setup := b.post(sqlSetupPath, `{"mode":"login","enable":true,`+body[1:])
			for name, res := range map[string]*httptest.ResponseRecorder{"Test only": test, "Start recording": setup} {
				refused := strings.Contains(res.Body.String(), `"code":"trust-not-this-pc"`)
				if refused == want {
					t.Errorf("%q, %s: refused=%v but the route says thisPc=%v (%d %s)", server, name, refused, want, res.Code, res.Body)
				}
			}
		})
	}
}
