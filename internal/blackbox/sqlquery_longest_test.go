package blackbox

import (
	"reflect"
	"testing"

	"api-audit-explorer/internal/bbsql"
)

// TestSQLQueryLongestFiguresValuesAndZeroHandling (BL-1172) proves the one shared function both doors (the one-shot ops reader and
// the chart series) call for a bb:qhash pair: the longest-execution fields become named numbers, qNewRecord is 1 or 0 only beside a
// non-zero qMaxElapsedUs, and a pair with none of the longest-execution fields (an old recording) gives nothing at all.
func TestSQLQueryLongestFiguresValuesAndZeroHandling(t *testing.T) {
	tests := []struct {
		name string
		q    bbsql.QHash
		want map[string]float64
	}{
		{"full row, new record", bbsql.QHash{MaxElapsedUs: 41_000_000, MaxCPUUs: 39_000_000, PlanCreated: 1765900800, NewRecord: true},
			map[string]float64{"qMaxElapsedUs": 41_000_000, "qMaxCpuUs": 39_000_000, "qPlanCreated": 1765900800, "qNewRecord": 1}},
		{"full row, no new record this interval", bbsql.QHash{MaxElapsedUs: 41_000_000, MaxCPUUs: 39_000_000, PlanCreated: 1765900800, NewRecord: false},
			map[string]float64{"qMaxElapsedUs": 41_000_000, "qMaxCpuUs": 39_000_000, "qPlanCreated": 1765900800, "qNewRecord": 0}},
		{"old recording: none of the fields set", bbsql.QHash{Hash: "0x0011223344556677", Execs: 4}, map[string]float64{}},
		{"max elapsed with no plan-created yet (cannot happen, but must not crash)", bbsql.QHash{MaxElapsedUs: 9000},
			map[string]float64{"qMaxElapsedUs": 9000, "qMaxCpuUs": 0, "qNewRecord": 0}},
		{"a real zero CPU maximum is kept when the pair has longest-execution data", bbsql.QHash{MaxElapsedUs: 700, PlanCreated: 1765900800},
			map[string]float64{"qMaxElapsedUs": 700, "qMaxCpuUs": 0, "qPlanCreated": 1765900800, "qNewRecord": 0}},
		{"cpu maximum alone, no elapsed maximum: no qNewRecord key (it is MaxElapsedUs's flag)", bbsql.QHash{MaxCPUUs: 500},
			map[string]float64{"qMaxCpuUs": 500}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SQLQueryLongestFigures(tc.q); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

// TestSQLQueryPlanFiguresAndRank (BL-1172 item 11) proves the shared plan lines and the ranking both doors use: qPlanChange is 1 on a
// flip and 0 on a pair listed only for its several plans, qPlans only from 2 up, nothing for a pair with neither, and a flip ranks
// before any multi-plan pair.
func TestSQLQueryPlanFiguresAndRank(t *testing.T) {
	tests := []struct {
		name     string
		q        bbsql.QHash
		want     map[string]float64
		wantRank float64
	}{
		{"flip with two plans", bbsql.QHash{PlanChange: true, Plans: 2}, map[string]float64{"qPlanChange": 1, "qPlans": 2}, 1e6 + 2},
		{"flip, one plan hash seen", bbsql.QHash{PlanChange: true}, map[string]float64{"qPlanChange": 1}, 1e6},
		{"several plans, no flip", bbsql.QHash{Plans: 3}, map[string]float64{"qPlanChange": 0, "qPlans": 3}, 3},
		{"neither", bbsql.QHash{Hash: "0x0011223344556677", Execs: 4}, map[string]float64{}, 0},
		{"plans of 1 is nothing", bbsql.QHash{Plans: 1}, map[string]float64{}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SQLQueryPlanFigures(tc.q); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("figures = %#v, want %#v", got, tc.want)
			}
			if got := SQLQueryPlanRank(tc.q); got != tc.wantRank {
				t.Errorf("rank = %v, want %v", got, tc.wantRank)
			}
		})
	}
	if SQLQueryPlanRank(bbsql.QHash{PlanChange: true}) <= SQLQueryPlanRank(bbsql.QHash{Plans: 200}) {
		t.Error("a flip must rank before a mere multi-plan hash")
	}
	if SQLQueryCostPairs*8+SQLQueryLongestPairs*4+SQLQueryPlanPairs*2 != 40 {
		t.Error("the three selections no longer add up to the 40-line cap")
	}
}

// TestSQLQueryCostFiguresOmitIntervalsOfAPlanChangeRow proves a plan-change row (no baseline) plots no interval figure, never a 0.
func TestSQLQueryCostFiguresOmitIntervalsOfAPlanChangeRow(t *testing.T) {
	normal := SQLQueryCostFigures(bbsql.QHash{Execs: 2, CPUUs: 3, ElapsedUs: 4, Reads: 5, ExecsCum: 12, CPUUsCum: 13, ElapsedUsCum: 14, ReadsCum: 15})
	if len(normal) != 8 || normal["qCpuUs"] != 3 || normal["qReadsCum"] != 15 {
		t.Errorf("normal row = %v, want 8 lines", normal)
	}
	flip := SQLQueryCostFigures(bbsql.QHash{PlanChange: true, ExecsCum: 12, CPUUsCum: 13, ElapsedUsCum: 14, ReadsCum: 15})
	for _, k := range []string{"qExecs", "qCpuUs", "qElapsedUs", "qReads"} {
		if _, has := flip[k]; has {
			t.Errorf("a plan-change row carries the interval line %s: %v", k, flip)
		}
	}
	if len(flip) != 4 || flip["qCpuUsCum"] != 13 {
		t.Errorf("plan-change row = %v, want the four cumulative lines", flip)
	}
}
