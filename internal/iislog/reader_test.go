package iislog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	dayOne  = "u_ex261206.log"
	dayTwo  = "u_ex261207.log"
	dayNext = "u_ex261208.log"
	header  = "#Fields: date time sc-status time-taken\r\n"
	goodRow = "2026-12-06 01:02:03 200 30\r\n"
)

func putLog(t testing.TB, folder, name, payload string) string {
	t.Helper()
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func appendLog(t testing.TB, path, data string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0) //nolint:gosec // a test file under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.WriteString(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("append: write %v, close %v", writeErr, closeErr)
	}
}

func newTestReader(t testing.TB, folder string) *Reader {
	t.Helper()
	r := New(folder)
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	return r
}

func round(t testing.TB, r *Reader) Stats {
	t.Helper()
	got, err := r.ReadRound()
	if err != nil {
		t.Fatal(err)
	}
	if got.BytesRead > RoundByteCap {
		t.Fatalf("read %d bytes, cap %d", got.BytesRead, RoundByteCap)
	}
	return got
}

func TestAttachAndRollover(t *testing.T) {
	folder := t.TempDir()
	old := putLog(t, folder, "u_ex261205.log", header+goodRow)
	putLog(t, folder, "u_ex999999.log", header+goodRow)
	putLog(t, folder, "httperr1.log", header+goodRow)
	first := putLog(t, folder, dayOne, "\xef\xbb\xbf"+header+goodRow)
	r := newTestReader(t, folder)
	if got := round(t, r); got.Requests != 0 || got.BehindBytes != 0 || got.BytesRead != uint64(3+len(header+goodRow)) {
		t.Fatalf("initial attach: %+v", got)
	}
	appendLog(t, old, goodRow)
	appendLog(t, first, goodRow)
	if got := round(t, r); got.Requests != 1 || got.Markers != 0 || got.BytesRead != uint64(len(goodRow)) {
		t.Fatalf("append: %+v", got)
	}
	if got := round(t, r); got != (Stats{}) {
		t.Fatalf("idle: %+v", got)
	}
	appendLog(t, first, goodRow+"2026-12-06 01:")
	putLog(t, folder, dayNext, header+goodRow)
	putLog(t, folder, dayTwo, header+"2026-12-07 01:02:03 503 6000\r\n")
	info, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}
	r.dirStamp = info.ModTime() // Simulate a directory stamp that missed the new files.
	if got := round(t, r); got.Requests != 2 || got.Status503 != 1 || got.LinesSkipped != 1 || got.BehindBytes != 0 || got.Markers != Rollover {
		t.Fatalf("first rollover: %+v", got)
	}
	if got := round(t, r); got.Requests != 1 || got.Markers != Rollover {
		t.Fatalf("second rollover: %+v", got)
	}
}

func TestTruncateAndReplace(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*testing.T, string, string)
	}{
		{"shrink", func(t *testing.T, folder, _ string) {
			putLog(t, folder, dayOne, header+goodRow)
		}},
		{"replace with identical header and larger file", func(t *testing.T, folder, path string) {
			if err := os.Rename(path, filepath.Join(folder, "archived.log")); err != nil {
				t.Fatal(err)
			}
			putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 4))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 3))
			r := newTestReader(t, folder)
			round(t, r)
			tc.change(t, folder, path)
			if got := round(t, r); got.Markers != Reset || got.Requests == 0 || got.BehindBytes != 0 {
				t.Fatalf("reset: %+v", got)
			}
			if got := round(t, r); got != (Stats{}) {
				t.Fatalf("idle after reset: %+v", got)
			}
		})
	}
}

func TestPartialLine(t *testing.T) {
	for _, tc := range []struct {
		name, past, firstAppend, secondAppend string
		wantRequests, wantBehind              uint64
	}{
		{"new partial row", header, goodRow[:12], goodRow[12:], 1, 12},
		{"historical partial row", header + goodRow[:12], goodRow[12:15], goodRow[15:] + goodRow, 1, 3},
		{"historical partial directive", "\xef\xbb\xbf#Fie", "lds: date time ", "sc-status time-taken\r\n" + goodRow, 1, 15},
		{"split CRLF", header, goodRow[:len(goodRow)-1], "\n", 1, uint64(len(goodRow) - 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			path := putLog(t, folder, dayOne, tc.past)
			r := newTestReader(t, folder)
			round(t, r)
			committed := r.current.offset
			appendLog(t, path, tc.firstAppend)
			if got := round(t, r); got.Requests != 0 || got.LinesSkipped != 0 || got.BehindBytes != tc.wantBehind || r.current.offset != committed {
				t.Fatalf("partial at offset %d: %+v", r.current.offset, got)
			}
			if got := round(t, r); got.BytesRead != 0 || got.BehindBytes != tc.wantBehind {
				t.Fatalf("idle with partial: %+v", got)
			}
			appendLog(t, path, tc.secondAppend)
			if got := round(t, r); got.Requests != tc.wantRequests || got.TimedRequests != tc.wantRequests || got.LinesSkipped != 0 || got.BehindBytes != 0 {
				t.Fatalf("complete: %+v", got)
			}
		})
	}
}

func TestLayoutsAndMalformedRows(t *testing.T) {
	for _, tc := range []struct {
		name, payload                 string
		requests, timed, skipped, bad uint64
		marks                         Markers
	}{
		{"reordered with CRLF", "#fIeLdS:\tTIME Cs-URI-STEM SC-STATUS time-TAKEN date\r\n01:02:03 /ignored 504 31000 2026-12-06\r\n", 1, 1, 0, 1, 0},
		{"missing duration and restored", "#Fields: date time sc-status\n2026-12-06 01:02:03 501\n" + header + goodRow, 2, 1, 0, 1, NoTimeTaken},
		{"unavailable optional value", "2026-12-06 01:02:03 502 -\n", 1, 0, 0, 1, 0},
		{"wrong width", "2026-12-06 01:02:03 200\n2026-12-06 01:02:03 200 1 extra\n" + goodRow, 1, 1, 2, 0, 0},
		{"invalid UTC calendar and clock", "2025-02-29 01:02:03 200 1\n2026-12-06 01:02:60 200 1\n2000-02-29 23:59:59 200 1\n", 1, 1, 2, 0, 0},
		{"invalid numbers", "2026-12-06 01:02:03 999 1\n2026-12-06 01:02:03 200 4294967296\n2026-12-06 01:02:03 200 -1\n2026-12-06 01:02:03 200 1\x00\n" + goodRow, 1, 1, 4, 0, 0},
		{"invalid layouts clear old positions", "#Fields: date date time sc-status\n" + goodRow + "#Fields: date time\n" + goodRow + header + goodRow, 1, 1, 4, 0, 0},
		{"oversized layout clears old positions", "#Fields: " + strings.Repeat("xx ", maxLineBytes) + "\n" + goodRow + header + goodRow, 1, 1, 2, 0, 0},
		{"blank lines and unrelated directives", "\r\n#Software: IIS\r\n#Date: 2026-12-06\r\n" + goodRow, 1, 1, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			path := putLog(t, folder, dayOne, header)
			r := newTestReader(t, folder)
			round(t, r)
			appendLog(t, path, tc.payload)
			got := round(t, r)
			if got.Requests != tc.requests || got.TimedRequests != tc.timed || got.LinesSkipped != tc.skipped || got.Status5xx != tc.bad || got.Markers != tc.marks {
				t.Fatalf("unexpected stats: %+v", got)
			}
		})
	}
}

func TestCapAndRolloverCatchUp(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	count := RoundByteCap/len(goodRow) + 3
	appended := strings.Repeat(goodRow, count)
	appendLog(t, path, appended)
	putLog(t, folder, dayTwo, header+goodRow)
	r.unchanged = rescanInterval
	first := round(t, r)
	if first.BytesRead != RoundByteCap || first.Requests != uint64(RoundByteCap/len(goodRow)) || first.Markers != 0 ||
		first.BehindBytes != uint64(len(appended)+len(header+goodRow))-first.Requests*uint64(len(goodRow)) {
		t.Fatalf("capped: %+v", first)
	}
	last := round(t, r)
	if last.Requests+first.Requests != uint64(count+1) || last.BytesRead != first.BehindBytes || last.BehindBytes != 0 || last.Markers != Rollover {
		t.Fatalf("catch-up: %+v", last)
	}
}

func TestGiantLinesAcrossRoundAndBufferBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name string
		size int
	}{
		{"buffer boundary", bufferBytes + 3},
		{"round boundary", RoundByteCap + 23},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			path := putLog(t, folder, dayOne, header)
			r := newTestReader(t, folder)
			round(t, r)
			appendLog(t, path, strings.Repeat("x", tc.size)+"\r\n"+goodRow)
			var stats Stats
			for attempts := 0; ; attempts++ {
				got := round(t, r)
				stats.BytesRead += got.BytesRead
				stats.LinesSkipped += got.LinesSkipped
				stats.Requests += got.Requests
				if got.BehindBytes == 0 {
					break
				}
				if attempts == 2 {
					t.Fatal("reader is stuck behind a giant line")
				}
			}
			if stats.LinesSkipped != 1 || stats.Requests != 1 || stats.BytesRead != uint64(tc.size+2+len(goodRow)) { //nolint:gosec // a small test size
				t.Fatalf("giant line: %+v", stats)
			}
		})
	}
}

func TestLayoutProbeAndEmptyFolder(t *testing.T) {
	t.Run("recent declaration supersedes prefix", func(t *testing.T) {
		folder := t.TempDir()
		path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 5000)+"#Fields: sc-status date time\n")
		r := newTestReader(t, folder)
		if got := round(t, r); got.Requests != 0 || got.BytesRead != 2*probeBytes || got.Markers != NoTimeTaken {
			t.Fatalf("bounded probe: %+v", got)
		}
		appendLog(t, path, "503 2026-12-06 01:02:03\n")
		if got := round(t, r); got.Status503 != 1 || got.TimedRequests != 0 || got.Markers != NoTimeTaken {
			t.Fatalf("active layout: %+v", got)
		}
	})
	t.Run("directive early and none in the tail is found by looking back", func(t *testing.T) {
		folder := t.TempDir()
		path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 5000))
		r := newTestReader(t, folder)
		// The whole file is within reach of the backward search, which ends at
		// the start of the file: the layout from the prefix is the last one.
		if got := round(t, r); got.Markers != 0 || got.BytesRead <= 2*probeBytes || got.BytesRead > 2*probeBytes+layoutSearchBytes {
			t.Fatalf("attach: %+v", got)
		}
		appendLog(t, path, goodRow)
		if got := round(t, r); got.Requests != 1 || got.TimedRequests != 1 || got.MaxMs != 30 || got.LinesSkipped != 0 || got.Markers != 0 {
			t.Fatalf("verified layout counts durations: %+v", got)
		}
	})
	t.Run("the last directive before the tail wins over the first one", func(t *testing.T) {
		const second = "#Fields: date time sc-status\r\n"
		const secondRow = "2026-12-06 01:02:03 503\r\n"
		folder := t.TempDir()
		path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 3000)+second+strings.Repeat(secondRow, 3000))
		r := newTestReader(t, folder)
		if got := round(t, r); got.Markers != NoTimeTaken {
			t.Fatalf("attach should have found the later layout: %+v", got)
		}
		appendLog(t, path, secondRow)
		if got := round(t, r); got.Requests != 1 || got.Status503 != 1 || got.TimedRequests != 0 || got.LinesSkipped != 0 || got.Markers != NoTimeTaken {
			t.Fatalf("later layout: %+v", got)
		}
	})
	t.Run("a directive that straddles a search chunk is still found", func(t *testing.T) {
		const second = "#Fields: date time sc-status\r\n"
		const secondRow = "2026-12-06 01:02:03 503\r\n"
		// The directive lands about one chunk before the tail window, and a
		// padding comment after it moves it earlier by one byte per step, so it
		// crosses the edge of the first chunk (inside, straddling, before).
		after := (probeBytes+bufferBytes)/len(secondRow) - 2
		for pad := 0; pad < 100; pad++ {
			folder := t.TempDir()
			payload := header + strings.Repeat(goodRow, 2000) + second + "#" + strings.Repeat("p", pad) + "\r\n" + strings.Repeat(secondRow, after)
			putLog(t, folder, dayOne, payload)
			r := New(folder)
			got, err := r.ReadRound()
			_ = r.Close()
			if err != nil || got.Markers != NoTimeTaken {
				t.Fatalf("pad %d: %+v, %v", pad, got, err)
			}
		}
	})
	t.Run("a directive that is nowhere is verified for a small file and not for a large one", func(t *testing.T) {
		row := strings.Repeat(goodRow, 5000)
		for _, tc := range []struct {
			name, payload string
			marks         Markers
		}{
			{"small, whole file searched", row, 0},
			{"large, search capped", strings.Repeat(goodRow, layoutSearchBytes/len(goodRow)+3000), LayoutUnverified},
		} {
			folder := t.TempDir()
			path := putLog(t, folder, dayOne, tc.payload)
			r := newTestReader(t, folder)
			if got := round(t, r); got.Markers != tc.marks {
				t.Fatalf("%s: attach: %+v", tc.name, got)
			}
			appendLog(t, path, goodRow)
			// With no layout at all nothing can be read, as for any file with no directive.
			if got := round(t, r); got.Requests != 0 || got.LinesSkipped != 1 || got.TimedRequests != 0 || got.Markers != tc.marks {
				t.Fatalf("%s: append: %+v", tc.name, got)
			}
		}
	})
	t.Run("a long file with the directive out of reach counts requests but no durations", func(t *testing.T) {
		folder := t.TempDir()
		path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, layoutSearchBytes/len(goodRow)+3000))
		r := newTestReader(t, folder)
		if got := round(t, r); got.Markers != LayoutUnverified || got.BytesRead < 2*probeBytes+layoutSearchBytes || got.BytesRead > 2*probeBytes+layoutSearchBytes+4096 {
			t.Fatalf("bounded search: %+v", got)
		}
		appendLog(t, path, goodRow+"2026-12-06 01:02:03 503 123456789\r\n"+"2026-12-06 01:02:03 99 1\r\n"+"not a row\r\n")
		got := round(t, r)
		if got.Requests != 2 || got.Status2xx != 1 || got.Status503 != 1 || got.TimedRequests != 0 || got.MaxMs != 0 || got.Over1s != 0 || got.LinesSkipped != 2 || got.Markers != LayoutUnverified {
			t.Fatalf("unverified counts: %+v", got)
		}
		if got.P50Ms != 0 || got.P95Ms != 0 || got.P99Ms != 0 {
			t.Fatalf("no durations, no percentiles: %+v", got)
		}
		// A declaration in the file ends it, and the layout is exact from there.
		appendLog(t, path, "#Fields: sc-status time-taken date time\r\n"+"200 40 2026-12-06 01:02:03\r\n")
		if got := round(t, r); got.Requests != 1 || got.TimedRequests != 1 || got.MaxMs != 40 || got.LinesSkipped != 0 || got.Markers != LayoutUnverified {
			t.Fatalf("layout seen: %+v", got)
		}
		appendLog(t, path, "500 7 2026-12-06 01:02:03\r\n")
		if got := round(t, r); got.Requests != 1 || got.TimedRequests != 1 || got.Status500 != 1 || got.Markers != 0 {
			t.Fatalf("marker should clear: %+v", got)
		}
	})
	t.Run("a layout change after attach replaces the verified one", func(t *testing.T) {
		folder := t.TempDir()
		path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 3000))
		r := newTestReader(t, folder)
		round(t, r)
		appendLog(t, path, goodRow+"#Fields: sc-status date time\r\n"+"502 2026-12-06 01:02:03\r\n")
		if got := round(t, r); got.Requests != 2 || got.TimedRequests != 1 || got.Status502 != 1 || got.LinesSkipped != 0 || got.Markers != NoTimeTaken {
			t.Fatalf("layout change: %+v", got)
		}
	})
	t.Run("a long line across the tail window does not hide the layout", func(t *testing.T) {
		folder := t.TempDir()
		path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 5000)+strings.Repeat("x", 3*probeBytes))
		r := newTestReader(t, folder)
		if got := round(t, r); got.Markers != 0 || got.LinesSkipped != 0 {
			t.Fatalf("attach inside a giant line: %+v", got)
		}
		appendLog(t, path, "\r\n"+goodRow)
		if got := round(t, r); got.Requests != 1 || got.TimedRequests != 1 || got.LinesSkipped != 0 {
			t.Fatalf("after the giant line: %+v", got)
		}
	})
	t.Run("empty initial folder", func(t *testing.T) {
		folder := t.TempDir()
		r := newTestReader(t, folder)
		if got := round(t, r); got != (Stats{}) {
			t.Fatalf("empty: %+v", got)
		}
		putLog(t, folder, dayOne, "\xef\xbb\xbf"+header+goodRow)
		// The reader looks at a folder again when its write time changes. This test makes the file within the same clock tick as the first
		// look at the empty folder (t.TempDir has just made it), so on a fast machine both stamps are equal and the file is only found by
		// the periodic rescan 20 rounds later (1 run in 4 failed here, and once on CI). Rounds are 15 s apart in production, so a new file
		// always moves the stamp; the test says so explicitly.
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(folder, later, later); err != nil {
			t.Fatal(err)
		}
		if got := round(t, r); got.Requests != 1 || got.LinesSkipped != 0 {
			t.Fatalf("new file: %+v", got)
		}
	})
}

func TestDirectoryBudgetContinuesDiscovery(t *testing.T) {
	folder := t.TempDir()
	for i := 0; i < maxDirEntries+8; i++ {
		putLog(t, folder, fmt.Sprintf("unrelated-%04d.log", i), "")
	}
	putLog(t, folder, dayOne, header+goodRow)
	r := newTestReader(t, folder)
	if got := round(t, r); got.Markers != DiscoveryPending || got.BytesRead != 0 {
		t.Fatalf("first listing: %+v", got)
	}
	if got := round(t, r); got.Markers != 0 || got.Requests != 0 || got.BytesRead == 0 {
		t.Fatalf("finished listing and attach: %+v", got)
	}
}

func TestStatsAreAggregatesOnly(t *testing.T) {
	var check func(reflect.Type)
	check = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Struct:
			for field := range typ.Fields() {
				check(field.Type)
			}
		case reflect.Array:
			check(typ.Elem())
		case reflect.Uint32, reflect.Uint64:
		default:
			t.Fatalf("output can carry non-numeric data: %v", typ)
		}
	}
	check(reflect.TypeFor[Stats]())
	folder := t.TempDir()
	const privateHeader = "#Fields: date time cs-uri-stem cs-uri-query c-ip cs-username cs-cookie cs(Referer) cs(User-Agent) s-sitename cs-method sc-status time-taken\r\n"
	secrets := []string{"/private-url", "secret=abc", "192.0.2.87", "private-user", "session=secret", "https://example.invalid", "unique-agent", "internal-site", "PROPFIND"}
	path := putLog(t, folder, dayOne, privateHeader)
	r := newTestReader(t, folder)
	round(t, r)
	appendLog(t, path, "2026-12-06 01:02:03 "+strings.Join(secrets, " ")+" 200 7\n")
	got := round(t, r)
	if got.Requests != 1 || got.MaxMs != 7 {
		t.Fatalf("private columns should not interfere: %+v", got)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets {
		if bytes.Contains(encoded, []byte(secret)) || bytes.Contains(r.buffer[:], []byte(secret)) {
			t.Fatalf("private column survived the scan: %q", secret)
		}
	}
}

func TestStatusAndDurationEdges(t *testing.T) {
	var stats Stats
	cols := fieldLayout([]byte(strings.TrimSpace(header)))
	for i, sample := range []struct{ status, ms uint32 }{
		{101, 0}, {200, 1}, {301, 1000}, {401, 1001}, {404, 5000}, {429, 5001},
		{499, 30000}, {500, 30001}, {502, 31}, {503, 32}, {504, 4294967295}, {599, 7},
	} {
		row := []byte(fmt.Sprintf("2026-12-06 01:02:03 %d %d", sample.status, sample.ms))
		if !cols.readRow(row, &stats) {
			t.Fatalf("row %d rejected", i)
		}
	}
	if stats.Requests != 12 || stats.TimedRequests != 12 || stats.Status2xx != 1 || stats.Status3xx != 1 || stats.Status4xx != 4 || stats.Status5xx != 5 ||
		stats.Status500 != 1 || stats.Status502 != 1 || stats.Status503 != 1 || stats.Status504 != 1 || stats.Over1s != 6 || stats.Over5s != 4 || stats.Over30s != 2 ||
		stats.Histogram[0] != 1 || stats.Histogram[32] != 1 || stats.MaxMs != 4294967295 || stats.percentile(50) != 1023 || stats.percentile(95) != stats.MaxMs || stats.percentile(99) != stats.MaxMs {
		t.Fatalf("edge counts: %+v", stats)
	}
	for _, tc := range []struct {
		bucket int
		upper  uint32
	}{{0, 0}, {1, 1}, {5, 31}, {6, 63}, {32, 4294967295}} {
		if got := BucketUpperMs(tc.bucket); got != tc.upper {
			t.Fatalf("bucket %d upper limit: %d, want %d", tc.bucket, got, tc.upper)
		}
	}
}

func TestLineParserZeroAllocations(t *testing.T) {
	declaration := []byte(strings.TrimSpace(header))
	valid := []byte(strings.TrimSpace(goodRow))
	malformed := []byte("2026-02-31 01:02:03 200 /ignored?secret=yes")
	if allocs := testing.AllocsPerRun(100, func() {
		cols := fieldLayout(declaration)
		var stats Stats
		if !cols.readRow(valid, &stats) || cols.readRow(malformed, &stats) {
			panic("unexpected line parse")
		}
	}); allocs != 0 {
		t.Fatalf("parser allocated %g objects per declaration and two records", allocs)
	}
}

func TestRolloverReadsRowsWrittenAfterTheFirstLook(t *testing.T) {
	folder := t.TempDir()
	first := putLog(t, folder, dayOne, header+goodRow)
	r := newTestReader(t, folder)
	round(t, r)
	appendLog(t, first, goodRow)
	putLog(t, folder, dayTwo, header+"2026-12-07 01:02:03 503 6000\r\n")
	info, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}
	r.dirStamp = info.ModTime()
	r.unchanged = rescanInterval // find the new day on this round
	writes := 0
	r.beforeRestat = func() {
		writes++
		appendLog(t, first, goodRow+goodRow) // IIS flushes two more rows after the new file appeared
	}
	got := round(t, r)
	if writes != 1 {
		t.Fatalf("the old file was looked at again %d times, want once", writes)
	}
	// One row before the first look, two after it, and the first row of the new day.
	if got.Requests != 4 || got.Status503 != 1 || got.Markers != Rollover || got.BehindBytes != 0 {
		t.Fatalf("rollover with late rows: %+v", got)
	}
}

func TestRolloverLateRowsStayWithinTheByteLimit(t *testing.T) {
	folder := t.TempDir()
	first := putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	putLog(t, folder, dayTwo, header+goodRow)
	r.unchanged = rescanInterval
	r.beforeRestat = func() {
		r.beforeRestat = nil
		appendLog(t, first, strings.Repeat(goodRow, 10))
	}
	one := uint64(len(goodRow))
	got, err := r.ReadRoundCap(5 * one)
	if err != nil {
		t.Fatal(err)
	}
	if got.Requests != 5 || got.BytesRead != 5*one || got.Markers&Rollover != 0 || got.BehindBytes == 0 || !r.Capped() {
		t.Fatalf("late rows should wait for the next round, not for the new day: %+v capped=%v", got, r.Capped())
	}
	got = round(t, r)
	if got.Requests != 5+1 || got.Markers != Rollover || r.Capped() {
		t.Fatalf("catch-up then the new day: %+v", got)
	}
}

func TestRewriteInPlaceIsNoticedEvenWhenAsLargeAsBefore(t *testing.T) {
	older := "#Software: Microsoft Internet Information Services 10.0\r\n#Version: 1.0\r\n#Date: 2026-12-06 08:15:32\r\n" + header
	newer := "#Software: Microsoft Internet Information Services 10.0\r\n#Version: 1.0\r\n#Date: 2026-12-06 09:45:10\r\n" + header
	for _, tc := range []struct {
		name  string
		after func(old string) string
	}{
		{"same size", func(old string) string { return newer + strings.Repeat(goodRow, 3) }},
		{"larger", func(old string) string { return newer + strings.Repeat(goodRow, 6) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			old := older + strings.Repeat(goodRow, 3)
			path := putLog(t, folder, dayOne, old)
			r := newTestReader(t, folder)
			round(t, r)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			fresh := tc.after(old)
			if tc.name == "same size" && int64(len(fresh)) != info.Size() {
				t.Fatalf("fixture sizes differ: %d and %d", len(fresh), info.Size())
			}
			if err := os.WriteFile(path, []byte(fresh), 0600); err != nil { // same file, rewritten in place
				t.Fatal(err)
			}
			got := round(t, r)
			if got.Markers&Reset == 0 || got.Requests != uint64(strings.Count(fresh, goodRow)) { //nolint:gosec // a small test count
				t.Fatalf("rewrite not noticed: %+v", got)
			}
			if got := round(t, r); got != (Stats{}) {
				t.Fatalf("idle after the reset: %+v", got)
			}
		})
	}
}

func TestIdentityGrowsWithAFileThatStartedShort(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, "#Software: Micro")
	r := newTestReader(t, folder)
	round(t, r)
	if r.current.headLen != len("#Software: Micro") {
		t.Fatalf("remembered %d bytes", r.current.headLen)
	}
	// An ordinary append never counts as a rewrite, and the remembered start
	// grows to the limit and no further.
	appendLog(t, path, "soft IIS\r\n"+strings.Repeat("#Version: 1.0\r\n", 20)+header+goodRow)
	if got := round(t, r); got.Markers&Reset != 0 || got.Requests != 1 {
		t.Fatalf("append of a short file: %+v", got)
	}
	if r.current.headLen != IdentityBytes {
		t.Fatalf("remembered %d bytes, want %d", r.current.headLen, IdentityBytes)
	}
}

func TestReadRoundCapSplitsABacklogAcrossRounds(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	appendLog(t, path, strings.Repeat(goodRow, 10))
	one := uint64(len(goodRow))
	for i, tc := range []struct {
		limit    uint64
		requests uint64
		capped   bool
	}{{0, 0, true}, {3 * one, 3, true}, {RoundByteCap * 4, 7, false}, {5, 0, false}} {
		got, err := r.ReadRoundCap(tc.limit)
		if err != nil {
			t.Fatal(err)
		}
		if got.Requests != tc.requests || r.Capped() != tc.capped || got.BytesRead > tc.limit {
			t.Fatalf("round %d with limit %d: %+v capped=%v", i, tc.limit, got, r.Capped())
		}
	}
}

func TestPartialLineAndWaitingFileAreNotACap(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	appendLog(t, path, goodRow+"2026-12-06 01:")
	got := round(t, r)
	if got.Requests != 1 || got.BehindBytes == 0 || r.Capped() {
		t.Fatalf("a partial line is not a backlog: %+v capped=%v", got, r.Capped())
	}
}

func TestSharedBufferReadersAndPrivacy(t *testing.T) {
	buffer := make([]byte, bufferBytes)
	a, b := t.TempDir(), t.TempDir()
	pa := putLog(t, a, dayOne, header)
	pb := putLog(t, b, dayOne, header)
	ra, rb := NewWithBuffer(a, buffer), NewWithBuffer(b, buffer)
	t.Cleanup(func() { _ = ra.Close(); _ = rb.Close() })
	round(t, ra)
	round(t, rb)
	appendLog(t, pa, "2026-12-06 01:02:03 200 5\r\n")
	appendLog(t, pb, "2026-12-06 01:02:03 500 9000\r\n")
	if got := round(t, ra); got.Requests != 1 || got.Status5xx != 0 {
		t.Fatalf("first folder: %+v", got)
	}
	if bytes.Count(buffer, []byte{0}) != len(buffer) {
		t.Fatal("the shared buffer was not cleared after a round that read bytes")
	}
	if got := round(t, rb); got.Requests != 1 || got.Status500 != 1 || got.Over5s != 1 {
		t.Fatalf("second folder: %+v", got)
	}
	short := NewWithBuffer(a, make([]byte, 10))
	t.Cleanup(func() { _ = short.Close() })
	if len(short.buffer) != bufferBytes {
		t.Fatalf("a short buffer must be replaced, got %d bytes", len(short.buffer))
	}
}

func TestMissingFolderIsAnErrorTheCallerCanClassify(t *testing.T) {
	r := newTestReader(t, filepath.Join(t.TempDir(), "W3SVC9"))
	if _, err := r.ReadRound(); !os.IsNotExist(err) {
		t.Fatalf("a missing folder should report a not-exist error, got %v", err)
	}
	if r.Started() {
		t.Fatal("a missing folder must not count as attached")
	}
}

func TestStatsAddSumsTwoGoesOfOneRound(t *testing.T) {
	var a, b Stats
	cols := fieldLayout([]byte(strings.TrimSpace(header)))
	for _, row := range []string{"2026-12-06 01:02:03 200 5", "2026-12-06 01:02:03 503 40000"} {
		cols.readRow([]byte(row), &a)
	}
	for _, row := range []string{"2026-12-06 01:02:03 404 2000", "2026-12-06 01:02:03 200 3"} {
		cols.readRow([]byte(row), &b)
	}
	a.BytesRead, a.BehindBytes, a.Markers = 10, 99, Rollover
	b.BytesRead, b.BehindBytes, b.Markers = 5, 7, Reset
	a.Add(b)
	if a.Requests != 4 || a.Status503 != 1 || a.Status4xx != 1 || a.Over1s != 2 || a.Over30s != 1 || a.MaxMs != 40000 || a.BytesRead != 15 ||
		a.BehindBytes != 7 || a.Markers != Rollover|Reset || a.TimedRequests != 4 || a.P50Ms != 7 || a.P95Ms != 40000 || a.P99Ms != 40000 {
		t.Fatalf("sum of two rounds: %+v", a)
	}
}
