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
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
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
			if stats.LinesSkipped != 1 || stats.Requests != 1 || stats.BytesRead != uint64(tc.size+2+len(goodRow)) {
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
	t.Run("unverified history is marked", func(t *testing.T) {
		folder := t.TempDir()
		path := putLog(t, folder, dayOne, header+strings.Repeat(goodRow, 5000))
		r := newTestReader(t, folder)
		if got := round(t, r); got.Markers != LayoutUnverified || got.BytesRead != 2*probeBytes {
			t.Fatalf("bounded probe: %+v", got)
		}
		// The skipped historical span may have moved a private numeric
		// column into the old duration position. Wait for a known layout.
		appendLog(t, path, "2026-12-06 01:02:03 200 123456789\n"+header+goodRow)
		if got := round(t, r); got.Markers != LayoutUnverified || got.TimedRequests != 1 || got.LinesSkipped != 1 || got.MaxMs != 30 {
			t.Fatalf("observed layout: %+v", got)
		}
		if got := round(t, r); got != (Stats{}) {
			t.Fatalf("layout marker should clear: %+v", got)
		}
	})
	t.Run("empty initial folder", func(t *testing.T) {
		folder := t.TempDir()
		r := newTestReader(t, folder)
		if got := round(t, r); got != (Stats{}) {
			t.Fatalf("empty: %+v", got)
		}
		putLog(t, folder, dayOne, "\xef\xbb\xbf"+header+goodRow)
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
