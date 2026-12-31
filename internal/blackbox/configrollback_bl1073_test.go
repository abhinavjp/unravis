package blackbox

import (
	"context"
	"slices"
	"testing"
)

func bl1073Change(t *testing.T, g *svcRig, op ChangeOp) int {
	t.Helper()
	res, err := g.m.ChangeConfig(op)
	if err != nil {
		t.Fatal(err)
	}
	return res.Line.Seq
}

func TestBL1073RollbackOnlyUndoesTheChangeShown(t *testing.T) {
	g := changeRig(t)
	first := bl1073Change(t, g, ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileEverything})
	second := bl1073Change(t, g, ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileDeep})
	for _, seq := range []int{0, -1, first, second + 1} {
		if _, err := g.m.RollbackConfigAt(seq, true); !reasonIs(err, ReasonChangeRefused) {
			t.Fatalf("seq %d: error = %v, want refused", seq, err)
		}
	}
	if got := g.installedCfg(t).SQLProfileName(); got != SQLProfileDeep {
		t.Fatalf("a refused undo changed the profile to %s", got)
	}
	res, err := g.m.RollbackConfigAt(second, false)
	if err != nil || res.Line.Verb != OpRollback || g.installedCfg(t).SQLProfileName() != SQLProfileEverything {
		t.Fatalf("undo = %+v, %v", res.Line, err)
	}
	// The same number a second time is stale: it would otherwise redo what was just undone.
	if _, err := g.m.RollbackConfigAt(second, true); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("stale undo: %v", err)
	}
}

func TestBL1073RollbackRefusedWhenSettingsChangedOutsideTheList(t *testing.T) {
	g := changeRig(t)
	seq := bl1073Change(t, g, ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileEverything})
	if h, err := g.m.History(); err != nil || h.Undo != seq {
		t.Fatalf("offered undo = %d, %v, want %d", h.Undo, err, seq)
	}
	cur := g.installedCfg(t)
	cur.KeepDays++ // a save from the app writes no line in the list
	if _, err := g.m.ApplyConfig(cur); err != nil {
		t.Fatal(err)
	}
	if h, err := g.m.History(); err != nil || h.Undo != 0 {
		t.Fatalf("offered undo after a save = %d, %v, want none", h.Undo, err)
	}
	if _, err := g.m.RollbackConfigAt(seq, true); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("error = %v", err)
	}
	if got := g.installedCfg(t); got.KeepDays != cur.KeepDays {
		t.Fatalf("keep days = %d, want %d", got.KeepDays, cur.KeepDays)
	}
}

func TestBL1073RollbackNeverTurnsQueryTextOnSilently(t *testing.T) {
	g := changeRig(t)
	bl1073Change(t, g, ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileDeep})
	bl1073Change(t, g, ChangeOp{Verb: OpSQLQueryText, QueryText: "on"})
	off := bl1073Change(t, g, ChangeOp{Verb: OpSQLQueryText, QueryText: "off"})
	if _, err := g.m.RollbackConfigAt(off, false); !reasonIs(err, ReasonConfirmQueryText) {
		t.Fatalf("error = %v, want confirm", err)
	}
	if on, _ := g.installedCfg(t).SQLQueryText(); on {
		t.Fatal("query text came back without a yes")
	}
	if _, err := g.m.RollbackConfigAt(off, true); err != nil {
		t.Fatal(err)
	}
	if on, _ := g.installedCfg(t).SQLQueryText(); !on {
		t.Fatal("query text is not back after the yes")
	}
}

func TestBL1073StartsQueryText(t *testing.T) {
	cfg := func(profile string, text bool, max int) Config {
		return Config{SQL: &SQLSettings{Profile: profile, QueryText: text, QueryTextMaxChars: max}}
	}
	for name, tc := range map[string]struct {
		cur, want Config
		starts    bool
	}{
		"switch on":           {cfg(SQLProfileDeep, false, 0), cfg(SQLProfileDeep, true, 0), true},
		"dormant switch":      {Config{}, cfg("", true, 0), true},
		"dormant comes alive": {cfg("", true, 0), cfg(SQLProfileDeep, true, 0), true},
		"larger statements":   {cfg(SQLProfileDeep, true, 500), cfg(SQLProfileDeep, true, 1000), true},
		"already on":          {cfg(SQLProfileDeep, true, 0), cfg(SQLProfileDeep, true, 0), false},
		"switch off":          {cfg(SQLProfileDeep, true, 0), cfg(SQLProfileDeep, false, 0), false},
	} {
		if got := startsQueryText(tc.cur, tc.want); got != tc.starts {
			t.Errorf("%s: %v, want %v", name, got, tc.starts)
		}
	}
}

func TestBL1073HelperCallsAreElevatedAndNamed(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true,"restarted":true,"history":{"lines":[],"verified":true,"pending":false}}`}
	pc := &ThisPC{Elev: f, Program: "p"}
	if _, err := pc.ConfigHistory(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := pc.ConfigRollback(context.Background(), 7, false); err != nil {
		t.Fatal(err)
	}
	if _, err := pc.ConfigRollback(context.Background(), 0, true); err == nil || len(f.calls) != 2 {
		t.Fatalf("seq 0 reached the helper: %v, %d calls", err, len(f.calls))
	}
	want := [][]string{{"changes-list", "--json"}, {"changes-undo", "--json", "--expect-seq", "7"}}
	for i, c := range f.calls {
		if !c.elevated || !slices.Equal(c.args, want[i]) {
			t.Errorf("call %d = %+v", i, c)
		}
	}
}
