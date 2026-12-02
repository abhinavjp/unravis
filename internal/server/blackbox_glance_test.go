package server

import (
	"context"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/tray"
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

func TestGlanceCleansWhatTheRecorderSays(t *testing.T) {
	b, g := glancerOf(t)
	b.world.put(share, bbRec("web\tb\n\u202eevil\u202c\x00\u200b", nil))
	b.mustAdd(share, "")
	got := g.Glance(context.Background())
	if len(got) != 1 || got[0].Name != "web b evil" {
		t.Fatalf("glance = %+v", got)
	}
	// What the tray builds from it is accepted whole.
	if err := tray.ValidateItems([]tray.Item{{ID: 1, Text: "Blackbox on " + got[0].Name + ": stopped"}}); err != nil {
		t.Fatalf("menu refused: %v", err)
	}
	if err := tray.ValidateNotice(tray.Notice{Title: "Blackbox on " + got[0].Name, Text: "ok"}); err != nil {
		t.Fatalf("notice refused: %v", err)
	}
}

func TestCleanGlanceText(t *testing.T) {
	for in, want := range map[string]string{
		"1.4.0":                  "1.4.0",
		" 1.4\t0\r\n":            "1.4 0",
		"\u202e1.4.0\u2069":      "1.4.0",
		"a b c\x1b[2Jd\x7fe":     "a b c[2Jde",
		strings.Repeat("é", 100): strings.Repeat("é", 40),
	} {
		if got := cleanGlanceText(in, 40); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
