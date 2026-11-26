package server

import (
	"context"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func glancerOf(t *testing.T) (*bbEnv, *BlackboxGlancer) {
	t.Helper()
	var d BlackboxDeps
	b := newBBEnv(t, func(x *BlackboxDeps) { d = *x })
	return b, NewBlackboxGlancer(d)
}

func TestBlackboxGlancerReadsWhatTheListShows(t *testing.T) {
	b, g := glancerOf(t)
	b.world.put(share, bbRec("web-b", nil))
	it := b.mustAdd(share, "")
	got := g.Glance(context.Background())
	if len(got) != 1 {
		t.Fatalf("glances = %+v", got)
	}
	x := got[0]
	if x.ID != it.ID || x.Name != "web-b" || x.State != string(blackbox.SRunning) || !x.Recording() || x.LastSample == nil || x.IntervalSeconds == 0 {
		t.Fatalf("glance = %+v", x)
	}
}

func TestBlackboxGlancerNilAndEmpty(t *testing.T) {
	if (*BlackboxGlancer)(nil).Glance(context.Background()) != nil {
		t.Error("a nil glancer gave a list")
	}
	if NewBlackboxGlancer(BlackboxDeps{}) != nil {
		t.Error("no store gave a glancer")
	}
	_, g := glancerOf(t)
	if got := g.Glance(context.Background()); len(got) != 0 {
		t.Errorf("empty list gave %+v", got)
	}
}

func TestGlanceRecordingStates(t *testing.T) {
	for st, want := range map[blackbox.PageState]bool{
		blackbox.SRunning: true, blackbox.SRunningLate: true, blackbox.SDiskLow: true,
		blackbox.SStopped: false, blackbox.SUnreachable: false, blackbox.SNotFound: false, blackbox.SNotPlaced: false,
	} {
		if got := (BlackboxGlance{State: string(st)}).Recording(); got != want {
			t.Errorf("%s recording = %v, want %v", st, got, want)
		}
	}
}
