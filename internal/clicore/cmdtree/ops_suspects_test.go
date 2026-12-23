package cmdtree

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1178: `unravis ops suspects` over fixture recordings, through the real command tree: the server itself names what it saw, never
// rules out what it could not read, and prints no name the host wrote unless asked.

func opsSuspects(t *testing.T, e *opsEnv, from, to time.Time, more ...string) (map[string]map[string]any, map[string]any) {
	t.Helper()
	f, tt := incWindow(from, to)
	r := e.bbRun("suspects", f, tt, more...)
	if r.code != 0 {
		t.Fatalf("ops suspects: %+v", r)
	}
	data := bbData(t, r)
	out := map[string]map[string]any{}
	for _, s := range data["suspects"].([]any) {
		m := s.(map[string]any)
		out[m["id"].(string)] = m
	}
	if len(out) != 15 {
		t.Fatalf("%d suspects, want all 15: %v", len(out), data)
	}
	return out, data
}

func TestBL1178OpsSuspectsNamesTheBlockingHeadByItsQueryFingerprint(t *testing.T) {
	fx := incidentHost(t, true)
	at := opsFixT0.Add(incSpikeAt)
	writeSQLHour(t, fx.dir, opsFixT0,
		sqlLine(at.Add(15*time.Second), "blocking", `[{"bkSpid":10,"bkBlocker":500,"bkWaitType":"LCK_M_X","bkWaitMs":38000,"bkClass":"KEY","bkBlockerQHash":"`+incHeadHash+`"}]`),
	)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	got, data := opsSuspects(t, e, at, at.Add(5*time.Minute))
	if got["hostCpu"]["verdict"] != "named" {
		t.Errorf("the 96%% spike is not named: %v", got["hostCpu"])
	}
	if got["sqlBlocking"]["verdict"] != "named" || got["sqlBlocking"]["key"] != incHeadHash {
		t.Errorf("blocking must be named with the head's fingerprint: %v", got["sqlBlocking"])
	}
	if data["textLeftOut"] != false {
		t.Errorf("nothing here was written by the host: %v", data)
	}
	noTextLeak(t, "ops suspects", data)
}

func TestBL1178OpsSuspectsNeverRulesOutSQLThatWasNotRecorded(t *testing.T) {
	fx := incidentHost(t, true)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	at := opsFixT0.Add(incSpikeAt)
	got, data := opsSuspects(t, e, at, at.Add(5*time.Minute))
	for _, id := range []string{"sqlBlocking", "sqlPlanChange", "sqlQueryCost", "sqlDeadlock", "redis", "mongo"} {
		if got[id]["verdict"] != "cannot_tell" {
			t.Errorf("%s was not recorded, verdict = %v", id, got[id]["verdict"])
		}
	}
	if ws, _ := data["warnings"].([]any); len(ws) == 0 {
		t.Errorf("the answer does not say SQL samples are missing: %v", data)
	}
}

func TestBL1178OpsSuspectsKeepsHostNamesOutUnlessAsked(t *testing.T) {
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 20, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	for n, at := 0, opsFixT0; !at.After(opsFixT0.Add(time.Hour)); n, at = n+1, at.Add(20*time.Second) {
		now = at
		cpu, used := 12.0, 1.0
		if !at.Before(opsFixT0.Add(incSpikeAt)) && at.Before(opsFixT0.Add(incSpikeAt+5*time.Minute)) {
			cpu, used = 96, 90
		}
		var procs []blackbox.ProcRow
		if err := json.Unmarshal([]byte(fmt.Sprintf(`[{"name":"CustomerPayroll.exe","cpuPct":%v}]`, used)), &procs); err != nil {
			t.Fatal(err)
		}
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(n + 1), T: at, CPU: &cpu, Procs: procs}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	e := newOpsEnv(t)
	e.useRecording(dir)
	at := opsFixT0.Add(incSpikeAt)

	_, data := opsSuspects(t, e, at, at.Add(5*time.Minute))
	raw, _ := json.Marshal(data)
	if strings.Contains(string(raw), "CustomerPayroll") || data["textLeftOut"] != true {
		t.Errorf("a process name must be left out and said so: %s", raw)
	}
	got, _ := opsSuspects(t, e, at, at.Add(5*time.Minute), "--include-text")
	cpu, _ := json.Marshal(got["hostCpu"])
	if !strings.Contains(string(cpu), "CustomerPayroll") || !strings.Contains(string(cpu), `"untrusted":true`) {
		t.Errorf("--include-text must give the name marked untrusted: %s", cpu)
	}
}

func TestBL1178OpsSuspectsRefusesAWindowItCannotRead(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(incidentHost(t, false).dir)
	for _, c := range [][]string{
		{"2026-12-01T00:00:00Z", "2026-12-01T07:00:00Z"},
		{"2026-12-01T10:00:00Z", "2026-12-01T10:30:00Z", "--compare-from", "2026-12-01T10:15:00Z", "--compare-to", "2026-12-01T10:45:00Z"},
		{"2026-12-01T10:00:00Z", "2026-12-01T10:30:00Z", "--compare-from", "2026-12-01T09:00:00Z"},
	} {
		if r := e.bbRun("suspects", c[0], c[1], c[2:]...); r.code != 2 {
			t.Errorf("%v: code %d, want 2: %+v", c, r.code, r)
		}
	}
}
