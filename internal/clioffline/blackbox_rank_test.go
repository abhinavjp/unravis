package clioffline

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/blackbox"
)

func rankOpt(from time.Time, now time.Time) RankOptions {
	return RankOptions{WindowOptions: WindowOptions{From: from, To: from.Add(time.Hour)}, Now: now}
}

func rankJSON(t *testing.T, r bbrank.Ranked) string {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestBL1012RankWindowSameFromSummaries: stored summaries and every reading give the same lists.
func TestBL1012RankWindowSameFromSummaries(t *testing.T) {
	var got [2]string
	for i, stored := range []bool{false, true} {
		rec, src, m := synthMinute(t, 3*time.Hour, stored)
		r, wr := RankWindow(context.Background(), src, m, rankOpt(rec.Start.Add(75*time.Minute), rec.End.Add(time.Minute)))
		if wr.BytesCut || wr.Interrupted || len(r.ChangedFirst.Items) == 0 {
			t.Fatalf("stored %t: %+v %+v", stored, wr, r)
		}
		got[i] = rankJSON(t, r)
	}
	if got[0] != got[1] {
		t.Errorf("stored summaries give another ranking:\n%s\n%s", got[0], got[1])
	}
}

// TestBL1012RankWindowNeverRanksAPart: a byte cap, in the window or in the time before it, and a stopped call give empty lists.
func TestBL1012RankWindowNeverRanksAPart(t *testing.T) {
	rec, src, m := synthMinute(t, 3*time.Hour, false)
	opt := rankOpt(rec.Start.Add(75*time.Minute), rec.End.Add(time.Minute))
	var all int64
	opt.AddRead = func(n int64) bool { all += n; return true }
	if r, _ := RankWindow(context.Background(), src, m, opt); r.EmptyReason != "" {
		t.Fatalf("uncapped: %+v", r)
	}
	for _, limit := range []int64{1000, all - 1000} { // stopped early, and only just before the end
		var n int64
		opt.AddRead = func(k int64) bool { n += k; return n <= limit }
		r, wr := RankWindow(context.Background(), src, m, opt)
		if !wr.BytesCut || r.EmptyReason != bbrank.ReasonUnfinished || len(r.ChangedFirst.Items)+len(r.ChangedMost.Items) != 0 || len(r.LookedAt) != 0 {
			t.Errorf("cut at %d of %d bytes: %+v %s", limit, all, wr, rankJSON(t, r))
		}
	}
	opt.AddRead = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r, wr := RankWindow(ctx, src, m, opt); !wr.Interrupted || r.EmptyReason != bbrank.ReasonUnfinished {
		t.Errorf("a stopped call: %+v %s", wr, rankJSON(t, r))
	}
}

// TestBL1012RankWindowUnreadFile: an hour that cannot be opened is said in the note, not passed over.
func TestBL1012RankWindowUnreadFile(t *testing.T) {
	rec, src, m := synthMinute(t, 3*time.Hour, false)
	opt := rankOpt(rec.Start.Add(75*time.Minute), rec.End.Add(time.Minute))
	whole, _ := RankWindow(context.Background(), src, m, opt)
	m.Files = append([]blackbox.FileEntry(nil), m.Files...)
	n := 0
	for i := range m.Files {
		if !m.Files[i].Hour.After(opt.From) {
			m.Files[i].Name = "zz-" + m.Files[i].Name
			n++
		}
	}
	if n == 0 {
		t.Fatal("no file was hidden")
	}
	part, _ := RankWindow(context.Background(), src, m, opt)
	if part.EmptyReason == "" && part.Note == whole.Note {
		t.Errorf("%d files could not be opened and the answer does not say so: %s", n, part.Note)
	}
}

// TestBL1012RankWindowMachineOnly: figures of named items are left out and the answer says so.
func TestBL1012RankWindowMachineOnly(t *testing.T) {
	rec, src, m := synthMinute(t, 3*time.Hour, false)
	opt := rankOpt(rec.Start.Add(150*time.Minute), rec.End.Add(time.Minute)) // the planted web queue begins at minute 160
	opt.To = opt.From.Add(25 * time.Minute)
	all, _ := RankWindow(context.Background(), src, m, opt)
	opt.MachineOnly = true
	machine, _ := RankWindow(context.Background(), src, m, opt)
	if !strings.Contains(rankJSON(t, all), "ShopPool") || strings.Contains(rankJSON(t, machine), "ShopPool") {
		t.Errorf("all %s\nmachine %s", rankJSON(t, all), rankJSON(t, machine))
	}
	if len(machine.NotLookedAt) != len(all.NotLookedAt)+1 {
		t.Errorf("not looked at: %v", machine.NotLookedAt)
	}
}
