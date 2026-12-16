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
// (the keys are parsed and the record survives) and the strictness that did not change (an out-of-range value, or any
// other unknown key, still blanks the record).
func TestReadSQLStatusParsesSlowReadKeysAndStillBlanksOutOfRange(t *testing.T) {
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
		{"a negative count", on + `,"slowReads":-1}`, "off"},
		{"a time in the future", on + `,"lastSlowAt":"` + now.Add(10*time.Minute).Format(time.RFC3339) + `"}`, "off"},
		{"the zero time", on + `,"lastSlowAt":"0001-01-01T00:00:00Z"}`, "off"},
		{"a count that is not a number", on + `,"slowReads":"3"}`, "off"},
		{"any other unknown key", on + `,"slowReads":1,"server":"db"}`, "off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := sqlTestFolder(t)
			putRunStatus(t, folder, tc.body)
			if st := readSQLStatus(folder, now); st.State != tc.wantState {
				t.Fatalf("state = %q, want %q (body %s)", st.State, tc.wantState, tc.body)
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
