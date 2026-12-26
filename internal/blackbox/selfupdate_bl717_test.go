package blackbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// BL-717: the helper rolled the new version back and the recorder could not be started again. An admin presses Start hours later: the
// marker is old by then, and the version must still not be installed again.
func TestBL717ARolledBackVersionIsNotRetriedWhenTheRecorderWasLeftStopped(t *testing.T) {
	for name, c := range map[string]struct {
		marker time.Duration // when the marker was written, from now
		block  bool          // the helper cannot replace result.json when it rolls back
	}{
		"plain":                            {marker: -time.Minute},
		"clock went backwards in between":  {marker: time.Hour},
		"the result could not be replaced": {marker: -time.Minute, block: true},
	} {
		t.Run(name, func(t *testing.T) {
			g := updateRig(t)
			dir := bl710UpdatesDir(g.prog)
			p := pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(c.marker).UTC()}
			bl710StartFor(t, g, p)
			g.svc.failStarts = 2 // neither the new program nor the previous one starts
			if c.block {
				g.svc.onStart = func() { // a folder that is not empty in the file's place: no rename can replace it
					g.svc.onStart = nil
					if err := errors.Join(os.Remove(updateResultPath(dir)), os.MkdirAll(filepath.Join(updateResultPath(dir), "x"), 0o700)); err != nil {
						t.Error(err)
					}
				}
			}
			_, err := g.m.Update()
			var ue *UpdateError
			if !errors.As(err, &ue) || !ue.RolledBack || ue.Running {
				t.Fatalf("want rolled back and left stopped, got %#v", err)
			}

			r := newSURig(t, UpdateInstall)
			r.u.Dir = dir
			r.u.Now = func() time.Time { return p.At.Add(5 * time.Hour) } // Start is pressed hours later
			r.u.Reconcile(context.Background())
			r.u.CheckOnce(context.Background())
			if r.stages != 0 || r.applies != 0 {
				t.Fatalf("the rolled-back version was tried again: stages %d applies %d", r.stages, r.applies)
			}
			// Only that version: the next one is offered.
			r.res.Manifest.Version = "1.3.0"
			r.u.CheckOnce(context.Background())
			if r.applies != 1 {
				t.Fatal("the next version was not offered")
			}
		})
	}
}

// A marker with no "at" has no age to judge by: it reads as old, so the version gets its one extra try and no more.
func TestBL717AMarkerWithoutATimeGetsOneMoreTry(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	for try, wantSkipped := range []bool{false, true} {
		if err := os.WriteFile(filepath.Join(r.u.Dir, pendingName), []byte(`{"from":"1.1.0","to":"1.2.0"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		r.u.Reconcile(context.Background())
		if got := r.u.tracker().Skipped("1.2.0"); got != wantSkipped {
			t.Fatalf("marker %d without a time: skipped %v, want %v", try+1, got, wantSkipped)
		}
	}
}

// A retry note for version A must not use up version B's own extra try, and B's second marker without a result skips B only.
func TestBL717ARetryNoteForAnotherVersionDoesNotCount(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	r.u.Now = func() time.Time { return clock }
	stale := func(version string) {
		t.Helper()
		r.res.Manifest.Version = version
		r.u.CheckOnce(context.Background())
		if p, ok := r.marker(t); !ok || p.To != version {
			t.Fatalf("no marker for %s", version)
		}
		clock = clock.Add(3 * time.Hour)
		r.u.Reconcile(context.Background())
	}
	stale("1.2.0") // A: its retry is noted
	stale("1.3.0") // B: the note names A
	if r.u.tracker().Skipped("1.3.0") {
		t.Fatal("the note for 1.2.0 used up the extra try of 1.3.0")
	}
	stale("1.3.0")
	if !r.u.tracker().Skipped("1.3.0") || r.u.tracker().Skipped("1.2.0") {
		t.Fatal("the second marker without a result must skip 1.3.0 and only 1.3.0")
	}
}
