package blackbox

import (
	"fmt"
	"testing"
	"time"
)

// BL-632: a recorder that crashes in a loop adds one event per restart. Those must be dropped before anything else, and the
// first and the newest crash stay.
func TestCrashLoopDoesNotPushOlderEventsOut(t *testing.T) {
	at := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	events := []Event{{T: at, Kind: EventScheduled, Detail: "kept"}}
	for i := 1; i <= maxEvents+50; i++ {
		events = append(events, Event{T: at.Add(time.Duration(i) * time.Minute), Kind: EventCrashed, Detail: fmt.Sprintf("crashes=1 at=%d", i)})
	}
	got := trimEvents(events, maxEvents)
	if len(got) != maxEvents || got[0].Detail != "kept" || got[1].Detail != "crashes=1 at=1" {
		t.Fatalf("len=%d first=%+v second=%+v", len(got), got[0], got[1])
	}
	if got[len(got)-1].Detail != fmt.Sprintf("crashes=1 at=%d", maxEvents+50) {
		t.Fatalf("newest crash lost: %+v", got[len(got)-1])
	}
}
