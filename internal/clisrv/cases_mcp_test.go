package clisrv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/masterkey"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// BL-951 part 2: the MCP tools cases_list and cases_show over the REAL dashboard handler and a real case store, so a change to the
// dashboard's case routes that the tools do not follow fails here (the tools' own tests run against a fake dashboard). The MCP package
// may not import the case store, which is why this test lives here.

func mcpCall(t *testing.T, b *mcp.Bridge, tool, args string) (map[string]any, error) {
	t.Helper()
	got, err := b.Call(context.Background(), tool, json.RawMessage(args))
	if err != nil {
		return nil, err
	}
	raw, merr := json.Marshal(got)
	if merr != nil {
		t.Fatal(merr)
	}
	var out map[string]any
	if uerr := json.Unmarshal(raw, &out); uerr != nil {
		t.Fatal(uerr)
	}
	return out, nil
}

func TestMCPCasesToolsOverTheRealDashboardHandler(t *testing.T) {
	store := casestore.NewMemory()
	ctx := context.Background()
	a, err := store.Create(ctx, "Payroll slowdown")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, "Second case"); err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, nil, nil))
	b := mcp.NewLocal(dash, caseToken)

	l, err := mcpCall(t, b, "cases_list", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	cs, _ := l["cases"].([]any)
	if len(cs) != 2 || l["total"] != float64(2) || l["archivedTotal"] != float64(0) {
		t.Fatalf("list: %v", l)
	}
	var row map[string]any
	for _, c := range cs {
		if m := c.(map[string]any); m["id"] == string(a.ID) {
			row = m
		}
	}
	if row == nil || row["title"] != "Payroll slowdown" || row["closed"] != nil || row["archived"] != false || row["keyLocked"] != false || row["recordId"] != "case:"+string(a.ID) {
		t.Fatalf("the case is not listed as the store has it: %v", l)
	}
	created, _ := row["created"].(string)
	if ct, perr := time.Parse(time.RFC3339Nano, created); perr != nil || !strings.HasSuffix(created, "Z") || ct.IsZero() {
		t.Errorf("created must be a UTC time: %q", created)
	}
	// the command line and the tool read the same dashboard rows
	if cli := op(t, casesHandler(dash), "cases.list", ""); !cli.OK || len(cli.Data["cases"].([]any)) != len(cs) {
		t.Errorf("the command line lists %s", cli.Raw)
	}

	s, err := mcpCall(t, b, "cases_show", `{"id":"`+string(a.ID)+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	if s["id"] != string(a.ID) || s["title"] != "Payroll slowdown" || s["recordId"] != row["recordId"] {
		t.Fatalf("show: %v", s)
	}
	for _, k := range []string{"envs", "sources", "imports", "bytes", "created", "ownKey", "history", "historyTruncated", "untrustedFolder"} {
		if _, has := s[k]; !has {
			t.Errorf("show has no %s: %v", k, s)
		}
	}
	h, _ := s["history"].([]any)
	if len(h) == 0 {
		t.Fatalf("a new case has a history line (made): %v", s)
	}
	if first := h[0].(map[string]any); first["kind"] == "" || first["recordId"] == "" || !strings.HasSuffix(first["at"].(string), "Z") {
		t.Errorf("history line: %v", first)
	}

	// an id that is a case id but is not a case, and the archived page of a store with none
	if _, err := mcpCall(t, b, "cases_show", `{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaa"}`); mcp.Code(err) != mcp.CodeNotFound {
		t.Errorf("unknown case: %v", err)
	}
	if ar, err := mcpCall(t, b, "cases_list", `{"archived":true,"offset":0}`); err != nil || len(ar["cases"].([]any)) != 0 || ar["pageSize"] != float64(50) {
		t.Errorf("archived page: %v %v", ar, err)
	}
}

// What the window hides stays hidden: a case with its own key that is locked has a placeholder title, and its show answers locked and no data;
// with the master key locked every case read answers locked. No title reaches an error.
func TestMCPCasesToolsRealLocks(t *testing.T) {
	sess := dashboard.NewMasterKeySession(t.TempDir())
	store, err := sqlite.New(sqlite.Options{
		Root: filepath.Join(t.TempDir(), "cases"), Protector: storetest.RandomProtector(), MinFreeBytes: -1,
		Protectors: sess.Lookup, NewCaseKind: sess.NewCaseKind, LegacyCheck: sess.LegacyCheck, LegacyDone: sess.LegacyDone,
		KeyParams: masterkey.Params{Time: 1, Memory: 16 << 10, Threads: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, nil, nil), dashboard.WithMasterKey(sess))
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		r.Header.Set("X-Audit-Token", caseToken)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		dash.ServeHTTP(w, r)
		return w
	}
	const pass, ck = "a long master key phrase for tests", "a case key phrase for tests ok"
	if w := do(http.MethodPost, "/api/master-key/setup", `{"passphrase":`+strconv.Quote(pass)+`,"confirm":`+strconv.Quote(pass)+`,"acknowledged":true}`); w.Code/100 != 2 {
		t.Fatalf("setup %d %s", w.Code, w.Body)
	}
	w := do(http.MethodPost, "/api/cases", `{"title":"Keyed SECRETTITLE","caseKey":`+strconv.Quote(ck)+`,"caseKeyConfirm":`+strconv.Quote(ck)+`}`)
	if w.Code != 201 {
		t.Fatalf("create %d %s", w.Code, w.Body)
	}
	id := w.Body.String()[strings.Index(w.Body.String(), `"id":"`)+6:][:26]
	b := mcp.NewLocal(dash, caseToken)
	if s, err := mcpCall(t, b, "cases_show", `{"id":"`+id+`"}`); err != nil || s["title"] != "Keyed SECRETTITLE" || s["ownKey"] != true {
		t.Errorf("an open case with its own key: %v %v", s, err)
	}
	if w := do(http.MethodPost, "/api/cases/"+id+"/key/lock", ""); w.Code/100 != 2 {
		t.Fatalf("key lock %d %s", w.Code, w.Body)
	}
	l, err := mcpCall(t, b, "cases_list", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(l)
	row := l["cases"].([]any)[0].(map[string]any)
	if strings.Contains(string(raw), "SECRETTITLE") || row["title"] != "(locked)" || row["keyLocked"] != true || row["created"] != nil {
		t.Errorf("a locked case key: %s", raw)
	}
	_, err = mcpCall(t, b, "cases_show", `{"id":"`+id+`"}`)
	if mcp.Code(err) != mcp.CodeLocked || err == nil || strings.Contains(err.Error(), "SECRETTITLE") || !strings.Contains(err.Error(), "own key") {
		t.Errorf("show of a case with a locked key: %v", err)
	}
	if w := do(http.MethodPost, "/api/master-key/lock", ""); w.Code/100 != 2 {
		t.Fatalf("master key lock %d %s", w.Code, w.Body)
	}
	for _, c := range []struct{ tool, args string }{{"cases_list", `{}`}, {"cases_show", `{"id":"` + id + `"}`}, {"cases_list", `{"archived":true}`}} {
		_, err := mcpCall(t, b, c.tool, c.args)
		if err == nil || mcp.Code(err) != mcp.CodeLocked || strings.Contains(err.Error(), "SECRETTITLE") || !strings.Contains(err.Error(), "Unravis is locked") {
			t.Errorf("%s with the master key locked: %v", c.tool, err)
		}
	}
}
