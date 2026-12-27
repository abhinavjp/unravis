package figures

import (
	"strings"
	"testing"
)

// TestBL1012ShortNamesNoHostileText: a short name names an app pool, an instance, a drive or a site number only when that name is a safe
// one, and never a program, a service, a path or a counter an owner typed in.
func TestBL1012ShortNamesNoHostileText(t *testing.T) {
	for _, c := range []struct {
		key   string
		named bool
		want  string
	}{
		{"cpu", false, "Processor busy"},
		{"http.ShopPool.currentQueueSize", true, "Requests waiting in the queue (app pool ShopPool)"},
		{`http.C:\sites\Planted.currentQueueSize`, true, "Requests waiting in the queue (one app pool)"},
		{"http.SELECT planted FROM x.currentQueueSize", true, "Requests waiting in the queue (one app pool)"},
		{"iisLog.W3SVC1.status503", true, "Service unavailable errors (503) (IIS site W3SVC1)"},
		{"volumes.C.f", true, "Free space (drive C)"},
		{"services.W3SVC.restarts", true, "Restarts (one Windows service)"},
		{"services.W3SVC.exitCode", true, "Exit code of the last stop (one Windows service)"},
	} {
		if got := Short(c.key, c.named); got != c.want {
			t.Errorf("Short(%q) = %q, want %q", c.key, got, c.want)
		}
	}
	for _, key := range []string{"proc10.PlantedProgram.handles", "procIO.PlantedProgram.readBps", "clr.PlantedProgram.gcPct", "services.PlantedService.restarts",
		`extraCounters.\Planted(x)\y`, `volumes.D:\Planted`, "unknownGroup.Planted thing.x", "iisSites.Planted Site.bytes"} {
		if got := Short(key, true); got == "" || strings.Contains(got, "Planted") || strings.ContainsAny(got, `\:`) {
			t.Errorf("Short(%q) = %q", key, got)
		}
	}
}
