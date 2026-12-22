package cmdtree

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1187: `unravis ops coverage` counted the recorder's own write rhythm of programs and Windows events as holes (52 gaps in an hour on a
// healthy recording, 0 for the host numbers). The process list rides on every round, so processes are judged by it, and Windows events
// are written only when something happened, so their gaps are the host's: the rule of the Coverage window (coverage.JudgeWindow). A
// stretch with no sample at all is still a gap of every type.

// opsRecordRhythm writes one hour of samples, 15 s apart, from 10:00:00 to 11:00:00 (a sample AT 11:00:00 too). Every sample has the host
// numbers and the process list; the selected-program figures (proc10) come every fourth round and Windows events every 5 minutes, their
// own rhythm. With hole, nothing is written after 10:20:00 and before 10:30:00.
func opsRecordRhythm(t *testing.T, hole bool) string {
	t.Helper()
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	holeFrom, holeTo := opsFixT0.Add(20*time.Minute), opsFixT0.Add(30*time.Minute)
	n := 0
	for at := opsFixT0; !at.After(opsFixT0.Add(time.Hour)); at = at.Add(15 * time.Second) {
		i := n
		n++
		if hole && at.After(holeFrom) && at.Before(holeTo) {
			continue
		}
		now = at
		cpu := float64(i % 100)
		s := blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: at, CPU: &cpu}
		s.Procs = []blackbox.ProcRow{{PID: 4242, Name: "w3wp.exe", Threads: 3}}
		if i%4 == 0 {
			s.Proc10 = &blackbox.Proc10Group{}
		}
		if at.Sub(opsFixT0)%(5*time.Minute) == 0 {
			s.Events = &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7, Level: 2, Count: 1, T: at.Add(-5 * time.Second)}}}
		}
		if err := st.Append(s, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBL1187OpsCoverageReadsEachTypesRhythmNotAsHoles(t *testing.T) {
	for name, c := range map[string]struct {
		hole bool
		gaps float64
	}{
		"healthy recording": {false, 0},
		"a real hole":       {true, 1},
	} {
		t.Run(name, func(t *testing.T) {
			e := newOpsEnv(t)
			e.useRecording(opsRecordRhythm(t, c.hole))
			d := bbData(t, e.bbRun("coverage", "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z"))
			types := map[string]map[string]any{}
			for _, dt := range d["dataTypes"].([]any) {
				m := dt.(map[string]any)
				types[m["type"].(string)] = m
			}
			if d["gaps"] != c.gaps {
				t.Errorf("recording gaps %v, want %v", d["gaps"], c.gaps)
			}
			for _, kind := range []string{"host_metrics", "processes", "events"} {
				m := types[kind]
				if m == nil || m["recorded"] != true || m["gaps"] != c.gaps {
					t.Errorf("%s: gaps %v, want %v (%v)", kind, m["gaps"], c.gaps, m)
				}
			}
			// The types this recording never wrote are not recorded and have no gaps.
			for _, kind := range []string{"iis_log", "queue", "redis", "mongo"} {
				if m := types[kind]; m == nil || m["recorded"] != false || m["gaps"] != float64(0) {
					t.Errorf("%s: %v", kind, m)
				}
			}
		})
	}
}
