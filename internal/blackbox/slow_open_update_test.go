package blackbox

import (
	"errors"
	"testing"
	"time"
)

// BL-1190: the recorder opens its recordings before its status port. When that takes several minutes the recorder's own updater
// must keep waiting: a rollback also puts the version on the list that is never offered again.
func TestBL1190SelfUpdateWaitsForARecorderThatOpensItsRecordingsSlowly(t *testing.T) {
	g := updateRig(t)
	p := pending{From: "1.0.0", To: "1.1.0", At: time.Now().Add(-time.Second)}
	bl710StartFor(t, g, p)
	g.env.aliveFails = 5 * answerRounds // about five minutes of refused connections
	res, err := g.m.Update()
	if err != nil || !res.Updated || !res.Restarted {
		t.Fatalf("%+v %v", res, err)
	}
	if out, ok := readUpdateResult(bl710UpdatesDir(g.prog), p); !ok || out != UpdateDone {
		t.Fatalf("result %q %v", out, ok)
	}
}

// The longer wait still ends: a program that never answers is rolled back and the version is marked.
func TestBL1190SelfUpdateStillRollsBackAProgramThatNeverAnswers(t *testing.T) {
	g := updateRig(t)
	p := pending{From: "1.0.0", To: "1.1.0", At: time.Now().Add(-time.Second)}
	bl710StartFor(t, g, p)
	g.env.aliveFails = 1 << 20
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if g.env.alive != selfAnswerMinutes*answerRounds {
		t.Fatalf("probes %d", g.env.alive)
	}
	if out, ok := readUpdateResult(bl710UpdatesDir(g.prog), p); !ok || out != UpdateRolledBack {
		t.Fatalf("result %q %v", out, ok)
	}
}

// The new program drops the pending marker after the confirm time. If the helper could still be waiting then, its rollback would
// find no marker, record nothing, and the same version would be installed and rolled back again and again.
func TestBL1190MarkerOutlivesTheLongestWait(t *testing.T) {
	// The last probe may start just inside the window: eight tries of up to 3 seconds and a half second pause each.
	longest := selfAnswerMinutes*answerWindow + 8*(3*time.Second+500*time.Millisecond)
	if selfUpdateConfirm <= longest {
		t.Fatalf("the marker is dropped after %s, the helper may wait %s", selfUpdateConfirm, longest)
	}
	if selfUpdateConfirm >= staleAfter {
		t.Fatalf("confirm time %s reaches the stale age %s", selfUpdateConfirm, staleAfter)
	}
}
