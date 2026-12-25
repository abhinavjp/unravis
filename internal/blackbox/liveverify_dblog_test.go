package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestContainerDBLogRecording feeds the log of a real Redis or MongoDB container to the recorder's log group and reports
// the counts (container evidence only, never the Windows service). Skipped unless UNRAVIS_VERIFY_DBLOG names a log copy;
// tools/blackbox/container-verify/dblogs.sh sets it.
func TestContainerDBLogRecording(t *testing.T) {
	src, kind := os.Getenv("UNRAVIS_VERIFY_DBLOG"), os.Getenv("UNRAVIS_VERIFY_DBLOG_KIND")
	if src == "" {
		t.Skip("driven by tools/blackbox/container-verify/dblogs.sh only")
	}
	data, err := os.ReadFile(src) //nolint:gosec // G304: the container harness names the file
	if err != nil {
		t.Fatal(err)
	}
	count := countRedisLine
	if kind == MongoLogName {
		count = countMongoLine
	}
	// The group starts at the end of the file it finds, so it opens an empty copy and the server's lines arrive after.
	path := filepath.Join(t.TempDir(), "server.log")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g, err := newDBLogGroup(kind, []string{path}, count)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // G703: the container harness names the file
		t.Fatal(err)
	}
	got, err := g.Collect(time.Now(), 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("dblog %s: %s", kind, out)
	if got.(*DBLogGroup).Lines == 0 || got.(*DBLogGroup).Behind {
		t.Fatalf("no whole read of the log: %s", out)
	}
}

// TestContainerSQLLogRecording feeds the ERRORLOG of a real SQL Server container to the recorder's sqlLog group (container
// evidence only). The file is SQL Server's own, so its encoding and line layout are the real ones; its times are UTC.
func TestContainerSQLLogRecording(t *testing.T) {
	src := os.Getenv("UNRAVIS_VERIFY_SQLLOG")
	if src == "" {
		t.Skip("driven by tools/blackbox/container-verify/dblogs.sh only")
	}
	data, err := os.ReadFile(src) //nolint:gosec // G304: the container harness names the file
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ERRORLOG")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := sqlLogInstancesPlatform
	sqlLogInstancesPlatform = func() []sqlLogInstance {
		return []sqlLogInstance{{Label: "MSSQLSERVER", LogPath: path}}
	}
	t.Cleanup(func() { sqlLogInstancesPlatform = old })
	g := &sqlLogGroup{errlog: true, discover: sqlLogInstancesPlatform, loc: time.UTC, decodeHealth: decodeSystemHealth}
	now := time.Now()
	if _, err := g.Collect(now, 0); err != nil && err != errQuiet {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // G703: the container harness names the file
		t.Fatal(err)
	}
	got, err := g.Collect(now.Add(2*sqlLogPollEvery), 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sqllog: %s", out)
}
