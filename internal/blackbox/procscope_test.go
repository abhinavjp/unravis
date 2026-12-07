package blackbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// scopeProc is one process of a scripted round; its figures depend on the pid and
// the round only, so a process that keeps its pid but changes its #N name keeps
// its figures (as a real one does).
type scopeProc struct {
	name  string
	pid   int
	start int64
}

// scopeFake is a scripted CounterSource. Unscoped it reads every metric of every
// process (the old all-instance wildcard). Scoped it reads the identity counters
// of every process and the metrics of the instances in scope only, and a handle
// added after round k is valid from round k+1, as a primed PDH handle is.
type scopeFake struct {
	metrics []string
	procs   []scopeProc
	round   int
	capable bool // implements the scope (Scoped() reports true while on)
	on      bool
	inScope map[string]bool
	failSet bool
	rounds  [][]CounterReading
}

func (f *scopeFake) value(p scopeProc, counter string) float64 {
	switch counter {
	case "ID Process":
		return float64(p.pid)
	case "Elapsed Time":
		return elapsedFor(p.start) + 15*float64(f.round)
	}
	k := 0
	for i, m := range f.metrics {
		if m == counter {
			k = i + 1
		}
	}
	return float64(p.pid%7+k) * float64(f.round+1) * 3 // grows, never resets
}

// instances lists the readings (or paths) the source holds under its current scope.
func (f *scopeFake) each(fn func(p scopeProc, counter string)) {
	for _, p := range f.procs {
		for _, c := range []string{"ID Process", "Elapsed Time"} {
			fn(p, c)
		}
		if f.on && !f.inScope[p.name] {
			continue
		}
		for _, c := range f.metrics {
			fn(p, c)
		}
	}
}

func (f *scopeFake) Collect() ([]CounterReading, error) {
	var out []CounterReading
	f.each(func(p scopeProc, c string) { out = append(out, proc10Reading(p.name, c, f.value(p, c))) })
	f.rounds = append(f.rounds, out)
	return out, nil
}

func (f *scopeFake) Paths() []string {
	var out []string
	f.each(func(p scopeProc, c string) { out = append(out, proc10Path(p.name, c)) })
	return out
}

func (f *scopeFake) Close() error            { return nil }
func (f *scopeFake) RefreshInstances() error { return nil }
func (f *scopeFake) Scoped() bool            { return f.capable && f.on }
func (f *scopeFake) SetScoped(on bool) {
	f.on = on
	f.inScope = map[string]bool{}
}
func (f *scopeFake) SetMetricInstances(set map[string]bool) (bool, error) {
	if f.failSet {
		return false, errors.New("scripted add failure")
	}
	f.inScope = map[string]bool{}
	for k := range set {
		f.inScope[k] = true
	}
	return true, nil
}

// scopeProcs: rounds 0..13. "svc" (pid 100, not a target) exits after round 6, so
// svc#1 (pid 200) becomes "svc" and svc#2 (pid 300) becomes "svc#1" at round 7,
// where the process set is reported changed. "other" (pid 400) is never a target.
func scopeProcs(round int) []scopeProc {
	if round <= 6 {
		return []scopeProc{{"svc", 100, 500}, {"svc#1", 200, 600}, {"svc#2", 300, 700}, {"other", 400, 800}}
	}
	return []scopeProc{{"svc", 200, 600}, {"svc#1", 300, 700}, {"other", 400, 800}}
}

var scopeTargets = []ResolvedTarget{
	{Key: "t:b", PID: 200, Start: 600, Runtime: 2},
	{Key: "t:c", PID: 300, Start: 700, Runtime: 2},
}

// scopeRun drives one group kind over the script and returns, per round, the JSON
// row of each target key.
func scopeRun(t *testing.T, kind string, f *scopeFake) []map[string]map[string]any {
	t.Helper()
	changed := func() bool { return f.round == 7 }
	deps := GroupDeps{Source: f, Cores: 4, Targets: func() []ResolvedTarget { return scopeTargets }, ProcessSetChanged: changed}
	var g Group
	var err error
	if kind == "proc10" {
		f.metrics = proc10MetricCounters
		f.procs = scopeProcs(0)
		g, err = newProc10Group(deps)
	} else {
		f.metrics = procIOMetricCounters
		f.procs = scopeProcs(0)
		g, err = newProcIOGroup(deps)
	}
	if err != nil {
		t.Fatal(err)
	}
	var all []map[string]map[string]any
	for r := 0; r < 14; r++ {
		f.round = r
		f.procs = scopeProcs(r)
		v, err := g.Collect(time.Unix(1000+15*int64(r), 0), 15)
		if err != nil {
			t.Fatalf("%s round %d: %v", kind, r, err)
		}
		var raw []byte
		switch x := v.(type) {
		case *Proc10Group:
			raw, _ = json.Marshal(x.Targets)
		case *ProcIOGroup:
			raw, _ = json.Marshal(x.Targets)
		}
		rows := map[string]map[string]any{}
		if raw != nil {
			var list []map[string]any
			if err := json.Unmarshal(raw, &list); err != nil {
				t.Fatal(err)
			}
			for _, m := range list {
				rows[fmt.Sprint(m["target"])] = m
			}
		}
		all = append(all, rows)
	}
	return all
}

func TestProcScopeRowsEqualAllInstanceRead(t *testing.T) {
	for _, kind := range []string{"proc10", "procIO"} {
		t.Run(kind, func(t *testing.T) {
			old := &scopeFake{}
			oldRows := scopeRun(t, kind, old)
			nu := &scopeFake{capable: true, on: true, inScope: map[string]bool{}}
			newRows := scopeRun(t, kind, nu)

			// (1) Never a figure the all-instance read does not give, and every
			// figure the new read gives equals the old one for the same round.
			for r := range newRows {
				for key, nrow := range newRows[r] {
					orow, ok := oldRows[r][key]
					if !ok {
						t.Errorf("round %d %s: new row without an old row: %v", r, key, nrow)
						continue
					}
					for f, nv := range nrow {
						if ov, has := orow[f]; !has || fmt.Sprint(ov) != fmt.Sprint(nv) {
							t.Errorf("round %d %s field %s: new %v old %v", r, key, f, nv, ov)
						}
					}
				}
			}
			// (2) Once the handles of a new instance are primed and its two
			// baselines are in (3 rounds after the first sight, and after the
			// rename at round 7), the rows are the same in full.
			full := 0
			for r := range newRows {
				if r < 3 || (r > 6 && r < 10) {
					continue
				}
				if len(newRows[r]) != 2 || len(oldRows[r]) != 2 {
					t.Fatalf("round %d: %d new, %d old target rows, want 2", r, len(newRows[r]), len(oldRows[r]))
				}
				for key, orow := range oldRows[r] {
					full++
					if fmt.Sprint(orow) != fmt.Sprint(newRows[r][key]) {
						t.Errorf("round %d %s: new %v old %v", r, key, newRows[r][key], orow)
					}
				}
			}
			if full == 0 {
				t.Fatal("nothing compared")
			}
			// (3) Metrics of an instance that is no target are never formatted.
			metricOf := func(rs []CounterReading, inst string) int {
				n := 0
				for _, c := range rs {
					if strings.HasPrefix(c.Path, `\Process(`+inst+`)\`) &&
						!strings.HasSuffix(c.Path, `\ID Process`) && !strings.HasSuffix(c.Path, `\Elapsed Time`) {
						n++
					}
				}
				return n
			}
			for r, rs := range nu.rounds {
				if n := metricOf(rs, "other"); n != 0 {
					t.Errorf("round %d: %d metric readings of a non-target", r, n)
				}
				if r == 0 && metricOf(rs, "svc#1")+metricOf(rs, "svc#2") != 0 {
					t.Errorf("round 0 read metrics before any target joined")
				}
				if r > 0 && r < 7 && metricOf(rs, "svc") != 0 {
					t.Errorf("round %d: metrics of the non-target svc", r)
				}
			}
			if metricOf(old.rounds[3], "other") == 0 {
				t.Error("control: the all-instance read must format every instance")
			}
		})
	}
}

// A failed handle change reads every instance again, so the figures still come.
func TestProcScopeFallbackToAllInstances(t *testing.T) {
	for _, kind := range []string{"proc10", "procIO"} {
		t.Run(kind, func(t *testing.T) {
			old := &scopeFake{}
			oldRows := scopeRun(t, kind, old)
			nu := &scopeFake{capable: true, on: true, inScope: map[string]bool{}, failSet: true}
			newRows := scopeRun(t, kind, nu)
			if nu.on {
				t.Fatal("the source should be back to the all-instance read")
			}
			// The fallback happens in round 0; every instance has figures from
			// round 1, so from round 3 the rows are the old rows.
			for r := 3; r < len(newRows); r++ {
				if len(newRows[r]) != 2 {
					t.Fatalf("round %d: %d rows, want 2", r, len(newRows[r]))
				}
				for key, orow := range oldRows[r] {
					if fmt.Sprint(orow) != fmt.Sprint(newRows[r][key]) {
						t.Errorf("round %d %s: new %v old %v", r, key, newRows[r][key], orow)
					}
				}
			}
		})
	}
}

// The documented price of the target-only read (docs/blackbox/FOOTPRINT-PASS-2-PROC.md, "Lag"): a target's
// metric figures come exactly one round after the all-instance read gave them, once, at first sight. A watched
// program is never more than one round late, and every identity field is on time. If this test breaks, the doc
// line and the owner's decision on the trade-off are out of date.
func TestProcScopeFiguresLagExactlyOneRoundAtFirstSight(t *testing.T) {
	for _, kind := range []string{"proc10", "procIO"} {
		t.Run(kind, func(t *testing.T) {
			oldRows := scopeRun(t, kind, &scopeFake{})
			newRows := scopeRun(t, kind, &scopeFake{capable: true, on: true, inScope: map[string]bool{}})
			first := func(rows []map[string]map[string]any, key, field string) int {
				for r := range rows {
					if _, ok := rows[r][key][field]; ok {
						return r
					}
				}
				return -1
			}
			late := 0
			for key, orow := range oldRows[3] {
				for field := range orow {
					of, nf := first(oldRows, key, field), first(newRows, key, field)
					if of < 0 || nf < 0 {
						t.Errorf("%s %s: field never appears (old round %d, new round %d)", key, field, of, nf)
						continue
					}
					switch nf - of {
					case 0:
					case 1:
						late++
					default:
						t.Errorf("%s %s: first figure in round %d, the all-instance read had it in round %d (more than one round late)", key, field, nf, of)
					}
				}
			}
			if late == 0 {
				t.Error("no figure was one round late: the documented lag is gone, update the doc and the footprint note")
			}
		})
	}
}

// scoperStub records what the group asked of the source.
type scoperStub struct {
	CounterSource // never called: only the scope methods are used
	scoped        bool
	sets          []map[string]bool
}

func (s *scoperStub) Scoped() bool      { return s.scoped }
func (s *scoperStub) SetScoped(on bool) { s.scoped = on }
func (s *scoperStub) SetMetricInstances(set map[string]bool) (bool, error) {
	s.sets = append(s.sets, set)
	return true, nil
}

// A fallback whose own refresh fails is retried on the next round, even on a quiet host where the process set
// does not change (review finding: it used to wait for a process-set change that may never come).
func TestProcScopeRetriesAFailedFallbackNextRound(t *testing.T) {
	src := &scoperStub{scoped: true}
	s := newProcScope(src)
	if err := s.fallback(func() error { return errors.New("expand failed") }); err == nil {
		t.Fatal("the refresh error must be returned")
	}
	if err := s.apply(map[string]bool{"svc": true}, false); err != nil {
		t.Fatal(err)
	}
	if !src.scoped || len(src.sets) != 1 {
		t.Fatalf("the next round did not go back to the target-only read: scoped=%v sets=%v", src.scoped, src.sets)
	}
}

// After a fallback every instance holds metric handles, so choosing nobody must still remove them.
func TestProcScopeEmptyChoiceAfterFallbackStillRemovesHandles(t *testing.T) {
	src := &scoperStub{scoped: true}
	s := newProcScope(src)
	if err := s.fallback(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.apply(map[string]bool{}, true); err != nil {
		t.Fatal(err)
	}
	if len(src.sets) != 1 || len(src.sets[0]) != 0 {
		t.Fatalf("the empty choice was not applied: %v", src.sets)
	}
	if err := s.apply(map[string]bool{}, false); err != nil || len(src.sets) != 1 {
		t.Fatalf("an unchanged choice must touch nothing: %v %v", err, src.sets)
	}
}
