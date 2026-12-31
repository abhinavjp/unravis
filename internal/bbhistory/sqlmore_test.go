package bbhistory

import (
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BL-1591: the second line's figures appear in a history row only when the recording holds them.
func TestSQLValuesMoreOnlyWhenRecorded(t *testing.T) {
	without := sqlValues(&blackbox.SQLSample{Kind: "tempdb", Tempdb: &bbsql.Tempdb{}})
	if _, there := without["More"]; there {
		t.Fatalf("a reading without a second line has More: %v", without)
	}
	with := sqlValues(&blackbox.SQLSample{Kind: "trans", More: blackbox.SQLMore{Trans: &bbsql.TransMore{}}})
	more, ok := with["More"].(map[string]any)
	if !ok || len(more) != 1 || more["Trans"] == nil {
		t.Fatalf("More = %v, want only Trans", with["More"])
	}
}
