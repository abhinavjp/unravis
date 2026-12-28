package bbsql

import (
	"encoding/json"
	"strings"
	"testing"
)

// requests_maint_test.go pins BL-819: two aliased numbers on bb:requests, the
// count of backup/restore/DBCC requests in a group and their highest
// percent_complete. Fixtures are fake rows keyed by the statement's aliases.

func maintRow(ops, pct any) Row {
	r := requestsSampleRow("BACKUPIO", 3, 900, 0, 0, 0)
	r["maint_ops"] = ops
	r["maint_pct"] = pct
	return r
}

func TestRequestsMaintenanceDecode(t *testing.T) {
	got, err := decodeBlocker(t, maintRow(int64(2), float64(41.5)))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got[0].MaintOps != 2 || got[0].MaintMaxPct == nil || *got[0].MaintMaxPct != 41.5 {
		t.Errorf("maintenance = %d %v, want 2 and 41.5", got[0].MaintOps, got[0].MaintMaxPct)
	}
	// A just-started operation reports 0 percent: present, not absent.
	got, err = decodeBlocker(t, maintRow(int64(1), float64(0)))
	if err != nil || got[0].MaintMaxPct == nil || *got[0].MaintMaxPct != 0 {
		t.Errorf("0 percent with a running operation must stay present: %v %v", got, err)
	}
	// Operations that report no percentage keep the count and no percent.
	got, err = decodeBlocker(t, maintRow(int64(1), nil))
	if err != nil || got[0].MaintOps != 1 || got[0].MaintMaxPct != nil {
		t.Errorf("count without percent: %v %v", got, err)
	}
}

func TestRequestsMaintenanceAbsentWhenNone(t *testing.T) {
	// The statement sums to 0 and the max is NULL for a group with none.
	for name, row := range map[string]Row{
		"zero and null": maintRow(int64(0), nil),
		"old reply":     requestsSampleRow("RUNNING", 3, 900, 0, 0, 0),
		"both null":     maintRow(nil, nil),
	} {
		got, err := decodeBlocker(t, row)
		if err != nil {
			t.Fatalf("%s: decode: %v", name, err)
		}
		data, _ := json.Marshal(got[0])
		if strings.Contains(string(data), "maint") {
			t.Errorf("%s: JSON %s must carry neither maintenance field", name, data)
		}
	}
}

func TestRequestsMaintenanceRejected(t *testing.T) {
	cases := map[string]Row{
		"raw command column": func() Row { r := maintRow(int64(1), float64(5)); r["command"] = "BACKUP DATABASE"; return r }(),
		"raw percent column": func() Row { r := maintRow(int64(1), float64(5)); r["percent_complete"] = float64(5); return r }(),
		"percent over 100":   maintRow(int64(1), float64(100.5)),
		"negative percent":   maintRow(int64(1), float64(-1)),
		"negative count":     maintRow(int64(-1), nil),
		"count over tasks":   maintRow(int64(4), nil),
		"percent no count":   maintRow(int64(0), float64(10)),
	}
	for name, row := range cases {
		if got, err := decodeBlocker(t, row); err == nil {
			t.Errorf("%s: decoded %v, want a fixed error", name, got)
		}
	}
}

func TestRequestsMaintenanceStatementShape(t *testing.T) {
	text := statements["bb:requests"]
	up := strings.ToUpper(text)
	if strings.Count(up, "SELECT") != 1 || !strings.HasPrefix(strings.TrimPrefix(up, strings.ToUpper(setPrefix)), "SELECT TOP 257 ") {
		t.Error("bb:requests must stay one SELECT with TOP 257")
	}
	for _, banned := range []string{"SQL_TEXT", "MSDB"} {
		if strings.Contains(up, banned) {
			t.Errorf("bb:requests contains %s", banned)
		}
	}
	// The command column is only ever compared, never a bare output column.
	if strings.Count(text, "r.command IN (") != 4 || strings.Count(text, "r.command") != 4 {
		t.Error("r.command must appear only inside the four closed-list CASE tests")
	}
}
