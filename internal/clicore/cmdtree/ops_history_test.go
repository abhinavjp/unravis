package cmdtree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1211 H8 fixtures: the ops reader answers history.v1 for the one local recording, inside the ops boundaries (7 day window, caps, no path).

func TestOpsHistorySaysPartialAndWhy(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)

	// The recorder began at 10:00: the hour before it is never_recorded, not healthy and not zero.
	r := e.bbRun("history", "2026-12-01T09:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--limit", "5")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	d := bbData(t, r)
	if d["complete"] != false || d["host"] != "HOST1" {
		t.Fatalf("a window with an hour before the recording must say complete false: %v", d)
	}
	h := d["history"].(map[string]any)
	if h["contract"] != "history.v1" {
		t.Errorf("contract %v", h["contract"])
	}
	srv := h["servers"].([]any)[0].(map[string]any)
	if srv["id"] != nil && srv["id"] != "" {
		t.Errorf("the server id must stay hidden: %v", srv["id"])
	}
	var seen []string
	for _, c := range srv["coverage"].([]any) {
		for _, sp := range c.(map[string]any)["spans"].([]any) {
			seen = append(seen, sp.(map[string]any)["status"].(string))
		}
	}
	if len(seen) < 2 || seen[0] != "never_recorded" || seen[1] != "data" {
		t.Errorf("spans %v", seen)
	}
	rows := h["timeline"].([]any)
	if len(rows) != 5 {
		t.Fatalf("%d rows, want the 5 asked for", len(rows))
	}
	next := h["page"].(map[string]any)["nextCursor"].(string)
	if next == "" {
		t.Fatal("a page that stopped at the limit must give the next cursor")
	}
	// The next page: timeline rows only, after the last row of the first page.
	r2 := e.bbRun("history", "2026-12-01T09:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--limit", "5", "--cursor", next)
	if r2.code != 0 {
		t.Fatalf("%+v", r2)
	}
	h2 := bbData(t, r2)["history"].(map[string]any)
	rows2 := h2["timeline"].([]any)
	if len(rows2) == 0 || rows2[0].(map[string]any)["t"] == rows[len(rows)-1].(map[string]any)["t"] {
		t.Errorf("the second page must continue after the first: %v", rows2)
	}
}

func TestOpsHistoryWholeWindowIsComplete(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.bbRun("history", "2026-12-01T10:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--limit", "3"))
	if d["complete"] != true {
		t.Errorf("a window the recording covers is complete: %v", d["complete"])
	}
}

func TestOpsHistoryStaysInsideTheReaderBoundaries(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	for name, args := range map[string][]string{
		"more than 7 days": {"history", "--from", "2026-11-23T12:59:59Z", "--to", "2026-12-01T13:00:00Z"},
		"8 days":           {"history", "--from", "2026-11-23T13:00:00Z", "--to", "2026-12-01T13:00:00Z"},
		"future end":       {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T20:00:00Z"},
		"bad collector":    {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T11:00:00Z", "--collector", "nope"},
		"limit too big":    {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T11:00:00Z", "--limit", "5001"},
		"oversize cursor":  {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T11:00:00Z", "--cursor", strings.Repeat("a", 5000)},
	} {
		r := run(t, nil, append(args, "--json")...)
		if r.code == 0 {
			t.Errorf("%s: accepted: %s", name, r.out)
		}
	}
}

func TestOpsHistoryNeverPrintsAHostPath(t *testing.T) {
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 20, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		now = opsFixT0.Add(time.Duration(i) * 20 * time.Second)
		cpu := 1.0
		smp := blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, CPU: &cpu,
			Paths: &blackbox.PathsGroup{Paths: []blackbox.PathFact{{Path: `C:\Users\secret\app\web.config`, Exists: true}, {Path: `\\fileserver\share\private\x.log`}}},
			Logs:  []blackbox.LogEntry{{Path: `D:\inetpub\logs\site\u_ex.log`, Size: 5, MTime: now}}}
		if err := st.Append(smp, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	e := newOpsEnv(t)
	e.useRecording(dir)
	r := e.bbRun("history", "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z", "--collector", "paths", "--collector", "logs")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, bad := range []string{"secret", "fileserver", "private", "inetpub", `D:\\`} {
		if strings.Contains(r.out, bad) {
			t.Errorf("BL-1211 fixture: ops history printed %q: %.400s", bad, r.out)
		}
	}
	if !strings.Contains(r.out, `"timeline"`) {
		t.Errorf("the rows must be there: %.300s", r.out)
	}
}

// BL-1211 P4: a window longer than 24 hours (36 hours, 7 days) is read page by page with the cursor; every row lies in [from, to).
func TestOpsHistoryLongWindowPagesAndStaysInWindow(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	for name, w := range map[string][2]string{
		"36 hours": {"2026-11-30T01:00:00Z", "2026-12-01T13:00:00Z"},
		"7 days":   {"2026-11-24T13:00:00Z", "2026-12-01T13:00:00Z"},
	} {
		from, to := w[0], w[1]
		cursor, rows := "", 0
		var last string
		for page := 0; page < 100; page++ {
			args := []string{"--collector", "cpu", "--limit", "50"}
			if cursor != "" {
				args = append(args, "--cursor", cursor)
			}
			r := e.bbRun("history", from, to, args...)
			if r.code != 0 {
				t.Fatalf("%s page %d: %+v", name, page, r)
			}
			d := bbData(t, r)
			if page == 0 && d["complete"] != false {
				t.Errorf("%s: the days before the recording must say complete false", name)
			}
			h := d["history"].(map[string]any)
			for _, row := range h["timeline"].([]any) {
				ts := row.(map[string]any)["t"].(string)
				if ts < from || ts >= to {
					t.Fatalf("%s: row %s outside [%s, %s)", name, ts, from, to)
				}
				if ts <= last {
					t.Fatalf("%s: rows not increasing: %s after %s", name, ts, last)
				}
				last = ts
				rows++
			}
			cursor, _ = h["page"].(map[string]any)["nextCursor"].(string)
			if cursor == "" {
				break
			}
		}
		if cursor != "" || rows == 0 {
			t.Errorf("%s: paging did not finish (%d rows, cursor %q)", name, rows, cursor)
		}
	}
}

// BL-1211: an hour the housekeeping removed reads expired through the reader's door too, not as never recorded and not as a failure.
func TestOpsHistorySaysARemovedHourIsExpired(t *testing.T) {
	fx := opsRecord3h(t)
	path := filepath.Join(fx.dir, blackbox.ManifestName)
	b, err := os.ReadFile(path) //nolint:gosec // a test folder
	if err != nil {
		t.Fatal(err)
	}
	var m blackbox.Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	// 10:00 to 11:00 is removed as retention does it: the file is gone and the ledger says so.
	gone := m.Files[0]
	m.Files = m.Files[1:]
	m.FirstSample = &m.Files[0].First
	m.Removed = []blackbox.RemovedSpan{{From: gone.Hour, To: gone.Hour.Add(time.Hour)}}
	m.RemovedSince = m.Created
	if err := os.Remove(filepath.Join(fx.dir, gone.Name)); err != nil {
		t.Fatal(err)
	}
	if b, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.bbRun("history", "2026-12-01T10:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--limit", "3"))
	if d["complete"] != false {
		t.Errorf("a window with a removed hour is not complete: %v", d["complete"])
	}
	srv := d["history"].(map[string]any)["servers"].([]any)[0].(map[string]any)
	spans := srv["coverage"].([]any)[0].(map[string]any)["spans"].([]any)
	first := spans[0].(map[string]any)
	if first["status"] != "expired" || first["from"] != "2026-12-01T10:00:00Z" || first["to"] != "2026-12-01T11:00:00Z" {
		t.Errorf("spans %v", spans)
	}
}
