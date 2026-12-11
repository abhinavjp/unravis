package setup

import (
	"api-audit-explorer/internal/blackbox"
	"testing"
)

func TestSetupRigBlackboxConfigCarriesNoWindowsOnlyLogPath(t *testing.T) {
	e := newEnv(t, "1.2.0")
	o := e.withBlackbox(e.machineOpts(), true)
	cfg, ok := o.BlackboxConfig()
	if !ok {
		t.Fatalf("BlackboxConfig not returned")
	}
	// Ensure LogPaths not empty and not default Windows path.
	if len(cfg.LogPaths) == 0 {
		t.Fatalf("cfg.LogPaths is empty")
	}
	defaults := blackbox.DefaultLogPaths()
	for _, p := range cfg.LogPaths {
		for _, d := range defaults {
			if p == d {
				t.Fatalf("the test rig still carries the Windows default log path; set cfg.LogPaths to a folder of this machine (it is refused on Linux)")
			}
		}
	}
}
