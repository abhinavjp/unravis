package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"api-audit-explorer/internal/bbrows"
	"api-audit-explorer/internal/blackbox"
)

// TestPackedSeriesMatchesUnpacked holds the streamed chart build to the answer of
// the build over all samples, across files that overlap, repeat a sample, keep a
// torn line and hold samples out of order (BL-AUD-075).
func TestPackedSeriesMatchesUnpacked(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	line := func(at time.Duration, seq int) string {
		return fmt.Sprintf(`{"v":1,"run":"r","seq":%d,"t":%q,"cpu":%d,"netIn":%d,"redis":{"slow":[{"id":%d,"t":1767312060,"usec":5000,"cmd":"GET"}]},"mongoOps":{"list":[{"op":"query","secs":4}]},"procs":[{"pid":1,"name":"a.exe","cpuPct":%d,"ws":5,"threads":1}]}`+"\n",
			seq, start.Add(at).Format(time.RFC3339), seq, seq*1000, seq, seq)
	}
	m := blackbox.Manifest{Format: 1}
	for i, body := range []string{
		line(time.Minute, 1) + line(59*time.Minute, 2) + line(61*time.Minute, 4),
		line(61*time.Minute, 4) + line(60*time.Minute, 3) + line(62*time.Minute, 5),
		line(30*time.Minute, 6) + line(121*time.Minute, 7) + `{"v":1,"ru`,
	} {
		name := fmt.Sprintf("bb-20260102-%02d.ndjson", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		m.Files = append(m.Files, blackbox.FileEntry{Name: name, Hour: start.Add(time.Duration(i) * time.Hour)})
	}
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	ctx := context.Background()
	win := bbWindow{Start: start, End: start.Add(3 * time.Hour)}
	state := func(blackbox.ReadReport) blackbox.StateInfo { return blackbox.StateInfo{} }

	samples, rep, err := blackbox.ReadSamples(ctx, src, m, win.Start, win.End)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(buildBBSeriesWith(m, samples, rep, state(rep), win, 600, true, true, nil))
	if err != nil {
		t.Fatal(err)
	}
	packed, prep, err := blackbox.ReadPacked(ctx, src, m, win.Start, win.End)
	if err != nil {
		t.Fatal(err)
	}
	add, done := bbrows.Stream(win.Start, win.End)
	ans := buildBBSeriesPacked(m, packed, prep, state, win, 600, true, true, nil, add)
	// BL-AUD-075: the rows come out of the same single pass as the lines, and equal the rows of the whole sample list.
	if a, b := rowsJSON(t, done()), rowsJSON(t, bbrows.Build(samples, win.Start, win.End)); a != b {
		t.Fatalf("rows\ngot  %s\nwant %s", a, b)
	}
	got, err := json.Marshal(ans)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 7 || string(got) != string(want) {
		t.Fatalf("samples=%d\ngot  %s\nwant %s", len(samples), got, want)
	}
}

func rowsJSON(t *testing.T, v *bbrows.Answer) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil || v.Counts.SlowCommands == 0 || v.Counts.MongoOperations == 0 {
		t.Fatalf("no rows: %s %v", b, err)
	}
	return string(b)
}
