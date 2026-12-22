package coverage

import (
	"testing"
	"time"
)

// BL-1211 H3: the window answer judges Redis, MongoDB, the facts, the files list, the extra counters and the processor-disk group too.

var newWindowKinds = []string{TypeRedis, TypeMongo, TypeHostConfig, TypePaths, TypeExtraCounters, TypeDiskCpu}

func kindOf(t *testing.T, r WindowResult, typ string) WindowKind {
	t.Helper()
	for _, k := range r.Kinds {
		if k.Type == typ {
			return k
		}
	}
	t.Fatalf("kind %s missing from %d kinds", typ, len(r.Kinds))
	return WindowKind{}
}

func TestH3WindowNamesEveryKindOnce(t *testing.T) {
	r := winJudge(0, 10800, nil)
	seen := map[string]bool{}
	for _, k := range r.Kinds {
		if seen[k.Type] {
			t.Fatalf("%s twice", k.Type)
		}
		seen[k.Type] = true
	}
	for _, typ := range append(append([]string(nil), Order...), newWindowKinds...) {
		if !seen[typ] {
			t.Fatalf("%s missing", typ)
		}
	}
	for i, typ := range Order {
		if r.Kinds[i].Type != typ {
			t.Fatalf("Order must stay first: %d is %s", i, r.Kinds[i].Type)
		}
	}
}

// A hole per kind: a steady kind with a 10 minute hole is partly recorded; the hourly kinds tolerate it.
func TestH3WindowHolePerKind(t *testing.T) {
	steady := append(winRun(0, 3600, 15), winRun(4200, 7200, 15)...) // hole 3600..4200 (10 min)
	for _, typ := range []string{TypeRedis, TypeMongo, TypeExtraCounters, TypeDiskCpu} {
		r := winJudge(0, 7200, map[string][]int64{typ: steady})
		k := kindOf(t, r, typ)
		if k.State != WindowPartly || len(k.Missing) != 1 || !k.Missing[0].From.Equal(winAt(3600)) || !k.Missing[0].To.Equal(winAt(4200)) {
			t.Fatalf("%s: %+v", typ, k)
		}
	}
	// Hourly kinds: one reading at 20 min and one at 80 min in a 2 hour window is a full recording.
	for _, typ := range []string{TypeHostConfig, TypePaths} {
		r := winJudge(0, 7200, map[string][]int64{typ: {winAt(1200).UnixMilli(), winAt(4800).UnixMilli()}})
		if k := kindOf(t, r, typ); k.State != WindowRecorded {
			t.Fatalf("%s hourly readings: %+v", typ, k)
		}
		// 3 hours later with nothing after the second reading: partly.
		r = winJudge(0, 14400, map[string][]int64{typ: {winAt(1200).UnixMilli(), winAt(4800).UnixMilli()}})
		if k := kindOf(t, r, typ); k.State != WindowPartly {
			t.Fatalf("%s a missed hour: %+v", typ, k)
		}
	}
}

func TestH3WindowShortWindowForHourlyKindsCannotTell(t *testing.T) {
	for _, typ := range []string{TypeHostConfig, TypePaths} {
		k := kindOf(t, winJudge(0, 1800, nil), typ)
		if k.State != WindowCannotTell || k.Say != hourlyShortSay {
			t.Fatalf("%s: %+v", typ, k)
		}
	}
	// Redis in the same short window is simply not recorded.
	if k := kindOf(t, winJudge(0, 1800, nil), TypeRedis); k.State != WindowNotRecorded {
		t.Fatalf("redis %+v", k)
	}
}

// Window edges are half open: a record exactly at from is inside, one exactly at to is outside (it belongs to the next window).
func TestH3WindowBoundaryRecords(t *testing.T) {
	for _, typ := range newWindowKinds {
		only := func(sec int) WindowKind {
			return kindOf(t, winJudge(0, 10800, map[string][]int64{typ: {winAt(sec).UnixMilli()}}), typ)
		}
		if k := only(0); k.State == WindowNotRecorded {
			t.Fatalf("%s: a record exactly at from must count: %+v", typ, k)
		}
		if k := only(10800); k.State != WindowNotRecorded {
			t.Fatalf("%s: a record exactly at to must not count: %+v", typ, k)
		}
		if k := only(10785); k.State == WindowNotRecorded {
			t.Fatalf("%s: a record one interval before to counts: %+v", typ, k)
		}
		if k := only(-15); k.State != WindowNotRecorded {
			t.Fatalf("%s: a record before from must not count: %+v", typ, k)
		}
	}
}

// The same instants, whatever zone the caller's time carries (UTC+4 with no daylight time, and London across the autumn change).
func TestH3WindowZoneEdges(t *testing.T) {
	dubai := time.FixedZone("UAE", 4*3600)
	from := time.Date(2026, 12, 1, 16, 0, 0, 0, dubai) // 12:00Z
	r := JudgeWindow(WindowInput{From: from, To: from.Add(3 * time.Hour), Now: winAt(100000), IntervalSeconds: 15,
		Times: map[string][]int64{TypeRedis: winRun(0, 10800, 15)}})
	if !r.From.Equal(winBase) || r.From.Location() != time.UTC || r.TotalMinutes != 180 {
		t.Fatalf("from %v total %d", r.From, r.TotalMinutes)
	}
	if k := kindOf(t, r, TypeRedis); k.State != WindowRecorded {
		t.Fatalf("redis %+v", k)
	}
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip("no zone database: " + err.Error())
	}
	// 2026-10-25: clocks go back at 02:00 BST (01:00Z). Local 00:30 to 02:30 is three hours of real time.
	lf := time.Date(2026, 10, 25, 0, 30, 0, 0, london)
	lt := time.Date(2026, 10, 25, 2, 30, 0, 0, london)
	base := lf.UTC()
	var times []int64
	for s := 0; s < 3*3600; s += 15 {
		times = append(times, base.Add(time.Duration(s)*time.Second).UnixMilli())
	}
	r = JudgeWindow(WindowInput{From: lf, To: lt, Now: base.Add(48 * time.Hour), IntervalSeconds: 15, Times: map[string][]int64{TypeDiskCpu: times}})
	if r.TotalMinutes != 180 {
		t.Fatalf("across the autumn change the window is 180 real minutes, got %d", r.TotalMinutes)
	}
	if k := kindOf(t, r, TypeDiskCpu); k.State != WindowRecorded || k.RecordedMinutes != 180 {
		t.Fatalf("disk_cpu %+v", k)
	}
	// Spring: 2026-03-29, at 01:00Z the clocks go forward; local 00:30 GMT to 02:30 BST is one real hour (00:30Z to 01:30Z).
	sf := time.Date(2026, 3, 29, 0, 30, 0, 0, london)
	st := time.Date(2026, 3, 29, 2, 30, 0, 0, london)
	if got := st.Sub(sf); got != time.Hour {
		t.Fatalf("spring window length %v", got)
	}
	r = JudgeWindow(WindowInput{From: sf, To: st, Now: sf.Add(48 * time.Hour), IntervalSeconds: 15})
	if r.TotalMinutes != int(st.Sub(sf)/time.Minute) {
		t.Fatalf("spring total %d", r.TotalMinutes)
	}
}

func TestH3WindowReasons(t *testing.T) {
	earliest := winAt(-7200)
	samples := winRun(0, 7200, 15)
	in := func(mod func(*WindowInput)) WindowInput {
		w := WindowInput{From: winAt(0), To: winAt(7200), Now: winAt(100000), IntervalSeconds: 15, Earliest: &earliest, SampleTimes: samples,
			Times: map[string][]int64{TypeHost: samples}}
		mod(&w)
		return w
	}
	for _, typ := range newWindowKinds {
		// Samples were written and none carried the kind: it was off.
		k := kindOf(t, JudgeWindow(in(func(*WindowInput) {})), typ)
		if k.State != WindowNotRecorded || k.Reason != ReasonCollectorOff || k.Missing[0].Why != ReasonCollectorOff {
			t.Fatalf("%s off: %+v", typ, k)
		}
		// Samples named the kind in Missing: it was tried and failed.
		k = kindOf(t, JudgeWindow(in(func(w *WindowInput) { w.Failed = map[string][]int64{typ: samples[10:12]} })), typ)
		if k.Reason != ReasonCollectionFailed {
			t.Fatalf("%s failed: %+v", typ, k)
		}
		// The hours were removed by housekeeping: expired, even though samples are listed (none are, in life).
		k = kindOf(t, JudgeWindow(in(func(w *WindowInput) {
			w.Removed = []Span{{From: winAt(0), To: winAt(7200)}}
			w.SampleTimes = []int64{}
		})), typ)
		if k.Reason != ReasonExpired {
			t.Fatalf("%s expired: %+v", typ, k)
		}
		// The recording began after the window: never recorded.
		late := winAt(7200)
		k = kindOf(t, JudgeWindow(in(func(w *WindowInput) { w.Earliest = &late; w.SampleTimes = []int64{} })), typ)
		if k.Reason != ReasonNeverRecorded {
			t.Fatalf("%s never: %+v", typ, k)
		}
		// No sample at all inside the recording: a failure to record.
		k = kindOf(t, JudgeWindow(in(func(w *WindowInput) { w.SampleTimes = []int64{} })), typ)
		if k.Reason != ReasonCollectionFailed {
			t.Fatalf("%s no samples: %+v", typ, k)
		}
		// The caller gave no proof: no reason is claimed.
		k = kindOf(t, JudgeWindow(in(func(w *WindowInput) { w.SampleTimes = nil })), typ)
		if k.Reason != "" || k.Missing[0].Why != "" {
			t.Fatalf("%s no proof: %+v", typ, k)
		}
	}
}

// A reason never changes a state or a count.
func TestH3WindowReasonDoesNotChangeStates(t *testing.T) {
	times := map[string][]int64{TypeRedis: append(winRun(0, 1800, 15), winRun(2400, 3600, 15)...)}
	plain := JudgeWindow(WindowInput{From: winAt(0), To: winAt(3600), Now: winAt(100000), IntervalSeconds: 15, Times: times})
	proved := JudgeWindow(WindowInput{From: winAt(0), To: winAt(3600), Now: winAt(100000), IntervalSeconds: 15, Times: times, SampleTimes: winRun(0, 3600, 15)})
	for i := range plain.Kinds {
		a, b := plain.Kinds[i], proved.Kinds[i]
		if a.State != b.State || a.RecordedMinutes != b.RecordedMinutes || len(a.Missing) != len(b.Missing) {
			t.Fatalf("%s: %+v vs %+v", a.Type, a, b)
		}
	}
}

// BL-1230: an absent list in the samples makes the missing stretch "not applicable"; old recordings (no list) are judged as before.
func TestBL1230WindowNotApplicableReason(t *testing.T) {
	earliest := winAt(-7200)
	samples := winRun(0, 7200, 15)
	for _, typ := range newWindowKinds {
		base := func(mod func(*WindowInput)) WindowInput {
			w := WindowInput{From: winAt(0), To: winAt(7200), Now: winAt(100000), IntervalSeconds: 15, Earliest: &earliest, SampleTimes: samples,
				Times: map[string][]int64{TypeHost: samples}}
			mod(&w)
			return w
		}
		k := kindOf(t, JudgeWindow(base(func(w *WindowInput) { w.Absent = map[string][]int64{typ: samples[10:12]} })), typ)
		if k.State != WindowNotRecorded || k.Reason != ReasonNotApplicable || k.Missing[0].Why != ReasonNotApplicable {
			t.Fatalf("%s absent: %+v", typ, k)
		}
		// A real failure in the same stretch still wins.
		k = kindOf(t, JudgeWindow(base(func(w *WindowInput) {
			w.Absent = map[string][]int64{typ: samples[10:12]}
			w.Failed = map[string][]int64{typ: samples[20:22]}
		})), typ)
		if k.Reason != ReasonCollectionFailed {
			t.Fatalf("%s failed beats absent: %+v", typ, k)
		}
		// Old recording: no list at all, same answer as before.
		k = kindOf(t, JudgeWindow(base(func(w *WindowInput) {})), typ)
		if k.Reason != ReasonCollectorOff {
			t.Fatalf("%s old: %+v", typ, k)
		}
	}
	if kind, ok := AbsentKind("iisLog"); !ok || kind != TypeIISLog {
		t.Fatalf("AbsentKind iisLog = %q %v", kind, ok)
	}
	if _, ok := AbsentKind("not a group"); ok {
		t.Fatal("an unknown word must name no kind")
	}
}
