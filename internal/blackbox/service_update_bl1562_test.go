package blackbox

import (
	"os"
	"testing"
)

// BL-1562: a rename keeps the access list of the file that is moved in, so the staged program must hold the SQL service's launch
// entry before each rename: a helper killed right after one leaves a program the SQL service can start at the next boot.
func TestBL1562ProgramIsLaunchableBySQLAtEverySwap(t *testing.T) {
	for _, tc := range []struct {
		name     string
		initial  SvcState
		rollback bool
		swaps    int
	}{
		{name: "update", initial: SvcRunning, swaps: 1},
		{name: "SQL service stopped", initial: SvcStopped, swaps: 1},
		{name: "rollback", initial: SvcRunning, rollback: true, swaps: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := updateRig(t)
			env := &fakeSQLEnv{fakeEnv: g.env}
			g.m.Svc, g.m.Env = &twoSvc{host: g.svc, sql: &fakeSvc{state: tc.initial}}, env
			if err := writeSQLInstallMarker(sqlInstallMarkerPath(g.prog), g.cfg.Folder, g.p.ConfigPath); err != nil {
				t.Fatal(err)
			}
			if tc.rollback {
				g.env.aliveFails = answerRounds
			}
			sid, err := sqlServiceSID(SQLServiceName)
			if err != nil {
				t.Fatal(err)
			}
			swaps := 0
			g.m.rename = func(from, to string) error {
				swaps++
				if aceGrantNeeded(env.acl(from), sqlAllowACE(maskSQLProgram, sid)) {
					t.Errorf("swap %d put a program in place that the SQL service may not start", swaps)
				}
				if err := os.Rename(from, to); err != nil { //nolint:gosec // test paths
					return err
				}
				env.setACL(to, env.acl(from)) // as Windows does
				return nil
			}
			if _, err := g.m.Update(); (err != nil) != tc.rollback {
				t.Fatalf("update: %v", err)
			}
			if swaps != tc.swaps {
				t.Fatalf("swaps = %d, want %d", swaps, tc.swaps)
			}
		})
	}
}
