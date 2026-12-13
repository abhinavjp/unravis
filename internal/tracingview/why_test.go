package tracingview

import (
	"strings"
	"testing"
	"time"
)

func ts(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

// Every way a lane can show nothing has a plain sentence, so a lane is never empty without a reason (BL-612).
func TestWhyHasASentenceForEveryEmptyLane(t *testing.T) {
	w := Window{Start: *ts("2026-12-03T06:00:00Z"), End: *ts("2026-12-03T07:00:00Z")}
	cases := []struct {
		name     string
		l        Lane
		code     string
		contains string
	}{
		{"events", Lane{Key: LaneIIS, State: StateEvents, Complete: true}, "read", ""},
		{"clock", Lane{Key: LaneIIS, State: StateClockUnchecked, Disabled: "time-zone"}, "time-zone-unchecked", "time zone"},
		{"no file", Lane{Key: LaneIIS, State: StateNoData}, "no-data", "no file"},
		{"no audit", Lane{Key: LaneAudit, State: StateNoData}, "no-data", "audit source"},
		{"not imported (route reason)", Lane{Key: LaneSQL, State: StateNoData, ReasonCode: "not-imported", Reason: "Added but never imported."}, "not-imported", "never imported"},
		{"capped", Lane{Key: LaneIIS, State: StateNoData, ReasonCode: "capped", Reason: "left out by the cap"}, "capped", "cap"},
		{"out of range", Lane{Key: LaneIIS, State: StateOutOfRange, ImportedFrom: ts("2026-12-01T06:00:00Z"), ImportedTo: ts("2026-12-01T08:00:00Z")}, "out-of-range", "1 Dec 2026"},
		{"none seen", Lane{Key: LaneIIS, State: StateNoneSeen}, "none-seen", "nothing was seen"},
	}
	for _, c := range cases {
		code, text := Why(c.l, w)
		if code != c.code {
			t.Errorf("%s: code %q want %q", c.name, code, c.code)
		}
		if c.contains == "" {
			if text != "" {
				t.Errorf("%s: a lane that shows events needs no reason, got %q", c.name, text)
			}
			continue
		}
		if !strings.Contains(strings.ToLower(text), strings.ToLower(c.contains)) {
			t.Errorf("%s: %q does not say %q", c.name, text, c.contains)
		}
	}
}

func TestSourceNotesPutFailuresFirst(t *testing.T) {
	r := Response{Sources: []Ref{{SourceID: "a", Label: "a.log"}, {SourceID: "b", Label: "b.log"}},
		SourceStates: []SourceState{{SourceID: "a", State: "imported", Files: 1, Rows: 5}, {SourceID: "b", State: "failed", Reason: "refused"}}}
	n := SourceNotes(r)
	if len(n) == 0 {
		t.Fatal("no notes")
	}
	if n[0].SourceID != "b" {
		t.Errorf("a failed source comes first: %+v", n)
	}
}
