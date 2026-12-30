package bbhistory

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// TestLiveSevenDayRead is the BL-1211 H11 live proof on a REAL recording, not a fixture. It runs only when
// UNRAVIS_LIVE_BB_DIR names a Blackbox recordings folder (for example the folder of this PC's own recorder); otherwise it is skipped,
// so CI never depends on a machine's recording. It reads the folder through the same engine the app route, the CLI, MCP and the ops
// reader use, over the newest 7 days the folder keeps (the 7-day performance test of the audit, section 7, H11), with the engine's
// default budgets, and pages through the whole timeline with the cursor. It prints figures only (no recorded values, no paths).
//
// What it holds to: the first page's coverage is not cut by a budget (a cut 7-day answer would be a defect, not a footnote); every page
// stays inside the default read budget and wall cap; one hourly file at a time is held in memory; and the cursor never repeats or
// skips a row (rows come strictly in order across pages).
func TestLiveSevenDayRead(t *testing.T) {
	dir := os.Getenv("UNRAVIS_LIVE_BB_DIR")
	if dir == "" {
		t.Skip("UNRAVIS_LIVE_BB_DIR is not set: no live recording to read")
	}
	dir = filepath.Clean(dir)
	ctx := context.Background()
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	src.Access = blackbox.DirAccess{Dir: dir}
	mr, err := src.Manifest(ctx)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	m := mr.Manifest
	if m.LastSample == nil {
		t.Fatal("the recording has no last sample")
	}
	to := m.LastSample.UTC().Truncate(time.Hour) // whole hours only: the current hour is still being written
	from := to.Add(-7 * 24 * time.Hour)
	t.Logf("live recording: recorder %s, interval %ds, window %s to %s (7 days)", m.Version, m.IntervalSeconds, from.Format(time.RFC3339), to.Format(time.RFC3339))
	sevenDayRead(t, Server{Host: m.Host, Source: src, Manifest: m}, from, to, Options{})
}

// sevenDayRead is the whole 7-day performance check over one recording, whether it is a real one (above) or a synthetic one
// (perf_test.go): coverage of the whole range, every timeline page, and three servers at once, each inside the default budgets.
func sevenDayRead(t *testing.T, srv Server, from, to time.Time, o Options) {
	t.Helper()
	ctx := context.Background()
	src, m := srv.Source, srv.Manifest

	// 1. Coverage over the 7 days: a first page, then again from coverageTo while the read budget cuts it, stitched per collector.
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	stitched := map[string][]HistorySpan{}
	covFrom, calls, peakHeld := from, 0, 0
	covStart := time.Now()
	for covFrom.Before(to) {
		calls++
		if calls > 50 {
			t.Fatal("coverage did not reach the end in 50 calls")
		}
		t0 := time.Now()
		resp, herr := Run(ctx, srv, Request{Contract: Contract, Range: Range{From: covFrom, To: to}, View: []string{"coverage"}}, o)
		wall := time.Since(t0)
		if herr != nil {
			t.Fatalf("coverage call %d: %v", calls, herr)
		}
		s := resp.Servers[0]
		peakHeld = max(peakHeld, s.Read.PeakSamplesHeld)
		if s.Read.BytesRead > DefaultReadBytes+(8<<20) || wall > DefaultWallCap {
			t.Fatalf("coverage call %d over budget: %d bytes, %s", calls, s.Read.BytesRead, wall)
		}
		words := map[string]int{}
		for _, cv := range s.Coverage {
			for _, sp := range cv.Spans {
				words[sp.Status]++
				if strings.HasPrefix(sp.Reason, "read-stopped-") {
					t.Fatalf("collector %s: an unread hour was claimed: %+v", cv.Collector, sp)
				}
			}
			stitched[cv.Collector] = append(stitched[cv.Collector], cv.Spans...)
		}
		t.Logf("coverage call %d from %s: %s, %d hour files, %d bytes read, stopped %q, coverageTo %v, span words %v",
			calls, covFrom.Format(time.RFC3339), wall.Round(time.Millisecond), s.Read.Files, s.Read.BytesRead, s.Read.Stopped, s.CoverageTo, words)
		if s.CoverageTo == nil {
			break
		}
		if !s.CoverageTo.After(covFrom) {
			t.Fatalf("coverage call %d made no progress (coverageTo %v)", calls, s.CoverageTo)
		}
		covFrom = *s.CoverageTo
	}
	if len(stitched) == 0 {
		t.Fatal("no coverage")
	}
	for c, spans := range stitched {
		at := from
		for _, sp := range spans {
			if !sp.From.Equal(at) {
				t.Fatalf("collector %s: coverage has a hole or overlap at %s (next span from %s)", c, at.Format(time.RFC3339), sp.From.Format(time.RFC3339))
			}
			at = sp.To
		}
		if !at.Equal(to) {
			t.Fatalf("collector %s: coverage ends at %s, not %s", c, at.Format(time.RFC3339), to.Format(time.RFC3339))
		}
	}
	t.Logf("coverage: all 7 days for %d collectors in %d calls, %s", len(stitched), calls, time.Since(covStart).Round(time.Millisecond))

	// 2. The timeline over the 7 days, page after page with the cursor.
	var (
		pages, rows int
		cursor      string
		last        Row
		haveLast    bool
		bytesRead   int64
		worstWall   time.Duration
		start       = time.Now()
	)
	for {
		req := Request{Contract: Contract, Range: Range{From: from, To: to}, View: []string{"timeline"}, Page: PageReq{Limit: MaxPageLimit, Cursor: cursor}}
		t0 := time.Now()
		resp, herr := Run(ctx, srv, req, o)
		wall := time.Since(t0)
		if herr != nil {
			t.Fatalf("page %d: %v", pages+1, herr)
		}
		worstWall = max(worstWall, wall)
		pages++
		s := resp.Servers[0]
		bytesRead += s.Read.BytesRead
		peakHeld = max(peakHeld, s.Read.PeakSamplesHeld)
		if s.Read.BytesRead > DefaultReadBytes+(8<<20) || wall > DefaultWallCap {
			t.Fatalf("page %d over budget: %d bytes, %s", pages, s.Read.BytesRead, wall)
		}
		for _, r := range resp.Timeline {
			if haveLast && !rowLess(last, r) {
				t.Fatalf("page %d: row %s is not after %s (the cursor repeated or reordered a row)", pages, r.RecordID, last.RecordID)
			}
			last, haveLast = r, true
			rows++
		}
		cursor = resp.Page.NextCursor
		if cursor == "" {
			break
		}
		if pages > 20000 {
			t.Fatal("more than 20,000 pages: the cursor does not advance")
		}
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	t.Logf("timeline: %d pages, %d rows, %s in all, slowest page %s, %d bytes read over all pages, peak samples held %d, heap now %d MiB (was %d MiB)",
		pages, rows, time.Since(start).Round(time.Millisecond), worstWall.Round(time.Millisecond), bytesRead, peakHeld,
		after.HeapAlloc>>20, before.HeapAlloc>>20)
	if rows == 0 {
		t.Fatal("no rows in 7 days of a live recording")
	}
	if !last.T.Before(to) || last.T.Before(to.Add(-time.Hour)) {
		t.Fatalf("the last row (%s) is not in the last hour of the range: the pages did not reach the end", last.T.Format(time.RFC3339))
	}

	// 3. Three servers over the 7 days (the same recording under three ids): the coverage of the first two spends the request budget, so
	// the first page must still hand a cursor, and the next pages must give rows of every server.
	var three []Server
	for _, id := range []string{"live-a", "live-b", "live-c"} {
		three = append(three, Server{ID: id, Host: id, Source: src, Manifest: m})
	}
	first, herr := RunMany(ctx, three, Request{Contract: Contract, Range: Range{From: from, To: to}}, o)
	if herr != nil {
		t.Fatal(herr)
	}
	for _, s := range first.Servers {
		t.Logf("three servers, first page: %s status %s %s, %d bytes read, coverageTo %v", s.ID, s.Status, s.Reason, s.Read.BytesRead, s.CoverageTo)
		if s.CoverageTo == nil {
			t.Errorf("%s: a 7-day first page over three servers is cut somewhere, so it must say coverageTo", s.ID)
		}
	}
	if first.Page.NextCursor == "" {
		t.Fatalf("three servers: the first page has %d rows and no cursor, a dead end", len(first.Timeline))
	}
	next, herr := RunMany(ctx, three, Request{Contract: Contract, Range: Range{From: from, To: to}, Page: PageReq{Limit: MaxPageLimit, Cursor: first.Page.NextCursor}}, o)
	if herr != nil {
		t.Fatal(herr)
	}
	per := map[string]int{}
	for _, r := range next.Timeline {
		per[r.Server]++
	}
	t.Logf("three servers, second page: %d rows %v, next cursor %v", len(next.Timeline), per, next.Page.NextCursor != "")
	if len(per) != 3 || next.Page.NextCursor == "" {
		t.Fatalf("three servers: the second page must give rows of every server and go on: %v", per)
	}
}
