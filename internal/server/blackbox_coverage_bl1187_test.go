package server

import (
	"context"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
)

// BL-1187: the Coverage window route's own code (bbJudgeCoverageSpan: bbCoverageTimes, then coverage.JudgeWindow) counts the gaps per type
// that `unravis ops coverage` counts on the same recording. The fixture and the wanted gaps are those of
// TestBL1187OpsCoverageAgreesWithCoverageWindowPerType (internal/clicore/cmdtree/ops_coverage_bl1187_window_test.go); keep the two equal.

var bl1187T0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// bl1187Shape says what each sample of an hour at 15 s carries (the same fields as the cmdtree test's).
type bl1187Shape struct {
	procList   bool // the process list on every round
	events     bool // a Windows event every 5 minutes
	hostHole   bool // no sample at all after 10:40:00 and before 10:50:00
	redisHole  bool // no Redis reading after 10:10:00 and before 10:18:00 (8 minutes)
	queueEvery bool // the queue counters every 60 s
	hostSlow   int  // this many samples from 10:30:00 on have a host read that was slow (blackbox.MissingHostSlow) and no host numbers
}

// bl1187Record writes 10:00:00 to 11:00:00 at 15 s, as opsRecordBL1187 does in the cmdtree test.
func bl1187Record(t *testing.T, sh bl1187Shape) string {
	t.Helper()
	dir := t.TempDir()
	now := bl1187T0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	between := func(at time.Time, a, b time.Duration) bool {
		return at.After(bl1187T0.Add(a)) && at.Before(bl1187T0.Add(b))
	}
	n := 0
	for at := bl1187T0; !at.After(bl1187T0.Add(time.Hour)); at = at.Add(15 * time.Second) {
		i := n
		n++
		if sh.hostHole && between(at, 40*time.Minute, 50*time.Minute) {
			continue
		}
		now = at
		off := at.Sub(bl1187T0)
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

// bl1187Judge runs the route's per-span code on the recording in dir for 10:00 to 11:00 and gives each kind's gaps (missing stretches)
// and state, and the record times the route collected for the host and for every sample.
func bl1187Judge(t *testing.T, dir string) (gaps map[string]int, states map[string]coverage.WindowState, hostTimes, sampleTimes int) {
	t.Helper()
	ctx := context.Background()
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	rd, err := blackbox.ProbeSource(ctx, src, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	span := coverage.Span{From: bl1187T0, To: bl1187T0.Add(time.Hour)}
	res := bbJudgeCoverageSpan(ctx, src, rd.Manifest, span, now, false, nil)
	gaps, states = map[string]int{}, map[string]coverage.WindowState{}
	for _, k := range res.Kinds {
		gaps[k.Type] = len(k.Missing) + k.MissingMore
		states[k.Type] = k.State
	}
	times, truncated, _ := bbCoverageTimes(ctx, src, rd.Manifest, span.From, span.To)
	if truncated {
		t.Fatal("the read was cut")
	}
	return gaps, states, len(times.Kinds[coverage.TypeHost]), len(times.Samples)
}

func TestBL1187CoverageWindowRouteCountsTheSameGapsAsOpsCoverage(t *testing.T) {
	for name, c := range map[string]struct {
		shape bl1187Shape
		// want is the gaps per recorded type, the same as the cmdtree test wants of ops coverage; a type left out is not recorded,
		// except events, which takes the host's gaps.
		want map[string]int
		// skipped is how many samples the window leaves out of host_metrics (a host read that was slow or busy).
		skipped int
	}{
		"healthy, Redis and IIS log slower than the interval": {
			bl1187Shape{procList: true, events: true, queueEvery: true},
			map[string]int{"host_metrics": 0, "processes": 0, "events": 0, "redis": 0, "iis_log": 0, "queue": 0}, 0,
		},
		"process list off, programs selected, no event": {
			bl1187Shape{},
			map[string]int{"host_metrics": 0, "events": 0, "redis": 0, "iis_log": 0}, 0,
		},
		"a host hole and an 8 minute Redis hole": {
			bl1187Shape{procList: true, hostHole: true, redisHole: true},
			map[string]int{"host_metrics": 1, "processes": 1, "events": 1, "redis": 2, "iis_log": 1}, 0,
		},
		// The window skips the slow round for host_metrics (ops coverage counts every sample); the 30 s stretch it leaves is within the
		// hole limit, so both say 0.
		"one slow host read": {
			bl1187Shape{procList: true, events: true, hostSlow: 1},
			map[string]int{"host_metrics": 0, "processes": 0, "events": 0, "redis": 0, "iis_log": 0}, 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			gaps, states, hostTimes, sampleTimes := bl1187Judge(t, bl1187Record(t, c.shape))
			if sampleTimes-hostTimes != c.skipped {
				t.Errorf("host records %d of %d samples: want %d skipped", hostTimes, sampleTimes, c.skipped)
			}
			for _, kind := range []string{"host_metrics", "processes", "events", "iis_log", "queue", "services", "redis", "mongo"} {
				want, recorded := c.want[kind]
				if !recorded && kind != "events" {
					if states[kind] != coverage.WindowNotRecorded {
						t.Errorf("%s: state %s, want %s", kind, states[kind], coverage.WindowNotRecorded)
					}
					continue
				}
				if gaps[kind] != want {
					t.Errorf("%s: window gaps %d, want %d (what ops coverage counts)", kind, gaps[kind], want)
				}
			}
		})
	}
}

// Two slow host reads in a row: the window skips both for host_metrics, so it counts a 45 s stretch as one gap and events copy it; ops
// coverage counts every sample and says 0 (TestBL1187SlowHostReadsOpsCountsEverySampleWindowSkipsThem pins its side). The documented
// difference.
func TestBL1187CoverageWindowRouteSkipsSlowHostReads(t *testing.T) {
	gaps, _, hostTimes, sampleTimes := bl1187Judge(t, bl1187Record(t, bl1187Shape{procList: true, events: true, hostSlow: 2}))
	if sampleTimes-hostTimes != 2 {
		t.Errorf("host records %d of %d samples: want 2 skipped", hostTimes, sampleTimes)
	}
	for kind, want := range map[string]int{"host_metrics": 1, "events": 1, "processes": 0, "redis": 0, "iis_log": 0} {
		if gaps[kind] != want {
			t.Errorf("%s: window gaps %d, want %d", kind, gaps[kind], want)
		}
	}
}
