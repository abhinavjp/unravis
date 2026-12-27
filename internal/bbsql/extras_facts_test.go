package bbsql

import (
	"context"
	"encoding/json"
	"errors"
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
	if _, err = decode("f_ifi", int64(2)); err == nil {
		t.Error("a flag of 2 was accepted")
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
	row["fdb_delayed_dur"] = int64(3)
	if _, _, err := xbSampler(t, "factsdb").Decode([]Row{row}); err == nil {
		t.Error("a delayed durability of 3 was accepted")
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
		{FactsCfg{ID: 1543, Value: 16, Set: set(512)}, true, true},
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
	for _, id := range factsStepIDs[2:] {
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
			return []Row{factsRow()}, nil
		}
	}
	return nil, errors.New("not a facts statement")
}

// A refused view or a missing column moves the reading to the simpler statement at the next tick; the kind is never switched off for it,
// and the last statement keeps the ordinary failure handling.
func TestFactsStepDown(t *testing.T) {
	denied, missing := mssql.Error{Number: 300, Message: "VIEW SERVER SECURITY STATE permission was denied"}, mssql.Error{Number: 207, Message: "Invalid column name"}
	for _, c := range []struct {
		name   string
		refuse map[string]error
		ticks  int
		want   []string
		off    bool
	}{
		{"all allowed", nil, 3, []string{"bb:facts"}, false},
		{"view refused", map[string]error{"bb:facts": denied}, 3, []string{"bb:facts", "bb:factsos"}, false},
		{"SQL Server 2016 RTM", map[string]error{"bb:facts": missing, "bb:factsos": missing}, 4, []string{"bb:facts", "bb:factsos", "bb:factsold"}, false},
		{"no rights at all", map[string]error{"bb:facts": denied, "bb:factsos": denied, "bb:factsold": denied}, 5, []string{"bb:facts", "bb:factsos", "bb:factsold"}, true},
	} {
		q := &refusingQ{refuse: c.refuse}
		r := NewRunner(t.TempDir(), ConnConfig{})
		r.q, r.EnabledExtras = q, []string{"facts"}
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
	// A statement that only times out is given a few tries first.
	s, run := &factsSampler{}, &extraRun{}
	slow := &Error{CodeTimeout, "slow"}
	for i := range stepsDownAfter {
		run.fails = i
		if got := stepsDown(context.Background(), s, run, slow); got != (i == stepsDownAfter-1) {
			t.Errorf("failure %d: stepped %v", i+1, got)
		}
	}
	if stepsDown(context.Background(), s, run, &Error{CodeNetwork, "gone"}) || stepsDown(context.Background(), s, run, ErrTooManyRights) {
		t.Error("a failure of the instance moved the statement")
	}
}
