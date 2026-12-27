package bbsql

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"
)

// olderReader is what a copy of Unravis from before BL-1591 takes on the first line of the readings that got a second one: the keys of a row
// and the most rows. It counts a line with anything else as damaged and loses all of it, so these lists never grow. Something new
// goes on the second line (more.go).
var olderReader = map[string]struct {
	required, optional []string
	rows               int // 0: one object
}{
	"requests": {[]string{"waitType", "tasks", "maxWaitMs", "blocked", "headBlockers", "maxBlockMs"}, []string{"headSessionId", "headQueryHash", "maintOps", "maintMaxPct"}, 256},
	"waits":    {[]string{"waitType", "deltaMs", "deltaTasks"}, nil, 20},
	"grants":   {[]string{"grantsTotal", "grantsWaiting", "grantsRequestedKb", "grantsGrantedKb", "grantsUsedKb", "grantsMaxWaitMs"}, nil, 0},
	"conns":    {[]string{"connsTotal", "connsUser", "connsRunning", "connsSleeping", "connsInTran", "connsIdleTranSec"}, nil, 0},
	"trans":    {[]string{"transOpen", "transOldestSec", "transRollingBack"}, nil, 0},
	"memclerks": {
		[]string{"clerkType", "clerkPagesKb", "clerkVmKb"}, nil, 10},
	"perfctr": {[]string{"k", "v"}, []string{"db"}, 1024},
}

// olderPerfKeys are the counters it knows.
var olderPerfKeys = []string{
	"bm.ple", "bm.hit", "bm.reads", "bm.writes", "bm.lookups", "bm.lazy", "bm.ckpt", "bm.freestall", "bm.readahead", "bm.dbpages",
	"bm.target", "mm.total", "mm.target", "mm.grantpend", "mm.grantout", "mm.workspace", "mm.conn", "mm.optim", "ss.batches", "ss.compiles",
	"ss.recompiles", "ss.autoparam", "ss.autoparamfail", "ss.autoparamsafe", "gs.conns", "gs.blocked", "gs.logouts", "gs.tmpcreate", "gs.tmpactive", "gs.trans",
	"am.fullscans", "am.idxsearch", "am.splits", "am.forwarded", "am.workfiles", "am.worktables", "am.fsscans", "am.escalations", "lk.requests", "lk.waits",
	"lk.timeouts", "lk.deadlocks", "lk.waitms", "lt.waits", "lt.waitms", "tx.tempfree", "tx.vstore", "tx.vgen", "tx.vclean", "tx.longest",
	"tx.snapshots", "er.errors", "db.trans", "db.active", "db.logflush", "db.logbytes", "db.loggrow", "db.logshrink", "db.logpct", "db.datakb",
	"db.logkb", "db.logusedkb",
}

// fullReply is a reply with every column a statement selects and more rows than its reading keeps.
func fullReply(t *testing.T, id string, round int64) []Row {
	t.Helper()
	text := statements[id]
	n := statementCap(text)
	if n > 1 {
		n++
	}
	rows := make([]Row, n)
	for i := range rows {
		rows[i] = Row{}
		for _, col := range outputColumns(t, text) {
			rows[i][col] = int64(1)
		}
		switch id {
		case "bb:requests":
			rows[i]["wait_type"], rows[i]["head_qhash"], rows[i]["rollback_pct"] = "W"+strconv.Itoa(i), "0x0123456789ABCDEF", 40.0
		case "bb:waits":
			rows[i]["wait_type"], rows[i]["wait_time_ms"], rows[i]["waiting_tasks_count"] = "W"+strconv.Itoa(i), int64(1000-i)+10*round, 10+round
			if i < len(WatchedWaits) {
				rows[i]["wait_type"], rows[i]["wait_time_ms"] = WatchedWaits[i], 10*round
			}
			rows[i]["wait_all_ms"], rows[i]["wait_all_tasks"] = 100000+1000*round, 1000+100*round
		case "bb:memclerks":
			rows[i]["clerk_type"], rows[i]["clerk_pages_kb"] = "C"+strconv.Itoa(i), int64(1000-i)
			if i < 2 {
				rows[i]["clerk_type"], rows[i]["clerk_pages_kb"] = []string{ClerkTokenPerm, ClerkXTP}[i], int64(5)
			}
		}
	}
	if id == "bb:perfctr" {
		rows = rows[:0]
		for _, d := range perfDefs {
			kind := map[perfKind]int64{pcRate: pcTypeRate, pcCum: pcTypeValue, pcGauge: pcTypeValue, pcRatio: pcTypeRatio, pcBase: pcTypeBase}[d.kind]
			inst := map[perfInst]string{instNone: "", instTotal: "_Total", instDB: "_Total", instSum: "db"}[d.inst]
			rows = append(rows, Row{"pc_object": d.object, "pc_counter": d.counter, "pc_inst": inst, "pc_db": nil, "pc_value": 100 + round, "pc_type": kind})
		}
	}
	return rows
}

func TestFirstLineIsWhatAnOlderReaderTakes(t *testing.T) {
	samplers := []Sampler{&requestsSampler{}, &waitsSampler{}}
	for _, kind := range []string{"grants", "conns", "trans", "memclerks", "perfctr"} {
		samplers = append(samplers, xbSampler(t, kind))
	}
	at := time.Date(2026, 12, 27, 3, 0, 0, 123456700, time.UTC)
	for _, s := range samplers {
		old := olderReader[s.Kind()]
		var docs []SampleDoc
		for round := range int64(2) { // the second reading has something to subtract from
			payload, cut, err := s.Decode(fullReply(t, s.ID(), round))
			if err != nil {
				t.Fatalf("%s: %v", s.Kind(), err)
			}
			docs = SampleDocs(at, s.Kind(), cut, payload)
		}
		if len(docs) != 2 || docs[0].V != 1 || docs[1].V != 2 || docs[1].Kind != docs[0].Kind || !docs[1].T.Equal(docs[0].T) {
			t.Fatalf("%s: lines %+v", s.Kind(), docs)
		}
		raw, err := json.Marshal(docs[0].Rows)
		if err != nil {
			t.Fatal(err)
		}
		if old.rows == 0 {
			raw = append(append([]byte("["), raw...), ']')
		}
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 || len(rows) > max(old.rows, 1) {
			t.Errorf("%s: %d rows on the first line, an older reader takes %d", s.Kind(), len(rows), old.rows)
		}
		for _, row := range rows {
			for key := range row {
				if !slices.Contains(old.required, key) && !slices.Contains(old.optional, key) {
					t.Fatalf("%s: an older reader refuses the key %s", s.Kind(), key)
				}
			}
			for _, key := range old.required {
				if _, ok := row[key]; !ok {
					t.Fatalf("%s: an older reader misses the key %s", s.Kind(), key)
				}
			}
			if key, ok := row["k"].(string); ok && !slices.Contains(olderPerfKeys, key) {
				t.Errorf("an older reader refuses the counter %s", key)
			}
		}
		if s.Kind() == "perfctr" && len(rows) != len(olderPerfKeys) {
			t.Errorf("perfctr: %d counters on the first line, there were %d", len(rows), len(olderPerfKeys))
		}
	}
}

// Nothing new to say, no second line: the reader knows the largest of no grants without being told.
func TestNoSecondLineWithNothingToSay(t *testing.T) {
	for kind, row := range map[string]Row{
		"grants": xbRow("grants_total", int64(0), "grants_waiting", int64(0), "grants_requested_kb", int64(0), "grants_granted_kb", int64(0), "grants_used_kb", int64(0),
			"grants_max_wait_ms", int64(0), "grants_max_granted_kb", int64(0), "grants_max_requested_kb", int64(0)),
		"conns": xbRow("conns_total", int64(9), "conns_user", int64(8), "conns_running", int64(1), "conns_sleeping", int64(7), "conns_in_tran", int64(0),
			"conns_idle_tran_sec", int64(0), "conns_idle_tran", int64(0)),
		"trans": xbRow("trans_open", int64(0), "trans_oldest_sec", int64(0), "trans_rolling_back", int64(0), "trans_implicit", int64(0)),
	} {
		payload, _, err := xbSampler(t, kind).Decode([]Row{row})
		if err != nil {
			t.Fatal(err)
		}
		if docs := SampleDocs(time.Now(), kind, false, payload); len(docs) != 1 {
			t.Errorf("%s: a second line with nothing new: %+v", kind, docs[1])
		}
	}
	if wholeUpTo(int64(math.MaxInt64), maxWait) == nil {
		t.Error("the largest total a bigint holds must pass")
	}
}
