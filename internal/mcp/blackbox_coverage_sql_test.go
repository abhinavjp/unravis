package mcp

// BL-992: live check of the coverage tool, see docs/blackbox/LIVE-CHECK-2026-12-06.md.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
)

// RC requirement R5: the coverage answer shows the SQL rights verdict. For the recorder on this PC the verdict comes from the recorder's own
// sql-status (carried in the this-PC block of the list); for any other Blackbox only the four fields of its status page can be used.

var (
	bbCovIPLike = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
	bbCovLastOK = time.Date(2026, 12, 1, 11, 50, 0, 0, time.UTC)
)

func bbCovPCItem(raw bbPCSQLRaw) *BlackboxItem {
	pc := bbPCSQLOf(raw)
	return &BlackboxItem{ID: bbTestID, Name: "Recorder A", ThisPC: true, Facts: &BlackboxFacts{SQL: &BlackboxSQL{Enabled: true, State: "ok"}}, sqlPC: &pc}
}

func bbCovRemoteItem(q *BlackboxSQL) *BlackboxItem {
	return &BlackboxItem{ID: bbTestID, Name: "Recorder A", Facts: &BlackboxFacts{SQL: q}}
}

func TestBBCovSQLVerdictTable(t *testing.T) {
	failed := time.Date(2026, 12, 1, 9, 0, 0, 0, time.FixedZone("x", 3600))
	for _, tc := range []struct {
		name       string
		item       *BlackboxItem
		verdict    string
		source     string
		code       string
		wantFailed bool
	}{
		{"this pc too many rights", bbCovPCItem(bbPCSQLRaw{State: "turned-off", Code: "too-many-rights", FailedAt: &failed}), "too-many-rights", "recorder-sql-status", "too-many-rights", true},
		{"this pc permission", bbCovPCItem(bbPCSQLRaw{State: "needs-grant", Code: "permission", FailedAt: &failed}), "needs-grant", "recorder-sql-status", "permission", true},
		{"this pc login failed", bbCovPCItem(bbPCSQLRaw{State: "turned-off", Code: "login-failed"}), "needs-grant", "recorder-sql-status", "login-failed", false},
		{"this pc needs-grant state without code", bbCovPCItem(bbPCSQLRaw{State: "needs-grant"}), "needs-grant", "recorder-sql-status", "", false},
		{"this pc unknown code is dropped", bbCovPCItem(bbPCSQLRaw{State: "turned-off", Code: `x\y`, FailedAt: &failed}), "denied", "recorder-sql-status", "", false},
		{"this pc path as code is dropped", bbCovPCItem(bbPCSQLRaw{State: "turned-off", Code: `C:\ProgramData\Rec\sql.log`}), "denied", "recorder-sql-status", "", false},
		{"this pc other known code", bbCovPCItem(bbPCSQLRaw{State: "turned-off", Code: "tls"}), "denied", "recorder-sql-status", "tls", false},
		{"this pc ok", bbCovPCItem(bbPCSQLRaw{State: "ok"}), "ready", "recorder-sql-status", "", false},
		{"this pc not installed", bbCovPCItem(bbPCSQLRaw{State: "not-installed"}), "not-installed", "recorder-sql-status", "", false},
		{"remote denied", bbCovRemoteItem(&BlackboxSQL{Enabled: true, State: "denied", Failures: 3}), "not-reported", "status-page", "", false},
		{"remote on with lastOK", bbCovRemoteItem(&BlackboxSQL{Enabled: true, State: "on", LastOK: &bbCovLastOK}), "ready", "status-page", "", false},
		{"remote on without lastOK", bbCovRemoteItem(&BlackboxSQL{Enabled: true, State: "on"}), "not-reported", "status-page", "", false},
		{"remote no sql object", bbCovRemoteItem(nil), "not-recording", "status-page", "", false},
		{"remote sql not enabled", bbCovRemoteItem(&BlackboxSQL{Enabled: false, State: "off"}), "not-recording", "status-page", "", false},
		{"no facts at all", &BlackboxItem{ID: bbTestID}, "not-reported", "status-page", "", false},
	} {
		got := bbCoverageSQL(tc.item)
		if got.Verdict != tc.verdict || got.Source != tc.source || got.Code != tc.code || (got.FailedAt != nil) != tc.wantFailed {
			t.Errorf("%s: verdict %q source %q code %q failedAt %v", tc.name, got.Verdict, got.Source, got.Code, got.FailedAt)
		}
		if got.Say == "" || got.Say != bbSQLSay[got.Verdict] {
			t.Errorf("%s: say %q", tc.name, got.Say)
		}
		if got.FailedAt != nil && got.FailedAt.Location() != time.UTC {
			t.Errorf("%s: failedAt is not UTC: %v", tc.name, got.FailedAt)
		}
	}
}

func TestBBCovSQLSayWords(t *testing.T) {
	if s := bbSQLSay["too-many-rights"]; !strings.Contains(s, "The SQL login holds more rights than the recorder accepts, so SQL recording stopped. Remove the extra rights.") || !strings.Contains(s, "unravis-blackbox sql-status") {
		t.Errorf("too-many-rights say: %q", s)
	}
	if s := bbSQLSay["not-reported"]; !strings.Contains(s, "unravis-blackbox sql-status --json") || !strings.Contains(s, "BlackboxSqlStatus") {
		t.Errorf("not-reported say: %q", s)
	}
	for v, s := range bbSQLSay {
		for _, bad := range []string{"GRANT ", "CREATE LOGIN", "password", `\`} {
			if strings.Contains(s, bad) {
				t.Errorf("%s say holds %q", v, bad)
			}
		}
	}
	if len(bbSQLSay) != 7 {
		t.Errorf("%d verdicts", len(bbSQLSay))
	}
}

// Every code the bridge accepts is one the recorder really has, and the two codes the verdict hangs on are among them.
func TestBBCovSQLCodesAreRecorderCodes(t *testing.T) {
	for _, c := range bbSQLCodes {
		if !bbsql.ValidCode(c) {
			t.Errorf("%q is not a bbsql code", c)
		}
	}
	for _, c := range []string{bbsql.CodeTooManyRights, bbsql.CodePermission, bbsql.CodeLoginFailed} {
		if bbClosed(c, bbSQLCodes) != c {
			t.Errorf("%q is missing from the closed list", c)
		}
	}
}

// bbCovListServer answers only the list, with the this-PC block as the dashboard sends it (sqlState, sqlCode, sqlFailedAt) and the
// planted host text the answer must never carry.
func bbCovListServer(t *testing.T, pc map[string]any, items ...map[string]any) *Bridge {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/blackbox" {
			w.WriteHeader(404)
			return
		}
		list := make([]any, 0, len(items))
		for _, it := range items {
			list = append(list, it)
		}
		pc["folder"], pc["bind"], pc["sqlScript"] = `C:\ProgramData\Rec`, "0.0.0.0", "GRANT VIEW SERVER STATE TO [DOM\\svc]"
		_ = json.NewEncoder(w).Encode(map[string]any{"items": list, "thisPc": pc})
	}))
	t.Cleanup(srv.Close)
	b := newBridge(fixed(srv.URL), srv.Client())
	b.now = func() time.Time { return bbClock }
	return b
}

func bbCovSQLOf(t *testing.T, out map[string]any, i int) map[string]any {
	t.Helper()
	items := out["items"].([]any)
	if i >= len(items) {
		t.Fatalf("no item %d in %v", i, items)
	}
	sql, ok := items[i].(map[string]any)["sql"].(map[string]any)
	if !ok {
		t.Fatalf("item %d has no sql object: %v", i, items[i])
	}
	return sql
}

func TestBL992CoverageSQLThroughTheBridge(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pc      map[string]any
		verdict string
		code    any
		failed  any
	}{
		{"too many rights", map[string]any{"sqlInstalled": true, "sqlState": "turned-off", "sqlCode": "too-many-rights", "sqlFailedAt": "2026-12-01T10:00:00+01:00"}, "too-many-rights", "too-many-rights", "2026-12-01T09:00:00Z"},
		{"permission", map[string]any{"sqlInstalled": true, "sqlState": "needs-grant", "sqlCode": "permission"}, "needs-grant", "permission", nil},
		{"unknown code", map[string]any{"sqlInstalled": true, "sqlState": "turned-off", "sqlCode": `DOM\svc`, "sqlFailedAt": "2026-12-01T10:00:00Z"}, "denied", nil, nil},
		{"ok", map[string]any{"sqlInstalled": true, "sqlState": "ok"}, "ready", nil, nil},
	} {
		b := bbCovListServer(t, tc.pc, (&bbFake{}).item0())
		out := bbCallMap(t, b, "blackbox_get_coverage", json.RawMessage(`{}`))
		sql := bbCovSQLOf(t, out, 0)
		if sql["verdict"] != tc.verdict || sql["source"] != "recorder-sql-status" || sql["code"] != tc.code || sql["failedAt"] != tc.failed || sql["say"] == "" {
			t.Errorf("%s: %v", tc.name, sql)
		}
		raw, _ := json.Marshal(out)
		bbCovNoLeak(t, tc.name, string(raw))
	}
}

func TestBBCovSQLRemoteItemsThroughTheBridge(t *testing.T) {
	mk := func(id, name string, thisPC bool, q any) map[string]any {
		it := (&bbFake{}).item0()
		it["id"], it["name"], it["thisPc"] = id, name, thisPC
		if q == nil {
			delete(it["facts"].(map[string]any), "sql")
		} else {
			it["facts"].(map[string]any)["sql"] = q
		}
		return it
	}
	b := bbCovListServer(t, map[string]any{},
		mk("bb-aaaaaaaaaaaaaaaaaaaaaaaa", "DENIED", false, map[string]any{"enabled": true, "state": "denied", "failures": 4}),
		mk("bb-bbbbbbbbbbbbbbbbbbbbbbbb", "READY", false, map[string]any{"enabled": true, "state": "on", "lastOK": "2026-12-01T11:55:00Z"}),
		mk("bb-cccccccccccccccccccccccc", "NOSQL", false, nil))
	out := bbCallMap(t, b, "blackbox_get_coverage", json.RawMessage(`{}`))
	for i, want := range []string{"not-reported", "ready", "not-recording"} {
		sql := bbCovSQLOf(t, out, i)
		if sql["verdict"] != want || sql["source"] != "status-page" || sql["code"] != nil || sql["failedAt"] != nil {
			t.Errorf("item %d: %v", i, sql)
		}
	}
	if say := bbCovSQLOf(t, out, 0)["say"].(string); !strings.Contains(say, "unravis-blackbox sql-status --json") || !strings.Contains(say, "BlackboxSqlStatus") {
		t.Errorf("not-reported say: %q", say)
	}
	raw, _ := json.Marshal(out)
	bbCovNoLeak(t, "remote", string(raw))
}

// bbCovNoLeak checks that no password word, backslash or IP-looking text is in an answer.
func bbCovNoLeak(t *testing.T, name, raw string) {
	t.Helper()
	// \u005c is how encoding/json writes a backslash in a string; the answer must have neither form.
	if strings.Contains(strings.ToLower(raw), "password") || strings.Contains(raw, `\\`) || strings.Contains(raw, `\u005c`) || bbCovIPLike.MatchString(raw) {
		t.Errorf("%s: the answer holds a password word, a backslash or an address: %s", name, raw)
	}
	for _, bad := range append([]string{"DOM", "GRANT", "ProgramData"}, bbPlanted...) {
		if strings.Contains(raw, bad) {
			t.Errorf("%s: the answer holds %q", name, bad)
		}
	}
}

func TestBBCoverageDetailSQLStateAndCodeModeFields(t *testing.T) {
	// Code Mode reaches coverage via mcp.BindingTools() + mcp.Bridge.blackboxCoverage:
	// verify the output schema for blackbox_get_coverage exposes the new fields on dataTypes[].
	found := false
	for _, tool := range BindingTools() {
		if tool.Name != "blackbox_get_coverage" {
			continue
		}
		found = true
		raw, err := json.Marshal(tool.Output)
		if err != nil {
			t.Fatal(err)
		}
		schemaText := string(raw)
		for _, field := range []string{"readable", "state", "stateReason", "say", "serviceState", "profile"} {
			if !strings.Contains(schemaText, `"`+field+`"`) {
				t.Errorf("Code Mode schema for blackbox_get_coverage missing %q", field)
			}
		}
	}
	if !found {
		t.Fatal("blackbox_get_coverage is not a Code Mode binding")
	}

	// Verify detail mode populates the shared state fields on the sql dataTypes entry.
	f := newBBFake(t)
	f.facts = map[string]any{
		"samples":     10,
		"firstSample": "2026-12-01T10:00:00Z",
		"lastSample":  "2026-12-01T11:59:30Z",
		"sql":         map[string]any{"enabled": true, "state": "on", "lastOK": "2026-12-01T11:59:30Z"},
	}
	base := bbSeriesAt(f, []time.Duration{time.Hour}, []time.Duration{30 * time.Second})
	f.seriesFn = func(req map[string]any) map[string]any {
		s := base(req)
		s["lines"] = append(s["lines"].([]any), map[string]any{
			"key": "sqlDmv.health.deadlocks", "group": "sqlDmv", "label": "Deadlocks", "unit": "n",
			"points": [][]float64{{bbMs(bbClock.Add(-30 * time.Second)), 1, 0, 1}},
		})
		return s
	}
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
	sqlRow := bbCoverageTypeByName(t, out, BlackboxTypeSQL)
	if sqlRow["recorded"] != true || sqlRow["readable"] != true || sqlRow["state"] != "observed" || sqlRow["profile"] != "unknown" {
		t.Errorf("unexpected sql row with sqlDmv: %v", sqlRow)
	}
}

// The service word of the shared state follows the verdict of the same Blackbox: every verdict gets one serviceState, and fresh rows are
// observed whatever the verdict says.
func TestBBApplySQLStateMapsEveryVerdictToOneServiceState(t *testing.T) {
	last := bbClock.Add(-30 * time.Second)
	for verdict, want := range map[string]string{
		bbSQLReady: "working", bbSQLNotInstalled: "not_installed", bbSQLNeedsGrant: "needs_grant", bbSQLTooManyRights: "needs_grant",
		bbSQLNotRecording: "unknown", bbSQLNotReported: "unknown",
	} {
		ct := BlackboxCoverageType{Type: bbTypeSQL, Recorded: true, Last: &last}
		got := bbApplySQLState(bbClock, ct, nil, &BlackboxCoverageSQL{Verdict: verdict}, false, false, 0, false, false, "", false)
		if got.ServiceState != want || got.State == "observed" || got.Readable {
			t.Errorf("verdict %s: serviceState %q state %q readable %v, want %s and no observed without rows", verdict, got.ServiceState, got.State, got.Readable, want)
		}
		rows := bbApplySQLState(bbClock, ct, nil, &BlackboxCoverageSQL{Verdict: verdict}, true, false, 5, false, false, "", false)
		// Fresh rows in a live window are observed when the service is working or cannot say; a refused login or a missing service is the
		// answer otherwise, not rows that may be old.
		wantState := "observed"
		switch want {
		case "not_installed":
			wantState = "service_unavailable"
		case "needs_grant":
			wantState = "insufficient_permissions"
		}
		if rows.ServiceState != want || rows.State != wantState || !rows.Readable {
			t.Errorf("verdict %s with fresh rows: serviceState %q state %q readable %v, want state %s", verdict, rows.ServiceState, rows.State, rows.Readable, wantState)
		}
	}
}

// BL-1177: every kind is listed whatever the SQL service does. The settings of another server cannot be seen, so there no kind is "disabled";
// for the recorder on this PC they can, and the setting is named.
func TestBBSQLKindsListEveryKindWhateverTheServiceDoes(t *testing.T) {
	counted, older := &bbSeriesIn{}, &bbSeriesIn{}
	if err := json.Unmarshal([]byte(`{"sql":{"samples":0}}`), counted); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"sql":{"samples":7}}`), older); err != nil {
		t.Fatal(err)
	}
	total := len(coverage.SQLKindStates(coverage.SQLKindInput{}))
	for _, c := range []struct {
		verdict BlackboxCoverageSQL
		long    *bbSeriesIn
		want    string
	}{
		{BlackboxCoverageSQL{Verdict: bbSQLNotInstalled}, counted, "service_unavailable"},
		{BlackboxCoverageSQL{Verdict: bbSQLNotReported}, counted, "service_unavailable"},
		{BlackboxCoverageSQL{Verdict: bbSQLNotRecording, State: "off"}, counted, "disabled"},
		{BlackboxCoverageSQL{Verdict: bbSQLNeedsGrant, Code: "permission"}, counted, "insufficient_permissions"},
		{BlackboxCoverageSQL{Verdict: bbSQLReady}, counted, "no_data"},
		{BlackboxCoverageSQL{Verdict: bbSQLReady}, older, "stale_or_failed"},
	} {
		ct := bbApplySQLState(bbClock, BlackboxCoverageType{Type: bbTypeSQL}, nil, &c.verdict, false, false, 0, false, false, "", false)
		kinds := bbSQLKinds(&ct, nil, c.long, false, false)
		if len(kinds) != total {
			t.Fatalf("%s: %d kinds, want all %d", c.verdict.Verdict, len(kinds), total)
		}
		for _, k := range kinds {
			if k.State != c.want || k.Setting != ct.Setting || k.Missing != ct.Missing || strings.HasPrefix(k.Setting, "sql.") {
				t.Errorf("%s: %+v, want %s", c.verdict.Verdict, k, c.want)
			}
		}
	}
	ct := BlackboxCoverageType{Type: bbTypeSQL, ServiceState: coverage.ServiceWorking}
	std := coverage.StandardSQLKinds()
	for _, k := range bbSQLKinds(&ct, &BlackboxItem{pcConfig: &blackbox.Config{}}, counted, false, false) {
		if off := !slices.Contains(std, k.Kind); off != (k.State == "disabled" && k.Setting != "") {
			t.Errorf("settings seen: %+v", k)
		}
	}
}

// BL-1170: the app said the SQL sample files are locked to it: insufficient_permissions, never "the recorder is on, no record".
func TestBL1170MCPLockedSQLSamplesSayInsufficientPermissions(t *testing.T) {
	ct := BlackboxCoverageType{Type: bbTypeSQL}
	got := bbApplySQLState(bbClock, ct, nil, &BlackboxCoverageSQL{Verdict: bbSQLReady}, false, false, 0, false, false, "", true)
	kinds := bbSQLKinds(&got, nil, &bbSeriesIn{}, false, true)
	if got.State != "insufficient_permissions" || got.Missing == "" || len(kinds) == 0 || kinds[0].State != "insufficient_permissions" {
		t.Errorf("state %q kinds %v", got.State, kinds)
	}
	var in bbSeriesIn
	if err := json.Unmarshal([]byte(`{"sql":{"locked":true}}`), &in); err != nil || !bbSQLLocked(&in, nil) {
		t.Errorf("series lock flag not read: %v", err)
	}
}
