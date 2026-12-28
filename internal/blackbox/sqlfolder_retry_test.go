package blackbox

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
	"time"
)

// BL-1106: a passing refusal of the data-folder step is tried again, a lasting one gives up with its reason, and every other
// refusal (the folder checks themselves) fails at once.
func TestInstallSQLRetriesOnlyPassingDataFolderErrors(t *testing.T) {
	passing := []struct {
		name  string
		err   error
		stage string
	}{
		{"access denied", fmt.Errorf("%w: Windows refused the owner write (%w)", errSQLFolderOwner, winAccessDenied), "data-folder-denied"},
		{"sharing violation", &fs.PathError{Op: "open", Path: "x", Err: winSharingViolation}, "data-folder-busy"},
		{"lock violation", winLockViolation, "data-folder-busy"},
		{"account not resolvable", winNoneMapped, "data-folder-account"},
	}
	for _, tc := range passing {
		t.Run(tc.name+" clears", func(t *testing.T) {
			g := newSQLRig(t)
			g.env.sqlErrs = []error{tc.err, tc.err}
			if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
				t.Fatal(err)
			}
			if len(g.env.sqlLocked) != 3 || g.env.slept != 1500*time.Millisecond {
				t.Fatalf("tries = %d, slept %v", len(g.env.sqlLocked), g.env.slept)
			}
		})
		t.Run(tc.name+" lasts", func(t *testing.T) {
			g := newSQLRig(t)
			g.env.sqlErr = tc.err
			err := g.m.InstallSQL(g.cfg, g.configPath())
			var ie *InstallError
			words, _ := SQLStageWords(tc.stage)
			if !errors.As(err, &ie) || ie.Reason != ReasonFolder || ie.Stage != tc.stage || ie.Message != words {
				t.Fatalf("err = %v", err)
			}
			if len(g.env.sqlLocked) != sqlFolderTries || g.svc.did("create") != 0 {
				t.Fatalf("tries = %d, calls %v", len(g.env.sqlLocked), g.svc.calls)
			}
		})
	}
	for name, refusal := range map[string]error{
		"untrusted owner":    errors.New("blackbox: the SQL data folder chain has an untrusted owner"),
		"owner not set":      errSQLFolderOwner,
		"privilege not held": fmt.Errorf("%w: %w", errSQLFolderOwner, winAccessDenied+1295),
	} {
		t.Run(name, func(t *testing.T) {
			g := newSQLRig(t)
			g.env.sqlErr = refusal
			err := g.m.InstallSQL(g.cfg, g.configPath())
			var ie *InstallError
			if !errors.As(err, &ie) || ie.Stage != "data-folder" || len(g.env.sqlLocked) != 1 || g.env.slept != 0 {
				t.Fatalf("err = %v, tries %d, slept %v", err, len(g.env.sqlLocked), g.env.slept)
			}
		})
	}
}
