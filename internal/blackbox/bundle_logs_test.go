package blackbox

// Backlog: BL-697.

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
)

func utf16File(text string) []byte {
	b := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(text)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// logRig points the three log finders at temporary files.
func logRig(t *testing.T, sql []sqlLogInstance, redis, mongo []string) {
	t.Helper()
	s, r, m, tz := sqlLogInstancesPlatform, redisLogPaths, mongoLogPaths, time.Local
	t.Cleanup(func() { sqlLogInstancesPlatform, redisLogPaths, mongoLogPaths, time.Local = s, r, m, tz })
	time.Local = time.UTC
	sqlLogInstancesPlatform = func() []sqlLogInstance { return sql }
	redisLogPaths = func() []string { return redis }
	mongoLogPaths = func() []string { return mongo }
}

func put(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The planted secrets: none may be in any byte of the bundle or of the list beside it.
var logSentinels = []string{"SELECT", "tblSecretPay", "hunter2pw", "CORP\\jsmith", "jsmith", "10.20.30.40", "fe80::dead", "customer-db", "secret-key", "D:\\Data\\hidden.mdf", "ACME"}

func TestBL697BundleLogTailsHoldNoLogText(t *testing.T) {
	cfg, now := bundleRig(t)
	dir := logTempDir(t)
	errlog := put(t, filepath.Join(dir, "ERRORLOG"), utf16File(strings.Join([]string{
		"2026-11-26 12:00:00.10 Server      Microsoft SQL Server 2022 on ACME",
		"\tContinued banner for customer-db",
		"2026-11-26 12:01:00.10 spid7s      SQL Server is starting at normal priority base (=7).",
		"2026-11-26 12:02:00.10 Logon       Error: 18456, Severity: 14, State: 8.",
		"2026-11-26 12:02:00.10 Logon       Login failed for user 'CORP\\jsmith'. Reason: password hunter2pw did not match. [CLIENT: 10.20.30.40]",
		"2026-11-26 12:03:00.10 spid53      SELECT * FROM tblSecretPay WHERE pw = 'hunter2pw'",
		`2026-11-26 12:04:00.10 spid9s      SQL Server has encountered 3 occurrence(s) of I/O requests taking longer than 15 seconds to complete on file [D:\Data\hidden.mdf] in database id 7.  The OS file handle is 0x1.`,
		"2026-11-26 12:05:00.10 spid9s      I/O is frozen on database customer-db. No user action is required.",
		"2026-11-26 12:06:00.10 spid9s      SQL Server is term", // still being written: no line end
	}, "\r\n")))
	redis := put(t, filepath.Join(dir, "redis.log"), []byte(strings.Join([]string{
		"1:M 26 Nov 2026 12:00:00.000 # Can't save in background: fork: secret-key",
		"1:M 26 Nov 2026 12:00:01.000 # Possible attack from 10.20.30.40 user jsmith AUTH hunter2pw",
		"[1234] 26 Nov 12:00:02.000 * Server started, secret-key",
		"free text SELECT tblSecretPay", "",
	}, "\n")))
	mongo := put(t, filepath.Join(dir, "mongod.log"), []byte(strings.Join([]string{
		`{"t":{"$date":"2026-11-26T12:00:00.000+00:00"},"s":"I","c":"COMMAND","id":51803,"msg":"Slow query","attr":{"ns":"customer-db.pay","command":{"find":"tblSecretPay"},"remote":"10.20.30.40:1"}}`,
		`{"t":{"$date":"2026-11-26T12:00:01.000+00:00"},"s":"E","c":"ACCESS","id":20249,"msg":"Authentication failed jsmith","attr":{"user":"jsmith"}}`,
		`{"t":{"$date":"2026-11-26T12:00:02.000+00:00"},"s":"I","c":"NETWORK","id":22943,"msg":"Connection accepted","attr":{"remote":"fe80::dead"}}`,
		`{"t":{"$date":"9999-12-31T23:59:59-09:00"},"s":"W","c":"X","id":1,"msg":"ACME"}`,
		`{"msg": broken hunter2pw`, "",
	}, "\n")))
	logRig(t, []sqlLogInstance{{Label: "MSSQLSERVER", LogPath: errlog}}, []string{redis}, []string{mongo})

	res, err := MakeBundle(cfg, now, BundleOptions{Since: time.Hour, Out: "tails"})
	if err != nil {
		t.Fatal(err)
	}
	files := readZip(t, res.Path)
	outer, _ := os.ReadFile(res.ManifestPath)
	files["outer"] = string(outer)
	for name, body := range files {
		for _, s := range append([]string{dir}, logSentinels...) {
			esc, _ := json.Marshal(s) // a backslash is doubled inside JSON
			if strings.Contains(body, s) || strings.Contains(body, strings.Trim(string(esc), `"`)) {
				t.Errorf("%s holds %q", name, s)
			}
		}
	}

	read := func(name string) (d bundleLogDoc) {
		if err := json.Unmarshal([]byte(files[name]), &d); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return d
	}
	sql := read("logs/sql-errorlog-MSSQLSERVER.json")
	var kinds []string
	for _, l := range sql.Lines {
		kinds = append(kinds, fmt.Sprintf("%s/%d", l.Kind, l.Number))
	}
	if got := strings.Join(kinds, " "); got != "startup/0 error/18456 slowio/0 message/3197" || sql.OtherLines != 4 || sql.Previous != BundleLogMissing {
		t.Errorf("sql lines %q, other %d, previous %q", got, sql.OtherLines, sql.Previous)
	}
	if e := sql.Lines[1]; e.Severity == nil || *e.Severity != 14 || *e.State != 8 || !e.T.Equal(time.Date(2026, 11, 26, 12, 2, 0, 0, time.UTC)) {
		t.Errorf("error line %+v", e)
	}
	if e := sql.Lines[2]; e.Count != 3 || e.Seconds != 15 || e.Database != 7 {
		t.Errorf("slow I/O line %+v", e)
	}
	rd := read("logs/redis-log-1.json")
	if len(rd.Lines) != 2 || rd.OtherLines != 2 || rd.OtherWarnings != 1 || rd.Lines[0].Kind != "save-failed" || rd.Lines[0].Level != "warning" || rd.Lines[0].YearInferred {
		t.Errorf("redis %+v", rd)
	}
	if l := rd.Lines[1]; l.Kind != "restart" || (l.T != nil && !l.YearInferred) {
		t.Errorf("a line without a year must say its year was worked out: %+v", l)
	}
	md := read("logs/mongo-log-1.json")
	if len(md.Lines) != 3 || md.OtherLines != 2 || md.Lines[0].Kind != "slow-operation" || md.Lines[1].Kind != "message" || md.Lines[1].Level != "error" || md.Lines[1].Number != 20249 || md.Lines[2].T != nil {
		t.Errorf("mongo %+v", md)
	}
	// The three files are in the list with their hash (the hashes themselves: TestBundleHoldsTheWindowAndEveryHashIsRight).
	var man BundleManifest
	_ = json.Unmarshal(outer, &man)
	listed := 0
	for _, f := range man.Files {
		if strings.HasPrefix(f.Name, "logs/") && len(f.SHA256) == 64 && f.Bytes == int64(len(files[f.Name])) {
			listed++
		}
	}
	if listed != 3 || len(man.Logs) != 3 {
		t.Errorf("%d log files listed, logs %+v", listed, man.Logs)
	}
}

func TestBL697BundleSaysWhyALogWasNotRead(t *testing.T) {
	cfg, now := bundleRig(t)
	dir := logTempDir(t)
	target := put(t, filepath.Join(dir, "real.log"), []byte("x\n"))
	link := filepath.Join(dir, "link.log")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no links here")
	}
	logRig(t, []sqlLogInstance{{Label: "GONE", LogPath: filepath.Join(dir, "ERRORLOG")}}, []string{link, `\\server\share\redis.log`}, nil)
	reasons := func(cfg Config, out string) string {
		res, err := MakeBundle(cfg, now, BundleOptions{Since: time.Hour, Out: out})
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, l := range res.Logs {
			if l.File != "" {
				t.Errorf("a file for a log that was not read: %+v", l)
			}
			s = append(s, l.Kind+":"+l.Reason)
		}
		return strings.Join(s, " ")
	}
	if got := reasons(cfg, "a"); got != "sql-errorlog:file-missing redis-log:not-a-plain-local-file redis-log:not-a-plain-local-file mongo-log:not-found-on-this-server" {
		t.Errorf("got %s", got)
	}
	off := false
	cfg.Collectors = map[string]CollectorSetting{"redis.log": {On: &off}, "sql.errlog": {On: &off}}
	if got := reasons(cfg, "b"); got != "sql-errorlog:turned-off-in-settings redis-log:turned-off-in-settings mongo-log:not-found-on-this-server" {
		t.Errorf("got %s", got)
	}
	for err, want := range map[error]string{fs.ErrPermission: BundleLogNoPermission, syscall.Errno(32): BundleLogLocked, errors.New("C:\\secret"): BundleLogUnreadable} {
		if got := bundleLogOpenErr(&fs.PathError{Op: "open", Path: "x", Err: err}); got != want {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
}

func TestBL697BundleLogTailIsBoundedAndFollowsACycle(t *testing.T) {
	dir := logTempDir(t)
	path := filepath.Join(dir, "ERRORLOG")
	now := time.Date(2026, 11, 26, 12, 30, 0, 0, time.UTC)
	var b strings.Builder
	for i := 0; b.Len() < 700<<10; i++ {
		fmt.Fprintf(&b, "2026-11-26 11:%02d:%02d.00 spid5       Error: %d, Severity: 16, State: 1.\r\n", i/60%60, i%60, 50000+i)
	}
	for _, enc := range []struct {
		name string
		data []byte
	}{{"utf-8", []byte(b.String())}, {"utf-16", utf16File(b.String())}} {
		t.Run(enc.name, func(t *testing.T) {
			put(t, path, enc.data)
			_ = os.Remove(path + ".1")
			in := sqlLogInstance{Label: "X", LogPath: path}
			d, reason := readSQLTail(in, time.UTC, now)
			if reason != "" || d.BytesRead > bundleLogBytes+2 || len(d.Lines) != bundleLogLines || !d.Truncated || d.Previous != "" {
				t.Fatalf("%s: read %d, lines %d, truncated %v, previous %q", reason, d.BytesRead, len(d.Lines), d.Truncated, d.Previous)
			}
			// SQL Server starts a new log: the end of the one before it is read with what is left of the budget.
			if err := os.Rename(path, path+".1"); err != nil {
				t.Fatal(err)
			}
			put(t, path, utf16File("2026-11-26 12:20:00.00 spid5       SQL Server is starting now\r\n"))
			d, reason = readSQLTail(in, time.UTC, now)
			if last := d.Lines[len(d.Lines)-1]; reason != "" || d.Previous != "read" || last.Kind != SQLLogKindStartup || d.Lines[0].Kind != SQLLogKindError || d.BytesRead > bundleLogBytes+4 {
				t.Fatalf("%s: previous %q, last %+v, read %d", reason, d.Previous, last, d.BytesRead)
			}
			// In the middle of the cycle the live name does not exist for a moment.
			_ = os.Remove(path)
			if d, reason = readSQLTail(in, time.UTC, now); reason != "" || len(d.Lines) == 0 {
				t.Fatalf("only the log before it is there: %s, %d lines", reason, len(d.Lines))
			}
		})
	}
}

func TestBL697BundleStopsAndLeavesNothing(t *testing.T) {
	cfg, now := bundleRig(t)
	stop := make(chan struct{})
	close(stop)
	_, err := MakeBundle(cfg, now, BundleOptions{Since: time.Hour, Out: "x", Stop: stop})
	var se *SnapshotError
	if !errors.As(err, &se) || se.Reason != SnapStopped {
		t.Fatalf("%v", err)
	}
	if ents, _ := os.ReadDir(filepath.Join(cfg.Folder, SnapshotsDir)); len(ents) != 0 {
		t.Fatalf("left behind: %v", ents)
	}
}
