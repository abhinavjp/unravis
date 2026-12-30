package blackbox

import (
	"testing"

	"api-audit-explorer/internal/bbsql"
)

func TestBL692SettingAndCapability(t *testing.T) {
	c := Default()
	if c.SQLAutoStart() {
		t.Fatal("sql.auto must be off when absent")
	}
	c.SQL = &SQLSettings{Profile: SQLProfileStandard}
	if c.SQLAutoStart() {
		t.Fatal("sql.auto must be off when absent")
	}
	if SupportsSQLAutoStart(nil) || !SupportsSQLAutoStart(RecorderCapabilities()) {
		t.Fatal("capability word")
	}
}

func TestBL692ReadersKnowWaitingGrant(t *testing.T) {
	w := DescribeSQL(SvcRunning, nil, SQLStatus{State: bbsql.StateWaitingGrant})
	if w.State != SQLWordNeedsGrant || !w.ShowGrant || safeWord(bbsql.StateWaitingGrant) != bbsql.StateWaitingGrant {
		t.Fatalf("%+v", w)
	}
	if !validSQLPublicState(bbsql.StateWaitingGrant) {
		t.Fatal("public sidecar refuses the word")
	}
}
