package blackbox

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

func queryStorePayload() bbsql.QueryStore {
	state, reason, used, limit := uint8(1), int64(65536), int64(1000), int64(1000)
	return bbsql.QueryStore{DatabaseID: 7, Outcome: bbsql.QueryStoreRead, State: &state, ReadOnlyReason: &reason, UsedMB: &used, MaxMB: &limit,
		Plans: []bbsql.QueryStorePlan{{QHash: "0x00AB00CD00EF0011", PlanID: 42, Forced: 1, ForceFail: 8712, PlanCount: 3, Execs: 9, AvgUs: 1500,
			MaxUs: 9000, CPUAvgUs: 700, CPUMaxUs: 800, LastExec: 1766484000}}}
}

func TestQueryStoreFigures(t *testing.T) {
	q := queryStorePayload()
	got := map[string]float64{}
	for _, f := range SQLExtraFigures(&SQLSample{Kind: "querystore", T: time.Unix(1766484060, 0), QueryStore: &q}) {
		got[f.Key] = f.Val
		if label := SQLLineLabel(f.Key); label == "" || !strings.Contains(label, "(database 7") {
			t.Errorf("%s has the label %q", f.Key, label)
		}
	}
	p := "queryStore.db7_p42_0x00AB00CD00EF0011."
	want := map[string]float64{p + "maxMs": 9, p + "avgMs": 1.5, p + "cpuMaxMs": 0.8, p + "cpuAvgMs": 0.7, p + "executions": 9, p + "plansOfQuery": 3,
		p + "forced": 2, p + "lastRunAgeSec": 60, "queryStore.db7.read": 1, "queryStore.db7.readOnly": 1}
	if len(got) != len(want) {
		t.Errorf("figures = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if l := SQLLineLabel("sqlDmv." + p + "maxMs"); !strings.HasSuffix(l, "(database 7, plan 42, query 0x00AB00CD00EF0011)") {
		t.Errorf("label = %q", l)
	}
	// A database that could not be read says why, in one line with its own words.
	for _, outcome := range []string{bbsql.QueryStoreTooMany, bbsql.QueryStoreNoPermission, bbsql.QueryStoreCannotOpen, bbsql.QueryStoreNotSupported,
		bbsql.QueryStoreTimeout, bbsql.QueryStoreFailed, bbsql.QueryStoreOff, bbsql.QueryStoreError} {
		f := SQLExtraFigures(&SQLSample{Kind: "querystore", QueryStore: &bbsql.QueryStore{DatabaseID: 8, Outcome: outcome}})
		if len(f) != 1 || f[0].Val != 1 || SQLLineLabel(f[0].Key) == "" {
			t.Errorf("%s: figures %+v", outcome, f)
		}
	}
}

func TestDecodeSQLLineQueryStoreIsStrict(t *testing.T) {
	good := writerLine(t, "querystore", queryStorePayload(), false)
	if _, res := decodeSQLLine([]byte(good)); res != sqlLineOK {
		t.Fatalf("a good line: %v", res)
	}
	for name, change := range map[string][2]string{
		"database name":     {`"databaseId":7`, `"databaseId":7,"name":"Payroll"`},
		"system database":   {`"databaseId":7`, `"databaseId":1`},
		"plan field gone":   {`"qsPlanId":42,`, ``},
		"text in a plan":    {`"qsPlanId":42`, `"qsPlanId":42,"qText":"SELECT 1"`},
		"text as a hash":    {`0x00AB00CD00EF0011`, `SELECT 1`},
		"free outcome":      {`"qsOutcome":"read"`, `"qsOutcome":"Payroll"`},
		"null plan figure":  {`"qsMaxUs":9000`, `"qsMaxUs":null`},
		"negative duration": {`"qsMaxUs":9000`, `"qsMaxUs":-1`},
	} {
		bad := strings.Replace(good, change[0], change[1], 1)
		if bad == good {
			t.Fatalf("%s: nothing changed", name)
		}
		if _, res := decodeSQLLine([]byte(bad)); res != sqlLineBad {
			t.Errorf("%s: %v, want damaged", name, res)
		}
	}
}

func TestConfigSQLQueryStore(t *testing.T) {
	base := testConfig(t)
	base.SQL = nil
	on, err := ChangeOp{Verb: OpSQLQueryStore, QueryStore: "on"}.Apply(base)
	if err != nil || !on.SQLQueryStore() || base.SQLQueryStore() || on.SQLProfileName() != SQLProfileStandard || len(on.SQLEffectiveExtras()) != 0 {
		t.Fatalf("on: %+v %v", on.SQL, err)
	}
	if got := on.SQLRecordedOptionalKinds(); len(got) != 1 || got[0] != "querystore" {
		t.Errorf("recorded kinds = %v", got)
	}
	b, err := on.Marshal()
	if err != nil || !strings.Contains(string(b), `"queryStore": true`) {
		t.Fatalf("settings file: %s %v", b, err)
	}
	if back, err := ParseConfig(b); err != nil || !back.SQLQueryStore() {
		t.Errorf("read back: %+v %v", back.SQL, err)
	}
	// Changing another SQL setting keeps it, a rollback brings the snapshot's value back, and off leaves no empty block.
	deep, err := ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileDeep}.Apply(on)
	if err != nil || !deep.SQLQueryStore() {
		t.Errorf("profile change lost it: %+v %v", deep.SQL, err)
	}
	if rolled, err := tunables(on, base); err != nil || rolled.SQL != nil {
		t.Errorf("rollback to off: %+v %v", rolled.SQL, err)
	}
	if rolled, err := tunables(base, on); err != nil || !rolled.SQLQueryStore() {
		t.Errorf("rollback to on: %+v %v", rolled.SQL, err)
	}
	off, err := ChangeOp{Verb: OpSQLQueryStore, QueryStore: "off"}.Apply(on)
	if err != nil || off.SQL != nil {
		t.Errorf("off: %+v %v", off.SQL, err)
	}
	if _, err := (ChangeOp{Verb: OpSQLQueryStore, QueryStore: "yes"}).Apply(base); err == nil {
		t.Error("only on and off are values")
	}
}
