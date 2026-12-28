package bbrank

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// update rewrites the golden files. It is for authors only and refused when CI is set (REQ-015).
var update = flag.Bool("update", false, "rewrite internal/bbrank/testdata/*.golden.json from the current code (not in CI)")

func readInput(t *testing.T, path string) Input {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var in Input
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return in
}

func encode(t *testing.T, r Ranked) []byte {
	t.Helper()
	out, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return append(out, '\n')
}

func goldenInputs(t *testing.T) []string {
	t.Helper()
	ins, err := filepath.Glob(filepath.Join("testdata", "*.in.json"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	sort.Strings(ins)
	return ins
}

// TestBL1012Golden (BL-1012, spec REQ-015) walks every testdata/<name>.in.json and compares Rank's answer with <name>.golden.json, byte for
// byte (CRLF from a Windows checkout is read as LF).
func TestBL1012Golden(t *testing.T) {
	if *update && os.Getenv("CI") != "" {
		t.Fatal("-update is for authors only; it is refused when CI is set")
	}
	ins := goldenInputs(t)
	if len(ins) < 19 {
		t.Fatalf("want at least 19 golden pairs (spec REQ-015), found %d", len(ins))
	}
	for _, in := range ins {
		name := strings.TrimSuffix(filepath.Base(in), ".in.json")
		t.Run(name, func(t *testing.T) {
			got := encode(t, Rank(readInput(t, in)))
			golden := filepath.Join("testdata", name+".golden.json")
			if *update {
				if err := os.WriteFile(golden, got, 0o600); err != nil {
					t.Fatalf("write %s: %v", golden, err)
				}
				return
			}
			want, err := os.ReadFile(filepath.Clean(golden)) // winok: CRLF from a Windows checkout is turned into LF on the next line
			if err != nil {
				t.Fatalf("read %s: %v", golden, err)
			}
			want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs from the golden file.\ngot:\n%s\nwant:\n%s", name, got, want)
			}
		})
	}
}

// --- helpers for the rule tests -------------------------------------------------------------------------------------

var t0 = time.Date(2026, 1, 5, 2, 0, 0, 0, time.UTC)

// series builds a figure from one value per minute of the window; NaN means no readings that minute.
func series(key, unit string, values []float64) Figure {
	f := Figure{Key: key, Group: strings.SplitN(key, ".", 2)[0], Unit: unit, Label: key, RecordID: "bb:line:" + key}
	for m, v := range values {
		if v != v { // NaN: no readings
			continue
		}
		f.Minutes = append(f.Minutes, Minute{T: t0.Add(time.Duration(m) * time.Minute), Count: 4, Sum: 4 * v})
	}
	return f
}

// stepValues is base for n minutes, high from minute start up to end.
func stepValues(n int, base, high float64, start, end int) []float64 {
	v := make([]float64, n)
	for m := range v {
		v[m] = base
		if m >= start && m < end {
			v[m] = high
		}
	}
	return v
}

func window(n int, figs ...Figure) Input {
	return Input{From: t0, To: t0.Add(time.Duration(n) * time.Minute), Figures: figs}
}

func keys(l List) []string {
	out := []string{}
	for _, it := range l.Items {
		out = append(out, it.Key)
	}
	return out
}

// TestBL1012Order checks the two orders of D-1 C (REQ-004): changedFirst by start, then size, then key;
// changedMost by size, then start, then key; and both ranks over all moved figures even where a list cuts.
func TestBL1012Order(t *testing.T) {
	t.Run("same start and score order by key in both lists", func(t *testing.T) {
		r := Rank(window(60, series("host.b", "pct", stepValues(60, 20, 60, 30, 60)),
			series("host.a", "pct", stepValues(60, 20, 60, 30, 60))))
		if got := fmt.Sprint(keys(r.ChangedFirst), keys(r.ChangedMost)); got != "[host.a host.b] [host.a host.b]" {
			t.Errorf("got %s", got)
		}
	})
	t.Run("same start, different size: both lists order by size", func(t *testing.T) {
		r := Rank(window(60, series("host.a", "pct", stepValues(60, 20, 50, 30, 60)),
			series("host.b", "pct", stepValues(60, 20, 90, 30, 60))))
		if got := fmt.Sprint(keys(r.ChangedFirst), keys(r.ChangedMost)); got != "[host.b host.a] [host.b host.a]" {
			t.Errorf("got %s", got)
		}
	})
	t.Run("early small and late big are in opposite order", func(t *testing.T) {
		r := Rank(window(60, series("host.late", "pct", stepValues(60, 10, 100, 45, 60)),
			series("host.early", "pct", stepValues(60, 20, 45, 20, 60))))
		if got := fmt.Sprint(keys(r.ChangedFirst), keys(r.ChangedMost)); got != "[host.early host.late] [host.late host.early]" {
			t.Errorf("got %s", got)
		}
	})
	t.Run("each list caps at 10 and keeps the rank in the other", func(t *testing.T) {
		var figs []Figure
		for k := 0; k < 12; k++ {
			figs = append(figs, series(fmt.Sprintf("host.g%02d", k), "pct", stepValues(60, 20, float64(50+10*k), 16+2*k, 60)))
		}
		r := Rank(window(60, figs...))
		for name, l := range map[string]List{"changedFirst": r.ChangedFirst, "changedMost": r.ChangedMost} {
			if l.Shown != 10 || l.Omitted != 2 || len(l.Items) != 10 || l.Shown+l.Omitted != r.Total {
				t.Errorf("%s: shown %d omitted %d items %d total %d", name, l.Shown, l.Omitted, len(l.Items), r.Total)
			}
		}
		top := r.ChangedMost.Items[0]
		if top.Key != "host.g11" || top.FirstRank != 12 || top.MostRank != 1 {
			t.Errorf("top of changedMost: %+v", top)
		}
		first := r.ChangedFirst.Items[0]
		if first.Key != "host.g00" || first.FirstRank != 1 || first.MostRank != 12 {
			t.Errorf("top of changedFirst: %+v", first)
		}
	})
}

// TestBL1012Rules checks the rules of REQ-003, REQ-005, REQ-006, REQ-007 and REQ-018.
func TestBL1012Rules(t *testing.T) {
	nan := func() float64 { var z float64; return z / z }()
	only := func(r Ranked) Item {
		t.Helper()
		if r.Total != 1 || len(r.ChangedFirst.Items) != 1 {
			t.Fatalf("want one moved figure, got %d (%s)", r.Total, r.EmptyReason)
		}
		return r.ChangedFirst.Items[0]
	}
	t.Run("quiet start is the first quarter, at least 10 minutes", func(t *testing.T) {
		for _, c := range []struct{ minutes, quiet int }{{20, 10}, {39, 10}, {60, 15}, {120, 30}} {
			r := Rank(window(c.minutes, series("host.cpuPct", "pct", stepValues(c.minutes, 10, 10, 0, 0))))
			b := r.Basis
			if got := int(b.NormalTo.Sub(b.NormalFrom) / time.Minute); got != c.quiet || !b.AfterFrom.Equal(b.NormalTo) {
				t.Errorf("%d-minute window: quiet start %d minutes, want %d", c.minutes, got, c.quiet)
			}
		}
	})
	t.Run("window under 20 minutes is too short", func(t *testing.T) {
		if r := Rank(window(19, series("host.cpuPct", "pct", stepValues(19, 10, 90, 12, 19)))); r.EmptyReason != ReasonWindowTooShort {
			t.Errorf("got %q", r.EmptyReason)
		}
	})
	t.Run("window over 24 hours is too long, over 1,200 figures is too many", func(t *testing.T) {
		if r := Rank(window(1441)); r.EmptyReason != ReasonWindowTooLong {
			t.Errorf("1441 minutes: got %q", r.EmptyReason)
		}
		figs := make([]Figure, 1201)
		for i := range figs {
			figs[i] = Figure{Key: fmt.Sprintf("host.f%d", i), Unit: "pct"}
		}
		if r := Rank(window(60, figs...)); r.EmptyReason != ReasonTooManyFigures {
			t.Errorf("1201 figures: got %q", r.EmptyReason)
		}
	})
	t.Run("normal level is the median of the quiet minute averages", func(t *testing.T) {
		v := stepValues(60, 10, 50, 30, 60)
		v[0], v[1], v[2] = 1000, 1000, 1000 // three outliers in a quiet start of 15 do not move the median
		if it := only(Rank(window(60, series("host.cpuPct", "pct", v)))); it.Normal != 10 {
			t.Errorf("normal %v, want 10", it.Normal)
		}
	})
	t.Run("fewer than 5 quiet minutes is no-baseline", func(t *testing.T) {
		v := stepValues(60, 10, 50, 30, 60)
		for m := 4; m < 15; m++ {
			v[m] = nan
		}
		r := Rank(window(60, series("host.cpuPct", "pct", v)))
		if len(r.Unranked) != 1 || r.Unranked[0].Reason != ReasonNoBaseline || r.EmptyReason != ReasonNoQuietStart {
			t.Errorf("got %+v %q", r.Unranked, r.EmptyReason)
		}
	})
	t.Run("up needs both twice normal and the unit step", func(t *testing.T) {
		// pct step 10: normal 1 rising to 5 is five times but only 4 points; to 11 is enough.
		r := Rank(window(60, series("host.a", "pct", stepValues(60, 1, 5, 30, 60)), series("host.b", "pct", stepValues(60, 1, 11, 30, 60))))
		if got := fmt.Sprint(keys(r.ChangedFirst)); got != "[host.b]" {
			t.Errorf("got %s", got)
		}
		if it := r.ChangedFirst.Items[0]; it.Ratio != nil || it.Score != 1 {
			t.Errorf("normal under the step: ratio %v (want none), score %v (want 10/10 = 1)", it.Ratio, it.Score)
		}
	})
	t.Run("down is tested only when normal is at least twice the step", func(t *testing.T) {
		r := Rank(window(60, series("host.low", "count", stepValues(60, 1.5, 0, 30, 60)), series("host.high", "pct", stepValues(60, 40, 10, 30, 60))))
		if got := fmt.Sprint(keys(r.ChangedFirst)); got != "[host.high]" {
			t.Errorf("got %s", got)
		}
		if it := r.ChangedFirst.Items[0]; it.Direction != DirDown || it.Peak != 10 || it.Change != -30 || it.Ratio == nil || *it.Ratio != 0.25 {
			t.Errorf("got %+v", it)
		}
		if len(r.Unranked) != 1 || r.Unranked[0].Key != "host.low" || r.Unranked[0].Reason != ReasonLowNormal {
			t.Errorf("unranked %+v", r.Unranked)
		}
	})
	t.Run("two moved minutes are not a change", func(t *testing.T) {
		if r := Rank(window(60, series("host.cpuPct", "pct", stepValues(60, 10, 90, 30, 32)))); r.Total != 0 || r.EmptyReason != ReasonNothingChanged {
			t.Errorf("got total %d %q", r.Total, r.EmptyReason)
		}
	})
	t.Run("a minute without readings ends the run", func(t *testing.T) {
		v := stepValues(60, 10, 90, 30, 35)
		v[32] = nan
		r := Rank(window(60, series("host.cpuPct", "pct", v)))
		if r.Total != 0 || r.Basis.MinutesWithoutReadings != 1 {
			t.Errorf("got total %d, minutes without readings %d", r.Total, r.Basis.MinutesWithoutReadings)
		}
	})
	t.Run("a gap is neither quiet nor moved and changes no item", func(t *testing.T) {
		full := stepValues(60, 10, 90, 30, 40)
		gapped := append([]float64(nil), full...)
		for m := 45; m < 50; m++ { // a gap after the run: the item must be the same
			gapped[m] = nan
		}
		for m := 5; m < 8; m++ { // and a gap in the quiet start
			gapped[m] = nan
		}
		a := only(Rank(window(60, series("host.cpuPct", "pct", full))))
		b := only(Rank(window(60, series("host.cpuPct", "pct", gapped))))
		a.Says, b.Says = "", ""
		if !reflect.DeepEqual(a, b) {
			t.Errorf("a gap changed the item:\n%+v\n%+v", a, b)
		}
	})
	t.Run("zero normal uses the step and has no ratio", func(t *testing.T) {
		it := only(Rank(window(60, series("sql.blocked", "count", stepValues(60, 0, 5, 20, 60)))))
		if it.Score != 5 || it.Ratio != nil || it.Normal != 0 {
			t.Errorf("got %+v", it)
		}
	})
	t.Run("reading figures and short figures are left out", func(t *testing.T) {
		few := stepValues(60, 10, 10, 0, 0)
		for m := 15; m < 58; m++ {
			few[m] = nan
		}
		r := Rank(window(60,
			series("iisLog.coverSec", "sec", stepValues(60, 15, 120, 20, 60)),
			series("events.lost", "count", stepValues(60, 0, 50, 20, 60)),
			series("events.unreadable", "count", stepValues(60, 0, 50, 20, 60)),
			series("sql.waitMs", "ms", few)))
		if r.Total != 0 || len(r.Unranked) != 1 || r.Unranked[0].Reason != ReasonTooFewMinutes {
			t.Errorf("got total %d unranked %+v", r.Total, r.Unranked)
		}
	})
	t.Run("unranked holds at most 20", func(t *testing.T) {
		var figs []Figure
		for i := 0; i < 25; i++ {
			figs = append(figs, series(fmt.Sprintf("host.f%02d", i), "pct", stepValues(15, 10, 10, 0, 0)))
		}
		if r := Rank(window(60, figs...)); len(r.Unranked) != 20 || r.UnrankedOmitted != 5 {
			t.Errorf("unranked %d omitted %d, want 20 and 5", len(r.Unranked), r.UnrankedOmitted)
		}
	})
	t.Run("no readings at all", func(t *testing.T) {
		if r := Rank(window(60, Figure{Key: "host.cpuPct", Unit: "pct"})); r.EmptyReason != ReasonNoReadings || r.Basis.MinutesWithoutReadings != 60 {
			t.Errorf("got %q %d", r.EmptyReason, r.Basis.MinutesWithoutReadings)
		}
	})
	t.Run("minute bins in any order give the same answer", func(t *testing.T) {
		f := series("host.cpuPct", "pct", stepValues(60, 10, 90, 30, 40))
		a := Rank(window(60, f))
		rev := f
		rev.Minutes = append([]Minute(nil), f.Minutes...)
		for i, j := 0, len(rev.Minutes)-1; i < j; i, j = i+1, j-1 {
			rev.Minutes[i], rev.Minutes[j] = rev.Minutes[j], rev.Minutes[i]
		}
		if b := Rank(window(60, rev)); !reflect.DeepEqual(a, b) {
			t.Error("reversed bins changed the answer")
		}
	})
	t.Run("shape of the answer", func(t *testing.T) {
		for _, in := range goldenInputs(t) {
			r := Rank(readInput(t, in))
			raw := encode(t, r)
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatalf("%s: %v", in, err)
			}
			for _, k := range []string{"basis", "lookedAt", "total", "changedFirst", "changedMost", "unranked", "unrankedOmitted", "note"} {
				if _, ok := m[k]; !ok {
					t.Errorf("%s: no %q", in, k)
				}
			}
			basis, _ := m["basis"].(map[string]any)
			for _, k := range []string{"normalFrom", "normalTo", "afterFrom", "afterTo", "quietMinutesWithoutReadings", "rule"} {
				if _, ok := basis[k]; !ok {
					t.Errorf("%s: basis has no %q", in, k)
				}
			}
			_, hasEmpty := m["emptyReason"]
			if hasEmpty != (r.Total == 0) {
				t.Errorf("%s: emptyReason present %v with total %d", in, hasEmpty, r.Total)
			}
			for _, l := range []List{r.ChangedFirst, r.ChangedMost} {
				if l.Shown+l.Omitted != r.Total || l.Shown != len(l.Items) || l.Shown > 10 {
					t.Errorf("%s: shown %d omitted %d total %d", in, l.Shown, l.Omitted, r.Total)
				}
				for _, it := range l.Items {
					if it.RecordID == "" || it.Key == "" || it.Says == "" || it.At == "" || it.PeakAt == "" ||
						(it.Direction != DirUp && it.Direction != DirDown) || it.FirstRank < 1 || it.MostRank < 1 {
						t.Errorf("%s: incomplete item %+v", in, it)
					}
					if it.Score != round4(it.Score) || it.Normal != round4(it.Normal) || it.Peak != round4(it.Peak) {
						t.Errorf("%s: numbers not rounded to 4 digits: %+v", in, it)
					}
				}
			}
		}
	})
}

// TestBL1012Words reads every sentence of every golden answer: no cause word, no jargon, no hedge at the end, the
// place words on the first entry of each list only, the unit named, UTC, and the note of REQ-020 with N from basis.
func TestBL1012Words(t *testing.T) {
	for _, code := range []string{ReasonWindowTooShort, ReasonWindowTooLong, ReasonNoReadings, ReasonNothingChanged,
		ReasonNoQuietStart, ReasonNothingJudged, ReasonNoBaseline, ReasonTooFewMinutes, ReasonLowNormal, ReasonTooManyFigures, ReasonBusy} {
		for _, w := range forbiddenWords {
			if strings.Contains(code, strings.ReplaceAll(w, " ", "-")) {
				t.Errorf("the code %q holds the forbidden word %q", code, w)
			}
		}
	}
	for _, in := range goldenInputs(t) {
		r := Rank(readInput(t, in))
		sentences := []string{r.Note, r.Basis.Rule}
		for _, l := range []List{r.ChangedFirst, r.ChangedMost} {
			for _, it := range l.Items {
				sentences = append(sentences, it.Says)
			}
		}
		for _, s := range sentences {
			low := strings.ToLower(s)
			for _, w := range forbiddenWords {
				if strings.Contains(low, w) {
					t.Errorf("%s: %q holds the forbidden word %q", in, s, w)
				}
			}
			words := strings.Fields(strings.TrimRight(low, ". "))
			if len(words) > 0 {
				for _, h := range hedgeWords {
					if words[len(words)-1] == h {
						t.Errorf("%s: %q ends with a hedge word", in, s)
					}
				}
			}
		}
		if r.Note == "" || !strings.HasSuffix(r.Note, closingSentence) {
			t.Errorf("%s: note does not end with the closing sentence: %q", in, r.Note)
		}
		if r.Total > 0 {
			n := int(r.Basis.NormalTo.Sub(r.Basis.NormalFrom) / time.Minute)
			if want := fmt.Sprintf("Normal here means the first %d minutes of the window you chose; %d of the %d minutes had readings.", n, r.Basis.NormalMinutesWithReadings, n); !strings.Contains(r.Note, want) || !strings.Contains(r.Note, "starts earlier") {
				t.Errorf("%s: note lacks %q: %q", in, want, r.Note)
			}
		}
		for name, l := range map[string]List{"changed first": r.ChangedFirst, "changed most": r.ChangedMost} {
			for i, it := range l.Items {
				place := "also changed"
				if i == 0 {
					place = name
				}
				if !strings.Contains(it.Says, " "+place+": ") {
					t.Errorf("%s: entry %d of %s should say %q: %q", in, i+1, name, place, it.Says)
				}
				for _, other := range []string{"changed first", "changed most", "also changed"} {
					if other != place && strings.Contains(it.Says, other) {
						t.Errorf("%s: entry %d of %s says %q: %q", in, i+1, name, other, it.Says)
					}
				}
				if !strings.HasSuffix(it.Says, " UTC.") && !strings.Contains(it.Says, " UTC on ") {
					t.Errorf("%s: no UTC time: %q", in, it.Says)
				}
				if w := map[string]string{"pct": "%", "bytes": "B", "bytesPerSec": "per second", "us": "microseconds", "ms": "milliseconds",
					"sec": "seconds", "perSec": "per second", "count": "(a count)", "": "(a number with no unit)"}[it.Unit]; w != "" && !strings.Contains(it.Says, w) {
					t.Errorf("%s: unit %s not named (%q): %q", in, it.Unit, w, it.Says)
				}
			}
		}
	}
}

// TestBL1012EmptyReasonSentences checks the nine fixed sentences of REQ-021: each names an action and holds no code word.
func TestBL1012EmptyReasonSentences(t *testing.T) {
	reasons := []string{ReasonWindowTooShort, ReasonWindowTooLong, ReasonNoReadings, ReasonNothingChanged, ReasonNoQuietStart,
		ReasonNothingJudged, ReasonUnfinished, ReasonTooManyFigures, ReasonBusy}
	if len(emptySentences) != len(reasons) {
		t.Fatalf("want %d fixed sentences, have %d", len(reasons), len(emptySentences))
	}
	codeWords := append([]string{ReasonNoBaseline, ReasonTooFewMinutes, ReasonLowNormal}, reasons...)
	// What to do, where another window would not help.
	action := map[string]string{ReasonTooManyFigures: "read the groups you suspect", ReasonBusy: "ask again in a moment"}
	for _, reason := range reasons {
		s := emptyNote(reason)
		if !strings.HasPrefix(s, emptySentences[reason]) || emptySentences[reason] == "" {
			t.Errorf("%s: no fixed sentence", reason)
		}
		want := action[reason]
		if want == "" {
			want = "choose a window"
		} else if strings.Contains(strings.ToLower(s), "choose a window") {
			t.Errorf("%s: another window does not help: %q", reason, s)
		}
		if !strings.Contains(strings.ToLower(s), want) {
			t.Errorf("%s: no action phrase: %q", reason, s)
		}
		for _, c := range codeWords {
			if strings.Contains(s, c) {
				t.Errorf("%s: holds the code word %q: %q", reason, c, s)
			}
		}
		for _, w := range forbiddenWords {
			if strings.Contains(strings.ToLower(s), w) {
				t.Errorf("%s: holds the forbidden word %q", reason, w)
			}
		}
	}
}

// TestBL1012NoChartInputs proves the list cannot depend on chart size (REQ-008): no input type has a field for
// points, width, shape, resolution or buckets.
func TestBL1012NoChartInputs(t *testing.T) {
	banned := []string{"point", "width", "shape", "resolution", "bucket", "pixel"}
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(rt reflect.Type) {
		for rt.Kind() == reflect.Slice || rt.Kind() == reflect.Pointer {
			rt = rt.Elem()
		}
		if rt.Kind() != reflect.Struct || seen[rt] || rt.PkgPath() != reflect.TypeOf(Input{}).PkgPath() {
			return
		}
		seen[rt] = true
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			name := strings.ToLower(f.Name + " " + f.Tag.Get("json"))
			for _, b := range banned {
				if strings.Contains(name, b) {
					t.Errorf("%s.%s is a chart input (%q)", rt.Name(), f.Name, b)
				}
			}
			walk(f.Type)
		}
	}
	walk(reflect.TypeOf(Input{}))
	if len(seen) < 3 {
		t.Errorf("walked %d input types, want Input, Figure and Minute", len(seen))
	}
}

// bigInput is the bound of REQ-018's benchmark: 400 figures by 1,440 minutes, every tenth figure moving.
func bigInput() Input {
	const minutes, figures = 1440, 400
	in := Input{From: t0, To: t0.Add(minutes * time.Minute)}
	for f := 0; f < figures; f++ {
		fig := Figure{Key: fmt.Sprintf("host.f%03d", f), Group: "host", Unit: "pct", Label: fmt.Sprintf("Figure %d", f),
			RecordID: fmt.Sprintf("bb:line:host.f%03d", f), Minutes: make([]Minute, 0, minutes)}
		for m := 0; m < minutes; m++ {
			v := 20.0 + float64((m*7+f)%5)
			if f%10 == 0 && m > 600+f {
				v = 90
			}
			fig.Minutes = append(fig.Minutes, Minute{T: t0.Add(time.Duration(m) * time.Minute), Count: 4, Sum: 4 * v})
		}
		in.Figures = append(in.Figures, fig)
	}
	return in
}

// maxRankBytes is the memory the ranker may allocate for one call on bigInput (REQ-018).
const maxRankBytes = 8 << 20

func bytesPerRank(in Input, runs uint64) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := uint64(0); i < runs; i++ {
		_ = Rank(in)
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(runs)
}

// TestBL1012RankAllocs asserts the memory bound of REQ-018 on 400 figures by 1,440 minutes.
func TestBL1012RankAllocs(t *testing.T) {
	in := bigInput()
	if r := Rank(in); r.Total != 40 {
		t.Fatalf("the benchmark input should move 40 figures, got %d (%s)", r.Total, r.EmptyReason)
	}
	if b := bytesPerRank(in, 3); b >= maxRankBytes {
		t.Errorf("Rank allocated %d bytes per call, limit %d", b, maxRankBytes)
	}
}

// BenchmarkBL1012Rank measures one call on 400 figures by 1,440 minutes and fails above the bound of REQ-018.
func BenchmarkBL1012Rank(b *testing.B) {
	in := bigInput()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Rank(in)
	}
	b.StopTimer()
	if per := bytesPerRank(in, 1); per >= maxRankBytes {
		b.Fatalf("Rank allocated %d B/op, limit %d", per, maxRankBytes)
	}
}

// TestBL1012MergedMinuteNotFinite: two bins of one minute, each finite, can add up to infinity. Such a minute is
// dropped, so no number of the answer is infinite and the answer still marshals to JSON.
func TestBL1012MergedMinuteNotFinite(t *testing.T) {
	f := series("host.queue", "count", stepValues(60, 10, 10, 0, 0))
	for _, m := range []int{30, 31, 32} {
		at := t0.Add(time.Duration(m) * time.Minute)
		f.Minutes = append(f.Minutes,
			Minute{T: at, Count: 1, Sum: math.MaxFloat64},
			Minute{T: at, Count: 1, Sum: math.MaxFloat64})
	}
	r := Rank(window(60, f))
	for _, l := range []List{r.ChangedFirst, r.ChangedMost} {
		for _, it := range l.Items {
			for _, v := range []float64{it.Normal, it.Peak, it.Change, it.Score} {
				if math.IsInf(v, 0) || math.IsNaN(v) {
					t.Errorf("number not finite in %+v", it)
				}
			}
		}
	}
	if _, err := json.Marshal(r); err != nil {
		t.Errorf("the answer does not marshal: %v", err)
	}
}

// TestBL1012NothingJudged: when no figure reached the change test, the answer does not say that nothing changed (it
// was never tested) nor that the quiet start was thin (it may not have been). It says nothing could be judged.
func TestBL1012NothingJudged(t *testing.T) {
	nan := math.NaN()
	few := stepValues(60, 10, 10, 0, 0)
	for m := 15; m < 58; m++ {
		few[m] = nan
	}
	cases := map[string]Input{
		"every figure has too few minutes": window(60, series("sql.waitMs", "ms", few), series("host.cpuPct", "pct", few)),
		"only figures about the reading": window(60, series("iisLog.coverSec", "sec", stepValues(60, 15, 15, 0, 0)),
			series("events.lost", "count", stepValues(60, 0, 0, 0, 0))),
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if r := Rank(in); r.EmptyReason != ReasonNothingJudged || !strings.HasPrefix(r.Note, emptySentences[ReasonNothingJudged]) {
				t.Errorf("got %q %q", r.EmptyReason, r.Note)
			}
		})
	}
	t.Run("a figure judged with no change is still nothing-changed", func(t *testing.T) {
		in := window(60, series("sql.waitMs", "ms", few), series("host.cpuPct", "pct", stepValues(60, 10, 10, 0, 0)))
		if r := Rank(in); r.EmptyReason != ReasonNothingChanged {
			t.Errorf("got %q", r.EmptyReason)
		}
	})
}

// TestBL1012UnitWithoutName: a figure with no unit still has its unit named in the sentence (REQ-013).
func TestBL1012UnitWithoutName(t *testing.T) {
	r := Rank(window(60, series("host.queue", "", stepValues(60, 2, 30, 30, 60))))
	if r.Total != 1 {
		t.Fatalf("want one moved figure, got %d (%s)", r.Total, r.EmptyReason)
	}
	if s := r.ChangedFirst.Items[0].Says; !strings.Contains(s, "host.queue (a number with no unit) changed first: rose to 30 from") {
		t.Errorf("unit not named: %q", s)
	}
}

// TestBL1012ComparisonTime checks owner decision D-2 (2026-12-23): the normal level comes from the time just before the
// window, or from a time the caller chose, and only without one from the window's own first quarter; the note says which.
func TestBL1012ComparisonTime(t *testing.T) {
	// The window opens in the middle of the trouble: busy from its first minute.
	busy := series("cpu", "pct", stepValues(30, 90, 90, 0, 0))
	in := window(30, busy)
	if r := Rank(in); r.Total != 0 || r.Basis.NormalIs != NormalStart {
		t.Fatalf("without a time before: total %d, basis %q", r.Total, r.Basis.NormalIs)
	}
	for m := -30; m < 0; m++ {
		in.Figures[0].Before = append(in.Figures[0].Before, Minute{T: t0.Add(time.Duration(m) * time.Minute), Count: 2, Sum: 40})
	}
	in.NormalFrom, in.NormalTo = t0.Add(-30*time.Minute), t0
	r := Rank(in)
	if r.Total != 1 || r.ChangedFirst.Items[0].Normal != 20 || r.ChangedFirst.Items[0].At != t0.Format(time.RFC3339) || r.Basis.NormalIs != NormalBefore {
		t.Fatalf("with the time before: %+v", r)
	}
	if !strings.Contains(r.Note, "the 30 minutes just before the window you chose") || !strings.Contains(r.Basis.Rule, "just before this window") {
		t.Errorf("the answer does not say what normal is: %q %q", r.Note, r.Basis.Rule)
	}
	in.Chosen, in.PartlyRead = true, true
	if r = Rank(in); r.Basis.NormalIs != NormalChosen || !strings.Contains(r.Note, "the comparison time you chose, 30 minutes from 01:30 UTC on 5 Jan") || !strings.Contains(r.Note, partlyReadSentence) {
		t.Errorf("chosen: %q", r.Note)
	}
	in.Figures[0].Before = in.Figures[0].Before[:4]
	if r = Rank(in); r.EmptyReason != ReasonNoQuietStart || !strings.HasPrefix(r.Note, noQuietElsewhere) {
		t.Errorf("a thin comparison time: %q %q", r.EmptyReason, r.Note)
	}
	in.Unfinished = true
	if r = Rank(in); r.EmptyReason != ReasonUnfinished || r.Total != 0 {
		t.Errorf("an unfinished read was ranked: %+v", r)
	}
	for _, w := range forbiddenWords {
		for _, s := range []string{noQuietElsewhere, partlyReadSentence, ruleSentence(NormalBefore), ruleSentence(NormalChosen), normalSentence(Basis{NormalIs: NormalBefore})} {
			if strings.Contains(strings.ToLower(s), w) {
				t.Errorf("forbidden word %q in %q", w, s)
			}
		}
	}
}

func TestBL1012CheckComparison(t *testing.T) {
	at := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	for name, c := range map[string]struct {
		from, to time.Time
		ok       bool
	}{
		"none": {time.Time{}, time.Time{}, true}, "just before": {at(-60), at(0), true}, "yesterday": {at(-1440), at(-1380), true}, "after": {at(60), at(90), true},
		"half given": {at(-60), time.Time{}, false}, "backwards": {at(0), at(-60), false}, "short": {at(-9), at(0), false},
		"too long": {at(-1500), at(0), false}, "overlap": {at(-60), at(1), false}, "inside": {at(10), at(30), false},
	} {
		if words := CheckComparison(at(0), at(60), c.from, c.to); (words == "") != c.ok {
			t.Errorf("%s: %q", name, words)
		}
	}
}

// TestBL1012NotTestable: a figure that changed but that the rule has no way to count is never passed off as one that did not change.
func TestBL1012NotTestable(t *testing.T) {
	low := series("host.queue", "count", stepValues(60, 1.5, 0, 30, 60))
	low2 := series("host.waiting", "count", stepValues(60, 1.2, 0, 30, 60))
	steady := series("host.steadyPct", "pct", stepValues(60, 60, 64, 30, 60))
	r := Rank(window(60, low, low2, steady))
	if r.EmptyReason != ReasonNothingChanged || r.NotTestable != 2 || strings.Contains(r.Note, "No figure moved far") ||
		!strings.Contains(r.Note, "2 figures changed but could not be judged by this rule") {
		t.Errorf("%d %q", r.NotTestable, r.Note)
	}
	if got := fmt.Sprint(r.Unranked); got != "[{host.queue not-testable-low-normal} {host.waiting not-testable-low-normal}]" {
		t.Errorf("unranked %s", got)
	}
	r = Rank(window(60, low, series("host.cpuPct", "pct", stepValues(60, 10, 90, 30, 60))))
	if r.Total != 1 || !strings.Contains(r.Note, "1 figure changed but could not be judged by this rule") {
		t.Errorf("beside a list: %q", r.Note)
	}
	if r = Rank(window(60, steady)); r.NotTestable != 0 || !strings.HasPrefix(r.Note, emptySentences[ReasonNothingChanged]) {
		t.Errorf("a steady figure: %d %q", r.NotTestable, r.Note)
	}
	for _, w := range forbiddenWords {
		if strings.Contains(strings.ToLower(notTestableSentence(2)), w) {
			t.Errorf("forbidden word %q", w)
		}
	}
}

// TestBL1012PercentageByStep (decision D-5): a percentage counts as changed from 10 points above or below its normal level, whatever
// that level is, and is never left as not testable. The exact edge counts; just under it does not.
func TestBL1012PercentageByStep(t *testing.T) {
	for _, c := range []struct {
		normal, moved float64
		want          string
	}{
		{60, 99, DirUp}, {60, 70, DirUp}, {60, 69.9, ""}, {15, 2, DirDown}, {15, 5, DirDown}, {15, 5.1, ""}, {95, 100, ""},
		{80, 60, DirDown}, {99, 80, DirDown}, {30, 41, DirUp}, {8, 0, ""}, {0, 10, DirUp}, {80, 110, DirUp},
	} {
		r, got := Rank(window(60, series("host.x", "pct", stepValues(60, c.normal, c.moved, 30, 60)))), ""
		if r.Total == 1 {
			got = r.ChangedFirst.Items[0].Direction
		}
		if got != c.want || r.NotTestable != 0 || len(r.Unranked) != 0 {
			t.Errorf("%v to %v: %q, not testable %d, unranked %v; want %q", c.normal, c.moved, got, r.NotTestable, r.Unranked, c.want)
		}
	}
	// Another unit keeps the factor rule: 60 to 99 of a count is no change.
	if r := Rank(window(60, series("host.n", "count", stepValues(60, 60, 99, 30, 60)))); r.Total != 0 {
		t.Errorf("a count from 60 to 99 was listed: %+v", r.ChangedFirst.Items)
	}
}

// TestBL1012BasisCountsReadings: the answer says how many minutes of the comparison time hold readings, not only how long it is.
func TestBL1012BasisCountsReadings(t *testing.T) {
	f := series("cpu", "pct", stepValues(230, 90, 90, 0, 0))
	for m := -6; m < 0; m++ {
		f.Before = append(f.Before, Minute{T: t0.Add(time.Duration(m) * time.Minute), Count: 2, Sum: 40})
	}
	in := window(230, f)
	in.NormalFrom, in.NormalTo = t0.Add(-230*time.Minute), t0
	r := Rank(in)
	if r.Total != 1 || r.Basis.NormalMinutesWithReadings != 6 || !strings.Contains(r.Note, "the 230 minutes just before the window you chose; 6 of the 230 minutes had readings.") {
		t.Errorf("%d %q", r.Basis.NormalMinutesWithReadings, r.Note)
	}
	if in.Chosen = true; !strings.Contains(Rank(in).Note, "6 of the 230 minutes had readings.") {
		t.Errorf("chosen: %q", Rank(in).Note)
	}
	if r = Rank(window(60, series("cpu", "pct", stepValues(60, 10, 90, 30, 60)))); r.Basis.NormalMinutesWithReadings != 15 {
		t.Errorf("own start: %d", r.Basis.NormalMinutesWithReadings)
	}
}

// TestBL1012BusyAndTooMany: each has its own reason, before a read that did not finish.
func TestBL1012BusyAndTooMany(t *testing.T) {
	for want, in := range map[string]Input{ReasonBusy: {Busy: true}, ReasonTooManyFigures: {TooMany: true, Busy: true}} {
		in.From, in.To, in.Unfinished = t0, t0.Add(time.Hour), true
		if r := Rank(in); r.EmptyReason != want || !strings.HasPrefix(r.Note, emptySentences[want]) {
			t.Errorf("want %s: %q %q", want, r.EmptyReason, r.Note)
		}
	}
}

// TestBL1012OwnClock: a figure with its own, slower clock is judged by the same rule at one reading a minute; read every 5 minutes it can
// never give 3 minutes in a row, so it has too few minutes and does not pass for quiet.
func TestBL1012OwnClock(t *testing.T) {
	every := func(key string, n int) Figure {
		f := series(key, "count", stepValues(60, 1, 50, 30, 60))
		f.OwnClock = true
		var kept []Minute
		for i := 0; i < len(f.Minutes); i += n {
			kept = append(kept, f.Minutes[i])
		}
		f.Minutes = kept
		for m := -60; m < 0; m += n {
			f.Before = append(f.Before, Minute{T: t0.Add(time.Duration(m) * time.Minute), Count: 1, Sum: 1})
		}
		return f
	}
	in := window(60, every("minute", 1), every("fiveMinutes", 5))
	in.NormalFrom, in.NormalTo = t0.Add(-time.Hour), t0
	r := Rank(in)
	if r.Total != 1 || r.ChangedFirst.Items[0].Key != "minute" || r.ChangedFirst.Items[0].At != t0.Add(30*time.Minute).Format(time.RFC3339) {
		t.Errorf("one reading a minute: %+v", r.ChangedFirst)
	}
	if got := fmt.Sprint(r.Unranked); got != "[{fiveMinutes too-few-minutes}]" {
		t.Errorf("one reading in 5 minutes: %s", got)
	}
}

// TestBL1012FallsOnly: a figure that climbs by itself counts as changed only when it falls; another figure with the same minutes counts
// both ways, a percentage included.
func TestBL1012FallsOnly(t *testing.T) {
	for _, c := range []struct {
		unit             string
		normal, moved    float64
		ranked, mayClimb string
	}{
		{"sec", 1000, 3000, "up", ""},
		{"sec", 1000, 100, "down", "down"},
		{"pct", 60, 90, "up", ""},
	} {
		for _, only := range []bool{false, true} {
			f := series("x", c.unit, stepValues(60, c.normal, c.moved, 30, 60))
			f.FallsOnly = only
			r, got, want := Rank(window(60, f)), "", c.ranked
			if only {
				want = c.mayClimb
			}
			if r.Total == 1 {
				got = r.ChangedFirst.Items[0].Direction
			} else if len(r.Unranked) == 1 {
				got = r.Unranked[0].Reason
			}
			if got != want {
				t.Errorf("%s from %v to %v, falls only %t: %q, want %q", c.unit, c.normal, c.moved, only, got, want)
			}
		}
	}
}
