package bbsql

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

func factsRow(more ...any) Row {
	row := xbRow("f_version", "16.0.1.1", "f_engine_edition", int64(3), "f_clustered", int64(0), "f_hadr", int64(0), "f_cpus", int64(8), "f_ht_ratio", int64(4),
		"f_schedulers", int64(6), "f_max_workers", int64(576), "f_phys_kb", int64(1), "f_target_kb", int64(1), "f_vm_type", int64(0), "f_uptime_sec", int64(1))
	for i := 0; i+1 < len(more); i += 2 {
		row[more[i].(string)] = more[i+1]
	}
	return row
}

func TestFactsNewFigures(t *testing.T) {
	decode := func(more ...any) (Facts, error) {
		got, _, err := xbSampler(t, "facts").Decode([]Row{factsRow(more...)})
		if err != nil {
			return Facts{}, err
		}
		return got.(Facts), nil
	}
	f, err := decode("f_mem_model", int64(2), "f_sockets", int64(2), "f_numa", int64(4), "f_ifi", int64(0), "f_dumps", int64(3), "f_dump_age_min", int64(90))
	if err != nil || *f.MemModel != 2 || *f.Sockets != 2 || *f.NumaNodes != 4 || *f.IFI != 0 || *f.Dumps != 3 || *f.DumpAgeMin != 90 {
		t.Fatalf("facts = %+v (%v)", f, err)
	}
	// What the server did not give is absent, never 0: NULL, and a statement without the column.
	if f, err = decode("f_ifi", nil, "f_dumps", int64(0), "f_dump_age_min", nil); err != nil || f.IFI != nil || f.MemModel != nil || f.DumpAgeMin != nil || *f.Dumps != 0 {
		t.Errorf("facts = %+v (%v)", f, err)
	}
	if s := xbMarshal(t, f); strings.Contains(s, "fIfi") || strings.Contains(s, "fMemModel") {
		t.Errorf("an absent figure is written: %s", s)
	}
	// SQL Server on Linux dates its dumps 1601 (measured), and a clock set back gives a negative age.
	if f, err = decode("f_dumps", int64(1), "f_dump_age_min", int64(224046763)); err != nil || f.DumpAgeMin != nil {
		t.Errorf("an impossible dump age was kept: %+v (%v)", f, err)
	}
	if f, err = decode("f_dumps", int64(1), "f_dump_age_min", int64(-3)); err != nil || *f.DumpAgeMin != 0 {
		t.Errorf("a dump from the future: %+v (%v)", f, err)
	}
	// A value the reader would refuse is absent, and costs no other figure.
	for col, bad := range map[string][]int64{"f_mem_model": {0, 256}, "f_sockets": {-1, 1 << 32}, "f_numa": {-1, 1 << 32}, "f_ifi": {-1, 2}, "f_dumps": {-1, 1 << 32}} {
		for _, n := range bad {
			row := []any{"f_mem_model", int64(1), "f_sockets", int64(1), "f_numa", int64(1), "f_ifi", int64(1), "f_dumps", int64(1), "f_dump_age_min", int64(5), col, n}
			f, err := decode(row...)
			if err != nil || f.CPUs != 8 || !ValidFacts(f) {
				t.Errorf("%s = %d cost the row: %+v (%v)", col, n, f, err)
				continue
			}
			gone := map[string]bool{"f_mem_model": f.MemModel == nil, "f_sockets": f.Sockets == nil, "f_numa": f.NumaNodes == nil, "f_ifi": f.IFI == nil, "f_dumps": f.Dumps == nil}
			for name, absent := range gone {
				if absent != (name == col) {
					t.Errorf("%s = %d: %s absent %v", col, n, name, absent)
				}
			}
		}
	}
	two := uint8(2)
	if f.IFI = &two; ValidFacts(f) {
		t.Error("the reader accepts a flag of 2")
	}
}

func TestFactsDBNewFigures(t *testing.T) {
	row := xbRow("database_id", int64(2), "fdb_compat", int64(160), "fdb_recovery", int64(3), "fdb_state", int64(0), "fdb_access", int64(0),
		"fdb_page_verify", int64(2), "fdb_snapshot", int64(0), "fdb_read_only", int64(0), "fdb_auto_close", int64(0), "fdb_auto_shrink", int64(0),
		"fdb_auto_create_stats", int64(1), "fdb_auto_update_stats", int64(1), "fdb_rcsi", int64(0), "fdb_query_store", int64(0), "fdb_encrypted", int64(0),
		"fdb_async_stats", int64(0), "fdb_forced_param", int64(1), "fdb_is_snapshot", int64(0), "fdb_delayed_dur", int64(2), "fdb_adr", nil,
		"fdb_td_files", int64(4), "fdb_td_uneven", int64(1), "fdb_td_pct_grow", int64(0), "fdb_td_no_grow", int64(1))
	got, _, err := xbSampler(t, "factsdb").Decode([]Row{row})
	if err != nil {
		t.Fatal(err)
	}
	if s := xbMarshal(t, got); !strings.Contains(s, `"fdbAsyncStats":0,"fdbForcedParam":1,"fdbIsSnapshot":0,"fdbDelayedDur":2,"fdbTdFiles":4,"fdbTdUneven":1,"fdbTdPctGrow":0,"fdbTdNoGrow":1}`) {
		t.Errorf("factsdb = %s", s)
	}
	// A value the reader would refuse is absent, and costs neither the row nor the other databases.
	for col, bad := range map[string]int64{"fdb_async_stats": 2, "fdb_forced_param": -1, "fdb_is_snapshot": 2, "fdb_delayed_dur": 3, "fdb_adr": 300,
		"fdb_td_files": -1, "fdb_td_uneven": 2, "fdb_td_pct_grow": 1 << 32, "fdb_td_no_grow": -1} {
		one := maps.Clone(row)
		one[col] = bad
		got, _, err := xbSampler(t, "factsdb").Decode([]Row{one, maps.Clone(row)})
		if err != nil || len(got.([]FactsDB)) != 2 || !ValidFactsDB(got.([]FactsDB)[0]) || strings.Contains(strings.Split(xbMarshal(t, got), "},{")[0], `"`+extraColumnKeys[col]+`"`) {
			t.Errorf("%s = %d: %s (%v)", col, bad, xbMarshal(t, got), err)
		}
	}
	three := uint8(3)
	if ValidFactsDB(FactsDB{DelayedDur: &three}) {
		t.Error("the reader accepts a delayed durability of 3")
	}
}

func TestFactsCfgPending(t *testing.T) {
	set := func(n int64) *int64 { return &n }
	for _, c := range []struct {
		cfg            FactsCfg
		pending, known bool
	}{
		{FactsCfg{ID: 1538, Value: 5}, false, false}, // a recording from before the configured value
		{FactsCfg{ID: 1538, Value: 5, Set: set(5)}, false, true},
		{FactsCfg{ID: 1538, Value: 5, Set: set(0)}, true, true},
		{FactsCfg{ID: 1543, Value: 16, Set: set(0)}, false, true}, // min server memory: its default
		{FactsCfg{ID: 1543, Value: 16, Set: set(8)}, false, true},
		{FactsCfg{ID: 1543, Value: 8, Set: set(0)}, false, true},
		{FactsCfg{ID: 1543, Value: 16, Set: set(512)}, true, true},
		{FactsCfg{ID: 1543, Value: 512, Set: set(0)}, true, true},
		{FactsCfg{ID: 1544, Value: 2147483647, Set: set(0)}, false, true}, // max server memory: 0 is no limit
		{FactsCfg{ID: 1544, Value: 2147483647, Set: set(4096)}, true, true},
		{FactsCfg{ID: 1544, Value: 4096, Set: set(0)}, true, true},
		{FactsCfg{ID: 1539, Value: 16, Set: set(0)}, true, true},
	} {
		if p, k := c.cfg.Pending(); p != c.pending || k != c.known {
			t.Errorf("%+v: pending %v known %v", c.cfg, p, k)
		}
	}
	var old FactsCfg
	if json.Unmarshal([]byte(`{"cfgId":1,"cfgValue":2}`), &old) != nil || old.Set != nil {
		t.Error("an old row is not read")
	}
}

// Numbers and fixed codes only: the statements project no name, path or file name, and never the file list of every database.
func TestFactsStatementsProjectNoNames(t *testing.T) {
	for _, id := range append(slices.Clone(factsStepIDs), factsDBStepIDs...) {
		text := statements[id]
		sel, _, _ := strings.Cut(text[len(setPrefix):], "\nFROM ")
		for _, banned := range []string{"servicename", "filename", "service_account", ".name", "physical_name"} {
			if strings.Contains(sel, banned) {
				t.Errorf("%s projects %s", id, banned)
			}
		}
		if strings.Contains(text, "master_files") {
			t.Errorf("%s reads sys.master_files, which needs more than the ceiling", id)
		}
	}
	if text := statements["bb:factsdumps"]; strings.Contains(text, "dm_server_services") || !strings.Contains(text, "dm_server_memory_dumps") {
		t.Errorf("bb:factsdumps is the reading without the service list: %s", text)
	}
	if text := statements["bb:factsdbbase"]; strings.Contains(text, "database_files") || strings.Contains(text, "fdb_async_stats") || !strings.Contains(text, "fdb_encrypted") {
		t.Errorf("bb:factsdbbase is sys.databases with the first options alone: %s", text)
	}
	for _, id := range factsStepIDs[3:] {
		if strings.Contains(statements[id], "sql_memory_model") || strings.Contains(statements[id], "dm_server_") {
			t.Errorf("%s is the statement for the oldest server and the least rights: %s", id, statements[id])
		}
	}
	if strings.Contains(statements["bb:factsdbold"], "accelerated") {
		t.Error("bb:factsdbold names a column SQL Server 2017 does not have")
	}
}

// refusingQ answers the facts statements it is told to refuse with an error, and the others with a row.
type refusingQ struct {
	refuse map[string]error
	asked  []string
}

func (q *refusingQ) Query(_ context.Context, text string) ([]Row, error) {
	for _, id := range slices.Concat(factsStepIDs, factsDBStepIDs) {
		if text == statements[id] {
			q.asked = append(q.asked, id)
			if err := q.refuse[id]; err != nil {
				return nil, err
			}
			if slices.Contains(factsDBStepIDs, id) {
				return []Row{xbRow("database_id", int64(2), "fdb_compat", int64(160), "fdb_recovery", int64(3), "fdb_state", int64(0), "fdb_access", int64(0),
					"fdb_page_verify", int64(2), "fdb_snapshot", int64(0), "fdb_read_only", int64(0), "fdb_auto_close", int64(0), "fdb_auto_shrink", int64(0),
					"fdb_auto_create_stats", int64(1), "fdb_auto_update_stats", int64(1), "fdb_rcsi", int64(0), "fdb_query_store", int64(0), "fdb_encrypted", int64(0))}, nil
			}
			return []Row{factsRow()}, nil
		}
	}
	return nil, errors.New("not a facts statement")
}

// A refused view or a missing column moves the reading to the simpler statement at the next tick; the kind is never switched off for it,
// and the last statement keeps the ordinary failure handling.
func TestFactsStepDown(t *testing.T) {
	const facts, dumps, sys, old, db, dbOld, dbBase = "bb:facts", "bb:factsdumps", "bb:factsos", "bb:factsold", "bb:factsdb", "bb:factsdbold", "bb:factsdbbase"
	denied, missing := mssql.Error{Number: 300, Message: "VIEW SERVER SECURITY STATE permission was denied"}, mssql.Error{Number: 207, Message: "Invalid column name"}
	noFiles, locked := mssql.Error{Number: 229, Message: "The SELECT permission was denied on the object 'database_files'"}, mssql.Error{Number: 1222, Message: "Lock request time out period exceeded."}
	for _, c := range []struct {
		name   string
		kind   string
		refuse map[string]error
		ticks  int
		want   []string
		off    bool
	}{
		{"all allowed", "facts", nil, 3, []string{facts}, false},
		{"service list refused", "facts", map[string]error{facts: denied}, 3, []string{facts, dumps}, false},
		{"both views refused", "facts", map[string]error{facts: denied, dumps: denied}, 4, []string{facts, dumps, sys}, false},
		{"SQL Server 2016 RTM", "facts", map[string]error{facts: missing, dumps: missing, sys: missing}, 5, []string{facts, dumps, sys, old}, false},
		{"no rights at all", "facts", map[string]error{facts: denied, dumps: denied, sys: denied, old: denied}, 6, []string{facts, dumps, sys, old}, true},
		{"SQL Server 2017", "factsdb", map[string]error{db: missing}, 3, []string{db, dbOld}, false},
		{"tempdb file list refused", "factsdb", map[string]error{db: noFiles, dbOld: noFiles}, 4, []string{db, dbOld, dbBase}, false},
		{"tempdb file list locked", "factsdb", map[string]error{db: locked, dbOld: locked}, 4, []string{db, dbOld, dbBase}, false},
	} {
		q := &refusingQ{refuse: c.refuse}
		r := NewRunner(t.TempDir(), ConnConfig{})
		r.q, r.EnabledExtras = q, []string{c.kind}
		now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
		for i := range c.ticks {
			if err := r.tickExtras(context.Background(), context.Background(), now.Add(time.Duration(i)*BaseInterval)); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		if !slices.Equal(q.asked, c.want) || (len(r.ExtrasOff()) > 0) != c.off {
			t.Errorf("%s: asked %v (off %v), want %v", c.name, q.asked, r.ExtrasOff(), c.want)
		}
	}
	run := &extraRun{}
	r := NewRunner(t.TempDir(), ConnConfig{})
	for _, err := range []error{&Error{CodeNetwork, "gone"}, ErrTooManyRights} {
		if s := xbSampler(t, "facts"); r.stepsDown(context.Background(), s, run, err) || s.ID() != "bb:facts" {
			t.Errorf("a failure of the instance moved the statement: %v", err)
		}
	}
}

// A statement given up for a time-out or a general error is asked again, once, at the next daily reading; the simpler one answers the same
// day when it fails again. A refusal lasts, and a day never ends without the figures the server can give.
func TestFactsStepDownIsRetriedDaily(t *testing.T) {
	slow, denied := &Error{CodeTimeout, "slow"}, mssql.Error{Number: 229, Message: "The SELECT permission was denied"}
	for _, c := range []struct {
		name   string
		refuse map[string]error
		want   [3][]string // the statements of each day; from the third day on nothing fails
	}{
		{"slow for two days", map[string]error{"bb:facts": slow}, [3][]string{{"bb:facts", "bb:factsdumps"}, {"bb:facts", "bb:factsdumps"}, {"bb:facts"}}},
		{"a general error", map[string]error{"bb:facts": errors.New("boom")}, [3][]string{{"bb:facts", "bb:factsdumps"}, {"bb:facts", "bb:factsdumps"}, {"bb:facts"}}},
		{"refused", map[string]error{"bb:facts": denied}, [3][]string{{"bb:facts", "bb:factsdumps"}, {"bb:factsdumps"}, {"bb:factsdumps"}}},
		{"refused, then slow", map[string]error{"bb:facts": denied, "bb:factsdumps": slow},
			[3][]string{{"bb:facts", "bb:factsdumps", "bb:factsos"}, {"bb:factsdumps", "bb:factsos"}, {"bb:factsdumps"}}},
		{"every statement slow", map[string]error{"bb:facts": slow, "bb:factsdumps": slow, "bb:factsos": slow, "bb:factsold": slow},
			[3][]string{{"bb:facts", "bb:factsdumps", "bb:factsos", "bb:factsold"}, {"bb:facts", "bb:factsdumps", "bb:factsos", "bb:factsold"}, {"bb:facts"}}},
	} {
		q := &refusingQ{refuse: c.refuse}
		r := NewRunner(t.TempDir(), ConnConfig{})
		r.q, r.EnabledExtras = q, []string{"facts"}
		for day, want := range c.want {
			if day == 2 {
				q.refuse = nil
			}
			q.asked = nil
			start := time.Date(2026, 12, 27+day, 0, 0, 0, 0, time.UTC).Add(time.Duration(day) * time.Hour)
			for i := range 6 {
				if err := r.tickExtras(context.Background(), context.Background(), start.Add(time.Duration(i)*BaseInterval)); err != nil {
					t.Fatalf("%s: %v", c.name, err)
				}
			}
			if !slices.Equal(q.asked, want) || len(r.ExtrasOff()) > 0 {
				t.Errorf("%s, day %d: asked %v (off %v), want %v", c.name, day+1, q.asked, r.ExtrasOff(), want)
			}
		}
	}
}
