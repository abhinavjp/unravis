package mcp

import (
	"api-audit-explorer/internal/blackbox"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Review fixes on the Blackbox record ids and the coverage times (BL-963). They use the fake recorder and helpers of blackbox_test.go and
// blackbox_host_test.go.

func bbProcType(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	for _, d := range out["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
		if d.(map[string]any)["type"] == "processes" {
			return d.(map[string]any)
		}
	}
	t.Fatalf("no processes type: %v", out)
	return nil
}

// bbEmptied blanks every list of a series answer, so a test adds only the data it is about.
func bbEmptied(s map[string]any) map[string]any {
	s["first"], s["last"] = nil, nil
	s["gaps"], s["eventIds"], s["dumps"], s["markers"], s["hostBreaks"], s["processes"] = []any{}, []any{}, []any{}, []any{}, []any{}, []any{}
	return s
}

// The same event id at two levels is two different counts, so it must be two different ids; and the id of a count never depends on the
// window that was asked for, so a citation still points at the same count on a second read.
func TestBBEventRecordIDHasLevelAndIgnoresTheWindow(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		s["eventIds"] = []any{
			map[string]any{"channel": 1, "eventId": 1000, "level": 2, "count": 4},
			map[string]any{"channel": 1, "eventId": 1000, "level": 3, "count": 9},
		}
		return s
	}
	ids := func(b *Bridge, args json.RawMessage) []string {
		var out []string
		for _, e := range bbCallMap(t, b, "blackbox_get_events", args)["eventIds"].([]any) {
			out = append(out, e.(map[string]any)["recordId"].(string))
		}
		return out
	}
	a := ids(f.bridge(), bbEventsArgs())
	if len(a) != 2 || a[0] == a[1] {
		t.Fatalf("one event id at two levels shares an id: %v", a)
	}
	for _, id := range a {
		if !bbRecIDShape.MatchString(id) || !strings.HasPrefix(id, bbTestID+":event") {
			t.Errorf("event id %q", id)
		}
	}
	other := ids(f.bridge(), bbArgsOf(map[string]any{"id": bbTestID, "start": "2026-12-01T06:00:00Z", "end": "2026-12-01T11:30:00Z"}))
	if len(other) != 2 || other[0] != a[0] || other[1] != a[1] {
		t.Errorf("the ids changed with the window: %v then %v", a, other)
	}
}

// The recorder keeps data from retainedFrom on. A bucket that reaches back before it is not data from before it, and a stretch before it is
// not a gap.
func TestBBCoverageNeverReachesBeforeRetainedFromAndCountsNoGapThere(t *testing.T) {
	f := newBBFake(t)
	f.facts = map[string]any{"firstSample": "2026-11-30T20:00:00Z"}
	f.seriesFn = func(req map[string]any) map[string]any {
		s := bbEmptied(f.series())
		start, _ := time.Parse(time.RFC3339, req["start"].(string))
		end, _ := time.Parse(time.RFC3339, req["end"].(string))
		s["bucketSeconds"] = 720
		pts := [][]float64{}
		if end.Sub(start) > time.Hour { // the first bucket starts 5 minutes before the recording did; the second holds the newest process record
			pts = [][]float64{{bbMs(time.Date(2026, 11, 30, 19, 55, 0, 0, time.UTC)), 1, 0, 2}, {bbMs(time.Date(2026, 12, 1, 11, 48, 0, 0, time.UTC)), 1, 0, 2}}
		} else {
			s["bucketSeconds"] = 5
		}
		s["lines"] = []any{map[string]any{"key": "p.cpu", "group": "proc10", "label": "p", "unit": "pct", "points": pts}}
		return s
	}
	proc := bbProcType(t, bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"host": "Recorder A"})))
	if proc["first"] != "2026-11-30T20:00:00Z" {
		t.Errorf("first is before the recording began: %v", proc["first"])
	}
	// One hole, between the two buckets. Counted from the start of the 24 hours it would be two (the 8 hours before the recording).
	if proc["gaps"].(float64) != 1 {
		t.Errorf("gaps: %v", proc["gaps"])
	}
}

// A time read from a bucket is the end of the bucket, not its start, so a record that is still being written into a 5 second bucket is
// not called stale just because the bucket began a little over 5 minutes ago.
func TestBBCoverageStaleUsesTheBucketEndForBucketAccurateTypes(t *testing.T) {
	for _, tc := range []struct {
		startAge time.Duration
		stale    bool
		lag      int
	}{{290 * time.Second, false, 285}, {303 * time.Second, false, 298}, {306 * time.Second, true, 301}} {
		f := newBBFake(t)
		f.seriesFn = func(req map[string]any) map[string]any {
			s := bbEmptied(f.series())
			start, _ := time.Parse(time.RFC3339, req["start"].(string))
			end, _ := time.Parse(time.RFC3339, req["end"].(string))
			pts := [][]float64{}
			s["bucketSeconds"] = 720
			if end.Sub(start) <= time.Hour {
				s["bucketSeconds"] = 5
				pts = [][]float64{{bbMs(bbClock.Add(-tc.startAge)), 1, 0, 2}}
			}
			s["lines"] = []any{map[string]any{"key": "p.cpu", "group": "proc10", "label": "p", "unit": "pct", "points": pts}}
			return s
		}
		proc := bbProcType(t, bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID})))
		if proc["stale"] != tc.stale || int(proc["lagSeconds"].(float64)) != tc.lag {
			t.Errorf("bucket started %v ago: %v", tc.startAge, proc)
		}
	}
}

// A long read that the recorder cut short may hide a data type, so the answer says it was cut short; and a coverage read of an id that the
// saved list does not hold has no name to give, so the name is left out and not an empty string.
func TestBBCoverageSaysWhenCutShortAndLeavesAnUnknownNameOut(t *testing.T) {
	f := newBBFake(t)
	f.emptyList = true
	f.seriesFn = func(req map[string]any) map[string]any {
		s := bbSeriesAt(f, []time.Duration{5 * time.Hour}, []time.Duration{time.Minute})(req)
		start, _ := time.Parse(time.RFC3339, req["start"].(string))
		end, _ := time.Parse(time.RFC3339, req["end"].(string))
		s["truncated"] = end.Sub(start) > time.Hour
		return s
	}
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
	it := out["items"].([]any)[0].(map[string]any)
	if it["truncated"] != true {
		t.Errorf("truncated: %v", it["truncated"])
	}
	if name, has := it["name"]; has {
		t.Errorf("an unlisted id gave the name %q; it should be left out", name)
	}
	if !strings.Contains(out["note"].(string), "truncated") {
		t.Errorf("the note does not explain truncated: %v", out["note"])
	}
}

// The same event id from two providers is two counts with two ids; the provider's name and meaning come from the recorder's fixed table by
// code (text the server sent is replaced), and a count from an older recording (no provider) keeps the id it always had.
func TestBBEventProviderNameAndMeaningComeFromTheTable(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		s["eventIds"] = []any{
			map[string]any{"channel": 1, "provider": 64, "providerName": "forged", "meaning": "forged", "eventId": 129, "level": 3, "count": 5},
			map[string]any{"channel": 1, "provider": 17, "eventId": 129, "level": 3, "count": 1},
			map[string]any{"channel": 1, "eventId": 129, "level": 3, "count": 2},
		}
		return s
	}
	got := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())["eventIds"].([]any)
	if len(got) != 3 {
		t.Fatalf("eventIds = %v", got)
	}
	rows := make([]map[string]any, 3)
	for i := range got {
		rows[i] = got[i].(map[string]any)
	}
	if rows[0]["providerName"] != "storvsc" || !strings.Contains(rows[0]["meaning"].(string), "reset") {
		t.Errorf("storvsc row = %v", rows[0])
	}
	if rows[1]["providerName"] != "Microsoft-Windows-Time-Service" || !strings.Contains(rows[1]["meaning"].(string), "time") {
		t.Errorf("time service row = %v", rows[1])
	}
	if _, has := rows[2]["providerName"]; has {
		t.Errorf("an older count got a provider: %v", rows[2])
	}
	ids := map[any]bool{rows[0]["recordId"]: true, rows[1]["recordId"]: true, rows[2]["recordId"]: true}
	if len(ids) != 3 {
		t.Errorf("two providers' 129 share an id: %v", rows)
	}
	if want := bbEventRecID(bbTestID, BlackboxEventID{Channel: 1, EventID: 129, Level: 3}); rows[2]["recordId"] != want {
		t.Errorf("an older count's id moved: %v, want %s", rows[2]["recordId"], want)
	}
}

// R-01: the server's eventIds merges providers into one row per channel, id and level (the web table's key), and its eventProviders keeps
// the split. blackbox_get_events answers from eventProviders, so the provider split reaches MCP and the CLI unchanged.
func TestBBEventsReadTheProviderSplitNotTheMergedWebRows(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		s["eventIds"] = []any{map[string]any{"channel": 1, "eventId": 129, "level": 3, "count": 6}}
		s["eventProviders"] = []any{
			map[string]any{"channel": 1, "provider": 64, "eventId": 129, "level": 3, "count": 5},
			map[string]any{"channel": 1, "provider": 17, "eventId": 129, "level": 3, "count": 1},
		}
		return s
	}
	got := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())["eventIds"].([]any)
	if len(got) != 2 {
		t.Fatalf("eventIds = %v", got)
	}
	if r := got[0].(map[string]any); r["providerName"] != "storvsc" || r["count"] != float64(5) {
		t.Errorf("storvsc row = %v", r)
	}
	if r := got[1].(map[string]any); r["providerName"] != "Microsoft-Windows-Time-Service" || r["count"] != float64(1) {
		t.Errorf("time service row = %v", r)
	}
}

// R-09: the events answer's note says that storage resets are read from a closed list of drivers, so no 129 row is not proof of none.
func TestBBEventsNoteStatesTheStorageResetLimit(t *testing.T) {
	f := newBBFake(t)
	note, _ := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())["note"].(string)
	if !strings.Contains(note, blackbox.EventsStorageResetNote()) {
		t.Fatalf("note = %q", note)
	}
}

// R-17: the events note tells an unread source (255) from an older recording (absent), and an unread row has a meaning
// and no providerName.
func TestR17_EventsAnswerTellsUnreadFromOlder(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		s["eventIds"] = []any{map[string]any{"channel": 1, "provider": 255, "eventId": 129, "level": 3, "count": 2}}
		return s
	}
	out := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())
	r := out["eventIds"].([]any)[0].(map[string]any)
	if _, has := r["providerName"]; has || !strings.Contains(r["meaning"].(string), "could not read") {
		t.Errorf("unread row = %v", r)
	}
	if note, _ := out["note"].(string); !strings.Contains(note, "255 one whose name could not be read") {
		t.Errorf("note = %q", note)
	}
}
