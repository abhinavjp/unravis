package blackbox

import (
	"math"
	"os"
	"strings"
	"testing"
)

// BL-994: keep.days and keep.maxGB change, are audited, and roll back.
func TestBL991KeepChangesApplyHistoryAndRollback(t *testing.T) {
	g := changeRig(t)
	for _, tc := range []struct {
		op     ChangeOp
		detail string
	}{
		{ChangeOp{Verb: OpKeepDays, KeepDays: LiveKeepDays}, "keep.days 30"},
		{ChangeOp{Verb: OpKeepMaxGB, MaxGB: 3.5}, "keep.maxGB 3.5"},
		{ChangeOp{Verb: OpKeepMaxGB, MaxGB: 3}, "keep.maxGB 3"},
	} {
		res, err := g.m.ChangeConfig(tc.op)
		if err != nil || !res.Restarted || res.Line.Detail != tc.detail {
			t.Fatalf("change = %+v, error = %v", res, err)
		}
	}
	cur := g.installedCfg(t)
	if cur.KeepDays != 30 || cur.MaxGB != 3 {
		t.Fatalf("installed keepDays %d, maxGB %v", cur.KeepDays, cur.MaxGB)
	}
	raw, err := os.ReadFile(g.p.ConfigPath)
	compact := strings.ReplaceAll(string(raw), " ", "")
	if err != nil || !strings.Contains(compact, `"keepDays":30`) || !strings.Contains(compact, `"maxGB":3`) {
		t.Fatalf("blackbox.json does not hold the values (%v): %s", err, raw)
	}
	h, err := g.m.History()
	if err != nil || !h.Verified || len(h.Lines) != 3 || h.Lines[0].Verb != OpKeepDays || h.Lines[1].Verb != OpKeepMaxGB {
		t.Fatalf("history = %+v, error = %v", h, err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if cur := g.installedCfg(t); cur.KeepDays != 30 || cur.MaxGB != 3.5 {
		t.Fatalf("after one roll-back keepDays %d, maxGB %v", cur.KeepDays, cur.MaxGB)
	}
	if _, err := g.m.RollbackConfig(); err != nil { // a roll-back is itself a change: it goes back and forth
		t.Fatal(err)
	}
	if cur := g.installedCfg(t); cur.MaxGB != 3 {
		t.Fatalf("second roll-back maxGB %v", cur.MaxGB)
	}
}

func TestKeepRollbackRestoresDefaults(t *testing.T) {
	g := changeRig(t)
	before := g.installedCfg(t)
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpKeepDays, KeepDays: 30}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if cur := g.installedCfg(t); cur.KeepDays != before.KeepDays || cur.MaxGB != before.MaxGB {
		t.Fatalf("keepDays %d maxGB %v, want %d %v", cur.KeepDays, cur.MaxGB, before.KeepDays, before.MaxGB)
	}
}

func TestKeepChangesRefuseBadValuesAndLeaveTheFileAlone(t *testing.T) {
	g := changeRig(t)
	want, err := os.ReadFile(g.p.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []ChangeOp{
		{Verb: OpKeepDays, KeepDays: 0},
		{Verb: OpKeepDays, KeepDays: 366},
		{Verb: OpKeepDays, KeepDays: -1},
		{Verb: OpKeepMaxGB, MaxGB: 0},
		{Verb: OpKeepMaxGB, MaxGB: -1},
		{Verb: OpKeepMaxGB, MaxGB: math.NaN()},
		{Verb: OpKeepMaxGB, MaxGB: math.Inf(1)},
		{Verb: OpKeepMaxGB, MaxGB: 1e9},
		{Verb: OpKeepMaxGB, MaxGB: 10001},
	} {
		_, err := g.m.ChangeConfig(op)
		if !reasonIs(err, ReasonChangeRefused) || !strings.Contains(err.Error(), "must be") {
			t.Errorf("%+v: %v", op, err)
		}
		got, rerr := os.ReadFile(g.p.ConfigPath)
		if rerr != nil || string(got) != string(want) {
			t.Fatalf("%+v changed the settings file", op)
		}
	}
	if g.svc.did("stop") != 0 {
		t.Errorf("a refused change restarted the recorder: %v", g.svc.calls)
	}
	if h, err := g.m.History(); err != nil || len(h.Lines) != 0 {
		t.Errorf("history = %+v, error = %v", h, err)
	}
}

func TestKeepBoundsAreAccepted(t *testing.T) {
	base := testConfig(t)
	for _, op := range []ChangeOp{
		{Verb: OpKeepDays, KeepDays: 1}, {Verb: OpKeepDays, KeepDays: 365},
		{Verb: OpKeepMaxGB, MaxGB: 0.1}, {Verb: OpKeepMaxGB, MaxGB: 10000},
	} {
		if _, err := op.Apply(base); err != nil {
			t.Errorf("%+v: %v", op, err)
		}
	}
	if LiveKeepDays != 30 || DefaultKeepDays != 7 || DefaultMaxGB != 2.0 {
		t.Errorf("constants moved: %d %d %v", LiveKeepDays, DefaultKeepDays, DefaultMaxGB)
	}
}
