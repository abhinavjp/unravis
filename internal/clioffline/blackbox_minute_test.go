package clioffline

import (
	"context"
	"maps"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
	"api-audit-explorer/internal/clicore"
)

// synthMinute writes a synthetic whole-stack recording and, when asked, the per-minute summaries a recorder would keep of it.
func synthMinute(t *testing.T, d time.Duration, summaries bool) (*synth.Recording, blackbox.Source, blackbox.Manifest) {
	t.Helper()
	rec, err := synth.Write(t.TempDir(), synth.Options{Duration: d})
	if err != nil {
		t.Fatal(err)
	}
	if summaries {
		now := rec.End.Add(10 * time.Second)
		st, err := blackbox.OpenStore(rec.Dir, blackbox.StoreOptions{Name: synth.Name, Version: "test", Host: synth.Host, IntervalSeconds: rec.IntervalSeconds, RunID: "summaries", Now: func() time.Time { return now }})
		if err != nil {
			t.Fatal(err)
		}
		if res := st.SummarizePass(now, blackbox.SummaryOptions{NoRest: true, MaxBuild: 1000}); res.Built == 0 {
			t.Fatalf("no summary was built: %+v", res)
		}
		if err := st.Close("test"); err != nil {
			t.Fatal(err)
		}
	}
	src, m := openRecording(t, rec.Dir)
	return rec, src, m
}

func TestBL1009SummaryByMinuteEqualsEveryReading(t *testing.T) {
	t.Parallel()
	for _, stored := range []bool{true, false} {
		rec, src, m := synthMinute(t, 5*time.Hour, stored)
		groups := slices.Sorted(maps.Keys(groupCopiers))
		opt := WindowOptions{From: rec.Start.Add(20 * time.Minute), To: rec.End.Truncate(time.Minute)}
		raw, wr, e := SummarizeGroups(context.Background(), src, m, opt, groups, nil)
		if e != nil || !wr.Complete() {
			t.Fatal(e, wr)
		}
		got, mr, wr, e := SummarizeGroupsByMinute(context.Background(), src, m, opt, groups, rec.End)
		if e != nil || !wr.Complete() || !mr.CoveredFrom.Equal(opt.From) {
			t.Fatal(e, wr, mr.CoveredFrom)
		}
		if want := map[bool]string{true: "mixed", false: "raw"}[stored]; mr.Source() != want {
			t.Errorf("source %s, want %s: %d hours, raw %v", mr.Source(), want, mr.SummaryHours, mr.RawHours)
		}
		figures := 0
		for i, g := range groups {
			by := map[string]Figure{}
			for _, f := range got[i].Figures {
				by[f.Name] = f
			}
			for _, w := range raw[i].Figures {
				f, ok := by[w.Name]
				delete(by, w.Name)
				if !ok {
					t.Errorf("%s: %s is missing", g, w.Name)
					continue
				}
				figures++
				if (w.Name == "netInBps" || w.Name == "netOutBps") && f.Count == w.Count+1 {
					continue // the summary knows the reading before the window, so the first reading has a rate too
				}
				if f.Count != w.Count || f.Min != w.Min || f.Max != w.Max || (!f.NoAvg && math.Abs(f.Avg-w.Avg) > 1e-9*max(1, math.Abs(w.Avg))) {
					t.Errorf("%s: %+v, want %+v", g, f, w)
				}
			}
			for name := range by {
				if name == "events.lost" || name == "events.unreadable" {
					continue // a sample leaves them out when they are 0; the summary counts the 0
				}
				t.Errorf("%s: %s is only in the summary by minute", g, name)
			}
		}
		if figures < 100 {
			t.Errorf("only %d figures were compared", figures)
		}
	}
}

// With no summary stored, a minute read costs what a read of every reading costs, plus the hour before the window at most.
func TestBL1009MinuteReadsNoHourTwice(t *testing.T) {
	t.Parallel()
	rec, src, m := synthMinute(t, 4*time.Hour, false)
	cost := func(read func(WindowOptions) *clicore.Error) (n int64) {
		if e := read(WindowOptions{From: rec.Start, To: rec.End, AddRead: func(b int64) bool { n += b; return true }}); e != nil {
			t.Fatal(e)
		}
		return n
	}
	raw := cost(func(o WindowOptions) *clicore.Error {
		_, _, e := SummarizeGroups(context.Background(), src, m, o, []string{"cpu"}, nil)
		return e
	})
	minute := cost(func(o WindowOptions) *clicore.Error {
		_, _, _, e := SummarizeGroupsByMinute(context.Background(), src, m, o, []string{"cpu"}, rec.End)
		return e
	})
	if raw == 0 || minute > raw {
		t.Errorf("minute read %d bytes, raw %d", minute, raw)
	}
}

// A file the manifest lists twice is counted once.
func TestBL1009MinuteDuplicateFile(t *testing.T) {
	rec, src, m := synthMinute(t, 2*time.Hour, false)
	opt := WindowOptions{From: rec.Start, To: rec.End}
	one, _, _, _ := SummarizeGroupsByMinute(context.Background(), src, m, opt, []string{"cpu"}, rec.End)
	m.Files = append(m.Files, m.Files...)
	two, _, _, _ := SummarizeGroupsByMinute(context.Background(), src, m, opt, []string{"cpu"}, rec.End)
	if len(one[0].Figures) == 0 || one[0].Figures[0] != two[0].Figures[0] {
		t.Errorf("%+v, want %+v", two[0].Figures, one[0].Figures)
	}
}

// fill sets every field of a sample, so a figure no recording in the tests holds is compared too.
func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem())
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			if v.Field(i).CanSet() {
				fill(v.Field(i))
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(3)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(3)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(3)
	case reflect.String:
		v.SetString("x")
	}
}

// MinuteLeftOut is exactly what raw lists and the summaries do not, over a sample with every field set.
func TestBL1009MinuteLeftOutIsComplete(t *testing.T) {
	var s blackbox.Sample
	fill(reflect.ValueOf(&s).Elem())
	s.T = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	fold := blackbox.FoldRollup([]blackbox.Sample{s})
	seen := 0
	for g, cp := range groupCopiers {
		var one blackbox.Sample
		cp(&s, &one)
		z := &summarizer{figs: map[string]*acc{}}
		z.add([]blackbox.Sample{one})
		var out []string
		for _, f := range z.figures() {
			seen++
			if fold[f.Name] == nil {
				out = append(out, f.Name)
			}
		}
		slices.Sort(out)
		if want := MinuteLeftOut([]string{g}); !slices.Equal(out, want) {
			t.Errorf("%s: left out %v, the answer says %v", g, out, want)
		}
	}
	if seen < 50 {
		t.Errorf("only %d figures", seen)
	}
}
