package coverage

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestBL1005WindowNeverSaysHealthy(t *testing.T) {
	banned := regexp.MustCompile(`(?i)\b(healthy|fine|normal|ok)\b`)
	var all []string
	all = append(all, sentences.Empty, sentences.Order, sentences.TooLong, sentences.ComparisonMissing, sentences.EventsCannotTell)
	for state, say := range sentences.States {
		all = append(all, say)
		if state != WindowRecorded && state != WindowPartly && state != WindowNotRecorded && state != WindowCannotTell {
			t.Fatalf("unknown state %q in the sentences file", state)
		}
	}
	if len(sentences.States) != 4 {
		t.Fatalf("want 4 state sentences, have %d", len(sentences.States))
	}
	// every Say the judge can produce, in every state
	earliest := winAt(300)
	for _, in := range []WindowInput{
		{From: winAt(0), To: winAt(1800), Now: winAt(100000), Times: winEvery(winRun(0, 1800, 15))},
		{From: winAt(0), To: winAt(1800), Now: winAt(100000), Times: winEvery(winRun(0, 900, 15)), Earliest: &earliest},
		{From: winAt(0), To: winAt(1800), Now: winAt(100000)},
		{From: winAt(0), To: winAt(1800), Now: winAt(100000), Truncated: true},
		{From: winAt(0), To: winAt(1800), Now: winAt(100000), Times: map[string][]int64{TypeHost: winRun(0, 1800, 15)}},
	} {
		for _, k := range JudgeWindow(in).Kinds {
			all = append(all, k.Say)
		}
	}
	all = append(all, ComparisonMissingSentence(winBase))
	_, tooLong := CheckWindow(winAt(0), winAt(9*86400), nil, nil, winAt(0))
	all = append(all, tooLong)
	for _, s := range all {
		if s == "" {
			t.Fatal("an empty sentence")
		}
		if len(s) > 160 {
			t.Fatalf("%d characters: %q", len(s), s)
		}
		if banned.MatchString(s) {
			t.Fatalf("banned word in %q", s)
		}
	}
	if !banned.MatchString("Looks healthy") || !banned.MatchString("All OK.") || banned.MatchString("Recorded for the whole window.") {
		t.Fatal("the banned-word check itself is wrong")
	}
}

func TestBL1005WindowCheck(t *testing.T) {
	now := winAt(0)
	keep := func(n int) *int { return &n }
	ago := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	from := now.Add(-10 * 24 * time.Hour)
	days := func(n int) time.Time { return from.Add(time.Duration(n) * 24 * time.Hour) }
	rows := []struct {
		name     string
		from, to time.Time
		keep     *int
		earliest *time.Time
		code     string
		contains string
	}{
		{"from after to", days(2), days(1), keep(7), nil, "order", "end after its start"},
		{"from equals to", days(1), days(1), keep(7), nil, "order", "end after its start"},
		{"zero from", time.Time{}, days(1), keep(7), nil, "empty", "start and an end, in UTC"},
		{"zero to", days(1), time.Time{}, keep(7), nil, "empty", "start and an end, in UTC"},
		{"8 days, keep 7", from, days(8), keep(7), nil, "too-long", "longer than 7 days."},
		{"exactly 7 days, keep 7", from, days(7), keep(7), nil, "", ""},
		{"30 days, keep 30", from, days(30), keep(30), nil, "", ""},
		{"31 days, keep 30", from, days(31), keep(30), nil, "too-long", "longer than 30 days."},
		{"400 days, keep 365", from, days(400), keep(365), nil, "too-long", "longer than 365 days."},
		{"no keep, no earliest: 8 days", from, days(8), nil, nil, "too-long", "longer than 7 days."},
		{"no keep, no earliest: 7 days", from, days(7), nil, nil, "", ""},
		{"no keep, earliest 3 days ago: 4 days", from, days(4), nil, ago(72 * time.Hour), "too-long", "longer than 3 days."},
		{"no keep, earliest 3 days ago: 3 days", from, days(3), nil, ago(72 * time.Hour), "", ""},
		{"earliest today: 1 day", from, days(2), nil, ago(time.Hour), "too-long", "longer than 1 day."},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			code, sentence := CheckWindow(r.from, r.to, r.keep, r.earliest, now)
			if code != r.code {
				t.Fatalf("code %q want %q (%q)", code, r.code, sentence)
			}
			if r.code == "" && sentence != "" {
				t.Fatalf("a usable window got a sentence %q", sentence)
			}
			if r.code != "" && (sentence == "" || !strings.Contains(sentence, r.contains)) {
				t.Fatalf("sentence %q does not contain %q", sentence, r.contains)
			}
			if code == "too-long" && !strings.HasPrefix(sentence, "Each window needs an end after its start, and no window may be longer than ") {
				t.Fatalf("sentence %q", sentence)
			}
		})
	}
}

func TestBL1005WindowMaxDays(t *testing.T) {
	now := winAt(0)
	keep := func(n int) *int { return &n }
	ago := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	rows := []struct {
		name     string
		keep     *int
		earliest *time.Time
		want     int
	}{
		{"keep 7", keep(7), nil, 7},
		{"keep 30 beats earliest", keep(30), ago(48 * time.Hour), 30},
		{"keep 365", keep(365), nil, 365},
		{"keep 400 is not believed", keep(400), nil, 7},
		{"keep 0 is not believed", keep(0), ago(72 * time.Hour), 3},
		{"no keep, no earliest", nil, nil, 7},
		{"earliest 3 days ago", nil, ago(72 * time.Hour), 3},
		{"earliest 3 days less a minute ago", nil, ago(72*time.Hour - time.Minute), 2},
		{"earliest 20 days ago", nil, ago(480 * time.Hour), 7},
		{"earliest an hour ago", nil, ago(time.Hour), 1},
		{"earliest in the future", nil, ago(-time.Hour), 1},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			if got := MaxWindowDays(r.keep, r.earliest, now); got != r.want {
				t.Fatalf("got %d want %d", got, r.want)
			}
		})
	}
}

func TestBL1005WindowComparisonMissing(t *testing.T) {
	earliest := time.Date(2026, 12, 2, 9, 10, 0, 0, time.UTC)
	span := func(from time.Time) Span { return Span{From: from, To: from.Add(time.Hour)} }
	if !ComparisonMissing(span(earliest.Add(-time.Minute)), &earliest) {
		t.Fatal("starts before the earliest record")
	}
	if ComparisonMissing(span(earliest), &earliest) {
		t.Fatal("starts exactly at the earliest record")
	}
	if ComparisonMissing(span(earliest.Add(time.Hour)), &earliest) {
		t.Fatal("starts after the earliest record")
	}
	if ComparisonMissing(span(earliest.Add(-24*time.Hour)), nil) {
		t.Fatal("no earliest record known: nothing to say")
	}
	want := "Recording started on 2026-12-02 09:10 UTC, so there is no earlier time to compare with. Choose the comparison period yourself."
	if got := ComparisonMissingSentence(earliest.In(time.FixedZone("x", 3600))); got != want {
		t.Fatalf("got %q", got)
	}
}
