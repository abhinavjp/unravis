package cmdtree

import (
	"strings"
	"testing"
)

// BL-1067: 'blackbox happened' through the real command line, handler and MCP bridge code over the fake dashboard of
// blackbox_reads_test.go, by id and by name. The sentences themselves are held to the screen's in internal/blackboxwords.
func TestBL1067BlackboxHappenedByIDAndHost(t *testing.T) {
	d := newBBDash()
	d.serie["truncated"] = true
	o := newBBOwner(t, d)
	for _, target := range [][]string{{"--id", bbCLIID}, {"--host", "Recorder A"}} {
		args := append([]string{"blackbox", "happened", "--from", bbStart, "--to", bbEnd}, target...)
		r := o.run(args...)
		if r.code != 0 {
			t.Fatalf("%v: %+v", target, r)
		}
		for _, want := range []string{"Blackbox Recorder A.", "(UTC)", "Recorded from 2026-11-27 00:00 UTC to 2026-12-01 10:59 UTC.", "Partly ready. Some recording files", "TIME", "WHAT", "COUNTER", "COMPARED"} {
			if !strings.Contains(r.out, want) {
				t.Errorf("%v: the output lacks %q:\n%s", target, want, r.out)
			}
		}
		j := data(t, o.run(append(args, "-o", "json")...))
		screen, _ := j["screen"].(map[string]any)
		if j["hostName"] != "Recorder A" || screen == nil || screen["items"] == nil {
			t.Errorf("%v: json: %v", target, j)
		}
		if strings.Contains(r.out, "PLANTED") || strings.Contains(r.out, "10.1.2.3") {
			t.Errorf("%v: the output repeats recorded text:\n%s", target, r.out)
		}
	}
}
