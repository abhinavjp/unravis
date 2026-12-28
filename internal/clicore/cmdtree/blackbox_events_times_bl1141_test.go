package cmdtree

import (
	"bytes"
	"strings"
	"testing"
)

// 'unravis blackbox events' prints when a row was first and last seen, as the web events table does (BL-1141); a recording
// without times has no FIRST or LAST column.
func TestBL1141EventsTableShowsFirstAndLastTime(t *testing.T) {
	data := []byte(`{"start":"2026-12-25T14:00:00Z","end":"2026-12-25T15:00:00Z","eventIds":[
		{"recordId":"r1","channel":1,"provider":64,"eventId":129,"level":3,"count":2,"firstAt":"2026-12-25T14:08:00Z","lastAt":"2026-12-25T14:16:00Z"},
		{"recordId":"r2","channel":1,"provider":17,"eventId":129,"level":3,"count":1,"firstAt":"2026-12-25T14:10:00Z","lastAt":"2026-12-25T14:10:00Z"}]}`)
	var b bytes.Buffer
	if err := blackboxEventsTable(&b, data); err != nil {
		t.Fatal(err)
	}
	out := strings.ReplaceAll(b.String(), "\r\n", "\n")
	for _, want := range []string{"FIRST", "LAST", "2026-12-25T14:08:00Z", "2026-12-25T14:16:00Z", "storvsc", "Microsoft-Windows-Time-Service"} {
		if !strings.Contains(out, want) {
			t.Errorf("the table lacks %q:\n%s", want, out)
		}
	}
	b.Reset()
	if err := blackboxEventsTable(&b, []byte(`{"eventIds":[{"recordId":"r1","channel":1,"eventId":41,"level":1,"count":1}]}`)); err != nil {
		t.Fatal(err)
	}
	if out := b.String(); strings.Contains(out, "FIRST") || strings.Contains(out, "LAST") || !strings.Contains(out, "COUNT") {
		t.Errorf("a recording without times should have no FIRST or LAST column:\n%s", out)
	}
	if !strings.Contains(blackboxEventsSpec.long, "FIRST and LAST") {
		t.Error("the help of 'blackbox events' does not explain FIRST and LAST")
	}
}
