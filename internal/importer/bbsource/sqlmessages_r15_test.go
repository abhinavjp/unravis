package bbsource

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/importer"
)

// R-15: every ERRORLOG message the recorder writes as kind "message" (backups, I/O freeze, autogrow and the rest) is read
// back as an event, never as a damaged line, so a recording from a SQL host that runs backups is not reported as damaged.
func TestR15_EveryRecorderMessageKindIsReadNotDamage(t *testing.T) {
	at := time.Date(2001, 9, 9, 1, 47, 10, 0, time.UTC)
	nums := blackbox.SQLLogMessageNumbers()
	if len(nums) == 0 {
		t.Fatal("the recorder lists no message numbers")
	}
	var errs []blackbox.SQLLogEvent
	for _, n := range nums {
		if _, ok := sqlLogMessageLevel[n]; !ok {
			t.Errorf("message %d is written by the recorder but not known to the importer (it would be damage)", n)
		}
		errs = append(errs, blackbox.SQLLogEvent{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindMessage, Number: n, Count: 1, T: at})
	}
	s := blackbox.Sample{V: blackbox.FormatVersion, Run: "r", Seq: 1, T: at, SQLLog: &blackbox.SQLLogGroup{Errors: errs}}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	evs, rep, err := parse(t, string(raw)+"\n", importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if contains(rep.KnownGaps, GapGroupDamaged) {
		t.Fatalf("allowlisted messages marked a damaged line: %v", rep.KnownGaps)
	}
	got := map[string]bool{}
	for _, e := range evs {
		got[e.Attrs["error_number"]] = true
	}
	for _, n := range nums {
		if !got[strconv.FormatUint(uint64(n), 10)] {
			t.Errorf("message %d was not read back", n)
		}
	}
}
