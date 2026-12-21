package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func dstLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func startLine(stamp string) string {
	return stamp + ".00 Server      SQL Server is starting at normal priority base (=7).\r\n"
}

// A log written through the end of daylight saving: the wall clock goes 00:59 -> 01:00 -> ... -> 01:59 -> 01:00 -> ... -> 02:00.
func TestErrorLogRepeatedHourStaysInOrderAndIsMarked(t *testing.T) {
	for _, tc := range []struct {
		zone string
		date string
	}{
		{"Europe/London", "2026-10-25"},
		{"America/New_York", "2026-11-01"},
	} {
		loc := dstLoc(t, tc.zone)
		var b strings.Builder
		// wall stamps in log order; the 01:xx stamps appear twice
		for _, w := range []string{"00:30:00", "01:10:00", "01:50:00", "01:05:00", "01:45:00", "02:10:00"} {
			b.WriteString(startLine(tc.date + " " + w))
		}
		evs, last := parseLogText(b.String(), loc, time.Time{})
		if len(evs) != 6 {
			t.Fatalf("%s: %d events", tc.zone, len(evs))
		}
		for i := 1; i < len(evs); i++ {
			if !evs[i].T.After(evs[i-1].T) {
				t.Errorf("%s: not monotone at %d: %v then %v", tc.zone, i, evs[i-1].T, evs[i].T)
			}
		}
		// 01:10 and 01:50 are first pass, 01:05 and 01:45 second pass: exactly one hour apart from their twin.
		if d := evs[3].T.Sub(evs[1].T); d != 55*time.Minute {
			t.Errorf("%s: 01:05 second pass is %v after 01:10 first pass", tc.zone, d)
		}
		for i, want := range []bool{false, true, true, true, true, false} {
			if evs[i].RepeatedHour != want {
				t.Errorf("%s: event %d repeated=%v want %v", tc.zone, i, evs[i].RepeatedHour, want)
			}
		}
		// no line is an hour off: every instant, shown in the zone, reads as its own stamp
		for i, w := range []string{"00:30:00", "01:10:00", "01:50:00", "01:05:00", "01:45:00", "02:10:00"} {
			if got := evs[i].T.In(loc).Format("15:04:05"); got != w {
				t.Errorf("%s: event %d reads %s want %s", tc.zone, i, got, w)
			}
		}
		if !last.Equal(evs[5].T) {
			t.Errorf("%s: last %v", tc.zone, last)
		}
	}
}

// The poll can start inside the second pass: the cursor's last time decides the pass.
func TestErrorLogRepeatedHourAcrossPolls(t *testing.T) {
	loc := dstLoc(t, "Europe/London")
	dir := t.TempDir()
	path := filepath.Join(dir, "ERRORLOG")
	write := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	head := startLine("2026-10-25 00:30:00")
	write(head)
	r := readErrorLog(path, sqlLogCursor{}, 1<<20, loc) // first look: position only
	cur := r.cur
	body := head + startLine("2026-10-25 01:40:00") // first pass (BST)
	write(body)
	r = readErrorLog(path, cur, 1<<20, loc)
	if len(r.events) != 1 || !r.events[0].T.Equal(time.Date(2026, 10, 25, 0, 40, 0, 0, time.UTC)) {
		t.Fatalf("first pass: %+v", r.events)
	}
	cur = r.cur
	body += startLine("2026-10-25 01:20:00") // wall clock went back: second pass (GMT)
	write(body)
	r = readErrorLog(path, cur, 1<<20, loc)
	if len(r.events) != 1 || !r.events[0].T.Equal(time.Date(2026, 10, 25, 1, 20, 0, 0, time.UTC)) || !r.events[0].RepeatedHour {
		t.Fatalf("second pass: %+v", r.events)
	}
	cur = r.cur
	body += startLine("2026-10-25 01:50:00") // still second pass although 01:50 alone would read as first
	write(body)
	r = readErrorLog(path, cur, 1<<20, loc)
	if len(r.events) != 1 || !r.events[0].T.Equal(time.Date(2026, 10, 25, 1, 50, 0, 0, time.UTC)) {
		t.Fatalf("later second pass: %+v", r.events)
	}
}

// Spring forward: the skipped hour is never written; stamps either side are one real hour apart and in order.
func TestErrorLogSpringForwardKeepsOrderAndIsNotMarked(t *testing.T) {
	for _, tc := range []struct {
		zone, date, before, after string
		gap                       time.Duration
	}{
		{"Europe/London", "2026-03-29", "00:50:00", "02:10:00", 20 * time.Minute},
		{"America/New_York", "2026-03-08", "01:50:00", "03:10:00", 20 * time.Minute},
	} {
		loc := dstLoc(t, tc.zone)
		text := startLine(tc.date+" "+tc.before) + startLine(tc.date+" "+tc.after)
		evs, _ := parseLogText(text, loc, time.Time{})
		if len(evs) != 2 {
			t.Fatalf("%s: %d events", tc.zone, len(evs))
		}
		if d := evs[1].T.Sub(evs[0].T); d != tc.gap {
			t.Errorf("%s: gap %v want %v (the skipped hour must not count)", tc.zone, d, tc.gap)
		}
		if evs[0].RepeatedHour || evs[1].RepeatedHour {
			t.Errorf("%s: marked repeated on spring forward", tc.zone)
		}
		for i, w := range []string{tc.before, tc.after} {
			if got := evs[i].T.In(loc).Format("15:04:05"); got != w {
				t.Errorf("%s: event %d reads %s want %s", tc.zone, i, got, w)
			}
		}
	}
}
