package server

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/hosts"
	"api-audit-explorer/internal/importer/all"
	"api-audit-explorer/internal/ledger"
)

// realServerLog returns a private copy of the owner's pulled Redis log, or skips when this machine has none.
// UNRAVIS_REAL_SERVER_LOG overrides the default pulled-files path. The original is only read, never changed.
func realServerLog(t *testing.T) string {
	t.Helper()
	src := os.Getenv("UNRAVIS_REAL_SERVER_LOG")
	if src == "" {
		local := os.Getenv("LOCALAPPDATA")
		if local == "" {
			t.Skip("no LOCALAPPDATA: the real server_log.txt is not on this machine")
		}
		src = filepath.Join(local, "APIAuditExplorer", "pulled", "srv-c0046371481a2b971b259d2e", "job-48346f62f7ec99a7", "server_log.txt")
	}
	data, err := os.ReadFile(src) //nolint:gosec // a test reads the owner's own pulled file, read-only
	if err != nil {
		t.Skipf("real server_log.txt not available: %v", err)
	}
	dst := filepath.Join(t.TempDir(), "server_log.txt")
	if err := os.WriteFile(dst, data, 0o600); err != nil { //nolint:gosec // dst is inside t.TempDir()
		t.Fatal(err)
	}
	return dst
}

// TestRealRedisServerLogZoneFlow walks the owner's report on the real file: the Check step says the file names no computer AND
// needs a zone and a year; with the computer saved at Europe/London the same file reads and the time range is sane.
func TestRealRedisServerLogZoneFlow(t *testing.T) {
	path := realServerLog(t)
	body, err := os.ReadFile(path) //nolint:gosec // path is the private copy made above
	if err != nil {
		t.Fatal(err)
	}
	content := string(body)

	led, err := ledger.Open("")
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.New(sqlite.Options{Root: t.TempDir(), Protector: storetest.RandomProtector(), MinFreeBytes: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	e := &caseEnv{t: t, store: store, ledger: led}
	var saved *hosts.Map
	e.h = New(&fakeRepository{}, testAssets(), testToken, false,
		WithCases(store, mustHosts(t, `{"version":1,"hosts":[{"label":"sandbox"}]}`), all.Registry()), WithLedger(led),
		WithHostsSaver(func(m *hosts.Map) error { saved = m; return nil }))
	id := e.newCase("Real redis log")

	// 1. Check step: no computer named, so the card must ask for the zone and the year too.
	_, done := startedCheck(t, e, id, e.upload(checkPath(id), nil, &upload{"server_log.txt", content}))
	v := onlyVerdict(t, done)
	if v.Importer != "redis-log" || v.Verdict != verdictNoComputer || !v.NeedsZone || !v.NeedsYear {
		t.Fatalf("check verdict = %+v, want redis-log, no-computer, needsZone, needsYear", v)
	}

	// 2. The computer is saved with its zone (the same PUT the card sends).
	res := e.json(http.MethodPut, "/api/hosts", hostsBodyFor([]string{`{"label":"sandbox"}`}, "BG-SRV-UK-01", "Europe/London"))
	if res.Code != http.StatusOK || saved == nil {
		t.Fatalf("save computer = %d %s", res.Code, res.Body)
	}

	// 3. Without the year the file is still refused for the year, not the zone.
	base := "/api/cases/" + id + "/imports?preview=1&importer=redis-log&host=BG-SRV-UK-01"
	res = e.upload(base, nil, &upload{"server_log.txt", content})
	if res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("no year = %d %s", res.Code, res.Body)
	}

	// 4. With the year the whole file reads.
	res = e.upload(base+"&s.year=2026", nil, &upload{"server_log.txt", content})
	if res.Code != http.StatusOK {
		t.Fatalf("with year = %d %.300s", res.Code, res.Body)
	}
	var ans importAnswer
	decodeBody(t, res, &ans)
	if ans.Report == nil || ans.Report.Emitted == 0 || ans.Report.First == nil || ans.Report.Last == nil {
		t.Fatalf("report = %+v", ans.Report)
	}
	t.Logf("REAL FILE: rows=%d emitted=%d rejected=%d first=%s last=%s rules=%v observedHosts=%v",
		ans.Report.Rows, ans.Report.Emitted, ans.Report.Rejected, ans.Report.First.Format("2006-01-02T15:04:05.000Z"), ans.Report.Last.Format("2006-01-02T15:04:05.000Z"), ans.Report.FieldRules, ans.Report.ObservedHosts)
	if ans.Report.Rejected*100 > ans.Report.Rows {
		t.Errorf("rejected %d of %d rows", ans.Report.Rejected, ans.Report.Rows)
	}
	if ans.Report.First.Year() != 2026 || ans.Report.Last.Year() != 2026 || !ans.Report.Last.After(*ans.Report.First) {
		t.Errorf("time range %s .. %s", ans.Report.First, ans.Report.Last)
	}
}
