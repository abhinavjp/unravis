package bbhistory

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
)

// The BL-1211 H11 performance test on SYNTHETIC recordings, off by default like the other synthetic read-cost checks (it writes
// seven days of recording at the real 15 second pace):
//
//	SYNTH_PERF=1 go test ./internal/bbhistory -run TestSynthSevenDay -count=1 -v -timeout 30m
//
// The budgets it holds the reads to are the stated ones: 128 MiB and 40 s for one server's call, 1 MiB of rows in a page, 256 MiB and
// 90 s for a request over several servers, one hourly file held at a time. It proves nothing about a real server.

const synthWeek = 7 * 24 * time.Hour

func synthServer(t *testing.T, dir string) Server {
	t.Helper()
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	mr, err := src.Manifest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return Server{Host: mr.Manifest.Host, Source: src, Manifest: mr.Manifest}
}

// Every recorder group and SQL kind, seven days.
func TestSynthSevenDayHistoryRead(t *testing.T) {
	if os.Getenv("SYNTH_PERF") == "" {
		t.Skip("set SYNTH_PERF=1 to run the seven-day read-cost check")
	}
	dir := t.TempDir()
	began := time.Now()
	rec, err := synth.Write(dir, synth.Options{Duration: synthWeek, Plain: true})
	if err != nil {
		t.Fatal(err)
	}
	srv := synthServer(t, dir)
	t.Logf("wrote %d samples, %d MiB of host files, in %s", rec.Samples, heldMiB(srv.Manifest), time.Since(began).Round(time.Millisecond))
	now := rec.End.Add(time.Minute)
	sevenDayRead(t, srv, rec.Start, rec.End, Options{Now: func() time.Time { return now }})
}

// The `all` process scope (about 490 MB a day, docs/blackbox/BL-1018-footprint.md), the heaviest recording a server makes: coverage of
// the week, the first timeline page, and one collector's first page.
func TestSynthSevenDayAllProcessScopeRead(t *testing.T) {
	if os.Getenv("SYNTH_PERF") == "" {
		t.Skip("set SYNTH_PERF=1 to run the seven-day read-cost check")
	}
	const procs = 1270
	dir := t.TempDir()
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := start
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "synth", Version: "synth", Host: "SYNTH-WEB01", IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	rows := make([]blackbox.ProcRow, procs)
	for i := range rows {
		ws := uint64(i+1) << 20
		rows[i] = blackbox.ProcRow{PID: uint32(1000 + i), Name: fmt.Sprintf("service-host-%03d.exe", i), Threads: uint32(i%80 + 1), WS: &ws}
	}
	began := time.Now()
	for seq := uint64(1); now.Before(start.Add(synthWeek)); seq++ {
		cpu := float64(seq % 100)
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: seq, T: now, CPU: &cpu, Procs: rows}, ""); err != nil {
			t.Fatal(err)
		}
		now = now.Add(15 * time.Second)
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	srv := synthServer(t, dir)
	mib := heldMiB(srv.Manifest)
	t.Logf("wrote %d MiB (%d MiB a day) in %s", mib, mib/7, time.Since(began).Round(time.Millisecond))
	end := start.Add(synthWeek)
	o := Options{Now: func() time.Time { return end.Add(time.Minute) }}

	ask := func(name string, r Request) *Response {
		t0 := time.Now()
		resp := run(t, srv, r, o)
		wall := time.Since(t0)
		rd := resp.Servers[0].Read
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		t.Logf("%s: %s, %d hour files, %d MiB read, %d rows, held %d samples, heap %d MiB, stopped %q, coverageTo %v", name,
			wall.Round(time.Millisecond), rd.Files, rd.BytesRead>>20, len(resp.Timeline), rd.PeakSamplesHeld, ms.HeapAlloc>>20, rd.Stopped, resp.Servers[0].CoverageTo)
		if rd.BytesRead > DefaultReadBytes+(32<<20) || wall > DefaultWallCap {
			t.Errorf("%s: over budget: %d bytes, %s", name, rd.BytesRead, wall)
		}
		return resp
	}
	calls, t0 := 0, time.Now()
	for from := start; from.Before(end); calls++ {
		r := req(from, end, "cpu", "procs")
		r.View = []string{"coverage"}
		resp := ask(fmt.Sprintf("coverage call %d", calls+1), r)
		next := resp.Servers[0].CoverageTo
		if next == nil {
			calls++
			break
		}
		if !next.After(from) || calls > 100 {
			t.Fatalf("coverage made no progress at %s", from)
		}
		from = *next
	}
	t.Logf("coverage of 7 days: %d calls, %s", calls, time.Since(t0).Round(time.Millisecond))
	ask("first page, cpu and procs", req(start, end, "cpu", "procs"))
	ask("first page, cpu only", req(start, end, "cpu"))
	ask("one hour on day 4", req(start.Add(75*time.Hour), start.Add(76*time.Hour), "cpu", "procs"))
}

func heldMiB(m blackbox.Manifest) int64 {
	var n int64
	for _, f := range m.Files {
		n += f.Bytes
	}
	return n >> 20
}
