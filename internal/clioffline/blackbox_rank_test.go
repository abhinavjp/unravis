package clioffline

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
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
	t.Parallel()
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

// rankStore writes two and a half hours at one reading per 20 seconds and gives the source; fill sets the figures of a reading, whose changed
// is true for the last hour.
func rankStore(t *testing.T, fill func(s *blackbox.Sample, i int, changed bool)) (blackbox.Source, blackbox.Manifest, RankOptions) {
	t.Helper()
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	dir, now := t.TempDir(), start
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 20, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 450 {
		now = start.Add(time.Duration(i*20) * time.Second)
		s := blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now}
		fill(&s, i, i >= 270)
		if err := st.Append(s, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	src, m := openRecording(t, dir)
	return src, m, rankOpt(start.Add(75*time.Minute), now.Add(time.Minute))
}

// TestBL1012RankWindowOnlyLevels: a total that grows on a quiet server, a code and a figure about the recording are never ranked, and the
// answer says that it leaves them out. All of these were listed as changes once.
func TestBL1012RankWindowOnlyLevels(t *testing.T) {
	src, m, opt := rankStore(t, func(s *blackbox.Sample, i int, changed bool) {
		cpu, total, code := 10.0, float64(i*i), uint32(0)
		lost := uint64(0)
		if changed {
			cpu, code, lost = 90, 1067, 500
		}
		s.CPU = &cpu
		s.Redis = &blackbox.RedisGroup{State: "ok", Numbers: map[string]float64{"connected_clients": cpu}}
		for _, f := range []string{"total_net_input_bytes", "total_net_output_bytes", "evicted_keys", "rejected_connections", "used_cpu_sys", "used_cpu_user", "master_repl_offset",
			"total_error_replies", "total_forks", "sync_full", "sync_partial_err", "rdb_saves", "aof_delayed_fsync", "rdb_last_save_age_sec", "used_memory_peak"} {
			s.Redis.Numbers[f] = total * 1e6
		}
		s.HTTP = &blackbox.HTTPGroup{Pools: []blackbox.AppPoolWAS{{Pool: "Shop", WorkerFailures: &total, WorkerStartupFailures: &total, WorkerPingFailures: &total, Recycles: &total, WorkerProcesses: &cpu}}}
		s.NetCore = &blackbox.NetCoreGroup{Rows: []blackbox.NetCoreRow{{Name: "App", RequestsFailedTotal: &total}}}
		s.ASPNET = &blackbox.ASPNETGroup{ApplicationRestarts: &total}
		s.Mongo = &blackbox.MongoGroup{State: "ok", ServerStatusMs: int64(total)}
		s.Services = &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{{Name: "W3SVC", State: 1, Restarts: code, ExitCode: &code}}}
		s.ProcsMore = int(lost)
		s.IISLog = &blackbox.IISLogGroup{Omitted: code, Sites: []blackbox.IISLogSite{{Name: "W3SVC1", IISLogCounts: &blackbox.IISLogCounts{Requests: uint64(cpu)}, Skipped: lost, BehindBytes: lost << 20}}}
		s.SQLLog = &blackbox.SQLLogGroup{Unreadable: code, Lost: lost}
	})
	r, _ := RankWindow(context.Background(), src, m, opt)
	got := map[string]bool{}
	for _, it := range r.ChangedFirst.Items {
		got[it.Key] = true
	}
	want := []string{"cpu", "redis.numbers.connected_clients", "http.Shop.workerProcesses", "iisLog.W3SVC1.requests"}
	if len(got) != len(want) || r.Total != len(want) {
		t.Errorf("ranked %v, want only %v", got, want)
	}
	for _, k := range want {
		if !got[k] {
			t.Errorf("%s is not ranked: %v", k, got)
		}
	}
	said := strings.Join(r.NotLookedAt, "; ")
	for _, s := range append(slices.Clone(rankNotLookedAt), rankNotNamed) {
		if len(s) > 200 {
			t.Errorf("the MCP tools cut a text at 200 characters: %q", s)
		}
	}
	for _, words := range []string{"only grow", "exit codes", "about the recording itself"} {
		if !strings.Contains(said, words) {
			t.Errorf("the answer does not say %q is left out: %s", words, said)
		}
	}
}

// TestBL1012RankWindowRefusedEarly: a window that is too short or too long still says what is left out and what normal would have been.
func TestBL1012RankWindowRefusedEarly(t *testing.T) {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for why, d := range map[string]time.Duration{bbrank.ReasonWindowTooShort: 10 * time.Minute, bbrank.ReasonWindowTooLong: 25 * time.Hour} {
		opt := RankOptions{WindowOptions: WindowOptions{From: from, To: from.Add(d)}, CompareFrom: from.Add(-time.Hour), CompareTo: from, MachineOnly: true}
		r, _ := RankWindow(context.Background(), nil, blackbox.Manifest{}, opt)
		if r.EmptyReason != why || len(r.NotLookedAt) != len(rankNotLookedAt)+1 || r.Basis.NormalIs != bbrank.NormalChosen || !r.Basis.NormalFrom.Equal(opt.CompareFrom) || !r.Basis.NormalTo.Equal(from) {
			t.Errorf("%s: %s", why, rankJSON(t, r))
		}
	}
}

// poolsRecording is a host with 300 app pools, 6 figures each, whose level changes.
func poolsRecording(t *testing.T) (blackbox.Source, blackbox.Manifest, RankOptions) {
	t.Helper()
	return rankStore(t, func(s *blackbox.Sample, _ int, changed bool) {
		v := 1.0
		if changed {
			v = 50
		}
		s.CPU, s.HTTP = &v, &blackbox.HTTPGroup{}
		for p := range 300 {
			name := fmt.Sprintf("Pool%03d", p)
			s.HTTP.Queues = append(s.HTTP.Queues, blackbox.HTTPQueue{Pool: name, CurrentQueueSize: &v, MaxQueueItemAge: &v, RejectedRequests: &v, ArrivalRate: &v})
			s.HTTP.Pools = append(s.HTTP.Pools, blackbox.AppPoolWAS{Pool: name, WorkerProcesses: &v, Recycles: &v})
		}
	})
}

// TestBL1012RankWindowTooManyFigures: over 1,200 figures the read stops in the first hour that shows it, with its own reason; a door that
// ranks no names, or that keeps only some lines, is not refused for figures it leaves out.
func TestBL1012RankWindowTooManyFigures(t *testing.T) {
	t.Parallel()
	src, m, opt := poolsRecording(t)
	var all, n int64
	opt.MachineOnly, opt.AddRead = true, func(k int64) bool { all += k; return true }
	if r, _ := RankWindow(context.Background(), src, m, opt); r.Total != 1 {
		t.Errorf("machine figures only: %s", rankJSON(t, r))
	}
	opt.MachineOnly, opt.AddRead = false, func(k int64) bool { n += k; return true }
	r, wr := RankWindow(context.Background(), src, m, opt)
	if r.EmptyReason != bbrank.ReasonTooManyFigures || strings.Contains(r.Note, "24 hours") || wr.BytesCut {
		t.Errorf("%s", rankJSON(t, r))
	}
	if n >= all {
		t.Errorf("read %d bytes of %d: it did not stop", n, all)
	}
	opt.Keep = func(window blackbox.Rollup) (map[string]bool, int) {
		kept := map[string]bool{}
		for i, k := range slices.Sorted(maps.Keys(window)) {
			if i < 20 {
				kept[k] = true
			}
		}
		return kept, len(window) - len(kept)
	}
	if r, _ = RankWindow(context.Background(), src, m, opt); r.EmptyReason != "" || r.Total == 0 || !strings.Contains(strings.Join(r.NotLookedAt, ";"), "over the limit") {
		t.Errorf("a door that keeps 20 lines: %s", rankJSON(t, r))
	}
}

// TestBL1012RankWindowOneBudget: the window and the time before it share one budget of held minutes.
func TestBL1012RankWindowOneBudget(t *testing.T) {
	src, m, opt := rankStore(t, func(s *blackbox.Sample, _ int, changed bool) {
		v := 10.0
		if changed {
			v = 90
		}
		s.CPU = &v
	})
	defer func(was int64) { rankBudget = was }(rankBudget)
	rankBudget = 120 * rankMinuteBytes // an hour of one figure, twice
	if r, _ := RankWindow(context.Background(), src, m, opt); r.Total != 1 || r.Basis.NormalMinutesWithReadings != 60 {
		t.Fatalf("within the budget: %s", rankJSON(t, r))
	}
	rankBudget = 119 * rankMinuteBytes
	if r, _ := RankWindow(context.Background(), src, m, opt); r.EmptyReason != bbrank.ReasonUnfinished {
		t.Errorf("over the budget: %s", rankJSON(t, r))
	}
}

// waitingSource holds every open until it is let go.
type waitingSource struct {
	blackbox.Source
	opened, letGo chan struct{}
}

func (s waitingSource) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	s.opened <- struct{}{}
	<-s.letGo
	return s.Source.OpenFile(ctx, name)
}

// TestBL1012RankWindowBusy: when other reads take every place, the answer says so and does not ask for a shorter window.
func TestBL1012RankWindowBusy(t *testing.T) {
	src, m, opt := rankStore(t, func(s *blackbox.Sample, i int, _ bool) { v := float64(i % 2); s.CPU = &v })
	const places = 8 // as many reads as the process runs at once
	hold := waitingSource{Source: src, opened: make(chan struct{}, places), letGo: make(chan struct{})}
	one := m
	one.Files = m.Files[:1]
	var wg sync.WaitGroup
	for range places {
		wg.Go(func() {
			_, _, _ = blackbox.ReadSamples(context.Background(), hold, one, opt.From.Add(-3*time.Hour), opt.To)
		})
	}
	for range places {
		<-hold.opened
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r, _ := RankWindow(ctx, src, m, opt)
	close(hold.letGo)
	wg.Wait()
	if r.EmptyReason != bbrank.ReasonBusy || strings.Contains(r.Note, "shorter") {
		t.Errorf("%q %q", r.EmptyReason, r.Note)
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
