package cmdtree

import (
	"context"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
)

// BL-1187 review: `unravis ops coverage` and the Coverage window (coverage.JudgeWindow, fed as the window route feeds it, by
// coverage.SampleKinds) must count the same gaps per type on the same recording: the same hole limit (coverage.HoleLimit, at least 5
// minutes for a type not written every round), processes judged only by the process list, and events taking the host's gaps whenever the
// host was recorded, also when no event was written. The window route's own code is run on the same recording by
// TestBL1187CoverageWindowRouteCountsTheSameGapsAsOpsCoverage (internal/server/blackbox_coverage_bl1187_test.go), which writes it
// with the same shapes and wants the same gaps; keep the two fixtures and tables equal.

// bl1187Shape says what each sample of an hour at 15 s carries.
type bl1187Shape struct {
	procList   bool // the process list on every round
	events     bool // a Windows event every 5 minutes
	hostHole   bool // no sample at all after 10:40:00 and before 10:50:00
	redisHole  bool // no Redis reading after 10:10:00 and before 10:18:00 (8 minutes)
	queueEvery bool // the queue counters every 60 s
	hostSlow   int  // this many samples from 10:30:00 on have a host read that was slow (blackbox.MissingHostSlow) and no host numbers
}

// opsRecordBL1187 writes 10:00:00 to 11:00:00 at 15 s. Every sample has the host numbers; the selected-program figures (proc10) come every
// fourth round, Redis every 60 s and the IIS log every 45 s (both slower than twice the interval, so not written every round).
func opsRecordBL1187(t *testing.T, sh bl1187Shape) string {
	t.Helper()
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	between := func(at time.Time, a, b time.Duration) bool {
		return at.After(opsFixT0.Add(a)) && at.Before(opsFixT0.Add(b))
	}
	n := 0
	for at := opsFixT0; !at.After(opsFixT0.Add(time.Hour)); at = at.Add(15 * time.Second) {
		i := n
		n++
		if sh.hostHole && between(at, 40*time.Minute, 50*time.Minute) {
			continue
		}
		now = at
		off := at.Sub(opsFixT0)
		cpu := float64(i % 100)
		s := blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: at, CPU: &cpu}
		if slow := off - 30*time.Minute; slow >= 0 && slow < time.Duration(sh.hostSlow)*15*time.Second {
			s.CPU, s.Missing = nil, []string{blackbox.MissingHostSlow}
		}
		if sh.procList {
			s.Procs = []blackbox.ProcRow{{PID: 4242, Name: "w3wp.exe", Threads: 3}}
		}
		if i%4 == 0 {
			s.Proc10 = &blackbox.Proc10Group{}
		}
		if sh.events && off%(5*time.Minute) == 0 {
			s.Events = &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7, Level: 2, Count: 1, T: at.Add(-5 * time.Second)}}}
		}
		if off%time.Minute == 0 && (!sh.redisHole || !between(at, 10*time.Minute, 18*time.Minute)) {
			s.Redis = &blackbox.RedisGroup{}
		}
		if off%(45*time.Second) == 0 {
			s.IISLog = &blackbox.IISLogGroup{}
		}
		if sh.queueEvery && off%time.Minute == 0 {
			s.HTTP = &blackbox.HTTPGroup{}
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

// bl1187WindowGaps judges the window 10:00 to 11:00 of the recording the ops environment points at, as the Coverage window route does
// (internal/server bbCoverageTimes: the record times of each kind by coverage.SampleKinds, then coverage.JudgeWindow), and gives each
// kind's missing stretches (the window's gaps) and state.
func bl1187WindowGaps(t *testing.T) (map[string]int, map[string]coverage.WindowState) {
	t.Helper()
	ctx := context.Background()
	rec, e := openRecording(ctx)
	if e != nil {
		t.Fatal(e)
	}
	from, to := opsFixT0, opsFixT0.Add(time.Hour)
	samples, rep, err := blackbox.ReadSamples(ctx, rec.src, rec.m, from, to)
	if err != nil || rep.Limited || rep.Capped || len(rep.Dropped) > 0 || len(rep.Corrupt) > 0 {
		t.Fatalf("read: %v %+v", err, rep)
	}
	times := map[string][]int64{}
	var all []int64
	for i := range samples {
		all = append(all, samples[i].T.UnixMilli())
		for _, kind := range coverage.SampleKinds(&samples[i]) {
			times[kind] = append(times[kind], samples[i].T.UnixMilli())
		}
	}
	res := coverage.JudgeWindow(coverage.WindowInput{From: from, To: to, Now: opsFixNow, Earliest: rec.m.FirstSample,
		IntervalSeconds: rec.m.CadenceSeconds(), Times: times, SampleTimes: all})
	gaps, states := map[string]int{}, map[string]coverage.WindowState{}
	for _, k := range res.Kinds {
		gaps[k.Type] = len(k.Missing) + k.MissingMore
		states[k.Type] = k.State
	}
	return gaps, states
}

func TestBL1187OpsCoverageAgreesWithCoverageWindowPerType(t *testing.T) {
	for name, c := range map[string]struct {
		shape bl1187Shape
		// want is the gaps per recorded type; a type left out is not recorded (ops: recorded false, gaps 0; window: not-recorded),
		// except events, which always has the host's gaps; eventsRecorded is whether an event was written in the window.
		want           map[string]int
		eventsRecorded bool
	}{
		"healthy, Redis and IIS log slower than the interval": {
			bl1187Shape{procList: true, events: true, queueEvery: true},
			map[string]int{"host_metrics": 0, "processes": 0, "events": 0, "redis": 0, "iis_log": 0, "queue": 0}, true,
		},
		"process list off, programs selected, no event": {
			bl1187Shape{},
			map[string]int{"host_metrics": 0, "events": 0, "redis": 0, "iis_log": 0}, false,
		},
		"a host hole and an 8 minute Redis hole": {
			bl1187Shape{procList: true, hostHole: true, redisHole: true},
			map[string]int{"host_metrics": 1, "processes": 1, "events": 1, "redis": 2, "iis_log": 1}, false,
		},
		// One round whose host read was slow: the window skips it for host_metrics, ops coverage counts every sample, and the 30 s
		// stretch it leaves is within the hole limit, so both say 0.
		"one slow host read": {
			bl1187Shape{procList: true, events: true, hostSlow: 1},
			map[string]int{"host_metrics": 0, "processes": 0, "events": 0, "redis": 0, "iis_log": 0}, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newOpsEnv(t)
			e.useRecording(opsRecordBL1187(t, c.shape))
			d := bbData(t, e.bbRun("coverage", "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z"))
			types := map[string]map[string]any{}
			for _, dt := range d["dataTypes"].([]any) {
				m := dt.(map[string]any)
				types[m["type"].(string)] = m
			}
			winGaps, winStates := bl1187WindowGaps(t)
			if d["gaps"] != float64(c.want["host_metrics"]) {
				t.Errorf("recording gaps %v, want %d", d["gaps"], c.want["host_metrics"])
			}
			// sql has its own rule (the SQL service's files) and this recording has none: it is not compared here.
			for _, kind := range []string{"host_metrics", "processes", "events", "iis_log", "queue", "services", "redis", "mongo"} {
				m := types[kind]
				if m == nil {
					t.Fatalf("%s: not listed", kind)
				}
				want, recorded := c.want[kind]
				if kind == "events" {
					recorded = c.eventsRecorded
				}
				if m["recorded"] != recorded {
					t.Errorf("%s: recorded %v, want %v", kind, m["recorded"], recorded)
				}
				if m["gaps"] != float64(want) {
					t.Errorf("%s: ops gaps %v, want %d", kind, m["gaps"], want)
				}
				if !recorded && kind != "events" {
					if winStates[kind] != coverage.WindowNotRecorded {
						t.Errorf("%s: window state %s, want %s", kind, winStates[kind], coverage.WindowNotRecorded)
					}
					continue
				}
				if winGaps[kind] != want {
					t.Errorf("%s: window gaps %d, ops gaps %v: they must agree (want %d)", kind, winGaps[kind], m["gaps"], want)
				}
			}
		})
	}
}

// Events with no event written but the host recorded read recorded false with the host's gaps, which can be above 0: the help and the
// schema say so, and this pins it.
func TestBL1187OpsCoverageEventsNotRecordedCarryTheHostsGaps(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(opsRecordBL1187(t, bl1187Shape{procList: true, hostHole: true}))
	d := bbData(t, e.bbRun("coverage", "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z"))
	for _, dt := range d["dataTypes"].([]any) {
		m := dt.(map[string]any)
		if m["type"] != "events" {
			continue
		}
		if m["recorded"] != false || m["gaps"] != float64(1) || m["first"] != nil || m["last"] != nil {
			t.Errorf("events %v: want recorded false, gaps 1 (the host's), no first or last", m)
		}
		if d["gaps"] != float64(1) {
			t.Errorf("host gaps %v, want 1", d["gaps"])
		}
		return
	}
	t.Fatal("events not listed")
}

// Two rounds in a row whose host read was slow: both skip them for host_metrics (a 45 s stretch, one gap, which events copy), while the
// rows still count every sample. The other types agree.
func TestBL1187SlowHostReadsAreSkippedByOpsCoverageAsByTheWindow(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(opsRecordBL1187(t, bl1187Shape{procList: true, events: true, hostSlow: 2}))
	d := bbData(t, e.bbRun("coverage", "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z"))
	ops := map[string]map[string]any{}
	for _, dt := range d["dataTypes"].([]any) {
		m := dt.(map[string]any)
		ops[m["type"].(string)] = m
	}
	winGaps, _ := bl1187WindowGaps(t)
	for kind, want := range map[string]int{"host_metrics": 1, "events": 1, "processes": 0, "redis": 0, "iis_log": 0} {
		if ops[kind]["gaps"] != float64(want) || winGaps[kind] != want {
			t.Errorf("%s: ops gaps %v, window gaps %d; want %d", kind, ops[kind]["gaps"], winGaps[kind], want)
		}
	}
	if ops["host_metrics"]["rows"] != float64(240) {
		t.Errorf("rows %v: every sample is still counted", ops["host_metrics"]["rows"])
	}
}

// A window that starts before the recording: the minutes before the first sample are a gap, as in the window, and the retention block
// says where the recording starts.
func TestBL1187OpsCoverageCountsTheTimeBeforeTheRecording(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(opsRecordBL1187(t, bl1187Shape{procList: true}))
	d := bbData(t, e.bbRun("coverage", "2026-12-01T09:00:00Z", "2026-12-01T11:00:00Z"))
	if d["gaps"] != float64(1) {
		t.Errorf("gaps %v, want 1: the hour before the recording began", d["gaps"])
	}
	ret, _ := d["retention"].(map[string]any)
	if ret == nil || ret["earliest"] != "2026-12-01T10:00:00Z" || ret["limitedBy"] == nil || ret["bytes"] == nil {
		t.Errorf("retention %v", d["retention"])
	}
}

// The window's hole limit is the one ops coverage counts with: twice the interval for a type written every round, at least 5 minutes for
// one that is not.
func TestBL1187HoleLimitIsTheWindowsLimit(t *testing.T) {
	for _, c := range []struct {
		typ      string
		interval int
		want     time.Duration
	}{
		{"host_metrics", 15, 30 * time.Second},
		{"processes", 15, 30 * time.Second},
		{"redis", 15, 5 * time.Minute},
		{"iis_log", 15, 5 * time.Minute},
		{"queue", 15, 5 * time.Minute},
		{"services", 15, 5 * time.Minute},
		{"mongo", 15, 5 * time.Minute},
		{"redis", 300, 10 * time.Minute},
		{"host_metrics", 0, 30 * time.Second},
	} {
		if got := coverage.HoleLimit(c.typ, c.interval); got != c.want {
			t.Errorf("HoleLimit(%s, %d) = %s, want %s", c.typ, c.interval, got, c.want)
		}
	}
}
