package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sqlCrashFixture = `{"enabled":true,"state":"on","failures":0,"crashReport":{"count":2,"newestUTC":"2026-12-01T12:00:00Z"}}`

func TestSQLCrashLocalReaderAndStoppedPreserveReport(t *testing.T) {
	folder := sqlTestFolder(t)
	now := time.Now().UTC()
	path := filepath.Join(SQLDataDir(folder), "status.json")
	if err := os.WriteFile(path, []byte(sqlCrashFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	st := readSQLStatus(folder, now)
	if st.State != "on" {
		t.Fatalf("valid crash report blanked local SQL status: %+v", st)
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"enabled":true,"state":"on","failures":0}` {
		t.Fatalf("HTTP SQL shape changed: %s", b)
	}
	if err := PublishSQLStopped(folder); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"crashReport"`) {
		t.Fatalf("clean stop erased crash report: %s", b)
	}
}
