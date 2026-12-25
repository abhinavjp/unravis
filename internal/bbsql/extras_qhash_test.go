package bbsql

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// extras_qhash_test.go covers bb:qhash. Rows are keyed by the SQL column names
// the statement selects (qhash, q_execs, ...), never by the JSON keys: a fixture
// using JSON keys is an unknown column. It reuses the xs* helpers from
// extras_samplers_test.go. Nothing here connects to anything; every row is fake.

// xqH is a valid query hash built from a small number.
func xqH(n int) string { return fmt.Sprintf("0x%016X", n) }

type xqEntry struct {
	hash                      string
	execs, cpu, elapsed, read uint64
}

// xqRows leaves the BL-1172 longest-execution columns at a fixed 0: every delta scenario below is about the four original
// counters, and a 0 maximum/plan-creation time on every row of every cycle keeps qMaxElapsedUs, qMaxCpuUs, qPlanCreated and
// qNewRecord at their zero value throughout (0 is never higher than 0, and 0 always equals 0), so none of the existing
// assertions below need to change. TestXQNewRecordScenarios exercises the three columns directly with xqMaxRow.
func xqRows(entries ...xqEntry) []Row {
	rows := make([]Row, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, Row{
			"qhash":            e.hash,
			"q_execs":          int64(e.execs),   //nolint:gosec // test values are small
			"q_cpu_us":         int64(e.cpu),     //nolint:gosec // test values are small
			"q_elapsed_us":     int64(e.elapsed), //nolint:gosec // test values are small
			"q_reads":          int64(e.read),    //nolint:gosec // test values are small
			"q_max_elapsed_us": int64(0),
			"q_max_cpu_us":     int64(0),
			"q_plan_created":   int64(0),
		})
	}
	return rows
}

// xqMaxRow is xqRows for one row, with the BL-1172 longest-execution columns given explicitly.
func xqMaxRow(hash string, execs, cpu, elapsed, read, maxElapsed, maxCPU uint64, planCreated int64) Row {
	return Row{
		"qhash":            hash,
		"q_execs":          int64(execs),      //nolint:gosec // test values are small
		"q_cpu_us":         int64(cpu),        //nolint:gosec // test values are small
		"q_elapsed_us":     int64(elapsed),    //nolint:gosec // test values are small
		"q_reads":          int64(read),       //nolint:gosec // test values are small
		"q_max_elapsed_us": int64(maxElapsed), //nolint:gosec // test values are small
		"q_max_cpu_us":     int64(maxCPU),     //nolint:gosec // test values are small
		"q_plan_created":   planCreated,
	}
}

// xqD is the delta part of a QHash; the tables compare deltas only.
type xqD struct {
	Hash                       string
	Execs, CPU, Elapsed, Reads uint64
}

func xqOut(t *testing.T, payload any) []xqD {
	t.Helper()
	if payload == nil {
		return nil
	}
	got, ok := payload.([]QHash)
	if !ok {
		t.Fatalf("qhash payload = %T %#v, want []QHash", payload, payload)
	}
	out := make([]xqD, len(got))
	for i, q := range got {
		out[i] = xqD{q.Hash, q.Execs, q.CPUUs, q.ElapsedUs, q.Reads}
	}
	return out
}

type xqCycle struct {
	epoch uint64
	rows  []Row
	want  []xqD
}

func xqNamed(prefix, n int, v uint64) []Row {
	entries := make([]xqEntry, 0, n)
	for i := 0; i < n; i++ {
		entries = append(entries, xqEntry{xqH(prefix + i), v, v, v, v})
	}
	return xqRows(entries...)
}

// ---------------------------------------------------------------- 1. registration

func TestXQRegistered(t *testing.T) {
	has := func(list []string, kind string) bool {
		for _, k := range list {
			if k == kind {
				return true
			}
		}
		return false
	}
	if !has(ExtrasForProfile(ProfileDeep), "qhash") {
		t.Errorf("ExtrasForProfile(deep) = %v, missing qhash", ExtrasForProfile(ProfileDeep))
	}
	if has(ExtrasForProfile(ProfileEverything), "qhash") {
		t.Errorf("ExtrasForProfile(everything) = %v, must not include qhash", ExtrasForProfile(ProfileEverything))
	}
	if has(ExtrasForProfile(ProfileStandard), "qhash") {
		t.Errorf("standard profile includes qhash")
	}
	for _, s := range Samplers() {
		if s.Kind() == "qhash" || s.ID() == "bb:qhash" {
			t.Error("qhash is in the Standard Samplers() list")
		}
	}
	built := Extras([]string{"qhash"})
	if len(built) != 1 {
		t.Fatalf("Extras([qhash]) built %d samplers, want 1", len(built))
	}
	if built[0].ID() != "bb:qhash" {
		t.Errorf("ID = %q, want bb:qhash", built[0].ID())
	}
	if built[0].Interval() != ExtraEvery5m {
		t.Errorf("Interval = %v, want %v", built[0].Interval(), ExtraEvery5m)
	}
	if _, ok := built[0].(ObservingSampler); !ok {
		t.Error("qhash must implement ObservingSampler")
	}
}

// ---------------------------------------------------------------- 2. deltas

func TestXQDeltaScenarios(t *testing.T) {
	a, b := xqH(1), xqH(2)
	tests := []struct {
		name   string
		cycles []xqCycle
	}{
		{"first cycle is baseline only, second emits all four deltas", []xqCycle{
			{1, xqRows(xqEntry{a, 10, 1000, 2000, 300}), nil},
			{1, xqRows(xqEntry{a, 15, 1700, 2900, 340}), []xqD{{a, 5, 700, 900, 40}}},
		}},
		{"an idle hash (all four deltas zero) is dropped", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 1, 1, 1}, xqEntry{b, 1, 1, 1, 1}), nil},
			{1, xqRows(xqEntry{a, 1, 1, 1, 1}, xqEntry{b, 2, 1, 1, 1}), []xqD{{b, 1, 0, 0, 0}}},
			{1, xqRows(xqEntry{a, 1, 1, 1, 1}, xqEntry{b, 2, 1, 1, 1}), nil},
		}},
		{"a hash with no baseline is skipped, then reported", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 10, 10, 10}), nil},
			{1, xqRows(xqEntry{a, 2, 20, 20, 20}, xqEntry{b, 900, 9000, 9000, 9000}), []xqD{{a, 1, 10, 10, 10}}},
			{1, xqRows(xqEntry{a, 3, 30, 30, 30}, xqEntry{b, 901, 9005, 9006, 9007}), []xqD{
				{a, 1, 10, 10, 10}, {b, 1, 5, 6, 7}}},
		}},
		{"execs going backwards is skipped and re-baselined", []xqCycle{
			{1, xqRows(xqEntry{a, 100, 10, 10, 10}), nil},
			{1, xqRows(xqEntry{a, 5, 20, 20, 20}), nil},
			{1, xqRows(xqEntry{a, 7, 30, 30, 30}), []xqD{{a, 2, 10, 10, 10}}},
		}},
		{"cpu going backwards is skipped and re-baselined", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 100, 10, 10}), nil},
			{1, xqRows(xqEntry{a, 2, 50, 20, 20}), nil},
			{1, xqRows(xqEntry{a, 3, 80, 30, 30}), []xqD{{a, 1, 30, 10, 10}}},
		}},
		{"elapsed going backwards is skipped and re-baselined", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 10, 100, 10}), nil},
			{1, xqRows(xqEntry{a, 2, 20, 50, 20}), nil},
			{1, xqRows(xqEntry{a, 3, 30, 60, 30}), []xqD{{a, 1, 10, 10, 10}}},
		}},
		{"reads going backwards is skipped and re-baselined", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 10, 10, 100}), nil},
			{1, xqRows(xqEntry{a, 2, 20, 20, 50}), nil},
			{1, xqRows(xqEntry{a, 3, 30, 30, 70}), []xqD{{a, 1, 10, 10, 20}}},
		}},
		{"a reset in one hash does not hide a healthy one", []xqCycle{
			{1, xqRows(xqEntry{a, 100, 100, 100, 100}, xqEntry{b, 1, 1, 1, 1}), nil},
			{1, xqRows(xqEntry{a, 1, 1, 1, 1}, xqEntry{b, 2, 3, 4, 5}), []xqD{{b, 1, 2, 3, 4}}},
		}},
		{"a hash that left the reply loses its baseline", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 10, 10, 10}, xqEntry{b, 1, 1, 1, 1}), nil},
			{1, xqRows(xqEntry{b, 2, 2, 2, 2}), []xqD{{b, 1, 1, 1, 1}}},
			{1, xqRows(xqEntry{a, 2, 20, 20, 20}), nil},
			{1, xqRows(xqEntry{a, 3, 25, 25, 25}), []xqD{{a, 1, 5, 5, 5}}},
		}},
		{"an epoch change re-baselines and emits nothing", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 10, 10, 10}), nil},
			{2, xqRows(xqEntry{a, 99, 999, 999, 999}), nil},
			{2, xqRows(xqEntry{a, 100, 1009, 1009, 1009}), []xqD{{a, 1, 10, 10, 10}}},
		}},
		{"an empty reply clears baselines", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 10, 10, 10}), nil},
			{1, xqRows(xqEntry{a, 2, 20, 20, 20}), []xqD{{a, 1, 10, 10, 10}}},
			{1, nil, nil},
			{1, xqRows(xqEntry{a, 500, 5000, 5000, 5000}), nil},
			{1, xqRows(xqEntry{a, 501, 5010, 5010, 5010}), []xqD{{a, 1, 10, 10, 10}}},
		}},
		{"a zero-length (non-nil) empty reply clears baselines too", []xqCycle{
			{1, xqRows(xqEntry{a, 1, 10, 10, 10}), nil},
			{1, []Row{}, nil},
			{1, xqRows(xqEntry{a, 20, 200, 200, 200}), nil},
			{1, xqRows(xqEntry{a, 21, 210, 210, 210}), []xqD{{a, 1, 10, 10, 10}}},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &qhashSampler{}
			for i, c := range tc.cycles {
				payload, truncated, err := xsStep(s, c.epoch, c.rows)
				if err != nil || truncated {
					t.Fatalf("cycle %d: truncated=%v err=%v", i, truncated, err)
				}
				got := xqOut(t, payload)
				if len(got) != len(c.want) || (len(got) > 0 && !reflect.DeepEqual(got, c.want)) {
					t.Fatalf("cycle %d: got %#v, want %#v", i, got, c.want)
				}
				if len(c.want) == 0 && payload != nil {
					t.Fatalf("cycle %d: payload = %#v, want untyped nil when nothing is emitted", i, payload)
				}
			}
		})
	}
}

// ---------------------------------------------------------------- 3. ordering

func TestXQOutputSortedByCPUDescendingStable(t *testing.T) {
	h := []string{xqH(1), xqH(2), xqH(3), xqH(4), xqH(5)}
	s := &qhashSampler{}
	if _, _, err := xsStep(s, 1, xqRows(
		xqEntry{h[0], 0, 0, 0, 0}, xqEntry{h[1], 0, 0, 0, 0}, xqEntry{h[2], 0, 0, 0, 0},
		xqEntry{h[3], 0, 0, 0, 0}, xqEntry{h[4], 0, 0, 0, 0})); err != nil {
		t.Fatal(err)
	}
	// CPU deltas: h0=10, h1=500, h2=10, h3=70, h4=10. The ties (h0, h2, h4) must
	// keep their input order.
	payload, _, err := xsStep(s, 1, xqRows(
		xqEntry{h[0], 1, 10, 1, 1}, xqEntry{h[1], 1, 500, 1, 1}, xqEntry{h[2], 1, 10, 1, 1},
		xqEntry{h[3], 1, 70, 1, 1}, xqEntry{h[4], 1, 10, 1, 1}))
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, q := range xqOut(t, payload) {
		order = append(order, q.Hash)
	}
	want := []string{h[1], h[3], h[0], h[2], h[4]}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want %v (CPU desc, stable for ties)", order, want)
	}
}

// BL-816: a hash with a small total but a big change this interval outranks an
// old heavy hash whose change is small; the report carries both.
func TestXQNewlyHotRanksFirstAndCarriesCumulative(t *testing.T) {
	oldH, newH := xqH(1), xqH(2)
	s := &qhashSampler{}
	if _, _, err := xsStep(s, 1, xqRows(xqEntry{oldH, 1000, 9_000_000, 9_000_000, 9_000_000}, xqEntry{newH, 1, 10, 10, 10})); err != nil {
		t.Fatal(err)
	}
	payload, _, err := xsStep(s, 1, xqRows(xqEntry{oldH, 1001, 9_000_100, 9_000_100, 9_000_100}, xqEntry{newH, 500, 800_010, 800_010, 800_010}))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := payload.([]QHash)
	want := []QHash{
		{Hash: newH, Execs: 499, CPUUs: 800_000, ElapsedUs: 800_000, Reads: 800_000, ExecsCum: 500, CPUUsCum: 800_010, ElapsedUsCum: 800_010, ReadsCum: 800_010},
		{Hash: oldH, Execs: 1, CPUUs: 100, ElapsedUs: 100, Reads: 100, ExecsCum: 1001, CPUUsCum: 9_000_100, ElapsedUsCum: 9_000_100, ReadsCum: 9_000_100},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// ---------------------------------------------------------------- 4. cap

func TestXQCapKeepsCapAndTruncates(t *testing.T) {
	s := &qhashSampler{}
	payload, truncated, err := xsStep(s, 1, xqNamed(0, CapQHash+1, 1))
	if err != nil || payload != nil || !truncated {
		t.Fatalf("first cycle: payload=%v truncated=%v err=%v, want nil,true,nil", payload, truncated, err)
	}
	if len(s.prev) != CapQHash {
		t.Fatalf("len(prev) = %d, want %d", len(s.prev), CapQHash)
	}
	if _, ok := s.prev[qhashPair{query: xqH(CapQHash)}]; ok {
		t.Error("the row beyond the cap was baselined")
	}
	payload, truncated, err = xsStep(s, 1, xqNamed(0, CapQHash+1, 3))
	if err != nil || !truncated {
		t.Fatalf("second cycle: truncated=%v err=%v, want true,nil", truncated, err)
	}
	if got := xqOut(t, payload); len(got) != CapQHash {
		t.Fatalf("emitted %d rows, want %d", len(got), CapQHash)
	}
}

func TestXQBaselineStaysBoundedUnderChurn(t *testing.T) {
	s := &qhashSampler{}
	for cycle := 0; cycle < 50; cycle++ {
		// Every cycle carries more rows than the cap, all with hashes no earlier
		// cycle used.
		if _, _, err := xsStep(s, 1, xqNamed(cycle*1000, CapQHash+5, uint64(cycle))); err != nil {
			t.Fatalf("cycle %d: %v", cycle, err)
		}
		if len(s.prev) > CapQHash {
			t.Fatalf("cycle %d: baseline holds %d entries, cap is %d", cycle, len(s.prev), CapQHash)
		}
	}
}

// ---------------------------------------------------------------- 5. validation

func TestXQInvalidHashIsRejectedWithoutLeaking(t *testing.T) {
	bad := []string{
		"0x0123456789ABCDE",
		"0x0123456789ABCDEF0",
		"0123456789ABCDEF",
		"0x0123456789ABCDEG",
		"",
		"0x0123456789ABC\nEF",
		"0x0123456789ABCDEF;DROP",
		"0x0123456789ABCDEF\n",
		"0X0123456789ABCDEF",
		" 0x0123456789ABCDEF",
	}
	for _, name := range bad {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			s := &qhashSampler{}
			good := xqH(7)
			if _, _, err := xsStep(s, 1, xqRows(xqEntry{good, 1, 1, 1, 1})); err != nil {
				t.Fatalf("baseline: %v", err)
			}
			rows := xqRows(xqEntry{good, 2, 2, 2, 2}, xqEntry{name, 424242, 424242, 424242, 424242})
			payload, truncated, err := xsStep(s, 1, rows)
			if payload != nil || truncated {
				t.Errorf("payload=%#v truncated=%v, want nil,false", payload, truncated)
			}
			if !errors.Is(err, errQHash) {
				t.Errorf("err = %v, want errQHash", err)
			}
			xsNoLeak(t, "invalid hash", err, name, "424242", good, "qhash", "qHash")
			// An error is not a sample: the baseline survives it untouched.
			payload, _, err = xsStep(s, 1, xqRows(xqEntry{good, 5, 6, 7, 8}))
			if err != nil {
				t.Fatalf("after the error: %v", err)
			}
			if got := xqOut(t, payload); !reflect.DeepEqual(got, []xqD{{good, 4, 5, 6, 7}}) {
				t.Errorf("after the error: got %#v, want the delta against the old baseline", got)
			}
		})
	}
}

func TestXQAcceptsUpperAndLowerCaseHex(t *testing.T) {
	for _, name := range []string{"0x0123456789ABCDEF", "0x0123456789abcdef", "0xaBcDeF0123456789", "0x0000000000000000"} {
		s := &qhashSampler{}
		if _, _, err := xsStep(s, 1, xqRows(xqEntry{name, 1, 1, 1, 1})); err != nil {
			t.Fatalf("%q rejected: %v", name, err)
		}
		payload, _, err := xsStep(s, 1, xqRows(xqEntry{name, 2, 3, 4, 5}))
		if err != nil {
			t.Fatalf("%q rejected on cycle 2: %v", name, err)
		}
		if got := xqOut(t, payload); !reflect.DeepEqual(got, []xqD{{name, 1, 2, 3, 4}}) {
			t.Errorf("%q: got %#v", name, got)
		}
	}
}

// ---------------------------------------------------------------- 6. JSON contract

func TestXQJSONKeysAndInputContract(t *testing.T) {
	s := &qhashSampler{}
	h := xqH(9)
	_, _, _ = xsStep(s, 1, xqRows(xqEntry{h, 1, 1, 1, 1}))
	payload, _, err := xsStep(s, 1, xqRows(xqEntry{h, 3, 5, 7, 9}))
	if err != nil {
		t.Fatal(err)
	}
	got := xqOut(t, payload)
	if len(got) != 1 {
		t.Fatalf("got %#v, want one row", got)
	}
	xsKeysEqual(t, xsJSONKeys(t, payload.([]QHash)[0]), []string{"qHash", "qExecs", "qCpuUs", "qElapsedUs", "qReads",
		"qExecsCum", "qCpuUsCum", "qElapsedUsCum", "qReadsCum"})

	good := func() Row { return xqRows(xqEntry{h, 424242, 424242, 424242, 424242})[0] }
	forbidden := []string{"424242", "qhash", "q_execs", "q_cpu_us", "q_elapsed_us", "q_reads",
		"qHash", "qExecsCum", "qCpuUsCum", "qElapsedUsCum", "qReadsCum",
		"q_max_elapsed_us", "q_max_cpu_us", "q_plan_created", "qMaxElapsedUs", "qMaxCpuUs", "qPlanCreated"}
	for _, col := range []string{"qhash", "q_execs", "q_cpu_us", "q_elapsed_us", "q_reads", "q_max_elapsed_us", "q_max_cpu_us", "q_plan_created"} {
		missing, null := good(), good()
		delete(missing, col)
		null[col] = nil
		for what, row := range map[string]Row{"missing": missing, "null": null} {
			payload, _, err := xsStep(&qhashSampler{}, 1, []Row{row})
			if payload != nil {
				t.Errorf("%s %s: payload = %#v, want nil", what, col, payload)
			}
			xsNoLeak(t, what+" "+col, err, forbidden...)
		}
	}
	unknown := good()
	unknown["sql_handle"] = "SECRET"
	payload, _, err = xsStep(&qhashSampler{}, 1, []Row{unknown})
	if payload != nil {
		t.Errorf("unknown column: payload = %#v, want nil", payload)
	}
	xsNoLeak(t, "unknown column", err, append(forbidden, "sql_handle", "SECRET")...)

	// JSON keys used as column names are unknown columns.
	jsonKeys := Row{"qHash": h, "qExecs": int64(1), "qCpuUs": int64(1), "qElapsedUs": int64(1), "qReads": int64(1)}
	payload, _, err = xsStep(&qhashSampler{}, 1, []Row{jsonKeys})
	if payload != nil {
		t.Errorf("JSON-key fixture: payload = %#v, want nil", payload)
	}
	xsNoLeak(t, "JSON-key fixture", err, forbidden...)
}

// ---------------------------------------------------------------- 7. statement

func TestXQStatementContract(t *testing.T) {
	text, ok := Statement("bb:qhash")
	if !ok || text == "" {
		t.Fatal("Statement(bb:qhash) does not exist")
	}
	if CapQHash != 50 {
		t.Fatalf("CapQHash = %d, want 50", CapQHash)
	}
	for _, want := range []string{"TOP 51", "GROUP BY query_hash, query_plan_hash", "CONVERT(varchar(18), query_plan_hash, 1) AS qplanhash",
		"MAX(max_elapsed_time) AS q_max_elapsed_us", "MAX(max_worker_time) AS q_max_cpu_us", "MAX(creation_time))) AS q_plan_created", "SYSUTCDATETIME()"} {
		if !strings.Contains(text, want) {
			t.Errorf("statement lacks %q", want)
		}
	}
	lower := strings.ToLower(text)
	for _, banned := range []string{"sql_handle", "dm_exec_sql_text", "statement_start_offset"} {
		if strings.Contains(lower, banned) {
			t.Errorf("statement contains %q", banned)
		}
	}
	if err := lintStatement("bb:qhash", text); err != nil {
		t.Errorf("lintStatement: %v", err)
	}
	if !IsAllowed(text) {
		t.Error("statement text is not allowlisted")
	}
	if got := statementCap(text); got != CapQHash {
		t.Errorf("statementCap = %d, want %d", got, CapQHash)
	}
}

func TestQueryHashTracksEachPlanIndependently(t *testing.T) {
	const query = "0x0011223344556677"
	const planA = "0x1111111111111111"
	const planB = "0x2222222222222222"
	rows := func(a, b uint64) []Row {
		out := xqRows(xqEntry{query, a, a, a, a}, xqEntry{query, b, b, b, b})
		out[0]["qplanhash"], out[1]["qplanhash"] = planA, planB
		return out
	}
	s := &qhashSampler{}
	if payload, cut, err := xsStep(s, 1, rows(10, 100)); err != nil || cut || payload != nil {
		t.Fatalf("baseline = %v, %v, %v", payload, cut, err)
	}
	for _, tc := range []struct {
		name  string
		a, b  uint64
		plans []string
		cpu   []uint64
	}{
		{"different deltas", 13, 107, []string{planB, planA}, []uint64{7, 3}},
		{"only one reset", 2, 117, []string{planB}, []uint64{10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, cut, err := xsStep(s, 1, rows(tc.a, tc.b))
			if err != nil || cut {
				t.Fatalf("decode failed: %v, %v", cut, err)
			}
			got, _ := payload.([]QHash)
			if len(got) != len(tc.plans) {
				t.Fatalf("got %d rows, want %d", len(got), len(tc.plans))
			}
			for i, q := range got {
				if q.Hash != query || q.PlanHash != tc.plans[i] || q.CPUUs != tc.cpu[i] {
					t.Errorf("unexpected delta: %+v", q)
				}
			}
		})
	}
}

func TestQueryHashRejectsMalformedPlanHash(t *testing.T) {
	for name, plan := range map[string]any{
		"empty": "", "short": "0x00112233445566", "long": "0x001122334455667788",
		"nonhex": "0x001122334455667Z", "trailing newline": "0x0011223344556677\n",
		"text": "<QueryPlan>private</QueryPlan>", "number": int64(1),
	} {
		t.Run(name, func(t *testing.T) {
			rows := xqNamed(0, 1, 10)
			rows[0]["qplanhash"] = plan
			s := &qhashSampler{}
			payload, _, err := xsStep(s, 1, rows)
			if err == nil || payload != nil || len(s.prev) != 0 || strings.Contains(err.Error(), "private") {
				t.Fatalf("bad hash entered the payload, baseline or error: %v, %v", payload, err)
			}
		})
	}
}

// A SQL NULL plan fingerprint, and a reply from an older statement with no such
// column at all, both decode with no plan hash; the (query, plan) pair is the key.
func TestQueryHashPlanHashNullAbsentAndDuplicate(t *testing.T) {
	const query = "0x0011223344556677"
	const plan = "0x1111111111111111"
	mk := func(cpu uint64, planVal any, set bool) Row {
		r := xqRows(xqEntry{query, cpu, cpu, cpu, cpu})[0]
		if set {
			r["qplanhash"] = planVal
		}
		return r
	}
	for name, noPlan := range map[string]Row{"NULL": mk(10, nil, true), "column absent": mk(10, nil, false)} {
		t.Run(name, func(t *testing.T) {
			s := &qhashSampler{}
			if payload, _, err := xsStep(s, 1, []Row{noPlan, mk(10, plan, true)}); err != nil || payload != nil {
				t.Fatalf("baseline = %v, %v", payload, err)
			}
			next := mk(15, nil, true)
			if name == "column absent" {
				next = mk(15, nil, false)
			}
			payload, _, err := xsStep(s, 1, []Row{mk(30, plan, true), next})
			got, _ := payload.([]QHash)
			if err != nil || len(got) != 2 {
				t.Fatalf("deltas = %v, %v", payload, err)
			}
			for _, q := range got {
				switch q.PlanHash {
				case "":
					if q.CPUUs != 5 {
						t.Errorf("no-plan row delta %+v", q)
					}
				case plan:
					if q.CPUUs != 20 {
						t.Errorf("plan row delta %+v", q)
					}
				default:
					t.Errorf("unexpected plan %q", q.PlanHash)
				}
			}
			raw, _ := json.Marshal(got)
			if name != "" && strings.Contains(string(raw), `"qPlanHash":""`) {
				t.Errorf("an empty plan hash was written: %s", raw)
			}
		})
	}
	// The same pair twice in one reply is a malformed reply, not a sum.
	s := &qhashSampler{}
	if payload, _, err := xsStep(s, 1, []Row{mk(10, plan, true), mk(11, plan, true)}); !errors.Is(err, errQHashPair) || payload != nil || len(s.prev) != 0 {
		t.Fatalf("duplicate pair = %v, %v, prev %d", payload, err, len(s.prev))
	}
}

// ---------------------------------------------------------------- 8. longest single execution (BL-1172)

// TestXQNewRecordScenarios proves qNewRecord: true only when this interval's longest single execution beat every one since the
// plan was cached (qMaxElapsedUs rose AND qPlanCreated stayed the same against the previous baseline); a recompile (qPlanCreated
// changed) re-baselines the maxima with no record flag, even though the reported maximum can be higher than before; and a pair
// whose cumulative counters went backwards is re-baselined at its new maxima with no record flag, because the whole row is
// skipped before qNewRecord is even considered.
func TestXQNewRecordScenarios(t *testing.T) {
	h := xqH(1)
	t.Run("higher max elapsed, same plan: new record", func(t *testing.T) {
		s := &qhashSampler{}
		if _, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 1, 10, 10, 10, 5_000_000, 4_000_000, 1700000000)}); err != nil {
			t.Fatal(err)
		}
		payload, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 2, 20, 20, 20, 41_000_000, 4_000_000, 1700000000)})
		if err != nil {
			t.Fatal(err)
		}
		got, _ := payload.([]QHash)
		if len(got) != 1 || !got[0].NewRecord || got[0].MaxElapsedUs != 41_000_000 || got[0].MaxCPUUs != 4_000_000 || got[0].PlanCreated != 1700000000 {
			t.Fatalf("got %#v", got)
		}
	})
	t.Run("equal max elapsed: no record", func(t *testing.T) {
		s := &qhashSampler{}
		if _, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 1, 10, 10, 10, 5_000_000, 4_000_000, 1700000000)}); err != nil {
			t.Fatal(err)
		}
		payload, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 2, 20, 20, 20, 5_000_000, 4_000_000, 1700000000)})
		if err != nil {
			t.Fatal(err)
		}
		got, _ := payload.([]QHash)
		if len(got) != 1 || got[0].NewRecord {
			t.Fatalf("got %#v, want qNewRecord false", got)
		}
	})
	t.Run("lower max elapsed: no record, reported as-is", func(t *testing.T) {
		s := &qhashSampler{}
		if _, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 1, 10, 10, 10, 9_000_000, 4_000_000, 1700000000)}); err != nil {
			t.Fatal(err)
		}
		payload, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 2, 20, 20, 20, 5_000_000, 4_000_000, 1700000000)})
		if err != nil {
			t.Fatal(err)
		}
		got, _ := payload.([]QHash)
		if len(got) != 1 || got[0].NewRecord || got[0].MaxElapsedUs != 5_000_000 {
			t.Fatalf("got %#v, want qNewRecord false and the lower maximum reported as-is", got)
		}
	})
	t.Run("plan recompiled: higher max but no record, re-baselined", func(t *testing.T) {
		s := &qhashSampler{}
		if _, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 1, 10, 10, 10, 5_000_000, 4_000_000, 1700000000)}); err != nil {
			t.Fatal(err)
		}
		payload, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 2, 20, 20, 20, 41_000_000, 39_000_000, 1700003600)})
		if err != nil {
			t.Fatal(err)
		}
		got, _ := payload.([]QHash)
		if len(got) != 1 || got[0].NewRecord || got[0].MaxElapsedUs != 41_000_000 || got[0].PlanCreated != 1700003600 {
			t.Fatalf("got %#v, want the new maxima reported with no record flag", got)
		}
		// Re-baselined at the new maximum: an unchanged maximum next cycle is not a record against it.
		payload, _, err = xsStep(s, 1, []Row{xqMaxRow(h, 3, 30, 30, 30, 41_000_000, 39_000_000, 1700003600)})
		if err != nil {
			t.Fatal(err)
		}
		got, _ = payload.([]QHash)
		if len(got) != 1 || got[0].NewRecord {
			t.Fatalf("got %#v, want no record against the re-baselined maximum", got)
		}
	})
	t.Run("counters going backwards: re-baselined with no record flag even though the max rose", func(t *testing.T) {
		s := &qhashSampler{}
		if _, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 100, 100, 100, 100, 5_000_000, 4_000_000, 1700000000)}); err != nil {
			t.Fatal(err)
		}
		payload, _, err := xsStep(s, 1, []Row{xqMaxRow(h, 5, 20, 20, 20, 41_000_000, 4_000_000, 1700000000)})
		if err != nil {
			t.Fatal(err)
		}
		if payload != nil {
			t.Fatalf("payload = %#v, want nil: the counters went backwards", payload)
		}
		// Re-baselined at the new (higher) maximum from the skipped cycle: the next cycle's record is judged against it.
		payload, _, err = xsStep(s, 1, []Row{xqMaxRow(h, 6, 30, 30, 30, 41_000_000, 4_000_000, 1700000000)})
		if err != nil {
			t.Fatal(err)
		}
		got, _ := payload.([]QHash)
		if len(got) != 1 || got[0].NewRecord {
			t.Fatalf("got %#v, want no record against the re-baselined maximum", got)
		}
	})
}

// TestXQOldRecordingDecodesWithZeroMaxima proves a recording from before BL-1172 (no qMaxElapsedUs, qMaxCpuUs, qPlanCreated or
// qNewRecord key at all) still decodes: the four fields read as their zero value and ValidQHash still accepts it.
func TestXQOldRecordingDecodesWithZeroMaxima(t *testing.T) {
	const old = `{"qHash":"0x0011223344556677","qPlanHash":"0xFFEEDDCCBBAA9988","qExecs":4,"qCpuUs":900,"qElapsedUs":1500,"qReads":70,` +
		`"qExecsCum":40,"qCpuUsCum":9000,"qElapsedUsCum":15000,"qReadsCum":700}`
	var q QHash
	if err := json.Unmarshal([]byte(old), &q); err != nil {
		t.Fatal(err)
	}
	if q.MaxElapsedUs != 0 || q.MaxCPUUs != 0 || q.PlanCreated != 0 || q.NewRecord {
		t.Errorf("old recording decoded with a non-zero longest-execution field: %#v", q)
	}
	if !ValidQHash(q) {
		t.Errorf("old recording refused by ValidQHash: %#v", q)
	}
}

// TestXQLongestFieldsAreInTheStoredRow proves the three longest-execution fields (BL-1172) are written to the stored row when they
// are set, under the exact names the readers use, and that a rising maximum is kept even when every cumulative delta is zero (an
// eviction of one cached entry can offset the executions of another while the other raises the pair maximum).
func TestXQLongestFieldsAreInTheStoredRow(t *testing.T) {
	const h = "0x0011223344556677"
	s := &qhashSampler{}
	mk := func(maxElapsed uint64) []Row {
		r := xqRows(xqEntry{h, 5, 5, 5, 5})
		r[0]["q_max_elapsed_us"], r[0]["q_max_cpu_us"], r[0]["q_plan_created"] = maxElapsed, uint64(300), int64(1765900800)
		return r
	}
	if _, _, err := xsStep(s, 1, mk(1000)); err != nil {
		t.Fatal(err)
	}
	payload, _, err := xsStep(s, 1, mk(9000))
	if err != nil {
		t.Fatal(err)
	}
	rows := payload.([]QHash)
	if len(rows) != 1 || !rows[0].NewRecord || rows[0].MaxElapsedUs != 9000 {
		t.Fatalf("a rising maximum with zero deltas must still be emitted as a new record, got %#v", rows)
	}
	xsKeysEqual(t, xsJSONKeys(t, rows[0]), []string{"qHash", "qExecs", "qCpuUs", "qElapsedUs", "qReads",
		"qExecsCum", "qCpuUsCum", "qElapsedUsCum", "qReadsCum", "qMaxElapsedUs", "qMaxCpuUs", "qPlanCreated", "qNewRecord"})
}

// ---------------------------------------------------------------- 9. plan changes (BL-1172 item 11)

// xqPlanRow is one xqRows row of a query hash with a plan hash.
func xqPlanRow(hash, plan string, n uint64) Row {
	r := xqRows(xqEntry{hash, n, n, n, n})[0]
	r["qplanhash"] = plan
	r["q_plan_created"] = xsT0.Unix() + 1_000_000 // created after every cycle of these tests: a genuinely new plan
	return r
}

// xqCreatedRow is xqPlanRow for a plan created at xsT0 plus the given seconds (the cycle epochs are seconds after xsT0).
func xqCreatedRow(hash, plan string, n uint64, createdAfterT0 int64) Row {
	r := xqPlanRow(hash, plan, n)
	r["q_plan_created"] = xsT0.Unix() + createdAfterT0
	return r
}

// xqOldPlanRow is xqPlanRow for a plan that was cached long before: a day before the first cycle.
func xqOldPlanRow(hash, plan string, n uint64) Row {
	r := xqPlanRow(hash, plan, n)
	r["q_plan_created"] = xsT0.Unix() - 86400
	return r
}

// TestXQPlanChangeScenarios proves the flip (a plan hash with no baseline for a query hash that had another plan last sample) is
// emitted once with zero deltas, never on a first cycle or after an epoch change, never for a pair that has a baseline, and that
// Plans counts the plan hashes of a query hash on every emitted row of it, only from 2 up.
func TestXQPlanChangeScenarios(t *testing.T) {
	const planA, planB = "0x1111111111111111", "0x2222222222222222"
	h := xqH(7)
	tests := []struct {
		name   string
		cycles []xqCycle
		check  func(t *testing.T, got [][]QHash)
	}{
		{"flip emitted once with zero deltas", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 13), xqPlanRow(h, planB, 5)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 16), xqPlanRow(h, planB, 5)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 19), xqPlanRow(h, planB, 9)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[0]) != 0 {
				t.Fatalf("baseline cycle emitted %#v", got[0])
			}
			flip := QHash{}
			for _, q := range got[1] {
				switch q.PlanHash {
				case planB:
					flip = q
				case planA:
					if q.PlanChange || q.Plans != 2 || q.CPUUs != 3 {
						t.Errorf("the old plan row = %#v, want deltas 3, Plans 2, no PlanChange", q)
					}
				}
			}
			if len(got[1]) != 2 || !flip.PlanChange || flip.Plans != 2 || flip.NewRecord {
				t.Fatalf("flip cycle = %#v", got[1])
			}
			if flip.Hash != h || flip.Execs != 0 || flip.CPUUs != 0 || flip.ElapsedUs != 0 || flip.Reads != 0 ||
				flip.ExecsCum != 5 || flip.CPUUsCum != 5 || flip.ElapsedUsCum != 5 || flip.ReadsCum != 5 {
				t.Errorf("flip row = %#v, want zero deltas and the cumulative totals as read", flip)
			}
			for i, c := range got[2:] {
				for _, q := range c {
					if q.PlanChange {
						t.Errorf("cycle %d: %#v flagged again though it has a baseline", i+3, q)
					}
					if q.PlanHash == planB && q.Execs != uint64(4*i) {
						t.Errorf("cycle %d: %#v, want the interval delta of a baselined pair", i+3, q)
					}
				}
			}
		}},
		{"an old plan entering the top 50 is not a plan change", []xqCycle{
			{epoch: 1, rows: []Row{xqOldPlanRow(h, planA, 10)}},
			{epoch: 1, rows: []Row{xqOldPlanRow(h, planA, 13), xqOldPlanRow(h, planB, 5)}},
		}, func(t *testing.T, got [][]QHash) {
			for _, q := range got[1] {
				if q.PlanChange {
					t.Errorf("%#v flagged as a plan change though the plan was cached a day earlier", q)
				}
			}
		}},
		{"a plan with no creation time is not claimed as a change", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 13), func() Row { r := xqPlanRow(h, planB, 5); r["q_plan_created"] = int64(0); return r }()}},
		}, func(t *testing.T, got [][]QHash) {
			for _, q := range got[1] {
				if q.PlanChange {
					t.Errorf("%#v flagged without a creation time", q)
				}
			}
		}},
		{"first cycle never flips", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10), xqPlanRow(h, planB, 5)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[0]) != 0 {
				t.Errorf("first cycle emitted %#v", got[0])
			}
		}},
		{"epoch change never flips", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10)}},
			{epoch: 2, rows: []Row{xqPlanRow(h, planA, 13), xqPlanRow(h, planB, 5)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[1]) != 0 {
				t.Errorf("epoch change emitted %#v", got[1])
			}
		}},
		{"pairs with a baseline never flip", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10), xqPlanRow(h, planB, 5)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 13), xqPlanRow(h, planB, 8)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[1]) != 2 {
				t.Fatalf("got %#v", got[1])
			}
			for _, q := range got[1] {
				if q.PlanChange || q.Plans != 2 || q.Execs != 3 {
					t.Errorf("row = %#v, want deltas 3, Plans 2, no PlanChange", q)
				}
			}
		}},
		{"a first plan hash for a hash seen without one is not a flip", []xqCycle{
			{epoch: 1, rows: xqRows(xqEntry{h, 10, 10, 10, 10})},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 13)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[1]) != 0 {
				t.Errorf("emitted %#v", got[1])
			}
		}},
		{"a plan of another query hash is not a flip", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10), xqPlanRow(xqH(8), planB, 5)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[1]) != 0 {
				t.Errorf("emitted %#v", got[1])
			}
		}},
		{"one plan: Plans absent", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 10)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 13)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[1]) != 1 || got[1][0].Plans != 0 || got[1][0].PlanChange {
				t.Errorf("got %#v", got[1])
			}
		}},
		{"counters going backwards stay skipped", []xqCycle{
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 100)}},
			{epoch: 1, rows: []Row{xqPlanRow(h, planA, 5)}},
		}, func(t *testing.T, got [][]QHash) {
			if len(got[1]) != 0 {
				t.Errorf("emitted %#v", got[1])
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &qhashSampler{}
			var got [][]QHash
			for i, c := range tc.cycles {
				payload, _, err := xsStep(s, c.epoch, c.rows)
				if err != nil {
					t.Fatalf("cycle %d: %v", i+1, err)
				}
				q, _ := payload.([]QHash)
				got = append(got, q)
			}
			tc.check(t, got)
		})
	}
}

// TestXQPlanChangeFreshnessWindow proves the edges of the "plan created recently" rule: the second cycle runs at a fixed time and the
// new plan's creation time is placed around planFreshWindow before the first cycle, and after it.
func TestXQPlanChangeFreshnessWindow(t *testing.T) {
	const planA, planB = "0x1111111111111111", "0x2222222222222222"
	h := xqH(7)
	first := xsT0.Add(time.Hour) // the previous cycle's time
	for _, tc := range []struct {
		name    string
		created int64
		want    bool
	}{
		{"after the previous cycle", first.Unix() + 1, true},
		{"at the previous cycle", first.Unix(), true},
		{"exactly the window before", first.Add(-planFreshWindow).Unix(), true},
		{"one second outside the window", first.Add(-planFreshWindow).Unix() - 1, false},
		{"a day before", first.Add(-24 * time.Hour).Unix(), false},
		{"no creation time", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &qhashSampler{}
			s.Observe(Observation{Time: first, Epoch: 1})
			if _, _, err := s.Decode([]Row{xqPlanRow(h, planA, 10)}); err != nil {
				t.Fatal(err)
			}
			s.Observe(Observation{Time: first.Add(5 * time.Minute), Epoch: 1})
			b := xqPlanRow(h, planB, 5)
			b["q_plan_created"] = tc.created
			payload, _, err := s.Decode([]Row{xqPlanRow(h, planA, 13), b})
			if err != nil {
				t.Fatal(err)
			}
			got := false
			for _, q := range payload.([]QHash) {
				got = got || (q.PlanHash == planB && q.PlanChange)
			}
			if got != tc.want {
				t.Errorf("plan change = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestXQPlanFieldsJSONKeys proves qPlanChange and qPlans are written only when set.
func TestXQPlanFieldsJSONKeys(t *testing.T) {
	keys := xsJSONKeys(t, QHash{Hash: xqH(1), PlanHash: xqH(2), PlanChange: true, Plans: 2})
	for _, want := range []string{"qPlanChange", "qPlans"} {
		found := false
		for _, k := range keys {
			found = found || k == want
		}
		if !found {
			t.Errorf("key %s missing from %v", want, keys)
		}
	}
	for _, k := range xsJSONKeys(t, QHash{Hash: xqH(1)}) {
		if k == "qPlanChange" || k == "qPlans" {
			t.Errorf("key %s written for a row without plan figures", k)
		}
	}
}

// xqSplitOrder is the candidate order of decision BL-1004 D-5 (owner, 2026-12-23, cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp):
// the first 25 places go to the most total CPU, the rest by CPU per minute since the plan was cached, with a 5-minute floor.
const xqSplitOrder = `ORDER BY CASE WHEN RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25 THEN 0 ELSE 1 END,
  CASE WHEN RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25 THEN SUM(total_worker_time) ELSE 0 END DESC,
  SUM(CAST(total_worker_time AS float) * 60 / CASE WHEN DATEDIFF(SECOND, creation_time, SYSDATETIME()) < 300 THEN 300 ELSE DATEDIFF(SECOND, creation_time, SYSDATETIME()) END) DESC,
  query_hash, qplanhash /* unravis:bb:qhash */`

// xqTotalOrder is the order before D-5, the fallback: the 50 with the most total CPU.
const xqTotalOrder = `ORDER BY SUM(total_worker_time) DESC, query_hash, qplanhash /* unravis:bb:qhash */`

// xqColumns is the projection of bb:qhash; D-5 changes the order only, never a column.
var xqColumns = []string{"qhash", "qplanhash", "q_execs", "q_cpu_us", "q_elapsed_us", "q_reads", "q_max_elapsed_us", "q_max_cpu_us", "q_plan_created"}

// TestXQCandidateOrderIsPinnedBL1004 pins the D-5 split list: the statement sent for bb:qhash is one SELECT with TOP 51 (CapQHash = 50
// kept), the same view and the same columns, and only its ORDER BY differs from the statement before D-5.
func TestXQCandidateOrderIsPinnedBL1004(t *testing.T) {
	text, ok := Statement("bb:qhash")
	if !ok {
		t.Fatal("Statement(bb:qhash) does not exist")
	}
	head, order, found := strings.Cut(text, qPlanGroup)
	if !found {
		t.Fatal("bb:qhash lacks its GROUP BY fragment")
	}
	if order != xqSplitOrder {
		t.Errorf("bb:qhash does not choose its candidates by the D-5 split list; ORDER BY is:\n%s", order)
	}
	if strings.Contains(text, "ORDER BY SUM(total_worker_time) DESC, query_hash") {
		t.Error("bb:qhash still orders by total CPU only")
	}
	if CapQHash != 50 || strings.Count(text, "TOP 51") != 1 || statementCap(text) != CapQHash {
		t.Errorf("cap changed: CapQHash %d, TOP 51 count %d", CapQHash, strings.Count(text, "TOP 51"))
	}
	if n := strings.Count(strings.ToUpper(text), "SELECT"); n != 1 {
		t.Errorf("want one SELECT, got %d", n)
	}
	if !strings.Contains(head, "FROM sys.dm_exec_query_stats\nWHERE query_hash IS NOT NULL\n") {
		t.Error("bb:qhash no longer reads only sys.dm_exec_query_stats with its one filter")
	}
	if got := outputColumns(t, text); !reflect.DeepEqual(got, xqColumns) {
		t.Errorf("projection changed: %v, want %v", got, xqColumns)
	}
	if err := lintStatement("bb:qhash", text); err != nil || !IsAllowed(text) {
		t.Errorf("split statement refused by the send policy: %v", err)
	}
}

// TestXQSplitFallbackIsTodaysListBL1004 checks the D-5 fallback is ready: the statement before D-5 (the 50 pairs with the most total
// CPU) is kept on the same SELECT part as the split list, passes the same lint with the same two plan-hash fragments, and is not in
// the send policy while the split list is sent, so bb:qhash still has exactly one allowlisted text.
func TestXQSplitFallbackIsTodaysListBL1004(t *testing.T) {
	if stmtQHashTotalCPU != qhashSelect+xqTotalOrder || stmtQHash != qhashSelect+xqSplitOrder {
		t.Fatal("the split list and the fallback do not share one SELECT part with their pinned orders")
	}
	if err := lintStatementFrags("bb:qhash", stmtQHashTotalCPU, []string{qPlanProjection, qPlanGroup}); err != nil {
		t.Errorf("fallback refused by the lint: %v", err)
	}
	if got := outputColumns(t, stmtQHashTotalCPU); !reflect.DeepEqual(got, xqColumns) {
		t.Errorf("fallback projection %v, want %v", got, xqColumns)
	}
	if strings.Count(stmtQHashTotalCPU, "TOP 51") != 1 {
		t.Error("fallback lost TOP 51")
	}
	if IsAllowed(stmtQHashTotalCPU) {
		t.Error("the fallback is in the send policy while the split list is sent: bb:qhash would have two texts")
	}
	for _, frag := range []string{"RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25", "< 300 THEN 300", "AS float) * 60 /"} {
		if strings.Count(stmtQHash, frag) < 1 {
			t.Errorf("split list lacks %q (25 places by total CPU, 5-minute floor, per minute)", frag)
		}
	}
}

// xqUpdateDoc rewrites the statement block of docs/blackbox/BL-816-footprint.md from the constants (go test -run
// TestXQStatementsInFootprintDocBL1004 -update); without it the test only compares.
var xqUpdateDoc = flag.Bool("update", false, "rewrite the bb:qhash statement block of docs/blackbox/BL-816-footprint.md")

const (
	xqDocPath  = "../../docs/blackbox/BL-816-footprint.md"
	xqDocBegin = "<!-- bb:qhash statements: begin -->\n"
	xqDocEnd   = "<!-- bb:qhash statements: end -->"
)

// xqDocBlock is what the footprint note must hold between its two markers: both full statement texts, so the owner can run exactly
// them in the UK-01 read-only checks without assembling them from constants.
func xqDocBlock() string {
	return "\n#### Split list, sent now (`stmtQHash`)\n\n```sql\n" + stmtQHash + "\n```\n\n" +
		"#### Fallback, today's list (`stmtQHashTotalCPU`)\n\n```sql\n" + stmtQHashTotalCPU + "\n```\n\n"
}

// TestXQStatementsInFootprintDocBL1004 pins the two bb:qhash statement texts written in docs/blackbox/BL-816-footprint.md to the
// constants of extras_qhash.go (review finding of P-04: the owner must be able to copy the exact text the recorder sends).
func TestXQStatementsInFootprintDocBL1004(t *testing.T) {
	raw, err := os.ReadFile(filepath.Clean(xqDocPath))
	if err != nil {
		t.Fatalf("read the footprint note: %v", err)
	}
	doc := strings.ReplaceAll(string(raw), "\r\n", "\n") // a Windows checkout may hold CRLF
	head, rest, ok := strings.Cut(doc, xqDocBegin)
	if !ok {
		t.Fatalf("%s lacks the marker %q", xqDocPath, xqDocBegin)
	}
	block, tail, ok := strings.Cut(rest, xqDocEnd)
	if !ok {
		t.Fatalf("%s lacks the marker %q", xqDocPath, xqDocEnd)
	}
	want := xqDocBlock()
	if *xqUpdateDoc {
		if block != want {
			if err := os.WriteFile(filepath.Clean(xqDocPath), []byte(head+xqDocBegin+want+xqDocEnd+tail), 0o600); err != nil { //nolint:gosec // G703: a fixed repository path, written only under -update
				t.Fatalf("write the footprint note: %v", err)
			}
		}
		return
	}
	if block != want {
		t.Errorf("the statement block of %s differs from stmtQHash and stmtQHashTotalCPU; run go test ./internal/bbsql -run TestXQStatementsInFootprintDocBL1004 -update and read the diff", xqDocPath)
	}
}
