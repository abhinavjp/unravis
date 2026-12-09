package blackbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

// BL-1018: the process scope levels (record.processScope) and the caps behind them.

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

// BL-1018: table test for each level's caps and row counts.
func TestProcessScopeLevels(t *testing.T) {
	tests := []struct {
		scope    string
		wantCPU  int
		wantMem  int
		wantRows int
		wantMore int
	}{
		{"", 10, 5, 15, 0},
		{"top", 10, 5, 15, 0},
		{"top5", 5, 3, 8, 0},
		{"top10", 10, 5, 15, 0},
		{"top20", 20, 10, 30, 0},
		{"top50", 50, 25, 75, 0},
		{"top100", 100, 50, 150, 0},
	}
	for _, tt := range tests {
		t.Run(tt.scope, func(t *testing.T) {
			_, s := scopeCollector(t, 400, tt.scope)
			if len(s.Procs) != tt.wantRows {
				t.Errorf("scope %q: %d rows, want %d", tt.scope, len(s.Procs), tt.wantRows)
			}
			if s.ProcsMore != tt.wantMore {
				t.Errorf("scope %q: more %d, want %d", tt.scope, s.ProcsMore, tt.wantMore)
			}
		})
	}
}

// BL-1018: table test for ParseProcessScope and canonical name.
func TestParseProcessScope(t *testing.T) {
	tests := []struct {
		input     string
		wantValue string
		wantCPU   int
		wantMem   int
		wantErr   bool
	}{
		{"", "top10", 10, 5, false},
		{"top", "top10", 10, 5, false},
		{"top5", "top5", 5, 3, false},
		{"top10", "top10", 10, 5, false},
		{"top20", "top20", 20, 10, false},
		{"top50", "top50", 50, 25, false},
		{"top100", "top100", 100, 50, false},
		{"all", "all", 0, 0, false},
		{"10", "", 0, 0, true},
		{"top7", "", 0, 0, true},
		{"everything", "", 0, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			lvl, err := ParseProcessScope(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("ParseProcessScope(%q) = nil error, want error", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseProcessScope(%q) = %v", tt.input, err)
			}
			if lvl.Value != tt.wantValue {
				t.Errorf("Value = %q, want %q", lvl.Value, tt.wantValue)
			}
			if lvl.CPU != tt.wantCPU {
				t.Errorf("CPU = %d, want %d", lvl.CPU, tt.wantCPU)
			}
			if lvl.Mem != tt.wantMem {
				t.Errorf("Mem = %d, want %d", lvl.Mem, tt.wantMem)
			}
		})
	}
}

// BL-1018: ProcessScopeName returns canonical name (top and empty become top10).
func TestProcessScopeName(t *testing.T) {
	tests := []struct {
		scope string
		want  string
	}{
		{"", "top10"},
		{"top", "top10"},
		{"top5", "top5"},
		{"top10", "top10"},
		{"all", "all"},
	}
	for _, tt := range tests {
		t.Run(tt.scope, func(t *testing.T) {
			r := Record{ProcessScope: tt.scope}
			if got := r.ProcessScopeName(); got != tt.want {
				t.Errorf("ProcessScopeName(%q) = %q, want %q", tt.scope, got, tt.want)
			}
		})
	}
}

func TestProcessScopeAllKeepsEveryProcessWithPIDAndStart(t *testing.T) {
	_, s := scopeCollector(t, 400, "all")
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
	_, top := scopeCollector(t, 400, "top")
	for _, r := range top.Procs {
		if !seen[r.PID] {
			t.Errorf("PID %d is in the top list but not in all", r.PID)
		}
	}
}

func TestProcessScopeAllCapDropsTheLowestAndCountsThem(t *testing.T) {
	// shapeProcs: a higher PID changed more; a lower PID holds more memory. PID 100 is a selected target that is idle enough to fall past the cap.
	target := ResolvedTarget{Key: "pool:x", PID: 100, Start: 1000}
	_, s := scopeCollector(t, 800, "all", target)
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
	h, s := scopeCollector(t, 800, "all")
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
	_, top := scopeCollector(t, 800, "top10")
	topLine, _ := json.Marshal(top)
	if len(topLine) > 8<<10 {
		t.Errorf("a default sample takes %d bytes", len(topLine))
	}
}

func TestProcessScopeConfig(t *testing.T) {
	base := func(extra string) []byte {
		return []byte(`{"name":"web-a","folder":"` + strings.ReplaceAll(t.TempDir(), `\`, `\\`) + `"` + extra + `}`)
	}
	// An existing settings file (no key) reads as top10 and is written back without the key.
	c, err := ParseConfig(base(""))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := c.Marshal()
	if c.Record.ProcessScope != "" || strings.Contains(string(out), "processScope") {
		t.Fatalf("an old file grew the key: %q", out)
	}
	// All levels are accepted and round-trip.
	for _, scope := range []string{"all", "top", "top5", "top10", "top20", "top50", "top100"} {
		c, err := ParseConfig(base(`,"record":{"processes":true,"logsCatalogue":true,"processScope":"` + scope + `"}`))
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		data, _ := c.Marshal()
		again, err := ParseConfig(data)
		want := scope
		if scope == "top" {
			want = "top10"
		}
		if err != nil || again.Record.ProcessScopeName() != want {
			t.Fatalf("%s did not round-trip: %v %+v", scope, err, again.Record)
		}
		// The default level is never written; any other level is.
		if wrote := strings.Contains(string(data), "processScope"); wrote != (want != "top10") {
			t.Fatalf("%s: key written = %v in %s", scope, wrote, data)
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
	// Test all levels
	for _, scope := range []string{"all", "top5", "top10", "top20", "top50", "top100"} {
		on, err := ChangeOp{Verb: OpProcessScope, Scope: scope}.Apply(cfg)
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		lvl, _ := ParseProcessScope(scope)
		if lvl.Value == "top10" {
			if on.Record.ProcessScope != "" {
				t.Fatalf("%s: key should be cleared, got %q", scope, on.Record.ProcessScope)
			}
		} else if lvl.Value == "all" {
			if on.Record.ProcessScope != "all" {
				t.Fatalf("%s: got %q, want all", scope, on.Record.ProcessScope)
			}
		} else {
			if on.Record.ProcessScope != scope {
				t.Fatalf("%s: got %q, want %s", scope, on.Record.ProcessScope, scope)
			}
		}
	}
	// top clears the key
	off, err := ChangeOp{Verb: OpProcessScope, Scope: "top"}.Apply(cfg)
	data, _ := off.Marshal()
	if err != nil || off.Record.ProcessScope != "" || strings.Contains(string(data), "processScope") {
		t.Fatalf("top did not clear the key: %v %s", err, data)
	}
	// Unknown value is refused
	if _, err := (ChangeOp{Verb: OpProcessScope, Scope: "every"}).Apply(cfg); err == nil {
		t.Fatal("an unknown scope was accepted")
	}
	// all with process list off is refused
	noList := cfg
	noList.Record.Processes = false
	if _, err := (ChangeOp{Verb: OpProcessScope, Scope: "all"}).Apply(noList); err == nil {
		t.Fatal("all was accepted with the process list off")
	}
	if got := (ChangeOp{Verb: OpProcessScope, Scope: "all"}).Describe(); got != "record.processScope all" {
		t.Fatalf("describe = %q", got)
	}
}

// BL-1018: test that cost words contain the MB-a-day figure from the table.
func TestProcessScopeCostWords(t *testing.T) {
	tests := []struct {
		scope       string
		wantMBDay   int
		wantDays    int
		wantContain string
	}{
		{"top5", 7, 7, "5 programs"},
		{"top10", 14, 7, "10 programs"},
		{"top20", 26, 7, "20 programs"},
		{"top50", 61, 7, "50 programs"},
		{"top100", 117, 7, "100 programs"},
		{"all", 490, 4, "600"},
	}
	for _, tt := range tests {
		t.Run(tt.scope, func(t *testing.T) {
			got := ProcessScopeCostWords(tt.scope)
			if want := fmt.Sprintf("%d MB", tt.wantMBDay); !strings.Contains(got, want) {
				t.Errorf("cost words for %q should contain %q: %s", tt.scope, want, got)
			}
			if want := fmt.Sprintf("%d days", tt.wantDays); !strings.Contains(got, want) {
				t.Errorf("cost words for %q should contain %q: %s", tt.scope, want, got)
			}
			if tt.wantContain != "" && !strings.Contains(got, tt.wantContain) {
				t.Errorf("cost words for %q should contain %q: %s", tt.scope, tt.wantContain, got)
			}
		})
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
