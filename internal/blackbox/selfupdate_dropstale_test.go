package blackbox

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// BL-717: the recorder starts with automatic update off right after the helper rolled a version back. Switching automatic update on
// later must not install that version again; an attempt that never ran leaves the version open.
func TestBL717ARollbackIsRememberedWhileAutomaticUpdateIsOff(t *testing.T) {
	for _, c := range []struct {
		outcome string
		other   bool // the result belongs to another attempt
		applies int
	}{
		{outcome: UpdateRolledBack},
		{outcome: UpdateRolledBack, other: true, applies: 1},
		{outcome: UpdateNeverStarted, applies: 1},
		{outcome: UpdateDone, applies: 1},
	} {
		prog := t.TempDir()
		dir := bl710UpdatesDir(prog)
		p := pending{From: "1.1.0", To: "1.2.0", At: time.Now().UTC()}
		bl710WriteMarker(t, prog, p)
		of := p
		if c.other {
			of.At = p.At.Add(-time.Hour)
		}
		if err := writeUpdateResult(dir, of, c.outcome, time.Now()); err != nil {
			t.Fatal(err)
		}

		DropStalePending(filepath.Join(prog, InstalledExeName))
		for _, f := range []string{pendingName, updateResultName} {
			if _, err := os.Stat(filepath.Join(dir, f)); !os.IsNotExist(err) {
				t.Fatalf("%+v: %s was left behind", c, f)
			}
		}

		r := newSURig(t, UpdateInstall)
		r.u.Dir = dir
		r.u.Reconcile(context.Background())
		r.u.CheckOnce(context.Background())
		if r.applies != c.applies {
			t.Fatalf("%+v: the version was installed %d times", c, r.applies)
		}
	}
}
