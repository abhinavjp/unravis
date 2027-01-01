package server

import (
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// TestBL1175TopStatementObjects proves BL-1175 on a made-up recording: a top statement names its procedure from the newest reading that
// knows it, a hidden name stays blank with its ids, and a statement with no object has none.
func TestBL1175TopStatementObjects(t *testing.T) {
	const a, b, c = "0x1A2B3C4D5E6F7081", "0x00000000DEADBEEF", "0x00000000000000C1"
	t0 := time.Date(2026, 11, 3, 6, 0, 0, 0, time.UTC)
	o := func(hash string, id uint32, name string) bbsql.QObject {
		return bbsql.QObject{Hash: hash, DatabaseID: 5, ObjectID: id, Name: name}
	}
	in := &bbSQLRead{
		Samples: []blackbox.SQLSample{{Kind: "qhash", T: t0, QHashes: []bbsql.QHash{{Hash: a, CPUUs: 30, Execs: 1}, {Hash: b, CPUUs: 20, Execs: 1}, {Hash: c, CPUUs: 10, Execs: 1}}}},
		Report: blackbox.SQLReadReport{Objects: []blackbox.SQLSample{
			{Kind: bbsql.KindQObject, T: t0, Objects: []bbsql.QObject{o(a, 1, "GetPriceOld"), o(b, 7, "")}},
			{Kind: bbsql.KindQObject, T: t0.Add(time.Hour), Objects: []bbsql.QObject{o(a, 2, "GetPrice"), o(a, 3, "B"), o(a, 4, "C"), o(a, 5, "D"), o(a, 6, "E")}},
		}},
	}
	rows := bbSQLSummary(in).TopStatements
	if len(rows) != 3 || len(rows[0].Objects) != bbTopStatementObjects || rows[0].ObjectsMore != 1 || rows[0].Objects[0].Name != "GetPrice" {
		t.Fatalf("rows %+v", rows)
	}
	if len(rows[1].Objects) != 1 || rows[1].Objects[0] != (bbTopObject{DatabaseID: 5, ObjectID: 7}) || rows[2].Objects != nil {
		t.Errorf("hidden and absent: %+v", rows[1:])
	}
}
