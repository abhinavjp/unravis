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

// BL-630: the crash report is an optional LOCAL diagnostic. One that fails bbsql.ValidCrashReport (a clock that stepped
// back, a damaged or oversized record) is dropped from the answer, never printed, and never a reason to blank the SQL
// status - the local reader and the sidecar reader both keep the rest of the record.
func TestSQLCrashInvalidReportIsDroppedAndTheStatusSurvives(t *testing.T) {
	folder := sqlTestFolder(t)
	now := time.Now().UTC()
	path := filepath.Join(SQLDataDir(folder), "status.json")
	for name, report := range map[string]string{
		"a time in the reader's future": `{"count":2,"newestUTC":"` + now.Add(time.Hour).Format(time.RFC3339) + `"}`,
		"no crash at all":               `{"count":0,"newestUTC":"2026-12-01T12:00:00Z"}`,
		"more crashes than are kept":    `{"count":99,"newestUTC":"2026-12-01T12:00:00Z"}`,
		"a non-UTC offset":              `{"count":1,"newestUTC":"2026-12-01T12:00:00+01:00"}`,
		"the zero time":                 `{"count":1,"newestUTC":"0001-01-01T00:00:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			body := `{"enabled":true,"state":"on","failures":0,"crashReport":` + report + `}`
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			st := readSQLStatus(folder, now)
			if st.State != "on" || !st.Enabled {
				t.Fatalf("the invalid report blanked the SQL status: %+v", st)
			}
			if st.CrashReport != nil {
				t.Fatalf("the invalid report was kept: %+v", st.CrashReport)
			}
			// The same record through the sidecar the recorder writes for the unelevated local reader.
			m := validSidecar(now)
			m["state"] = "on"
			m["crashReport"] = json.RawMessage(report)
			writeSidecar(t, folder, m)
			p, ok := ReadSQLPublic(folder, now)
			if !ok || p.State != "on" || p.CrashReport != nil {
				t.Fatalf("the sidecar reader: %+v %v", p, ok)
			}
		})
	}
	// A valid report still comes through both readers.
	if err := os.WriteFile(path, []byte(sqlCrashFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := readSQLStatus(folder, now); st.CrashReport == nil || st.CrashReport.Count != 2 {
		t.Fatalf("a valid report was dropped: %+v", st.CrashReport)
	}
}
