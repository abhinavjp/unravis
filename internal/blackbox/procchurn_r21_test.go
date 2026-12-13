package blackbox

import (
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

// R-21: a creation time that flips between readable and unreadable never fakes an exit and a start; a PID reused with two
// known, different creation times still counts as one exit and one start. Production makes the first Collect the
// baseline (Prime is not called).
func TestR21_FlippingCreationTimeIsNotChurn(t *testing.T) {
	noTime := func(pid uint32, name string) sampler.ProcSample {
		p := procAt(pid, name, 0)
		p.Start = time.Time{} // creation time not readable
		return p
	}
	a := []sampler.ProcSample{procAt(4, "System", 10), procAt(500, "sqlservr.exe", 100), noTime(600, "w3wp.exe")}
	b := []sampler.ProcSample{procAt(4, "System", 10), noTime(500, "sqlservr.exe"), procAt(600, "w3wp.exe", 200)}
	c2 := []sampler.ProcSample{procAt(4, "System", 10), procAt(500, "sqlservr.exe", 100), procAt(600, "TiWorker.exe", 900)}
	c := churnHost(a, b, c2)
	first, err := c.Collect(t0) // no Prime: the first Collect is the baseline
	if err != nil {
		t.Fatal(err)
	}
	if !first.ProcBaseline || first.ProcStarts != nil {
		t.Fatalf("first Collect must be the baseline: %+v", first)
	}
	s, _ := c.Collect(t0.Add(15 * time.Second))
	if s.ProcStarts == nil || *s.ProcStarts != 0 || s.ProcExits == nil || *s.ProcExits != 0 || s.ProcStartNames != nil {
		t.Fatalf("a flipping creation time counted as churn: starts %v exits %v names %v", s.ProcStarts, s.ProcExits, s.ProcStartNames)
	}
	// 600 now has two known, different creation times (200, then 900): a reused PID, one exit and one start.
	r, _ := c.Collect(t0.Add(30 * time.Second))
	if r.ProcStarts == nil || *r.ProcStarts != 1 || r.ProcExits == nil || *r.ProcExits != 1 {
		t.Fatalf("PID reuse: starts %v exits %v, want 1/1", r.ProcStarts, r.ProcExits)
	}
}
