package cmdtree

import (
	"strings"
	"testing"
)

// R-17 and R-09: the events table names an unlisted source and an unread one with their fixed words, and keeps "-" for an
// older recording (code absent).
func TestR17_EventsTableNamesUnlistedAndUnreadSources(t *testing.T) {
	data := []byte(`{"start":"2026-12-01T10:00:00Z","end":"2026-12-01T11:00:00Z","eventIds":[` +
		`{"recordId":"r1","channel":1,"provider":254,"eventId":129,"level":3,"count":5},` +
		`{"recordId":"r2","channel":1,"provider":255,"eventId":129,"level":3,"count":1},` +
		`{"recordId":"r3","channel":1,"eventId":41,"level":1,"count":1}],"dumps":[],"gaps":[],"markers":[],"hostBreaks":[]}`)
	var b strings.Builder
	if err := blackboxEventsTable(&b, data); err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(b.String(), "\n") {
		switch {
		case strings.Contains(l, " r1"):
			if !strings.Contains(l, "unlisted source") || !strings.Contains(l, "storage driver") {
				t.Errorf("unlisted row %q", l)
			}
		case strings.Contains(l, " r2"):
			if !strings.Contains(l, "source not read") {
				t.Errorf("unread row %q", l)
			}
		case strings.Contains(l, " r3"):
			if !strings.Contains(l, " - ") {
				t.Errorf("older row %q", l)
			}
		}
	}
}
