package blackbox

import (
	"os"
	"path/filepath"
	"testing"
)

// A roll-back puts the recorded process level back, and going back and forth works both ways.
func TestRollbackRestoresTheProcessScope(t *testing.T) {
	for _, level := range []string{"all", "top50"} {
		g := changeRig(t)
		if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpProcessScope, Scope: level}); err != nil {
			t.Fatal(err)
		}
		if got := g.installedCfg(t).Record.ProcessScope; got != level {
			t.Fatalf("%s: saved scope %q", level, got)
		}
		if _, err := g.m.RollbackConfig(); err != nil {
			t.Fatalf("%s: roll-back: %v", level, err)
		}
		if got := g.installedCfg(t).Record.ProcessScope; got != "" {
			t.Fatalf("%s: after the roll-back the scope is still %q", level, got)
		}
		if _, err := g.m.RollbackConfig(); err != nil {
			t.Fatalf("%s: second roll-back: %v", level, err)
		}
		if got := g.installedCfg(t).Record.ProcessScope; got != level {
			t.Fatalf("%s: after the second roll-back the scope is %q", level, got)
		}
	}
}

// A process scope change whose process died is undone for real before "recovered" is written.
func TestCrashRecoveryRestoresTheProcessScope(t *testing.T) {
	g := changeRig(t)
	before := g.installedCfg(t)
	dir := g.changeDir()
	if err := g.m.prepareChangeDir(dir); err != nil {
		t.Fatal(err)
	}
	snap, err := writeSnapshot(dir, 1, before)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePending(dir, pendingMark{Seq: 1, Snapshot: snap, Detail: "record.processScope all"}); err != nil {
		t.Fatal(err)
	}
	changed, err := ChangeOp{Verb: OpProcessScope, Scope: "all"}.Apply(before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.ApplyConfig(changed); err != nil { // saved and restarted, then the process died
		t.Fatal(err)
	}
	if _, err := g.m.RollbackConfig(); err == nil {
		t.Fatal("the roll-back should say that the unfinished change was undone")
	}
	h, err := g.m.History()
	if err != nil || len(h.Lines) != 1 || h.Lines[0].Result != "recovered" {
		t.Fatalf("history = %+v, %v", h, err)
	}
	if got := g.installedCfg(t).Record.ProcessScope; got != "" {
		t.Fatalf("the history says recovered but the scope is still %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, pendingFileName)); err == nil {
		t.Fatal("the marker is still there")
	}
}
