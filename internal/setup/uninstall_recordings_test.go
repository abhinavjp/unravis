package setup

import (
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/datadir"
)

// BL-1596: "delete my cases" is not a yes to deleting the recordings, also when the Blackbox records into a folder inside the data folder.
func TestUninstallDeletingCasesKeepsRecordingsInsideTheDataFolder(t *testing.T) {
	for _, scope := range []Scope{ScopeMachine, ScopeUser} {
		t.Run(string(scope), func(t *testing.T) {
			e := newEnv(t, "1.2.0")
			opts := e.machineOpts()
			if scope == ScopeUser {
				opts = e.userOpts()
			}
			e.mustRun(OpInstall, opts, UninstallOptions{})
			l := NewLayout(opts, e.dirs)
			root, cases := l.SharedRoot, l.SharedCases
			if scope == ScopeUser {
				root = l.UserData[1]
				cases = filepath.Join(root, "cases")
			}
			cfg := blackbox.Default()
			cfg.Name, cfg.Folder, cfg.LogPaths = "web-b", filepath.Join(root, "recorder", "Blackbox"), []string{e.dirs.Temp}
			raw, err := cfg.Marshal()
			if err != nil {
				t.Fatal(err)
			}
			_, cfgPath, _ := l.BlackboxPaths()
			writeFile(t, cfgPath, string(raw))
			recording := filepath.Join(cfg.Folder, "bb-20261027-10.ndjson")
			sqlRecording := filepath.Join(cfg.Folder, "sql", "bb-sql-20261027-10.ndjson")
			theCase := filepath.Join(cases, "case-1", "case.db")
			beside := filepath.Join(root, "recorder", "other.txt")
			for _, f := range []string{recording, sqlRecording, theCase, beside} {
				writeFile(t, f, "data")
			}

			res := e.run(OpUninstall, Options{}, UninstallOptions{DeleteCases: true, ConfirmCases: ConfirmDeleteWord})
			if res.Outcome != OutcomeDone {
				t.Fatalf("%+v", res)
			}
			if !exists(recording) || !exists(sqlRecording) {
				t.Fatalf("the recordings were deleted without a yes; the result says kept: %v", res.Kept)
			}
			if exists(theCase) || exists(beside) {
				t.Error("what the person asked to delete is still there")
			}
			if scope == ScopeMachine {
				if err := datadir.TrustSharedFolder(root, e.f.Sec.Read, AnchorReader(e.f.Reg)); err != nil {
					t.Errorf("a later install would refuse the kept folder: %v", err)
				}
			}
			e.mustRun(OpInstall, opts, UninstallOptions{})
			if got, _ := os.ReadFile(recording); string(got) != "data" { //nolint:gosec // a file this test wrote
				t.Error("installing again lost the recording")
			}
		})
	}
}
