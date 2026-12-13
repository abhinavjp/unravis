package blackbox

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

func procAt(pid uint32, name string, start int64) sampler.ProcSample {
	p := proc(pid, name, 1)
	p.Start = time.Unix(start, 0)
	return p
}

func churnHost(snaps ...[]sampler.ProcSample) *HostCollector {
	host := []sampler.HostSample{{Times: sampler.HostTimes{Idle: 100, Kernel: 150, User: 50}}}
	c := NewHostCollector(&fakeSource{cores: 2, host: host, procs: snaps}, &fakeExtras{}, true)
	c.SetProcessScope("all") // start names are written only with the "all" scope (R-12)
	return c
}

// C20: the first read is the baseline (no starts), later reads count starts and exits keyed on (PID, creation time), so a
// reused PID is one exit and one start; the names are the distinct image names, earliest first.
func TestProcChurnBaselineStartsExitsAndPIDReuse(t *testing.T) {
	base := []sampler.ProcSample{{PID: 0, Image: "Idle"}, procAt(4, "System", 10), procAt(500, "sqlservr.exe", 100), procAt(600, "w3wp.exe", 200)}
	next := []sampler.ProcSample{{PID: 0, Image: "Idle"}, procAt(4, "System", 10), procAt(500, "sqlservr.exe", 100),
		procAt(600, "TiWorker.exe", 900), // PID 600 reused by a new process: w3wp ended, TiWorker started
		procAt(700, "MsMpEng.exe", 800), procAt(701, "MsMpEng.exe", 850), procAt(702, "", 860)}
	c := churnHost(base, next, next)
	first, err := c.Collect(t0)
	if err != nil {
		t.Fatal(err)
	}
	if !first.ProcBaseline || first.ProcStarts != nil || first.ProcExits != nil || first.ProcStartNames != nil {
		t.Fatalf("first sample must be a baseline with no counts: %+v", first)
	}
	s, _ := c.Collect(t0.Add(15 * time.Second))
	if s.ProcBaseline || s.ProcStarts == nil || *s.ProcStarts != 4 || s.ProcExits == nil || *s.ProcExits != 1 {
		t.Fatalf("starts/exits = %v/%v baseline %v, want 4/1", s.ProcStarts, s.ProcExits, s.ProcBaseline)
	}
	if want := []string{"MsMpEng.exe", "TiWorker.exe"}; !slices.Equal(s.ProcStartNames, want) || s.ProcStartNamesMore != 0 {
		t.Fatalf("names = %v more %d, want %v", s.ProcStartNames, s.ProcStartNamesMore, want)
	}
	quiet, _ := c.Collect(t0.Add(30 * time.Second))
	if quiet.ProcStarts == nil || *quiet.ProcStarts != 0 || quiet.ProcExits == nil || *quiet.ProcExits != 0 || quiet.ProcStartNames != nil {
		t.Fatalf("a quiet interval is a real 0, not missing: %+v", quiet)
	}
	raw, _ := json.Marshal(quiet)
	if !strings.Contains(string(raw), `"procStarts":0`) || !strings.Contains(string(raw), `"procExits":0`) {
		t.Fatalf("quiet sample must write the zeros: %s", raw)
	}
}

// A failed process read leaves every churn field absent and keeps the old baseline, and the name list is capped.
func TestProcChurnFailedReadAndNameCap(t *testing.T) {
	base := []sampler.ProcSample{procAt(4, "System", 10)}
	burst := []sampler.ProcSample{procAt(4, "System", 10)}
	for i := 0; i < 14; i++ {
		burst = append(burst, procAt(uint32(100+i), fmt.Sprintf("job%02d.exe", i), int64(1000+i)))
	}
	burst = append(burst, procAt(200, "job00.exe", 2000)) // a second job00 counts as a start, not a second name
	src := &fakeSource{cores: 1, host: []sampler.HostSample{{Times: sampler.HostTimes{Idle: 1, Kernel: 2, User: 1}}}, procs: [][]sampler.ProcSample{base, burst}}
	c := NewHostCollector(src, &fakeExtras{}, true)
	c.SetProcessScope("all")
	if s, _ := c.Collect(t0); !s.ProcBaseline {
		t.Fatal("first read must be the baseline")
	}
	src.procsErr = fmt.Errorf("denied")
	failed, _ := c.Collect(t0.Add(15 * time.Second))
	if failed.ProcStarts != nil || failed.ProcExits != nil || failed.ProcBaseline || failed.ProcStartNames != nil {
		t.Fatalf("a failed read must leave the churn missing: %+v", failed)
	}
	src.procsErr = nil
	s, _ := c.Collect(t0.Add(30 * time.Second))
	if s.ProcStarts == nil || *s.ProcStarts != 15 || *s.ProcExits != 0 {
		t.Fatalf("starts %v exits %v, want 15 and 0", s.ProcStarts, s.ProcExits)
	}
	if len(s.ProcStartNames) != MaxProcStartNames || s.ProcStartNames[0] != "job00.exe" || s.ProcStartNamesMore != 4 {
		t.Fatalf("names %v more %d, want %d names from job00.exe and 4 more", s.ProcStartNames, s.ProcStartNamesMore, MaxProcStartNames)
	}
}

// The churn fields go through the recorder to the hourly file and come back from the reader unchanged.
func TestProcChurnWrittenAndReadBack(t *testing.T) {
	base := []sampler.ProcSample{procAt(4, "System", 10)}
	next := []sampler.ProcSample{procAt(4, "System", 10), procAt(900, "VSSVC.exe", 5000)}
	hc := churnHost(base, next)
	cfg := Default()
	cfg.Name = "box"
	cfg.Folder = t.TempDir()
	cfg.Record.LogsCatalogue = false
	clk := &clock{t: t0}
	st := openT(t, cfg.Folder, "run1", clk)
	var mono time.Duration
	r := NewRecorder(RecorderOptions{Config: cfg, Store: st, Collector: hc, Disk: &pctDisk{pct: 80}, RunID: "run1",
		Now: clk.now, Mono: func() time.Duration { return mono }})
	r.Tick(clk.t)
	clk.t = clk.t.Add(15 * time.Second)
	mono += 15 * time.Second
	r.Tick(clk.t)
	got, _, err := ReadSamples(context.Background(), portableFolderSource(st.Dir()), st.Manifest(), t0, t0.Add(time.Hour))
	if err != nil || len(got) != 2 {
		t.Fatalf("read back %d samples: %v", len(got), err)
	}
	if !got[0].ProcBaseline || got[0].ProcStarts != nil {
		t.Fatalf("first sample on disk: %+v", got[0])
	}
	if got[1].ProcStarts == nil || *got[1].ProcStarts != 1 || got[1].ProcExits == nil || *got[1].ProcExits != 0 || !slices.Equal(got[1].ProcStartNames, []string{"VSSVC.exe"}) {
		t.Fatalf("second sample on disk: starts %v exits %v names %v", got[1].ProcStarts, got[1].ProcExits, got[1].ProcStartNames)
	}
}

// R-12: with a top-N process scope (top10, the default, here) the owner keeps only the names of the busiest processes, so
// a started process is counted but never named; the counts stay.
func TestProcChurnTopScopeCountsWithoutNames(t *testing.T) {
	base := []sampler.ProcSample{procAt(4, "System", 10)}
	next := []sampler.ProcSample{procAt(4, "System", 10), procAt(900, "installer.exe", 5000), procAt(901, "admin-tool.exe", 5001)}
	for _, scope := range []string{"", "top10", "top5", "top100"} {
		host := []sampler.HostSample{{Times: sampler.HostTimes{Idle: 100, Kernel: 150, User: 50}}}
		c := NewHostCollector(&fakeSource{cores: 2, host: host, procs: [][]sampler.ProcSample{base, next}}, &fakeExtras{}, true)
		c.SetProcessScope(scope)
		if s, _ := c.Collect(t0); !s.ProcBaseline {
			t.Fatalf("scope %q: first read must be the baseline", scope)
		}
		s, _ := c.Collect(t0.Add(15 * time.Second))
		if s.ProcStarts == nil || *s.ProcStarts != 2 || s.ProcExits == nil || *s.ProcExits != 0 {
			t.Fatalf("scope %q: starts %v exits %v, want 2 and 0", scope, s.ProcStarts, s.ProcExits)
		}
		if s.ProcStartNames != nil || s.ProcStartNamesMore != 0 {
			t.Fatalf("scope %q: start names %v (more %d) must not be written", scope, s.ProcStartNames, s.ProcStartNamesMore)
		}
		raw, _ := json.Marshal(s)
		if strings.Contains(string(raw), "procStartNames") { // (the top list itself may still name a busy process, as before)
			t.Fatalf("scope %q: the line lists started names: %s", scope, raw)
		}
	}
}
