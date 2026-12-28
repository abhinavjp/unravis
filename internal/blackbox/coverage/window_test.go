package coverage

import (
	"testing"
	"time"
)

var winBase = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// winAt is the base time plus a number of seconds.
func winAt(sec int) time.Time { return winBase.Add(time.Duration(sec) * time.Second) }

// winRun lists record times in ms: one every step seconds from fromSec up to (not including) toSec.
func winRun(fromSec, toSec, step int) []int64 {
	var out []int64
	for s := fromSec; s < toSec; s += step {
		out = append(out, winAt(s).UnixMilli())
	}
	return out
}

// winEvery gives every kind of Order the same record times.
func winEvery(times []int64) map[string][]int64 {
	m := map[string][]int64{}
	for _, typ := range Order {
		m[typ] = times
	}
	return m
}

func winKind(t *testing.T, r WindowResult, typ string) WindowKind {
	t.Helper()
	if len(r.Kinds) != len(WindowKinds) {
		t.Fatalf("got %d kinds, want %d", len(r.Kinds), len(WindowKinds))
	}
	for _, k := range r.Kinds {
		if k.Type == typ {
			return k
		}
	}
	t.Fatalf("kind %s missing", typ)
	return WindowKind{}
}

func winJudge(from, to int, times map[string][]int64) WindowResult {
	return JudgeWindow(WindowInput{From: winAt(from), To: winAt(to), Now: winAt(100000), IntervalSeconds: 15, Times: times})
}

func TestBL1005WindowRecordedFull(t *testing.T) {
	r := winJudge(0, 1800, winEvery(winRun(0, 1800, 15)))
	if r.TotalMinutes != 30 {
		t.Fatalf("total %d", r.TotalMinutes)
	}
	for i, typ := range Order {
		k := r.Kinds[i]
		if k.Type != typ || k.State != WindowRecorded || k.RecordedMinutes != 30 || k.TotalMinutes != 30 || len(k.Missing) != 0 || k.Say == "" {
			t.Fatalf("%s: %+v", typ, k)
		}
	}
}

func TestBL1005WindowPartlyCountsMinutes(t *testing.T) {
	t.Run("7 minute hole", func(t *testing.T) {
		times := append(winRun(0, 600, 15), winRun(1020, 1800, 15)...)
		k := winKind(t, winJudge(0, 1800, winEvery(times)), TypeProcesses)
		if k.State != WindowPartly || k.RecordedMinutes != 23 || k.TotalMinutes != 30 {
			t.Fatalf("%+v", k)
		}
		if len(k.Missing) != 1 || !k.Missing[0].From.Equal(winAt(600)) || !k.Missing[0].To.Equal(winAt(1020)) {
			t.Fatalf("missing %+v", k.Missing)
		}
		if k.Missing[0].From.Format(time.RFC3339) != "2026-12-01T12:10:00Z" || k.Missing[0].To.Format(time.RFC3339) != "2026-12-01T12:17:00Z" {
			t.Fatalf("times %v", k.Missing)
		}
	})
	t.Run("hole of exactly 2 intervals is not a gap", func(t *testing.T) {
		times := append(winRun(0, 301, 15), winRun(330, 1800, 15)...)
		k := winKind(t, winJudge(0, 1800, winEvery(times)), TypeProcesses)
		if k.State != WindowRecorded || len(k.Missing) != 0 {
			t.Fatalf("%+v", k)
		}
	})
	t.Run("hole of 2 intervals and 1 second is a gap", func(t *testing.T) {
		times := append(winRun(0, 301, 15), winRun(331, 1800, 15)...)
		k := winKind(t, winJudge(0, 1800, winEvery(times)), TypeProcesses)
		if k.State != WindowPartly || k.RecordedMinutes != 29 || len(k.Missing) != 1 {
			t.Fatalf("%+v", k)
		}
		if !k.Missing[0].From.Equal(winAt(315)) || !k.Missing[0].To.Equal(winAt(331)) {
			t.Fatalf("missing %+v", k.Missing)
		}
	})
	t.Run("first record 31 s after start is a gap", func(t *testing.T) {
		k := winKind(t, winJudge(0, 1800, winEvery(winRun(31, 1800, 15))), TypeProcesses)
		if k.State != WindowPartly || len(k.Missing) != 1 || !k.Missing[0].From.Equal(winAt(0)) || !k.Missing[0].To.Equal(winAt(31)) {
			t.Fatalf("%+v", k)
		}
	})
	t.Run("first record 30 s after start is not a gap", func(t *testing.T) {
		k := winKind(t, winJudge(0, 1800, winEvery(winRun(30, 1800, 15))), TypeProcesses)
		if k.State != WindowRecorded || len(k.Missing) != 0 {
			t.Fatalf("%+v", k)
		}
	})
	t.Run("last record 45 s before end is a gap", func(t *testing.T) {
		k := winKind(t, winJudge(0, 1800, winEvery(winRun(0, 1770, 15))), TypeProcesses)
		// last record at 1755 covers to 1770; 1800-1755 = 45 s > 30 s so the end is not covered
		if k.State != WindowPartly || len(k.Missing) != 1 || !k.Missing[0].From.Equal(winAt(1770)) || !k.Missing[0].To.Equal(winAt(1800)) {
			t.Fatalf("%+v", k)
		}
	})
	t.Run("records outside the window and out of order are handled", func(t *testing.T) {
		times := append(winRun(1800, 2400, 15), winRun(-600, 0, 15)...)
		times = append(times, winRun(0, 1800, 15)...)
		for i, j := 0, len(times)-1; i < j; i, j = i+1, j-1 {
			times[i], times[j] = times[j], times[i]
		}
		k := winKind(t, winJudge(0, 1800, winEvery(times)), TypeProcesses)
		if k.State != WindowRecorded || k.RecordedMinutes != 30 {
			t.Fatalf("%+v", k)
		}
	})
}

func TestBL1005WindowMissingListed(t *testing.T) {
	// a record every minute leaves a 45 second hole after each one: 150 holes in a 150 minute window
	k := winKind(t, winJudge(0, 9000, winEvery(winRun(0, 9000, 60))), TypeProcesses)
	if k.State != WindowPartly {
		t.Fatalf("%+v", k.State)
	}
	if len(k.Missing) != MaxMissingListed || k.MissingMore != 50 {
		t.Fatalf("listed %d more %d", len(k.Missing), k.MissingMore)
	}
	for i, m := range k.Missing {
		if !m.From.Equal(winAt(60*i+15)) || !m.To.Equal(winAt(60*(i+1))) {
			t.Fatalf("stretch %d is %v", i, m)
		}
	}
}

func TestBL1005WindowNotRecordedNeverZero(t *testing.T) {
	r := winJudge(0, 10800, nil)
	for _, k := range r.Kinds {
		if k.State != WindowNotRecorded || k.Say == "" || k.TotalMinutes != 180 || k.RecordedMinutes != 0 {
			t.Fatalf("%+v", k)
		}
		if len(k.Missing) != 1 || !k.Missing[0].From.Equal(winAt(0)) || !k.Missing[0].To.Equal(winAt(10800)) {
			t.Fatalf("missing %+v", k.Missing)
		}
	}
	cut := JudgeWindow(WindowInput{From: winAt(0), To: winAt(1800), Now: winAt(100000), Truncated: true})
	if cut.TotalMinutes != 30 {
		t.Fatalf("total %d", cut.TotalMinutes)
	}
	for _, k := range cut.Kinds {
		if k.State != WindowCannotTell || k.Say == "" || k.TotalMinutes != 30 {
			t.Fatalf("%+v", k)
		}
	}
	// one kind recorded, the others never: only the others are not recorded, and the default interval (15 s) is used
	some := JudgeWindow(WindowInput{From: winAt(0), To: winAt(1800), Now: winAt(100000), Times: map[string][]int64{TypeHost: winRun(0, 1800, 15)}})
	if winKind(t, some, TypeHost).State != WindowRecorded || winKind(t, some, TypeProcesses).State != WindowNotRecorded {
		t.Fatalf("%+v", some.Kinds)
	}
}

func TestBL1005WindowCutShortCannotTell(t *testing.T) {
	in := WindowInput{From: winAt(0), To: winAt(1800), Now: winAt(100000), IntervalSeconds: 15, Truncated: true}
	in.Times = winEvery(append(winRun(0, 600, 15), winRun(1020, 1800, 15)...))
	if k := winKind(t, JudgeWindow(in), TypeProcesses); k.State != WindowCannotTell || k.RecordedMinutes != 23 || len(k.Missing) != 1 {
		t.Fatalf("partly + cut short: %+v", k)
	}
	in.Times = winEvery(winRun(0, 1800, 15))
	if k := winKind(t, JudgeWindow(in), TypeProcesses); k.State != WindowRecorded {
		t.Fatalf("fully covered stays recorded even when cut short: %+v", k)
	}
	in.Truncated, in.ClockAhead = false, true
	for _, k := range JudgeWindow(in).Kinds {
		if k.State != WindowCannotTell {
			t.Fatalf("clock ahead: %+v", k)
		}
	}
}

func TestBL1005WindowClampsToNowAndEarliest(t *testing.T) {
	t.Run("end after now", func(t *testing.T) {
		in := WindowInput{From: winAt(0), To: winAt(3600), Now: winAt(1800), IntervalSeconds: 15, Times: winEvery(winRun(0, 3600, 15))}
		r := JudgeWindow(in)
		if !r.ClampedToNow || r.BeforeRecording || !r.To.Equal(winAt(1800)) || r.TotalMinutes != 30 {
			t.Fatalf("%+v", r)
		}
		if k := winKind(t, r, TypeProcesses); k.State != WindowRecorded || k.TotalMinutes != 30 {
			t.Fatalf("%+v", k)
		}
	})
	t.Run("start before the earliest record", func(t *testing.T) {
		earliest := winAt(600)
		in := WindowInput{From: winAt(0), To: winAt(1800), Now: winAt(100000), IntervalSeconds: 15, Earliest: &earliest, Times: winEvery(winRun(600, 1800, 15))}
		r := JudgeWindow(in)
		if !r.BeforeRecording || !r.From.Equal(winAt(0)) || r.TotalMinutes != 30 {
			t.Fatalf("%+v", r)
		}
		k := winKind(t, r, TypeProcesses)
		if k.State != WindowPartly || k.RecordedMinutes != 20 || len(k.Missing) != 1 || !k.Missing[0].From.Equal(winAt(0)) || !k.Missing[0].To.Equal(earliest) {
			t.Fatalf("a window reaching before the recording must not read recorded: %+v", k)
		}
	})
}

func TestBL1005WindowEmptyAfterClamp(t *testing.T) {
	cases := map[string]WindowInput{
		"starts after now": {From: winAt(3600), To: winAt(7200), Now: winAt(1800)},
		"start equals end": {From: winAt(600), To: winAt(600), Now: winAt(100000)},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			in.IntervalSeconds = 15
			in.Times = winEvery(winRun(0, 8000, 15))
			r := JudgeWindow(in)
			if r.TotalMinutes != 0 || len(r.Kinds) != len(WindowKinds) {
				t.Fatalf("%+v", r)
			}
			for _, k := range r.Kinds {
				if k.State != WindowNotRecorded || k.TotalMinutes != 0 || k.RecordedMinutes != 0 || k.Say == "" {
					t.Fatalf("%+v", k)
				}
			}
		})
	}
}

func TestBL1005WindowEventsFollowHost(t *testing.T) {
	event := []int64{winAt(500).UnixMilli()}
	run := func(host []int64, events []int64, truncated bool) WindowKind {
		times := map[string][]int64{TypeHost: host, TypeEvents: events}
		in := WindowInput{From: winAt(0), To: winAt(1800), Now: winAt(100000), IntervalSeconds: 15, Times: times, Truncated: truncated}
		return winKind(t, JudgeWindow(in), TypeEvents)
	}
	full := winRun(0, 1800, 15)
	if k := run(full, event, false); k.State != WindowRecorded || k.RecordedMinutes != 30 {
		t.Fatalf("host full + event: %+v", k)
	}
	if k := run(full, nil, false); k.State != WindowCannotTell || k.Say != sentences.EventsCannotTell || k.Say != "No Windows events were read. There may have been none, or they may have been missed." {
		t.Fatalf("host full, no event: %+v", k)
	}
	if k := run(full, []int64{winAt(5000).UnixMilli()}, false); k.State != WindowCannotTell {
		t.Fatalf("an event outside the window does not count: %+v", k)
	}
	partly := append(winRun(0, 600, 15), winRun(1020, 1800, 15)...)
	if k := run(partly, event, false); k.State != WindowPartly || k.RecordedMinutes != 23 || len(k.Missing) != 1 || !k.Missing[0].From.Equal(winAt(600)) {
		t.Fatalf("host partly (host minutes and stretches): %+v", k)
	}
	if k := run(partly, nil, false); k.State != WindowPartly {
		t.Fatalf("host partly, no event: %+v", k)
	}
	if k := run(nil, event, false); k.State != WindowNotRecorded {
		t.Fatalf("host not recorded: %+v", k)
	}
	if k := run(partly, event, true); k.State != WindowCannotTell {
		t.Fatalf("host cut short: %+v", k)
	}
	// the one function holds the rule
	if eventsWindowState(WindowKind{State: WindowRecorded}, true) != WindowRecorded || eventsWindowState(WindowKind{State: WindowRecorded}, false) != WindowCannotTell {
		t.Fatal("eventsWindowState")
	}
}

// The queue counters were seen on a real recorder every 60 to 75 seconds; that rhythm is not a hole.
func TestBL1005WindowSlowKindsTolerateTheirRhythm(t *testing.T) {
	r := winJudge(0, 1800, winEvery(winRun(0, 1800, 75)))
	if k := winKind(t, r, TypeQueue); k.State != WindowRecorded {
		t.Fatalf("queue %+v", k)
	}
	if k := winKind(t, r, TypeHost); k.State != WindowPartly {
		t.Fatalf("host keeps the two-interval rule: %+v", k)
	}
	times := append(winRun(0, 600, 75), winRun(1200, 1800, 75)...)
	if k := winKind(t, winJudge(0, 1800, winEvery(times)), TypeQueue); k.State != WindowPartly {
		t.Fatalf("a ten minute hole is a gap: %+v", k)
	}
}

// BL-1185: minutes after a saved copy was pulled are not in it, so they are not counted as missing; a window after the pull cannot be told.
func TestBL1185WindowOfASavedCopyEndsAtThePull(t *testing.T) {
	pull := winAt(1800)
	in := WindowInput{From: winAt(0), To: winAt(3600), Now: winAt(100000), IntervalSeconds: 15, Times: winEvery(winRun(0, 1800, 15)), PulledThrough: &pull}
	r := JudgeWindow(in)
	if !r.ClampedToPull || r.ClampedToNow || !r.To.Equal(pull) || r.TotalMinutes != 30 || r.Kinds[0].State != WindowRecorded {
		t.Errorf("copy: %+v", r)
	}
	in.Times = winEvery(winRun(0, 900, 15)) // the recorder had stopped before the pull: that gap stays
	if r = JudgeWindow(in); r.Kinds[0].State != WindowPartly {
		t.Errorf("a gap before the pull: %+v", r.Kinds[0])
	}
	in.From = winAt(2400)
	r = JudgeWindow(in)
	for _, k := range r.Kinds {
		if !r.ClampedToPull || k.State != WindowCannotTell || k.Say != afterPullSay {
			t.Errorf("after the pull: %+v", k)
		}
	}
	in.From, in.To = winAt(0), winAt(900)
	if r = JudgeWindow(in); r.ClampedToPull {
		t.Error("a window before the pull was cut")
	}
}
