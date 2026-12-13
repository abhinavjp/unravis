package bbsource

import (
	"encoding/json"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/sqlserver"
)

// C10: a recorder sample with allowlisted ERRORLOG messages (kind "message", number only) is read back as events with the
// error number and a fixed level, never with a made-up SQL severity; an unlisted number is damage, not an event.
func TestAllowlistedSQLMessagesAreReadBack(t *testing.T) {
	at := time.Date(2001, 9, 9, 1, 47, 10, 0, time.UTC)
	msg := func(n uint32) blackbox.SQLLogEvent {
		return blackbox.SQLLogEvent{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindMessage, Number: n, Count: 2, T: at}
	}
	s := blackbox.Sample{V: blackbox.FormatVersion, Run: "r", Seq: 1, T: at,
		SQLLog: &blackbox.SQLLogGroup{Errors: []blackbox.SQLLogEvent{msg(3197), msg(17883), msg(17890), msg(4242),
			{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindError, Number: 9002, Severity: 17, State: 2, Count: 1, T: at}}}}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	evs, _, err := parse(t, string(raw)+"\n", importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}})
	if err != nil {
		t.Fatal(err)
	}
	type got struct{ kind, sev, sqlSev string }
	byNum := map[string]got{}
	for _, e := range evs {
		if n := e.Attrs["error_number"]; n != "" {
			byNum[n] = got{e.Kind, e.Severity, e.Attrs["sql_severity"]}
			if *e.Value != float64(map[bool]int{true: 1, false: 2}[n == "9002"]) {
				t.Errorf("%s count %v", n, *e.Value)
			}
		}
	}
	want := map[string]got{
		"3197":  {sqlserver.KindError, "info", ""},
		"17883": {sqlserver.KindNonYielding, "error", ""},
		"17890": {sqlserver.KindError, "warning", ""},
		"9002":  {sqlserver.KindError, "error", "17"},
	}
	if len(byNum) != len(want) {
		t.Fatalf("events by number = %v, want %v (4242 is not on the list)", byNum, want)
	}
	for n, w := range want {
		if byNum[n] != w {
			t.Errorf("%s = %+v, want %+v", n, byNum[n], w)
		}
	}
}
