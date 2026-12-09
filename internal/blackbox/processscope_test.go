package blackbox

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

// BL-1018: the opt-in "all" process scope (record.processScope) and the caps behind it.

func scopeCollector(t *testing.T, n int, scope string, targets ...ResolvedTarget) (*HostCollector, Sample) {
	t.Helper()
	first, second := shapeProcs(n)
	src := &fakeSource{cores: 2, host: []sampler.HostSample{{}, {}}, procs: [][]sampler.ProcSample{first, second}}
	h := NewHostCollector(src, &fakeExtras{}, true)
	h.SetProcessScope(scope)
	if len(targets) > 0 {
		h.SetSelectedTargets(func() []ResolvedTarget { return targets })
	}
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	if err := h.Prime(now); err != nil {
		t.Fatal(err)
	}
	s, err := h.Collect(now.Add(15 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return h, s
}

func TestProcessScopeDefaultIsTop(t *testing.T) {
	if got := Default().Record.ProcessScopeName(); got != ProcessScopeTop {
		t.Fatalf("default scope = %q", got)
	}
	for _, scope := range []string{"", "top", "anything else"} {
		_, s := scopeCollector(t, 800, scope)
		if len(s.Procs) != TopCPU+TopMem || s.ProcsMore != 0 {
			t.Errorf("scope %q: %d rows, more %d; want the top %d", scope, len(s.Procs), s.ProcsMore, TopCPU+TopMem)
		}
	}
}

func TestProcessScopeAllKeepsEveryProcessWithPIDAndStart(t *testing.T) {
	_, s := scopeCollector(t, 400, ProcessScopeAll)
	if len(s.Procs) != 400 || s.ProcsMore != 0 {
		t.Fatalf("%d rows, more %d; want all 400", len(s.Procs), s.ProcsMore)
	}
	seen := map[uint32]bool{}
	for i, r := range s.Procs {
		if r.PID == 0 || seen[r.PID] {
			t.Fatalf("row %d: PID %d (zero or twice)", i, r.PID)
		}
		seen[r.PID] = true
		if r.Start != 1000 {
			t.Errorf("PID %d: start %d, want 1000", r.PID, r.Start)
		}
		if r.CPUPct == nil || r.WS == nil || r.CPUSec == nil {
			t.Errorf("PID %d: a figure is missing", r.PID)
		}
		if i > 0 && *s.Procs[i-1].CPUPct < *r.CPUPct {
			t.Fatalf("rows are not busiest first at %d", i)
		}
	}
	// "all" holds everything "top" holds.
	_, top := scopeCollector(t, 400, ProcessScopeTop)
	for _, r := range top.Procs {
		if !seen[r.PID] {
			t.Errorf("PID %d is in the top list but not in all", r.PID)
		}
	}
}

func TestProcessScopeAllCapDropsTheLowestAndCountsThem(t *testing.T) {
	// shapeProcs: a higher PID changed more; a lower PID holds more memory. PID 100 is a selected target that is idle enough to fall past the cap.
	target := ResolvedTarget{Key: "pool:x", PID: 100, Start: 1000}
	_, s := scopeCollector(t, 800, ProcessScopeAll, target)
	// 600 busiest (PIDs 201..800) + the 5 largest by memory (PIDs 1..5) + the target.
	want := MaxAllProcRows + TopMem + 1
	if len(s.Procs) != want {
		t.Fatalf("%d rows, want %d", len(s.Procs), want)
	}
	if s.ProcsMore != 800-want {
		t.Fatalf("more = %d, want %d", s.ProcsMore, 800-want)
	}
	have := map[uint32]bool{}
	for _, r := range s.Procs {
		have[r.PID] = true
	}
	for _, pid := range []uint32{800, 201, 1, 5, 100} {
		if !have[pid] {
			t.Errorf("PID %d was dropped", pid)
		}
	}
	for _, pid := range []uint32{200, 101, 6} {
		if have[pid] {
			t.Errorf("PID %d was kept past the cap", pid)
		}
	}
}

// Pins the per-sample cost of the "all" scope on a fake list of 800 processes, so a change that grows it fails here. The real-PC numbers are
// in docs/blackbox/PROC-CAP-MEASUREMENT.md; this pins the shape on every machine.
func TestProcessScopeAllFootprintIsPinned(t *testing.T) {
	h, s := scopeCollector(t, 800, ProcessScopeAll)
	line, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	perRow := float64(len(line)) / float64(len(s.Procs))
	t.Logf("fake list: %d rows, %d bytes a line (%.0f a row), more %d", len(s.Procs), len(line), perRow, s.ProcsMore)
	if len(s.Procs) > MaxAllProcRows+TopMem+maxTargets {
		t.Fatalf("a sample holds %d rows, over the cap", len(s.Procs))
	}
	if perRow > 260 {
		t.Errorf("a process row takes %.0f bytes, the budget is 260", perRow)
	}
	if len(line) > 160<<10 {
		t.Errorf("a full sample takes %d bytes, the budget is 160 KiB", len(line))
	}
	allocs := testing.AllocsPerRun(20, func() { _ = h.topProcesses(15) })
	if allocs > 5*float64(MaxAllProcRows+TopMem+1)+40 {
		t.Errorf("%.0f allocations per ranking, the budget is 5 a row", allocs)
	}
	// The default stays small: 15 rows and a few KiB.
	_, top := scopeCollector(t, 800, ProcessScopeTop)
	topLine, _ := json.Marshal(top)
	if len(topLine) > 8<<10 {
		t.Errorf("a default sample takes %d bytes", len(topLine))
	}
}

func TestProcessScopeConfig(t *testing.T) {
	base := func(extra string) []byte {
		return []byte(`{"name":"web-a","folder":"` + strings.ReplaceAll(t.TempDir(), `\`, `\\`) + `"` + extra + `}`)
	}
	// An existing settings file (no key) reads as top and is written back without the key.
	c, err := ParseConfig(base(""))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := c.Marshal()
	if c.Record.ProcessScope != "" || strings.Contains(string(out), "processScope") {
		t.Fatalf("an old file grew the key: %q", out)
	}
	// All and top are accepted and round-trip.
	for _, scope := range []string{"all", "top"} {
		c, err := ParseConfig(base(`,"record":{"processes":true,"logsCatalogue":true,"processScope":"` + scope + `"}`))
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		data, _ := c.Marshal()
		again, err := ParseConfig(data)
		if err != nil || again.Record.ProcessScope != scope {
			t.Fatalf("%s did not round-trip: %v %+v", scope, err, again.Record)
		}
	}
	// Anything else is refused, naming the key.
	_, err = ParseConfig(base(`,"record":{"processes":true,"processScope":"everything"}`))
	if !errors.Is(err, ErrInvalidConfig) || !strings.Contains(err.Error(), "processScope") {
		t.Fatalf("unknown value: %v", err)
	}
	if !SupportsProcessScope(RecorderCapabilities()) {
		t.Fatalf("this build must report %s: %v", CapProcessScope, RecorderCapabilities())
	}
	if SupportsProcessScope(nil) || SupportsProcessScope([]string{CapDiskDrives}) {
		t.Fatal("an older recorder reads the key")
	}
}

func TestProcessScopeChangeVerb(t *testing.T) {
	cfg := Default()
	cfg.Name = "web-a"
	cfg.Folder = t.TempDir()
	on, err := ChangeOp{Verb: OpProcessScope, Scope: "all"}.Apply(cfg)
	if err != nil || on.Record.ProcessScope != ProcessScopeAll {
		t.Fatalf("all: %v %+v", err, on.Record)
	}
	off, err := ChangeOp{Verb: OpProcessScope, Scope: "top"}.Apply(on)
	data, _ := off.Marshal()
	if err != nil || off.Record.ProcessScope != "" || strings.Contains(string(data), "processScope") {
		t.Fatalf("top did not clear the key: %v %s", err, data)
	}
	if _, err := (ChangeOp{Verb: OpProcessScope, Scope: "every"}).Apply(cfg); err == nil {
		t.Fatal("an unknown scope was accepted")
	}
	noList := cfg
	noList.Record.Processes = false
	if _, err := (ChangeOp{Verb: OpProcessScope, Scope: "all"}).Apply(noList); err == nil {
		t.Fatal("all was accepted with the process list off")
	}
	if got := (ChangeOp{Verb: OpProcessScope, Scope: "all"}).Describe(); got != "record.processScope all" {
		t.Fatalf("describe = %q", got)
	}
}

// A line with the new key still reads; an old line reads as before; the format version does not move.
func TestProcessScopeStoredFormatMigration(t *testing.T) {
	if FormatVersion != 1 {
		t.Fatalf("the format version moved to %d: the new key is additive and needs no bump", FormatVersion)
	}
	old := `{"v":1,"run":"r","seq":1,"t":"2026-12-09T09:00:00Z","procs":[{"pid":4,"name":"System","start":1000,"threads":2}]}`
	now := `{"v":1,"run":"r","seq":2,"t":"2026-12-09T09:00:15Z","procsMore":57,"procs":[{"pid":4,"name":"System","start":1000,"threads":2}]}`
	var a, b Sample
	if err := json.Unmarshal([]byte(old), &a); err != nil || a.ProcsMore != 0 || len(a.Procs) != 1 {
		t.Fatalf("old line: %v %+v", err, a)
	}
	if err := json.Unmarshal([]byte(now), &b); err != nil || b.ProcsMore != 57 || len(b.Procs) != 1 {
		t.Fatalf("new line: %v %+v", err, b)
	}
	// A default sample never writes the key.
	data, _ := json.Marshal(Sample{V: FormatVersion, Procs: []ProcRow{{PID: 4, Name: "System"}}})
	if strings.Contains(string(data), "procsMore") {
		t.Fatalf("the key is written by default: %s", data)
	}
}
