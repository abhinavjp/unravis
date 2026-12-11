package blackbox

import (
	"testing"
)

func TestRigConfigsCarryNoWindowsOnlyLogPath(t *testing.T) {
	// newSvcRig
	g1 := newSvcRig(t)
	checkConfig(t, g1.cfg)
	// newSQLRig
	g2 := newSQLRig(t)
	checkConfig(t, g2.cfg)
	// newWarnRig
	g3, _ := newWarnRig(t)
	checkConfig(t, g3.cfg)
}

func checkConfig(t *testing.T, cfg Config) {
	t.Helper()
	if len(cfg.LogPaths) == 0 {
		t.Fatalf("cfg.LogPaths is empty")
	}
	defaults := DefaultLogPaths()
	for _, p := range cfg.LogPaths {
		for _, d := range defaults {
			if p == d {
				t.Fatalf("the test rig still carries the Windows default log path; set cfg.LogPaths to a folder of this machine (it is refused on Linux)")
			}
		}
	}
}
