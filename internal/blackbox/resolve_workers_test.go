package blackbox

import "testing"

// A live worker W3SVC has not listed yet leaves the pool unavailable, and its late
// registration advances the generation even while the pool stays ambiguous (so it is
// never in the resolved targets and the process set does not change).
func TestLateW3SVCRegistrationAdvancesGeneration(t *testing.T) {
	var procs []ProcInfo
	for _, pid := range []uint32{100, 200, 300} {
		procs = append(procs, ProcInfo{PID: pid, Start: 1000, StartTicks: int64(pid) * 1000, Name: "w3wp.exe"})
	}
	inst := []string{}
	r := newMapTestResolver(func() []ProcInfo { return procs }, map[uint32][]string{100: {"clr.dll"}, 200: {"clr.dll"}, 300: {"clr.dll"}})
	r.instancesFn = func() ([]string, error) { return inst, nil }
	r.servicesFn = func() ([]svcProc, error) { return nil, nil }
	targets := []Target{{Kind: "appPool", Name: "Pool"}}
	now := r.nowFn()

	v := r.resolveTick(targets, now)
	if v.status["Pool"] != targetUnavailable {
		t.Fatalf("unmapped live workers: status = %q, want %q", v.status["Pool"], targetUnavailable)
	}
	for _, step := range [][]string{{"100_Pool", "200_Pool"}, {"100_Pool", "200_Pool", "300_Pool"}} {
		inst = step
		now = now.Add(mapRetryMax)
		next := r.resolveTick(targets, now)
		if next.status["Pool"] != targetAmbiguous || next.gen <= v.gen {
			t.Fatalf("%d workers listed: status %q, generation %d -> %d", len(step), next.status["Pool"], v.gen, next.gen)
		}
		v = next
	}
	if same := r.resolveTick(targets, now.Add(mapRetryMax)); same.gen != v.gen {
		t.Fatalf("stable workers moved the generation: %d -> %d", v.gen, same.gen)
	}
}
