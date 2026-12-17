package server

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/items"
)

func TestRecordViewCarriesLoadWarning(t *testing.T) {
	heavy := blackbox.Config{SQL: &blackbox.SQLSettings{Extras: []string{"qhash"}}}
	if got := withLoadWarning(bbRecordSelection{}, heavy, items.AreaSQL).LoadWarning; got != blackbox.SQLHeavyWarning {
		t.Fatalf("SQL view: %q", got)
	}
	deep := blackbox.Config{SQL: &blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep}}
	if withLoadWarning(bbRecordSelection{}, deep, items.AreaSQL).LoadWarning != "" || withLoadWarning(bbRecordSelection{}, heavy, items.AreaRedis).LoadWarning != "" {
		t.Fatal("warning outside its case")
	}
}
