package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func dbLogRound(t *testing.T, g Group) *DBLogGroup {
	t.Helper()
	v, err := g.Collect(time.Time{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*DBLogGroup)
}

func appendLines(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // a temporary file of this test
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}

// BL-796: new Redis log lines are counted by kind, and nothing of a line is kept.
func TestBL796RedisLogIsCountedWithoutText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "redis.log")
	appendLines(t, path, "1:M 23 Dec 2026 10:00:00.000 # old OOM command not allowed")
	g, err := newDBLogGroup("redisLog", []string{path}, countRedisLine)
	if err != nil {
		t.Fatal(err)
	}
	appendLines(t, path,
		"1:M 23 Dec 2026 10:00:01.000 * Server initialized",
		"1:M 23 Dec 2026 10:00:02.000 # Can't save in background: fork: secret-key",
		"1:M 23 Dec 2026 10:00:03.000 * Asynchronous AOF fsync is taking too long")
	got := dbLogRound(t, g)
	if got.Lines != 3 || got.Warnings != 1 || got.SaveFailed != 1 || got.SlowDisk != 1 || got.Restarts != 1 || got.OutOfMem != 0 {
		t.Fatalf("%+v", got)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "secret-key") {
		t.Fatal("log text left the reader")
	}
	if again := dbLogRound(t, g); again.Lines != 0 {
		t.Fatalf("read twice: %+v", again)
	}
}

// BL-797: MongoDB JSON log lines are counted by severity and kind.
func TestBL797MongoLogIsCountedWithoutText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mongod.log")
	appendLines(t, path, "")
	g, err := newDBLogGroup("mongoLog", []string{path}, countMongoLine)
	if err != nil {
		t.Fatal(err)
	}
	appendLines(t, path,
		`{"s":"E","c":"STORAGE","msg":"x","attr":{"user":"secret"}}`,
		`{"s":"I","c":"COMMAND","msg":"Slow query"}`,
		`{"s":"I","c":"ELECTION","msg":"Starting an election"}`,
		`not json`)
	got := dbLogRound(t, g)
	if got.Lines != 3 || got.Errors != 1 || got.SlowOps != 1 || got.Elections != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestBL796RedisWindowsLineMarksAreRead(t *testing.T) {
	out := &DBLogGroup{}
	countRedisLine(out, []byte("[1234] 23 Dec 10:00:00.123 # something failed"))
	countRedisLine(out, []byte("[1234] 23 Dec 10:00:00.123 * fine"))
	if out.Warnings != 1 || out.Lines != 2 {
		t.Fatalf("%+v", out)
	}
}

func TestBL797MongoLogPathIsReadFromTheSettings(t *testing.T) {
	cfg := "storage:\n  dbPath: C:\\data\nsystemLog:\r\n  destination: file\r\n  path: \"C:\\log\\mongod.log\"\nnet:\n  path: no\n"
	if got := mongoLogPath([]byte(cfg)); got != `C:\log\mongod.log` {
		t.Fatalf("path = %q", got)
	}
	if got := mongoLogPath([]byte("systemLog:\n  destination: syslog\n  path: x\n")); got != "" {
		t.Fatalf("path = %q", got)
	}
}

func TestDBLogWithoutALogIsNotApplicable(t *testing.T) {
	if _, err := newDBLogGroup("redisLog", []string{filepath.Join(t.TempDir(), "none.log")}, countRedisLine); err != errNotApplicable {
		t.Fatalf("err = %v", err)
	}
}
