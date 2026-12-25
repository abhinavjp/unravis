package clioffline

import (
	"context"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-108: `unravis blackbox inspect --offline --group diskCpu --samples N` returns the disk read/write latency split, reads,
// writes and split IO per second per disk, and the processor queue, privileged, DPC and interrupt time, as recorded. The
// per-disk rows are a list, so the summary leaves them out; the samples carry them. BL-121: the recorder writes no rate in the
// first two samples of a run, and a figure it did not write stays absent here, never 0.
func TestBL108_InspectDiskCPUShowsAllNineFigures(t *testing.T) {
	dir := recordWith(t, func(i int) blackbox.Sample {
		dc := &blackbox.DiskCPUGroup{
			Disks: []blackbox.DiskSplit{{Name: "0 C: D:", ReadMs: f64(2.2), WriteMs: f64(0.14)}},
			CPU:   &blackbox.CPUSplit{QueueLength: f64(1)},
		}
		if i >= 2 { // rates only from the third sample of the run (BL-121)
			d := &dc.Disks[0]
			d.ReadsPerSec, d.WritesPerSec, d.SplitIOPerSec = f64(234), f64(932), f64(99)
			dc.CPU.PrivilegedPct, dc.CPU.DPCPct, dc.CPU.InterruptPct = f64(16), f64(0.43), f64(0.63)
		}
		return blackbox.Sample{DiskCPU: dc}
	}, 3)
	res, e := Inspect(context.Background(), dir, Options{Group: "diskCpu", Samples: 3})
	if e != nil {
		t.Fatal(e)
	}
	if len(res.Samples.First) != 3 {
		t.Fatalf("samples = %d, want 3", len(res.Samples.First))
	}
	for i, s := range res.Samples.First {
		if s.DiskCPU == nil || len(s.DiskCPU.Disks) != 1 || s.DiskCPU.CPU == nil {
			t.Fatalf("sample %d: diskCpu = %+v, want one disk row and the cpu block", i, s.DiskCPU)
		}
		d, c := s.DiskCPU.Disks[0], s.DiskCPU.CPU
		if d.ReadMs == nil || *d.ReadMs != 2.2 || d.WriteMs == nil || *d.WriteMs != 0.14 || c.QueueLength == nil || *c.QueueLength != 1 {
			t.Errorf("sample %d: latencies or queue lost: %+v %+v", i, d, c)
		}
		rates := []*float64{d.ReadsPerSec, d.WritesPerSec, d.SplitIOPerSec, c.PrivilegedPct, c.DPCPct, c.InterruptPct}
		for j, r := range rates {
			if i < 2 && r != nil {
				t.Errorf("sample %d: rate %d = %v, want absent (not 0) before the two baselines", i, j, *r)
			}
			if i == 2 && r == nil {
				t.Errorf("sample %d: rate %d absent, want the recorded value", i, j)
			}
		}
	}
	last := res.Samples.First[2].DiskCPU
	if *last.Disks[0].ReadsPerSec != 234 || *last.Disks[0].SplitIOPerSec != 99 || *last.CPU.DPCPct != 0.43 {
		t.Errorf("values changed on the way: %+v %+v", last.Disks[0], last.CPU)
	}
}

// BL-121: a rate the recorder held back for its two baselines, and a figure whose reading was invalid, reach the inspect
// answer as absent (never 0); a gauge above 100 on a multi-core host comes back uncapped.
func TestBL121_InspectKeepsHeldBackRatesAbsentAndGaugesUncapped(t *testing.T) {
	dir := recordWith(t, func(i int) blackbox.Sample {
		c := &blackbox.CPUSplit{QueueLength: f64(3), UtilityPct: f64(148)}
		if i >= 2 {
			c.PrivilegedPct = f64(16)
		}
		return blackbox.Sample{DiskCPU: &blackbox.DiskCPUGroup{CPU: c}}
	}, 3)
	res, e := Inspect(context.Background(), dir, Options{Group: "diskCpu", Samples: 3})
	if e != nil {
		t.Fatal(e)
	}
	if len(res.Samples.First) != 3 {
		t.Fatalf("samples = %d, want 3", len(res.Samples.First))
	}
	for i, s := range res.Samples.First {
		c := s.DiskCPU.CPU
		if (i < 2) != (c.PrivilegedPct == nil) {
			t.Errorf("sample %d: privilegedPct = %v, want absent only before the two baselines", i, c.PrivilegedPct)
		}
		if c.UtilityPct == nil || *c.UtilityPct != 148 {
			t.Errorf("sample %d: utilityPct = %v, want 148 (not capped at 100)", i, c.UtilityPct)
		}
	}
}
