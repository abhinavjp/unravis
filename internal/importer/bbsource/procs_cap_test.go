package bbsource

import (
	"fmt"
	"strings"
	"testing"

	"api-audit-explorer/internal/importer"
)

// A sample in the "all" process scope can list more processes than the importer keeps. The cut keeps the busiest, not the lowest process
// ids, and the new "procsMore" key of such a sample is read past without harm (BL-1018).
func TestAnAllScopeSampleKeepsTheBusiestProcessesPastTheCut(t *testing.T) {
	var rows []string
	for pid := 1; pid <= maxProcs+72; pid++ {
		cpu := 0.1
		if pid == maxProcs+70 {
			cpu = 55 // the busiest, with a high id
		}
		rows = append(rows, fmt.Sprintf(`{"pid":%d,"name":"svchost.exe","cpuPct":%v,"threads":1}`, pid, cpu))
	}
	line := `{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:47:00Z","procsMore":57,"procs":[` + strings.Join(rows, ",") + `]}` + "\n"
	evs, _, err := parse(t, line, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}, Pseudonymize: func(kind, v string) string { return "x" }})
	if err != nil {
		t.Fatal(err)
	}
	pids := map[string]bool{}
	for _, e := range evs {
		if p := e.Attrs["pid"]; p != "" {
			pids[p] = true
		}
	}
	if len(pids) != maxProcs {
		t.Fatalf("%d processes kept, want %d", len(pids), maxProcs)
	}
	if !pids[fmt.Sprint(maxProcs+70)] {
		t.Errorf("the busiest process (pid %d) was cut", maxProcs+70)
	}
}
