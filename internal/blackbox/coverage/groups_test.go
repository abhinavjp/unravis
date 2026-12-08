package coverage

import "testing"

func TestBL1005GroupMapIsComplete(t *testing.T) {
	for _, g := range []string{"cpu", "memory", "disk", "network", "volumes", "procs", "logs", "http", "iis", "iisLog", "diskCpu", "sqlHost", "clr", "proc10", "procIO", "events", "tcp", "aspnet", "memPressure", "vm", "dumps", "sqlLog", "extraCounters", "paths", "facts", "redis", "mongo", "mongoOps", "host", "sqlDmv", "processes", "services"} {
		if _, ok := groups[g]; !ok {
			t.Errorf("missing group: %s", g)
		}
	}
	if TypeOfGroup("sqlLog") != TypeSQL || TypeOfGroup("unknown") != TypeHost {
		t.Fatal("mapping decision")
	}
}
