package cmdtree

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// Whole-incident journeys (BL-1172 item 16, BL-1170): not one command, but the walk an investigator takes from "something was slow" to the
// suspect, through the real command tree over fixture recordings. Each journey derives the next question from the previous answer (a time,
// a hash), so a break between two doors fails here. Four incidents: a blocking chain, a long query after a plan change, a host CPU spike
// with a SQL cause, and the same spike on a server whose SQL collection is turned off.

const (
	incHeadHash  = "0x00AABBCCDDEEFF11" // the head blocker's query, also the long query of the blocking incident
	incSpikeHash = "0x0011223344556677" // the query that burns the CPU in the spike incident
	incPlanA     = "0xAAAA000000000001"
	incPlanB     = "0xBBBB000000000002"
	incSpikeAt   = 40 * time.Minute // minutes after opsFixT0
)

// incidentHost writes an hour of host samples, 20 s apart from 10:00:00: cpu is 12 except for a spike (96) from 10:40:00 to 10:44:40.
func incidentHost(t *testing.T, spike bool) *opsFixture {
	t.Helper()
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 20, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	f := &opsFixture{dir: dir}
	for n, at := 0, opsFixT0; !at.After(opsFixT0.Add(time.Hour)); n, at = n+1, at.Add(20*time.Second) {
		now = at
		cpu := 12.0
		if spike && !at.Before(opsFixT0.Add(incSpikeAt)) && at.Before(opsFixT0.Add(incSpikeAt+5*time.Minute)) {
			cpu = 96
		}
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(n + 1), T: at, CPU: &cpu}, ""); err != nil {
			t.Fatal(err)
		}
		f.times = append(f.times, at)
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return f
}

func incQH(hash, plan string, execs, cpuUs, elapsedUs, maxElapsedUs int64, extra string) string {
	reads := int64(0) // a row with no interval activity (the plan-change row) has no reads either, as the writer emits it
	if execs > 0 {
		reads = 10
	}
	return fmt.Sprintf(`{"qHash":%q,"qPlanHash":%q,"qExecs":%d,"qCpuUs":%d,"qElapsedUs":%d,"qReads":%d,"qExecsCum":%d,"qCpuUsCum":%d,"qElapsedUsCum":%d,"qReadsCum":100,`+
		`"qMaxElapsedUs":%d,"qMaxCpuUs":%d,"qPlanCreated":%d%s}`,
		hash, plan, execs, cpuUs, elapsedUs, reads, execs*10, cpuUs*10, elapsedUs*10, maxElapsedUs, maxElapsedUs/10, opsFixT0.Add(-time.Hour).Unix(), extra)
}

// incWindow is the reader window of an answer: from, to as RFC 3339.
func incWindow(from, to time.Time) (string, string) {
	return from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)
}

// incRowTimes returns the time of every row of an answer, in order.
func incRowTimes(rows []map[string]any) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r["t"].(string))
	}
	return out
}

func incFigures(t *testing.T, e *opsEnv, from, to time.Time, group string) []map[string]any {
	t.Helper()
	f, tt := incWindow(from, to)
	r := e.bbRun("blackbox", f, tt, "--group", group)
	if r.code != 0 {
		t.Fatalf("ops blackbox %s %s..%s: %+v", group, f, tt, r)
	}
	return sqlRowsOf(t, bbData(t, r), group)
}

func noTextLeak(t *testing.T, label string, parts ...any) {
	t.Helper()
	raw, _ := json.Marshal(parts)
	for _, leak := range []string{"queryText", "plan.xml", "SELECT ", "select ", "password", "hunter2", "login"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("%s: the answer holds %q: %.500s", label, leak, raw)
		}
	}
}

// Incident 1: users report a freeze at 10:40. The walk: coverage says SQL is readable and the blocking kind is observed; the blocking answer
// names the head and how long it held the others; the head's query fingerprint is the SAME hash as the longest-running statement of the
// query lines (the join key between two doors), so the suspect is one query with one duration, never its text.
func TestIncidentBlockingFreezeNamesTheHeadAndItsLongQuery(t *testing.T) {
	fx := incidentHost(t, false)
	at := opsFixT0.Add(incSpikeAt)
	writeSQLHour(t, fx.dir, opsFixT0,
		sqlLine(at.Add(15*time.Second), "blocking", `[`+
			`{"bkSpid":10,"bkBlocker":500,"bkWaitType":"LCK_M_X","bkWaitMs":38000,"bkClass":"KEY","bkBlockerQHash":"`+incHeadHash+`"},`+
			`{"bkSpid":20,"bkBlocker":500,"bkWaitType":"LCK_M_S","bkWaitMs":31000,"bkClass":"PAGE","bkBlockerQHash":"`+incHeadHash+`"},`+
			`{"bkSpid":30,"bkBlocker":20,"bkWaitType":"LCK_M_U","bkWaitMs":9000,"bkClass":"KEY"}]`),
		sqlLine(at.Add(30*time.Second), "qhash", `[`+incQH(incHeadHash, incPlanA, 3, 2000, 41_000_000, 41_000_000, `,"qNewRecord":true`)+`]`),
	)
	lastOK := at.Add(time.Minute)
	writeJourneyPublic(t, fx.dir, blackbox.SQLPublic{V: 1, State: "on", LastOK: &lastOK, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow})
	e := newOpsEnv(t)
	e.useRecording(fx.dir)

	// Step 1: can the SQL side be read at all?
	cov := journeySQLRow(t, bbData(t, e.bbRun("coverage", bbFrom, bbTo)))
	if cov["state"] != "observed" || cov["readable"] != true {
		t.Fatalf("step 1, coverage: %v", cov)
	}

	// Step 2: who blocks whom in the incident window?
	rows := incFigures(t, e, at, at.Add(2*time.Minute), "sqlDmv")
	if len(rows) == 0 {
		t.Fatal("step 2: no blocking rows in the incident window")
	}
	f := figuresOf(rows[0], "sqlDmv")
	if f["blocking.heads"] != float64(1) || f["blockingByHead.s500.blocked"] != float64(3) {
		t.Fatalf("step 2: the head (session 500) and its three blocked sessions are missing: %v", f)
	}
	var hash string
	for k := range f {
		if strings.HasPrefix(k, "blockingByHeadQuery.") && strings.HasSuffix(k, ".blocked") {
			hash = strings.TrimSuffix(strings.TrimPrefix(k, "blockingByHeadQuery."), ".blocked")
		}
	}
	if hash != incHeadHash {
		t.Fatalf("step 2: the head's query fingerprint = %q, want %s: %v", hash, incHeadHash, f)
	}

	// Step 3: the fingerprint from step 2 names a statement in the query lines, and that statement ran for 41 s, a new record.
	qrows := incFigures(t, e, at, at.Add(2*time.Minute), "sqlDmv.qhash")
	if len(qrows) == 0 {
		t.Fatal("step 3: no query rows in the incident window")
	}
	qf := figuresOf(qrows[0], "sqlDmv.qhash")
	key := "qhash." + hash + "." + incPlanA
	if qf[key+".qMaxElapsedUs"] != float64(41_000_000) || qf[key+".qNewRecord"] != float64(1) {
		t.Fatalf("step 3: the head's query %s is not the 41 s record in the query lines: %v", hash, qf)
	}
	noTextLeak(t, "blocking incident", rows, qrows)
}

// Incident 2: a query that was fast all morning became slow at 10:40. The walk: the query lines show the plan hash changed at the same
// moment (qPlanChange on the new plan, qPlans 2), and the longest run since is on the new plan. "Plan changed before the slowdown."
func TestIncidentLongQueryAfterAPlanChange(t *testing.T) {
	fx := incidentHost(t, false)
	at := opsFixT0.Add(incSpikeAt)
	writeSQLHour(t, fx.dir, opsFixT0,
		sqlLine(at.Add(-5*time.Minute), "qhash", `[`+incQH(incSpikeHash, incPlanA, 50, 5000, 80_000, 90_000, ``)+`]`),
		// the flip: the new plan has no baseline, so its interval figures are zero and it carries qPlanChange; the old plan is still cached
		sqlLine(at, "qhash", `[`+incQH(incSpikeHash, incPlanB, 0, 0, 0, 0, `,"qPlanChange":true,"qPlans":2`)+`,`+incQH(incSpikeHash, incPlanA, 1, 100, 9_000, 90_000, `,"qPlans":2`)+`]`),
		sqlLine(at.Add(5*time.Minute), "qhash", `[`+incQH(incSpikeHash, incPlanB, 4, 4_000_000, 160_000_000, 44_000_000, `,"qNewRecord":true,"qPlans":2`)+`]`),
	)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)

	// Step 1: the slow minutes: the query lines of the whole window, which plan carried the longest run?
	all := incFigures(t, e, opsFixT0, opsFixT0.Add(time.Hour), "sqlDmv.qhash")
	if len(all) != 3 {
		t.Fatalf("step 1: %d query rows, want 3 (before, flip, slowdown): %v", len(all), incRowTimes(all))
	}
	last := figuresOf(all[2], "sqlDmv.qhash")
	if last["qhash."+incSpikeHash+"."+incPlanB+".qMaxElapsedUs"] != float64(44_000_000) {
		t.Fatalf("step 1: the 44 s run is not on the new plan: %v", last)
	}

	// Step 2: when did that plan appear? The time of the flip row, found by the flag, not by a hard-coded time.
	flipAt := ""
	for _, r := range all {
		f := figuresOf(r, "sqlDmv.qhash")
		if f["qhash."+incSpikeHash+"."+incPlanB+".qPlanChange"] == float64(1) {
			flipAt = r["t"].(string)
			if f["qhash."+incSpikeHash+"."+incPlanB+".qPlans"] != float64(2) {
				t.Errorf("step 2: the flip row must say the query has 2 plans: %v", f)
			}
		}
	}
	want := at.UTC().Format(time.RFC3339)
	if flipAt != want {
		t.Fatalf("step 2: plan change found at %q, want %s (rows %v)", flipAt, want, incRowTimes(all))
	}
	// The flip row has no baseline: it plots no interval figure for the new plan (a reading not taken is absent, never 0).
	for _, r := range all {
		f := figuresOf(r, "sqlDmv.qhash")
		if f["qhash."+incSpikeHash+"."+incPlanB+".qPlanChange"] == float64(1) {
			if _, has := f["qhash."+incSpikeHash+"."+incPlanB+".qCpuUs"]; has {
				t.Errorf("step 2: the plan-change row plots an interval figure: %v", f)
			}
		}
	}
	// Step 3: the flip is before the slowdown (the 44 s record), and before-the-flip rows carry no plan-change flag.
	if flipAt >= all[2]["t"].(string) {
		t.Errorf("step 3: the plan change (%s) is not before the slowdown (%v)", flipAt, all[2]["t"])
	}
	if _, has := figuresOf(all[0], "sqlDmv.qhash")["qhash."+incSpikeHash+"."+incPlanA+".qPlanChange"]; has {
		t.Errorf("step 3: a row before the flip carries a plan-change flag: %v", figuresOf(all[0], "sqlDmv.qhash"))
	}
	noTextLeak(t, "plan change incident", all)
}

// Incident 3: the host CPU hits 96% for five minutes. The walk: the host rows find the spike (time and size), the SQL window of exactly that
// minute names the query that burned the CPU, and the coverage row says the SQL side was readable. The question for the second step comes from
// the first answer.
func TestIncidentHostSpikeWithASQLCause(t *testing.T) {
	fx := incidentHost(t, true)
	at := opsFixT0.Add(incSpikeAt)
	writeSQLHour(t, fx.dir, opsFixT0,
		sqlLine(at.Add(-5*time.Minute), "qhash", `[`+incQH("0x00000000000000FF", incPlanA, 100, 8000, 90_000, 20_000, ``)+`]`),
		sqlLine(at.Add(2*time.Minute), "qhash", `[`+incQH(incSpikeHash, incPlanA, 12, 270_000_000, 275_000_000, 30_000_000, ``)+`]`),
		sqlLine(at.Add(2*time.Minute), "waits", `[{"waitType":"SOS_SCHEDULER_YIELD","deltaMs":240000,"deltaTasks":9000}]`),
	)
	lastOK := at.Add(10 * time.Minute)
	writeJourneyPublic(t, fx.dir, blackbox.SQLPublic{V: 1, State: "on", LastOK: &lastOK, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow})
	e := newOpsEnv(t)
	e.useRecording(fx.dir)

	// Step 1: the host answer: where is cpu highest?
	rows := bbRows(bbData(t, e.bbRun("blackbox", bbFrom, "2026-12-01T11:00:00Z", "--group", "cpu")))
	peak, peakAt := -1.0, ""
	for _, r := range rows {
		if c := cpuOf(t, r); c > peak {
			peak, peakAt = c, r["t"].(string)
		}
	}
	if peak != 96 {
		t.Fatalf("step 1: peak cpu %v, want 96", peak)
	}
	pt, err := time.Parse(time.RFC3339, peakAt)
	if err != nil || pt.Before(at) || !pt.Before(at.Add(5*time.Minute)) {
		t.Fatalf("step 1: the peak (%q) is not inside the spike", peakAt)
	}

	// Step 2: the SQL answer for the spike's own five minutes names the cost: which query, how much CPU.
	qrows := incFigures(t, e, at, at.Add(5*time.Minute), "sqlDmv.qhash")
	if len(qrows) != 1 {
		t.Fatalf("step 2: %d query rows inside the spike, want 1 (the quiet query ran before it): %v", len(qrows), incRowTimes(qrows))
	}
	f := figuresOf(qrows[0], "sqlDmv.qhash")
	if f["qhash."+incSpikeHash+"."+incPlanA+".qCpuUs"] != float64(270_000_000) {
		t.Fatalf("step 2: the query that burned the cpu is missing: %v", f)
	}
	// Step 3: the waits of the same minutes agree (CPU-bound, not blocked), and the SQL coverage was readable.
	waits := incFigures(t, e, at, at.Add(5*time.Minute), "sqlDmv")
	if len(waits) == 0 {
		t.Fatal("step 3: no wait rows inside the spike")
	}
	raw, _ := json.Marshal(waits)
	if !strings.Contains(string(raw), "SOS_SCHEDULER_YIELD") {
		t.Errorf("step 3: the cpu wait is missing: %s", raw)
	}
	if cov := journeySQLRow(t, bbData(t, e.bbRun("coverage", bbFrom, "2026-12-01T11:00:00Z"))); cov["state"] != "observed" {
		t.Errorf("step 3: coverage = %v", cov)
	}
	noTextLeak(t, "spike incident", qrows, waits)
}

// Incident 4: the same spike on a server whose SQL collection is turned off. The host answer still finds the spike; the SQL answer must not
// look like "SQL was fine": the coverage row says disabled and why, and the SQL rows are absent, never an empty success.
func TestIncidentHostSpikeWhenSQLIsTurnedOff(t *testing.T) {
	fx := incidentHost(t, true)
	writeJourneyPublic(t, fx.dir, blackbox.SQLPublic{V: 1, State: "off", SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow})
	e := newOpsEnv(t)
	e.useRecording(fx.dir)

	rows := bbRows(bbData(t, e.bbRun("blackbox", bbFrom, "2026-12-01T11:00:00Z", "--group", "cpu")))
	peak := 0.0
	for _, r := range rows {
		if c := cpuOf(t, r); c > peak {
			peak = c
		}
	}
	if peak != 96 {
		t.Fatalf("step 1: the host spike must still be found, peak %v", peak)
	}
	cov := journeySQLRow(t, bbData(t, e.bbRun("coverage", bbFrom, "2026-12-01T11:00:00Z")))
	if cov["state"] != "disabled" || cov["readable"] != false {
		t.Fatalf("step 2: coverage must say SQL is disabled and unreadable: %v", cov)
	}
	if say, _ := cov["say"].(string); say == "" {
		t.Errorf("step 2: the answer has no plain sentence: %v", cov)
	}
	for _, g := range []string{"sqlDmv", "sqlDmv.qhash"} {
		if got := incFigures(t, e, opsFixT0, opsFixT0.Add(time.Hour), g); len(got) != 0 {
			t.Errorf("step 3: %s returned %d rows from a server that records no SQL", g, len(got))
		}
	}
}
