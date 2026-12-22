package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/dbhealth"
)

// BL-1070: the grant script and the access check of the Connections drawer as tools.

func TestBL1070GrantScriptIsTheScreensText(t *testing.T) {
	f := newBbcFake(t)
	for args, want := range map[string]string{
		`{"kind":"sql"}`: dbhealth.SQLGrantScript(dbhealth.Era2022, "", ""),
		`{"kind":"sql","sqlVersion":"2019","login":"ro","database":"AppDb"}`: dbhealth.SQLGrantScript(dbhealth.Era2019, "ro", "AppDb"),
		`{"kind":"mongo","login":"ro","database":"Audit"}`:                   dbhealth.MongoGrantScript("ro", "Audit"),
	} {
		got := bbcCall(t, f.bridge(), "connections_get_grant_script", args)
		if got["script"] != want {
			t.Errorf("%s: script differs from the screen's:\n%v", args, got["script"])
		}
		if !strings.Contains(want, "\n") {
			t.Fatalf("%s: the expected script has no lines", args)
		}
	}
	if f.count() != 0 {
		t.Errorf("a grant script needs no request: %s", f.hitList())
	}
}

func TestBL1070GrantScriptRefusesWrongArgumentsWithoutRepeatingThem(t *testing.T) {
	f := newBbcFake(t)
	for _, args := range []string{
		`{"kind":"SECRET-WORD"}`, `{"kind":"redis"}`, `{"kind":"sql","sqlVersion":"SECRET-WORD"}`, `{"kind":"mongo","sqlVersion":"2022"}`,
		`{"kind":"sql","login":"` + strings.Repeat("a", 257) + `"}`, `{"kind":"sql","password":"SECRET-WORD"}`,
	} {
		_, err := f.bridge().call(context.Background(), "connections_get_grant_script", json.RawMessage(args))
		if Code(err) != CodeInvalidArguments || strings.Contains(err.Error(), "SECRET-WORD") {
			t.Errorf("%s: %v", args, err)
		}
	}
}

func TestBL1070AccessCheckSendsTheSavedIDOnly(t *testing.T) {
	f := newBbcFake(t)
	got := bbcCall(t, f.bridge(), "connections_check_access", `{"connection":"prod sql"}`)
	if body := f.body("POST /api/sql-connections/access"); body != `{"savedId":"sql-1"}` {
		t.Errorf("body: %s", body)
	}
	if got["verdict"] != "needs-grant" || got["ready"] != false || got["reached"] != true {
		t.Errorf("answer: %v", got)
	}
	if script, _ := got["script"].(string); script != bbcAccessScript {
		t.Errorf("the script lost its lines: %q", script)
	}
	raw, _ := json.Marshal(got)
	for _, bad := range bbcSecrets {
		if strings.Contains(string(raw), bad) {
			t.Errorf("the answer holds %q: %s", bad, raw)
		}
	}
}

func TestBL1070AccessCheckRefusals(t *testing.T) {
	f := newBbcFake(t)
	for args, code := range map[string]string{
		`{}`: CodeInvalidArguments, `{"connection":"Nothing"}`: CodeNotFound,
		`{"connection":"Prod SQL","password":"SECRET-WORD"}`: CodeInvalidArguments,
	} {
		_, err := f.bridge().call(context.Background(), "connections_check_access", json.RawMessage(args))
		if Code(err) != code || strings.Contains(err.Error(), "SECRET-WORD") {
			t.Errorf("%s: %v", args, err)
		}
	}
	if f.body("POST /api/sql-connections/access") != "" {
		t.Error("a refused call reached the check")
	}
	for status, code := range map[int]string{400: CodeInvalidArguments, 404: CodeNotFound, 429: CodeBusy, 503: CodeBackendUnavailable} {
		f := newBbcFake(t)
		f.status["/api/sql-connections/access"] = status
		_, err := f.bridge().call(context.Background(), "connections_check_access", json.RawMessage(`{"connection":"Prod SQL"}`))
		if Code(err) != code || strings.Contains(err.Error(), "PLANTED") {
			t.Errorf("status %d: %v", status, err)
		}
	}
}

func TestAccessCheckRefusedForTrustNamesTheWayOut(t *testing.T) {
	err := bbcAccessFailure(http.StatusBadRequest, []byte(`{"error":"PLANTED","code":"trust-not-this-pc"}`))
	if Code(err) != CodeInvalidArguments || !strings.Contains(err.Error(), "Trust server certificate") || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("trust refusal: %v", err)
	}
	if err := bbcAccessFailure(http.StatusBadRequest, []byte(`{"error":"PLANTED"}`)); !strings.Contains(err.Error(), "cannot be checked") || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("other refusal: %v", err)
	}
}
