package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/server"
)

// BL-1008 P-06 (REQ-013): the coverage type services is filled by rounds that carry this item's recorder shape (Sample.Services),
// read by the app's own series code (P-04) and judged by blackbox_get_coverage. BL-1005 owns the kind, its place among the seven and the
// status words; these tests prove only the join: real rounds give a services row with first and last, a recording without the group
// gives BL-1005's not-recorded row, and a stretch with no services block is a gap of services alone. They run against the real dashboard
// handler (server.New with a saved Blackbox), never bbFake, so the series answer is the one the app builds.

var covSvcStart = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

const (
	covSvcEvery   = 30 * time.Second
	covSvcSamples = 240 // two hours
)

// covSvcRecording writes two hours of host rounds, 30 seconds apart. A round carries the services block (W3SVC running, MSSQLSERVER
// stopped with its exit code) when withServices says so; the host numbers are in every round.
func covSvcRecording(t *testing.T, withServices func(i int) bool) iisSource {
	t.Helper()
	var buf bytes.Buffer
	var times []time.Time
	exit := uint32(0)
	for i := 0; i < covSvcSamples; i++ {
		ts := covSvcStart.Add(time.Duration(i) * covSvcEvery)
		cpu := 20.0
		s := blackbox.Sample{V: 1, Run: "run-1", Seq: uint64(i + 1), T: ts, CPU: &cpu}
		if withServices(i) {
			s.Services = &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{
				{Name: "MSSQLSERVER", State: blackbox.ServiceStopped, ExitCode: &exit},
				{Name: "W3SVC", State: blackbox.ServiceRunning},
			}}
		}
		line, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
		times = append(times, ts)
	}
	first, last := times[0], times[len(times)-1]
	man := blackbox.Manifest{
		Format: blackbox.FormatVersion, Name: "web-cov", Version: "0.9.0", Host: "WEB-COV", IntervalSeconds: int(covSvcEvery / time.Second),
		Created: first, Updated: last, State: "running", Runs: []blackbox.RunEntry{{ID: "run-1", Start: first, Version: "0.9.0"}},
		Gaps:        blackbox.DetectGaps(times, int(covSvcEvery/time.Second), blackbox.CauseLate),
		FirstSample: &first, LastSample: &last,
	}
	files := map[string][]byte{}
	// One file per hour, as the recorder writes them.
	var hourBuf bytes.Buffer
	var hourFirst time.Time
	n := 0
	flush := func() {
		if n == 0 {
			return
		}
		hour := hourFirst.Truncate(time.Hour)
		name := blackbox.FileNameFor(hour)
		files[name] = append([]byte(nil), hourBuf.Bytes()...)
		fileLast := hourFirst.Add(time.Duration(n-1) * covSvcEvery)
		man.Files = append(man.Files, blackbox.FileEntry{Name: name, Hour: hour, Bytes: int64(hourBuf.Len()), Samples: n, First: hourFirst, Last: fileLast})
		hourBuf.Reset()
		n = 0
	}
	for i, line := range bytes.SplitAfter(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		ts := times[i]
		if n > 0 && ts.Truncate(time.Hour) != hourFirst.Truncate(time.Hour) {
			flush()
		}
		if n == 0 {
			hourFirst = ts
		}
		hourBuf.Write(line)
		n++
	}
	flush()
	return iisSource{man: man, files: files}
}

// covSvcNow is when the coverage is asked: ten seconds after the newest round, so every type that is written every round is fresh.
var covSvcNow = covSvcStart.Add((covSvcSamples-1)*covSvcEvery + 10*time.Second)

// covSvcCoverage asks blackbox_get_coverage for the one saved Blackbox over the real dashboard handler, and gives its rows by type.
func covSvcCoverage(t *testing.T, src iisSource) map[string]map[string]any {
	t.Helper()
	store, err := bbsaved.New(filepath.Join(t.TempDir(), "blackboxes.dat"), iisProtector{})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := blackbox.ParseLocation(`D:\ServicesCoverageFixture`) // winok: a saved location the fake source ignores, never opened
	if err != nil {
		t.Fatal(err)
	}
	entry, err := store.Add(bbsaved.AddInput{Name: "web-cov", Location: loc, RecorderHost: "WEB-COV", RecorderName: "web-cov"})
	if err != nil {
		t.Fatal(err)
	}
	dash := server.New(audit.NewDemo(demoNow), nil, testSessionToken, true, server.WithBlackbox(server.BlackboxDeps{
		Store: store, Now: func() time.Time { return covSvcNow },
		Open: func(blackbox.Location, string) blackbox.Source { return src },
	}))
	srv := httptest.NewServer(http.HandlerFunc(dash.ServeHTTP))
	t.Cleanup(srv.Close)
	b := bridgeFor(t, srv)
	b.now = func() time.Time { return covSvcNow }
	out := bbCallMap(t, b, "blackbox_get_coverage", bbArgsOf(map[string]any{"id": entry.ID}))
	items, _ := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("%d coverage items: %v", len(items), out)
	}
	item := items[0].(map[string]any)
	if item["detailed"] != true {
		t.Fatalf("one Blackbox asked by id must be read in detail: %v", item)
	}
	rows := map[string]map[string]any{}
	for _, d := range item["dataTypes"].([]any) {
		m := d.(map[string]any)
		rows[m["type"].(string)] = m
	}
	return rows
}

func covSvcTime(t *testing.T, row map[string]any, field string) time.Time {
	t.Helper()
	s, ok := row[field].(string)
	if !ok {
		t.Fatalf("%s %s is %v, want a UTC time", row["type"], field, row[field])
	}
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("%s %s %q: %v", row["type"], field, s, err)
	}
	return v
}

// covSvcRow is the services row; BL-1005 lists it always, so a missing row is a failure of BL-1005's rule, not of this item.
func covSvcRow(t *testing.T, rows map[string]map[string]any) map[string]any {
	t.Helper()
	row := rows[bbTypeServices]
	if row == nil {
		t.Fatalf("no services row: BL-1005 lists all seven kinds always (rows: %v)", rows)
	}
	return row
}

func TestBBCovServicesData(t *testing.T) {
	rows := covSvcCoverage(t, covSvcRecording(t, func(int) bool { return true }))
	row := covSvcRow(t, rows)
	if row["recorded"] != true || row["readable"] != true {
		t.Fatalf("rounds with the services block must record services: %v", row)
	}
	firstRound, lastRound := covSvcStart, covSvcStart.Add((covSvcSamples-1)*covSvcEvery)
	first, last := covSvcTime(t, row, "first"), covSvcTime(t, row, "last")
	// first is the start of the oldest bucket, clamped to the start of the recording; last is the end of the newest tail bucket, never after now.
	if !first.Equal(firstRound) {
		t.Errorf("services first %v, want the first round %v", first, firstRound)
	}
	if last.Before(lastRound) || last.After(covSvcNow) {
		t.Errorf("services last %v, want between the newest round %v and now %v", last, lastRound, covSvcNow)
	}
	if row["gaps"] != float64(0) {
		t.Errorf("services written every round has %v gaps, want 0", row["gaps"])
	}
	if row["stale"] != false || row["status"] != "recording" {
		t.Errorf("fresh services: stale %v, status %v (%v)", row["stale"], row["status"], row)
	}
	if lag, ok := row["lagSeconds"].(float64); !ok || lag < 0 || lag > 10 {
		t.Errorf("services lagSeconds %v, want 0 to 10 (the newest round was 10 seconds ago)", row["lagSeconds"])
	}
	if _, ok := row["reason"]; ok {
		t.Errorf("a recorded type gives no reason: %v", row["reason"])
	}
	// The host is the unit every type rides on: same recording, same first, no gap.
	host := rows[bbTypeHost]
	if host["recorded"] != true || host["gaps"] != float64(0) || !covSvcTime(t, host, "first").Equal(firstRound) {
		t.Errorf("host row: %v", host)
	}
}

func TestBBCovServicesNotRecordedWhenAbsent(t *testing.T) {
	// A recorder without the group (an older version, or the group off): the same host rounds, never a services block.
	rows := covSvcCoverage(t, covSvcRecording(t, func(int) bool { return false }))
	row := covSvcRow(t, rows)
	if row["recorded"] != false || row["readable"] != false {
		t.Errorf("no services block means not recorded: %v", row)
	}
	if row["status"] != "not-recorded" {
		t.Errorf("services status %v, want BL-1005's word not-recorded (%v)", row["status"], row)
	}
	if row["first"] != nil || row["last"] != nil || row["lagSeconds"] != nil || row["gaps"] != float64(0) {
		t.Errorf("a type with no record has no first, last, lag or gaps: %v", row)
	}
	// Never an error, and the host it rides on is still recorded and fresh: the row is not "stale because of age".
	if host := rows[bbTypeHost]; host["recorded"] != true || host["status"] != "recording" {
		t.Errorf("host row: %v", host)
	}
}

func TestBBCovServicesGapIsOwnType(t *testing.T) {
	// Forty minutes in the middle with no services block (the group backed off or was switched off for a while); the host goes on.
	holeFrom, holeTo := 80, 160 // rounds 80 to 159: 08:40:00 to 09:19:30
	rows := covSvcCoverage(t, covSvcRecording(t, func(i int) bool { return i < holeFrom || i >= holeTo }))
	row := covSvcRow(t, rows)
	if row["recorded"] != true {
		t.Fatalf("services was recorded around the hole: %v", row)
	}
	if row["gaps"] != float64(1) {
		t.Errorf("services gaps %v, want 1 (the forty minutes with no services block)", row["gaps"])
	}
	if !covSvcTime(t, row, "first").Equal(covSvcStart) {
		t.Errorf("services first %v, want %v", row["first"], covSvcStart)
	}
	// The hole is a gap of services only: the host, and every other type, count none of it.
	for typ, r := range rows {
		if typ == bbTypeServices {
			continue
		}
		if r["gaps"] != float64(0) {
			t.Errorf("%s has %v gaps; the services hole must not count for it (%v)", typ, r["gaps"], r)
		}
	}
	if host := rows[bbTypeHost]; host["recorded"] != true || host["status"] != "recording" {
		t.Errorf("host row: %v", host)
	}
}
