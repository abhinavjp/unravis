package blackbox

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// BL-630 / BL-812: readSQLStatus now knows slowReads and lastSlowAt. The runner writes both into status.json as soon as a
// statement times out, and before this change they were unknown to a DisallowUnknownFields parser, so the whole SQL status
// was blanked to "off" - the recorder's own file made the recorder report SQL as off. These tests pin the new behaviour
// (the keys are parsed and the record survives) and the strictness that did not change (a value that is not a number still
// blanks the record). Review round 3: any other unknown key is now ignored and never published (finding 1b).
//
// BL-630 (adversarial review, SHOULD): a value that is OUT OF RANGE is now dropped like the other optional fields instead
// of blanking the record. A clock that stepped back after a statement timeout leaves lastSlowAt ahead of the reader, and
// that must not turn the recorder's own SQL section to "off".
func TestReadSQLStatusParsesSlowReadKeysAndDropsOutOfRange(t *testing.T) {
	now := time.Now().UTC()
	slow := now.Add(-time.Minute).Format(time.RFC3339)
	const on = `{"enabled":true,"state":"on","failures":0`

	for _, tc := range []struct {
		name, body, wantState string
	}{
		{"both keys", on + `,"slowReads":3,"lastSlowAt":"` + slow + `"}`, "on"},
		{"the count alone", on + `,"slowReads":1}`, "on"},
		{"the time alone", on + `,"lastSlowAt":"` + slow + `"}`, "on"},
		{"no keys at all", on + `}`, "on"},
		{"a negative count", on + `,"slowReads":-1}`, "on"},
		{"a time in the future", on + `,"lastSlowAt":"` + now.Add(10*time.Minute).Format(time.RFC3339) + `"}`, "on"},
		{"the zero time", on + `,"lastSlowAt":"0001-01-01T00:00:00Z"}`, "on"},
		{"a count that is not a number", on + `,"slowReads":"3"}`, "off"},
		// BL-630 review round 3 (finding 1b): a key this reader does not know is ignored, never published, and never
		// blanks the record - a newer runner adding one must not make this build report the SQL service as unknown.
		{"any other unknown key", on + `,"slowReads":1,"server":"db"}`, "on"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := sqlTestFolder(t)
			putRunStatus(t, folder, tc.body)
			st := readSQLStatus(folder, now)
			if st.State != tc.wantState {
				t.Fatalf("state = %q, want %q (body %s)", st.State, tc.wantState, tc.body)
			}
			if tc.wantState == "on" && (!st.Enabled || st.Failures != 0 || st.LastOK != nil) {
				t.Fatalf("an out-of-range slow field cost the record its own fields: %+v (body %s)", st, tc.body)
			}
			// Nothing of the dropped field reaches the answer: the published record has never carried it.
			b, err := json.Marshal(st)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(b), "slow") || strings.Contains(string(b), "db") {
				t.Fatalf("the slow-read keys leaked into the published SQL status: %s", b)
			}
		})
	}

	// The record that carries the keys is otherwise the same one the HTTP reader publishes: the fixed four fields only.
	folder := sqlTestFolder(t)
	putRunStatus(t, folder, on+`,"slowReads":3,"lastSlowAt":"`+slow+`"}`)
	st := readSQLStatus(folder, now)
	if !st.Enabled || st.Failures != 0 || st.LastOK != nil {
		t.Fatalf("the parsed record = %+v", st)
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "slow") {
		t.Fatalf("the slow-read keys leaked into the published SQL status: %s", b)
	}
}

// BL-630 review round 3 (finding 1b, compatibility): a newer SQL service adds keys to sql/status.json (develop added
// slowReads and lastSlowAt, BL-630 adds crashReport), and every reader that decoded it with DisallowUnknownFields read the
// whole SQL status as off, which the CLI reports as an unknown SQL service. This build's reader ignores a key it does not
// know: the record keeps its own fields, the crash report it does know survives, and nothing of the unknown key - nor
// of the crash report - reaches the published /status shape.
func TestReadSQLStatusIgnoresAKeyANewerRunnerAdds(t *testing.T) {
	now := time.Now().UTC()
	folder := sqlTestFolder(t)
	lastOK := now.Add(-time.Minute).Format(time.RFC3339)
	putRunStatus(t, folder, `{"enabled":true,"state":"on","failures":0,"lastOK":"`+lastOK+`","crashReport":{"count":2,"newestUTC":"2026-12-01T12:00:00Z"},"futureKey":{"instance":"MSSQL$SECRET","n":1},"futureWord":"Login failed for user sa"}`)
	st := readSQLStatus(folder, now)
	if st.State != "on" || !st.Enabled || st.LastOK == nil {
		t.Fatalf("an unknown key blanked the SQL status: %+v", st)
	}
	if st.CrashReport == nil || st.CrashReport.Count != 2 {
		t.Fatalf("the crash report next to an unknown key was lost: %+v", st.CrashReport)
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	for _, bit := range []string{"future", "SECRET", "Login failed", "crash"} {
		if strings.Contains(string(b), bit) {
			t.Fatalf("the published SQL status carries %q: %s", bit, b)
		}
	}
	// The same file through the door the CLI uses when there is no sidecar.
	if viaFacts, _ := ReadSQLStatusFacts(folder, now); viaFacts.State != "on" || viaFacts.CrashReport == nil {
		t.Fatalf("ReadSQLStatusFacts: %+v", viaFacts)
	}
}
