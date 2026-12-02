package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"api-audit-explorer/internal/server"
	"api-audit-explorer/internal/tray"
)

var bbT0 = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func glance(id, name, state string) server.BlackboxGlance {
	ls := bbT0.Add(-12 * time.Second)
	return server.BlackboxGlance{ID: id, Name: name, State: state, Version: "1.4.0", LastSample: &ls, IntervalSeconds: 10}
}

func TestViewBlackboxLines(t *testing.T) {
	failed := glance("a", "SERVER-A", "running")
	failed.UpdateState = "failed"
	cases := []struct {
		name   string
		list   []server.BlackboxGlance
		since  map[string]time.Time
		line   string
		act    bool
		attn   bool
		hasTip string
	}{
		{"none", nil, nil, "", false, false, ""},
		{"one recording", []server.BlackboxGlance{glance("a", "A", "running")}, nil, "Blackbox: recording, last reading 12 s ago", false, false, "last reading 12 s ago"},
		{"two recording", []server.BlackboxGlance{glance("a", "A", "running"), glance("b", "B", "running-late")}, nil, "Blackbox: 2 recording", false, false, "2 recording"},
		{"stopped a minute", []server.BlackboxGlance{glance("a", "SERVER-A", "stopped")}, map[string]time.Time{"a": bbT0.Add(-time.Minute)}, "Blackbox on SERVER-A: stopped", true, false, "SERVER-A stopped"},
		{"stopped long", []server.BlackboxGlance{glance("a", "SERVER-A", "stopped")}, map[string]time.Time{"a": bbT0.Add(-6 * time.Minute)}, "Blackbox on SERVER-A: stopped", true, true, "SERVER-A stopped"},
		{"not answering is no dot", []server.BlackboxGlance{glance("a", "SERVER-A", "unreachable")}, nil, "Blackbox on SERVER-A: not answering", true, false, "not answering"},
		{"key refused", []server.BlackboxGlance{func() server.BlackboxGlance {
			g := glance("a", "SERVER-A", "unreachable")
			g.KeyRefused = true
			return g
		}()}, nil, "Blackbox on SERVER-A: key not accepted", true, false, "key not accepted"},
		{"two problems", []server.BlackboxGlance{glance("a", "A", "stopped"), glance("b", "B", "unreachable")}, nil, "Blackbox: 2 need a look, click to check", true, false, "open Unravis to check"},
		{"update failed", []server.BlackboxGlance{failed}, nil, "Blackbox on SERVER-A could not update", true, true, "update failed"},
		{"nothing placed", []server.BlackboxGlance{glance("a", "A", "not-placed")}, nil, "Blackbox on A: not found, click to check", true, false, "A not found, open Unravis to check"},
		{"one recording one gone", []server.BlackboxGlance{glance("a", "A", "running"), glance("b", "B", "not-found")}, nil, "Blackbox: 1 recording, 1 need a look, click to check", true, false, "need a look"},
		{"two gone", []server.BlackboxGlance{glance("a", "A", "not-found"), glance("b", "B", "not-placed")}, nil, "Blackbox: 2 not found, click to check", true, false, "2 not found"},
	}
	for _, c := range cases {
		v := viewBlackbox(bbSnap{List: c.list, Since: c.since}, bbT0)
		if v.Has != (len(c.list) > 0) || v.Line != c.line || v.Act != c.act || v.Attention != c.attn || !strings.Contains(v.Tip, c.hasTip) {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
}

func TestViewBlackboxClipsLongNamesAndTextStaysInLimits(t *testing.T) {
	g := glance("a", strings.Repeat("É", 100), "stopped")
	v := viewBlackbox(bbSnap{List: []server.BlackboxGlance{g}}, bbT0)
	if n := utf8.RuneCountInString(v.Line); n > tray.MaxTextRunes {
		t.Errorf("line is %d characters", n)
	}
}

func TestSampleAge(t *testing.T) {
	for d, want := range map[time.Duration]string{-time.Second: "just now", 0: "0 s ago", 89 * time.Second: "89 s ago", 3 * time.Minute: "3 minutes ago"} {
		if got := sampleAge(bbT0, bbT0.Add(-d)); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

func TestBBCacheTracksHowLongARecorderIsStopped(t *testing.T) {
	now := bbT0
	state := "stopped"
	c := newBBCache(func(context.Context) []server.BlackboxGlance {
		g := glance("a", "A", state)
		g.LastSample = nil // no manifest time: a stop counts from when it was first seen
		return []server.BlackboxGlance{g}
	}, func() time.Time { return now })
	c.refresh(context.Background())
	now = now.Add(6 * time.Minute)
	s := c.refresh(context.Background())
	if !s.stoppedLong("a", now) {
		t.Fatalf("since = %v", s.Since)
	}
	state = "running"
	now = now.Add(time.Minute)
	if s = c.refresh(context.Background()); len(s.Since) != 0 {
		t.Fatalf("a running recorder still counted as stopped: %v", s.Since)
	}
	state = "stopped"
	now = now.Add(time.Minute)
	if s = c.refresh(context.Background()); s.stoppedLong("a", now) {
		t.Fatal("a new stop started counted from the old one")
	}
}

type bbRig struct {
	n      *bbNoticer
	shown  []tray.Notice
	opened []string
	err    error
	now    time.Time
}

func newBBRig(t *testing.T) *bbRig {
	r := &bbRig{now: bbT0}
	r.n = &bbNoticer{
		mem: openBBMemory(filepath.Join(t.TempDir(), "bb.json")),
		notify: func(n tray.Notice) error {
			if r.err != nil {
				return r.err
			}
			r.shown = append(r.shown, n)
			return nil
		},
		openTo: func(to string) { r.opened = append(r.opened, to) },
		now:    func() time.Time { return r.now },
	}
	return r
}

func TestBBNoticerFirstSightIsSilentThenAVersionChangeIsTold(t *testing.T) {
	r := newBBRig(t)
	g := glance("a", "SERVER-A", "running")
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 0 {
		t.Fatalf("told on first sight: %+v", r.shown)
	}
	g.Version = "1.4.1"
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 1 || r.shown[0].Title != "Blackbox on SERVER-A has been updated" || !strings.Contains(r.shown[0].Text, "1.4.1") {
		t.Fatalf("shown = %+v", r.shown)
	}
	r.shown[0].OnClick()
	if len(r.opened) != 1 || r.opened[0] != "blackbox" {
		t.Fatalf("opened = %v", r.opened)
	}
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 1 {
		t.Fatal("told twice")
	}
	// A restart (new noticer, same file) does not repeat it, and a later change is told.
	again := &bbNoticer{mem: openBBMemory(r.n.mem.path), notify: r.n.notify, now: r.n.now}
	again.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	g.Version = "1.4.2"
	again.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 2 {
		t.Fatalf("shown = %d", len(r.shown))
	}
}

func TestBBNoticerUpdateFailureOncePerVersion(t *testing.T) {
	r := newBBRig(t)
	g := glance("a", "SERVER-A", "running")
	g.UpdateState, g.UpdateLatest = "failed", "1.4.1"
	s := bbSnap{List: []server.BlackboxGlance{g}}
	r.n.onSnap(s)
	r.n.onSnap(s)
	if len(r.shown) != 1 || !strings.Contains(r.shown[0].Text, "still recording on 1.4.0") {
		t.Fatalf("shown = %+v", r.shown)
	}
	g.UpdateLatest = "1.4.2"
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 2 {
		t.Fatal("a failure of a newer version was hidden")
	}
}

func TestBBNoticerStopIsToldOncePerStopAndOnlyAfterFiveMinutes(t *testing.T) {
	r := newBBRig(t)
	g := glance("a", "SERVER-A", "stopped")
	snap := func(began time.Duration) bbSnap {
		return bbSnap{List: []server.BlackboxGlance{g}, Since: map[string]time.Time{"a": bbT0.Add(-began)}}
	}
	r.n.onSnap(snap(4 * time.Minute))
	if len(r.shown) != 0 {
		t.Fatal("told before five minutes")
	}
	r.n.onSnap(snap(6 * time.Minute))
	r.n.onSnap(snap(6 * time.Minute))
	if len(r.shown) != 1 || r.shown[0].Title != "Blackbox on SERVER-A has stopped recording" || !strings.Contains(r.shown[0].Text, "6 minutes ago") {
		t.Fatalf("shown = %+v", r.shown)
	}
	// A restart of this app while the recorder is still stopped does not tell it again.
	again := &bbNoticer{mem: openBBMemory(r.n.mem.path), notify: r.n.notify, now: r.n.now}
	again.onSnap(snap(6 * time.Minute))
	if len(r.shown) != 1 {
		t.Fatalf("told again after a restart: %d", len(r.shown))
	}
	g.State = "running"
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	g.State = "stopped"
	r.n.onSnap(snap(5 * time.Minute))
	if len(r.shown) != 2 {
		t.Fatal("a second stop was not told")
	}
}

func TestBBCacheKeepsAStopThroughUnreachableLooksAndStartsItFromTheLastSample(t *testing.T) {
	now := bbT0
	last := bbT0.Add(-2 * time.Hour)
	g := glance("a", "A", "stopped")
	g.LastSample = &last
	c := newBBCache(func(context.Context) []server.BlackboxGlance { return []server.BlackboxGlance{g} }, func() time.Time { return now })
	s := c.refresh(context.Background())
	if !s.Since["a"].Equal(last) || !s.stoppedLong("a", now) {
		t.Fatalf("a stop already two hours old should count from its last sample: %v", s.Since)
	}
	g.State = "unreachable"
	now = now.Add(time.Minute)
	if s = c.refresh(context.Background()); !s.Since["a"].Equal(last) {
		t.Fatalf("an unreachable look ended the stop: %v", s.Since)
	}
	g.State = "stopped"
	now = now.Add(time.Minute)
	if s = c.refresh(context.Background()); !s.Since["a"].Equal(last) {
		t.Fatalf("the stop was restarted after a flap: %v", s.Since)
	}
}

func TestBBNoticerRetriesWhenTheIconIsNotUpAndDropsRefusals(t *testing.T) {
	r := newBBRig(t)
	g := glance("a", "A", "running")
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	g.Version = "1.5.0"
	r.err = tray.ErrNotRunning
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	r.err = nil
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 1 {
		t.Fatalf("shown = %d", len(r.shown))
	}
	g.Version = "1.6.0"
	r.err = tray.ErrUnsupported
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	r.err = nil
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 2 {
		t.Fatalf("shown = %d", len(r.shown))
	}
}

func TestBBMemoryForgetsRemovedBlackboxesAndTellsMostImportantFirst(t *testing.T) {
	r := newBBRig(t)
	r.n.mem.setSeen("gone", "1.0")
	a := glance("a", "A", "stopped")
	a.UpdateState, a.UpdateLatest = "failed", "2"
	a.Version = "1.4.0"
	r.n.mem.setSeen("a", "1.3.0")
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{a}, Since: map[string]time.Time{"a": bbT0.Add(-10 * time.Minute)}})
	if _, ok := r.n.mem.seen("gone"); ok {
		t.Error("a removed Blackbox is still remembered")
	}
	if len(r.shown) != 1 || !strings.Contains(r.shown[0].Title, "could not update") {
		t.Fatalf("failure should come first: %+v", r.shown)
	}
}

func TestBBStopKeyIsStableWhenThereIsNoLastSample(t *testing.T) {
	g := glance("a", "A", "stopped")
	g.LastSample = nil
	k1 := bbStopKey(g, bbSnap{Since: map[string]time.Time{"a": bbT0}}, bbT0)
	k2 := bbStopKey(g, bbSnap{Since: map[string]time.Time{"a": bbT0.Add(40 * time.Minute)}}, bbT0.Add(50*time.Minute))
	if k1 != k2 {
		t.Fatalf("key changed with the clock: %q vs %q", k1, k2)
	}
	r := newBBRig(t)
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}, Since: map[string]time.Time{"a": bbT0.Add(-10 * time.Minute)}})
	if len(r.shown) != 1 {
		t.Fatalf("shown = %d", len(r.shown))
	}
	// The app restarts hours later: the stop is "first seen" again at a new time, but it is the same stop.
	r.now = bbT0.Add(3 * time.Hour)
	again := &bbNoticer{mem: openBBMemory(r.n.mem.path), notify: r.n.notify, now: r.n.now}
	again.onSnap(bbSnap{List: []server.BlackboxGlance{g}, Since: map[string]time.Time{"a": r.now.Add(-10 * time.Minute)}})
	if len(r.shown) != 1 {
		t.Fatalf("told again after a restart: %d", len(r.shown))
	}
	// Once the recorder records again, a new stop is told.
	g.State = "running"
	again.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	g.State = "stopped"
	again.onSnap(bbSnap{List: []server.BlackboxGlance{g}, Since: map[string]time.Time{"a": r.now.Add(-10 * time.Minute)}})
	if len(r.shown) != 2 {
		t.Fatalf("a second stop was not told: %d", len(r.shown))
	}
}

func TestBBNoticerOldStopHasTheDotButNoPopup(t *testing.T) {
	g := glance("a", "A", "stopped")
	old := bbT0.Add(-25 * time.Hour)
	g.LastSample = &old
	s := bbSnap{List: []server.BlackboxGlance{g}, Since: map[string]time.Time{"a": old}}
	if v := viewBlackbox(s, bbT0); !v.Attention || v.Line != "Blackbox on A: stopped" {
		t.Fatalf("an old stop lost its dot: %+v", v)
	}
	r := newBBRig(t)
	r.n.onSnap(s)
	if len(r.shown) != 0 {
		t.Fatalf("a 25 hour old stop gave a pop-up: %+v", r.shown)
	}
	recent := bbT0.Add(-23 * time.Hour)
	g.LastSample = &recent
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}, Since: map[string]time.Time{"a": recent}})
	if len(r.shown) != 1 || !strings.Contains(r.shown[0].Text, "23 hours ago") {
		t.Fatalf("a stop inside a day was not told: %+v", r.shown)
	}
}

func TestBBNoticerFailedUpdateWithNoVersionIsToldAgainAfterItRecovers(t *testing.T) {
	r := newBBRig(t)
	g := glance("a", "A", "running")
	g.UpdateState, g.UpdateLatest = "failed", ""
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 1 {
		t.Fatalf("shown = %d", len(r.shown))
	}
	// An unreadable look (no update state) does not end the failure.
	g.UpdateState = ""
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	g.UpdateState = "failed"
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 1 {
		t.Fatalf("told again with no recovery: %d", len(r.shown))
	}
	g.UpdateState = "idle"
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	g.UpdateState = "failed"
	r.n.onSnap(bbSnap{List: []server.BlackboxGlance{g}})
	if len(r.shown) != 2 {
		t.Fatalf("a later failure was silent: %d", len(r.shown))
	}
}
