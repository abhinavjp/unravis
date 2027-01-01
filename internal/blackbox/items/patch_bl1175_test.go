package items

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// TestBL1175RecordSaveSwitchesObjectNamesOff proves BL-1175: leaving Deep through the record window drops the names opt-in.
func TestBL1175RecordSaveSwitchesObjectNamesOff(t *testing.T) {
	cfg := blackbox.Config{SQL: &blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep, ObjectNames: true}}
	Patch{Area: AreaSQL, Profile: ""}.Apply(&cfg)
	Patch{Area: AreaSQL, Profile: blackbox.SQLProfileDeep}.Apply(&cfg)
	if cfg.SQL != nil && cfg.SQL.ObjectNames {
		t.Fatal("object names came back without being asked for")
	}
}
