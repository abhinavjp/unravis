package mcp

import (
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// RC wish list R2 and R7: Blackbox reads by host name and UTC window, citable record ids, explicit gaps, and the coverage tool. Everything
// here runs against the fake dashboard of blackbox_test.go, never a real recorder.

const bbOtherID = "bb-aaaaaaaaaaaaaaaaaaaaaaaa"

var bbClock = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func bbHostSeriesArgs(host string, extra map[string]any) json.RawMessage {
	m := map[string]any{"host": host, "start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z", "groups": []string{"host"}}
	for k, v := range extra {
		m[k] = v
	}
	return bbArgsOf(m)
}

func bbHostEventsArgs(host string) json.RawMessage {
	return bbArgsOf(map[string]any{"host": host, "start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z"})
}

func bbOther(name string) map[string]any {
	it := (&bbFake{}).item0()
	it["id"], it["name"] = bbOtherID, name
	return it
}

func bbCallMap(t *testing.T, b *Bridge, tool string, args json.RawMessage) map[string]any {
	t.Helper()
	res, err := b.call(context.Background(), tool, args)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return bbRoundTrip(t, res)
}

// ---- host instead of id ----

func TestBBHostSelectsTheBlackboxLikeAnID(t *testing.T) {
	f := newBBFake(t)
	f.extra = []map[string]any{bbOther("UK-WEB-02")}
	b := f.bridge()
	// Case does not matter, and neighbouring spaces are ignored.
	series := bbCallMap(t, b, "blackbox_get_series", bbHostSeriesArgs("  recorder A ", nil))
	if series["id"] != bbTestID || series["hostName"] != "Recorder A" || series["timeZone"] != "UTC" {
		t.Errorf("series: id %v host %v zone %v", series["id"], series["hostName"], series["timeZone"])
	}
	events := bbCallMap(t, b, "blackbox_get_events", bbHostEventsArgs("RECORDER A"))
	if events["id"] != bbTestID || events["hostName"] != "Recorder A" {
		t.Errorf("events: id %v host %v", events["id"], events["hostName"])
	}
	status := bbCallMap(t, b, "blackbox_get_status", bbArgsOf(map[string]any{"host": "recorder a"}))
	if items := status["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != bbTestID {
		t.Errorf("status: %v", status["items"])
	}
	// The second Blackbox is reachable by its own name, and the request goes to its own series route.
	if _, err := b.call(context.Background(), "blackbox_get_events", bbHostEventsArgs("uk-web-02")); err == nil {
		t.Log("the fake answers only the first id's series route") // a 404 from the fake is the proof the other id was requested
	}
	if !strings.Contains(f.hitList(), "POST /api/blackbox/"+bbOtherID+"/series") {
		t.Errorf("the other Blackbox was not requested: %s", f.hitList())
	}
	// The list was read once and cached: three host lookups cost one list call, not three.
	if n := strings.Count(f.hitList(), "GET /api/blackbox"); n != 1 {
		t.Errorf("%d list calls: %s", n, f.hitList())
	}
}

func TestBBIDAndHostGiveExactlyOne(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	for name, tc := range map[string]struct {
		tool string
		args json.RawMessage
	}{
		"series both":   {"blackbox_get_series", bbSeriesArgs(map[string]any{"host": "Recorder A"})},
		"events both":   {"blackbox_get_events", bbArgsOf(map[string]any{"id": bbTestID, "host": "Recorder A", "start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z"})},
		"status both":   {"blackbox_get_status", bbArgsOf(map[string]any{"id": bbTestID, "host": "Recorder A"})},
		"coverage both": {"blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID, "host": "Recorder A"})},
		"series none":   {"blackbox_get_series", bbArgsOf(map[string]any{"start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z", "groups": []string{"host"}})},
		"events none":   {"blackbox_get_events", bbArgsOf(map[string]any{"start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z"})},
		"empty host":    {"blackbox_get_events", bbHostEventsArgs("   ")},
		"host a number": {"blackbox_get_status", json.RawMessage(`{"host":7}`)},
		"host and null": {"blackbox_get_status", json.RawMessage(`{"id":"` + bbTestID + `","host":"x"}`)},
	} {
		_, err := b.call(context.Background(), tc.tool, tc.args)
		if Code(err) != CodeInvalidArguments {
			t.Errorf("%s: %v", name, err)
		}
	}
	if f.count() != 0 {
		t.Fatalf("a refused choice reached the dashboard: %s", f.hitList())
	}
	// With neither, status and coverage still list everything.
	for _, tool := range []string{"blackbox_get_status", "blackbox_get_coverage"} {
		if _, err := b.call(context.Background(), tool, json.RawMessage(`{}`)); err != nil {
			t.Errorf("%s with no argument: %v", tool, err)
		}
	}
}

func TestBBUnknownHostListsTheChoices(t *testing.T) {
	f := newBBFake(t)
	f.extra = []map[string]any{bbOther("UK-WEB-02")}
	b := f.bridge()
	_, err := b.call(context.Background(), "blackbox_get_series", bbHostSeriesArgs("nope", nil))
	if Code(err) != CodeInvalidArguments {
		t.Fatalf("unknown host: %v", err)
	}
	for _, want := range []string{"no saved Blackbox has that host name", "Recorder A", "UK-WEB-02"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not say %q: %v", want, err)
		}
	}
	// Choices are names, never ids or the planted host data.
	for _, bad := range append([]string{bbTestID, bbOtherID}, bbPlanted...) {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("the error holds %q: %v", bad, err)
		}
	}
	// Only the list was read: no series call is made for a name that matched nothing.
	if f.hitList() != "GET /api/blackbox" {
		t.Errorf("requests: %s", f.hitList())
	}
}

func TestBBAmbiguousHostAsksForAnID(t *testing.T) {
	f := newBBFake(t)
	f.extra = []map[string]any{bbOther("recorder a")}
	b := f.bridge()
	for _, tool := range []string{"blackbox_get_series", "blackbox_get_events", "blackbox_get_coverage", "blackbox_get_status"} {
		args := bbHostSeriesArgs("Recorder A", nil)
		switch tool {
		case "blackbox_get_events":
			args = bbHostEventsArgs("Recorder A")
		case "blackbox_get_coverage", "blackbox_get_status":
			args = bbArgsOf(map[string]any{"host": "Recorder A"})
		}
		_, err := b.call(context.Background(), tool, args)
		if Code(err) != CodeInvalidArguments {
			t.Fatalf("%s: %v", tool, err)
		}
		// Both ids are named so the caller can pick one; neither is guessed.
		for _, want := range []string{"more than one", bbTestID, bbOtherID} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: the error does not say %q: %v", tool, want, err)
			}
		}
	}
	if f.hitList() != "GET /api/blackbox" {
		t.Errorf("an ambiguous name must not read anything but the list: %s", f.hitList())
	}
}

func TestBBHostChoicesAreCappedAndCleaned(t *testing.T) {
	f := newBBFake(t)
	for i := 0; i < 30; i++ {
		it := bbOther(fmt.Sprintf("H%02d\x1b[31m", i))
		it["id"] = fmt.Sprintf("bb-%024x", i+1)
		f.extra = append(f.extra, it)
	}
	_, err := f.bridge().call(context.Background(), "blackbox_get_events", bbHostEventsArgs("zzz"))
	if err == nil || strings.Contains(err.Error(), "\x1b") || !strings.Contains(err.Error(), "and 11 more") || strings.Contains(err.Error(), "H25") {
		t.Fatalf("choices: %v", err)
	}
}

func TestBBHostLookupUsesTheSharedRateCounter(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	clock := bbClock
	b.now = func() time.Time { return clock }
	// By host: one list call plus one series call, then the list is cached. Five more series calls use the sixth and last of the minute.
	if _, err := b.call(context.Background(), "blackbox_get_events", bbHostEventsArgs("Recorder A")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if _, err := b.call(context.Background(), "blackbox_get_events", bbHostEventsArgs("Recorder A")); err != nil {
			t.Fatalf("call %d: %v", i+2, err)
		}
	}
	if f.count() != 6 {
		t.Fatalf("%d requests: %s", f.count(), f.hitList())
	}
	for _, tool := range []string{"blackbox_get_events", "blackbox_get_coverage", "blackbox_get_series"} {
		args := bbHostEventsArgs("Recorder A")
		switch tool {
		case "blackbox_get_coverage":
			args = bbArgsOf(map[string]any{"id": bbTestID})
		case "blackbox_get_series":
			args = bbHostSeriesArgs("Recorder A", nil)
		}
		if _, err := b.call(context.Background(), tool, args); Code(err) != CodeBusy {
			t.Errorf("%s over the limit: %v", tool, err)
		}
	}
	if f.count() != 6 {
		t.Fatalf("the limit let a request through: %d", f.count())
	}
}

// ---- UTC ----

func TestBBWindowsMustCarryAZone(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	for name, start := range map[string]string{
		"no zone":           "2026-12-01T10:00:00",
		"date only":         "2026-12-01",
		"space not T":       "2026-12-01 10:00:00Z",
		"a unix number":     "1796119200",
		"empty":             "",
		"words":             "yesterday",
		"zone without time": "2026-12-01Z",
	} {
		_, err := b.call(context.Background(), "blackbox_get_series", bbSeriesArgs(map[string]any{"start": start}))
		if Code(err) != CodeInvalidArguments || !strings.Contains(err.Error(), "start") {
			t.Errorf("%s: %v", name, err)
		}
		_, err = b.call(context.Background(), "blackbox_get_events", bbArgsOf(map[string]any{"id": bbTestID, "start": "2026-12-01T10:00:00Z", "end": start}))
		if Code(err) != CodeInvalidArguments || !strings.Contains(err.Error(), "end") {
			t.Errorf("%s (end): %v", name, err)
		}
	}
	// The text of the refusal says how to fix it, and that a missing zone is not guessed.
	_, err := b.call(context.Background(), "blackbox_get_series", bbSeriesArgs(map[string]any{"start": "2026-12-01T10:00:00"}))
	if err == nil || !strings.Contains(err.Error(), "not read as UTC") || !strings.Contains(err.Error(), "2026-12-01T09:00:00Z") {
		t.Errorf("the refusal does not explain itself: %v", err)
	}
	if f.count() != 0 {
		t.Fatalf("a window without a zone reached the dashboard: %s", f.hitList())
	}
}

func TestBBOffsetsAreConvertedToUTC(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	out := bbCallMap(t, b, "blackbox_get_series", bbSeriesArgs(map[string]any{"start": "2026-12-01T14:00:00+04:00", "end": "2026-12-01T05:00:00-06:00"}))
	var sent struct{ Start, End string }
	f.mu.Lock()
	body := f.bodies["POST /api/blackbox/"+bbTestID+"/series"]
	f.mu.Unlock()
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Start != "2026-12-01T10:00:00Z" || sent.End != "2026-12-01T11:00:00Z" {
		t.Errorf("the window sent was %s to %s", sent.Start, sent.End)
	}
	if out["timeZone"] != "UTC" {
		t.Errorf("timeZone: %v", out["timeZone"])
	}
}

// Every time in every answer ends in Z, whatever offset the recorder (or the fake) wrote.
func TestBBAnswerTimesAreAllUTC(t *testing.T) {
	f := newBBFake(t)
	f.facts = map[string]any{"firstSample": "2026-12-01T14:00:00+04:00", "lastSample": "2026-12-01T15:58:00+04:00", "sql": map[string]any{"enabled": true, "state": "ok", "lastOK": "2026-12-01T15:57:00+04:00"}}
	f.seriesFn = func(req map[string]any) map[string]any {
		s := f.series()
		s["start"], s["end"] = "2026-12-01T14:00:00+04:00", "2026-12-01T15:00:00+04:00"
		s["first"], s["last"] = "2026-12-01T14:00:00+04:00", "2026-12-01T14:59:50+04:00"
		s["gaps"] = []any{map[string]any{"from": "2026-12-01T14:10:00+04:00", "to": "2026-12-01T14:11:00+04:00", "seconds": 60, "cause": "stopped"}}
		s["dumps"] = []any{map[string]any{"name": "a.dmp", "size": 1, "mtime": "2026-12-01T14:30:00+04:00", "target": "w3wp"}}
		s["markers"] = []any{map[string]any{"t": "2026-12-01T14:05:00+04:00", "kind": "restart"}}
		return s
	}
	b := f.bridge()
	b.now = func() time.Time { return bbClock.In(time.FixedZone("x", 4*3600)) }
	zoned := regexp.MustCompile(`"[^"]*":"\d{4}-\d\d-\d\dT[^"]*[+-]\d\d:\d\d"`)
	for name, body := range bbAllCalls(t, b) {
		if m := zoned.FindString(string(body)); m != "" {
			t.Errorf("%s: a time with an offset: %s", name, m)
		}
	}
	c := f.bridge() // a fresh rate counter: the six calls of the minute are used up
	c.now = b.now
	out := bbCallMap(t, c, "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
	raw, _ := json.Marshal(out)
	if m := zoned.FindString(string(raw)); m != "" {
		t.Errorf("coverage: a time with an offset: %s", m)
	}
}

// ---- citable record ids ----

var bbRecIDShape = regexp.MustCompile(`^bb-[0-9a-f]{24}:[a-z]+(:\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ)?(:[0-9a-f]{6})?$`)

func TestBBRecordIDsAreStableCitableAndHoldNoHostData(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	collect := func(out map[string]any) map[string]string {
		got := map[string]string{}
		bbWalkIDs("", out, func(path, id string) { got[path+"="+id] = id })
		return got
	}
	first := collect(bbCallMap(t, b, "blackbox_get_events", bbEventsArgs()))
	second := collect(bbCallMap(t, b, "blackbox_get_events", bbEventsArgs()))
	if len(first) < 5 {
		t.Fatalf("expected an id on every event count, dump, gap, host break and marker, got %v", first)
	}
	for k := range first {
		if _, ok := second[k]; !ok {
			t.Errorf("the same recording gave a different id: %s", k)
		}
	}
	seen := map[string]string{}
	for k, id := range first {
		if !bbRecIDShape.MatchString(id) {
			t.Errorf("%s: %q is not a record id", k, id)
		}
		if !strings.HasPrefix(id, bbTestID+":") {
			t.Errorf("%s: %q does not start with the Blackbox id", k, id)
		}
		if prev, dup := seen[id]; dup {
			t.Errorf("%q is used for both %s and %s", id, prev, k)
		}
		seen[id] = k
		for _, bad := range bbPlanted {
			if strings.Contains(id, bad) {
				t.Errorf("%q holds %q", id, bad)
			}
		}
	}
	// The id is built from the kind and the UTC time, so a gap that starts at 10:10 is cited as that.
	want := bbTestID + ":gap:2026-12-01T10:10:00Z"
	if _, ok := seen[want]; !ok {
		t.Errorf("no id %q in %v", want, seen)
	}
	// Two dumps with different names at the same time get different ids.
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		s["dumps"] = []any{
			map[string]any{"name": "a.dmp", "size": 1, "mtime": "2026-12-01T10:30:00Z", "target": "x"},
			map[string]any{"name": "b.dmp", "size": 1, "mtime": "2026-12-01T10:30:00Z", "target": "x"},
		}
		return s
	}
	dumps := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())["dumps"].([]any)
	if len(dumps) != 2 || dumps[0].(map[string]any)["recordId"] == dumps[1].(map[string]any)["recordId"] {
		t.Errorf("dump ids: %v", dumps)
	}
}

// BL-1119: markers at the same instant and kind that differ only by detail get distinct recordIds without ever exposing detail text.
func TestBL1119MarkerRecordIDIncludesDetailHash(t *testing.T) {
	f := newBBFake(t)
	ts := time.Date(2026, 12, 13, 14, 23, 43, 799787000, time.UTC)
	tsStr := ts.Format(time.RFC3339Nano)
	details := []string{"own-cpu:clr", "own-cpu:dumps", "own-cpu:events", "own-cpu:http", "own-cpu:tcp"}
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		markers := make([]any, 0, len(details)+1)
		for _, d := range details {
			markers = append(markers, map[string]any{"t": tsStr, "kind": "throttled", "detail": d})
		}
		markers = append(markers, map[string]any{"t": tsStr, "kind": "throttled"})
		s["markers"] = markers
		return s
	}
	b := f.bridge()
	firstOut := bbCallMap(t, b, "blackbox_get_events", bbEventsArgs())
	secondOut := bbCallMap(t, b, "blackbox_get_events", bbEventsArgs())

	firstMarkers := firstOut["markers"].([]any)
	secondMarkers := secondOut["markers"].([]any)
	if len(firstMarkers) != 6 || len(secondMarkers) != 6 {
		t.Fatalf("expected 6 markers, got %d and %d", len(firstMarkers), len(secondMarkers))
	}
	seen := map[string]bool{}
	firstIDs := make([]string, len(firstMarkers))
	for i, raw := range firstMarkers {
		id := raw.(map[string]any)["recordId"].(string)
		firstIDs[i] = id
		if seen[id] {
			t.Errorf("duplicate marker recordId %q", id)
		}
		seen[id] = true
		if secondID := secondMarkers[i].(map[string]any)["recordId"].(string); secondID != id {
			t.Errorf("marker %d id changed across calls: %q vs %q", i, id, secondID)
		}
	}
	if len(seen) != 6 {
		t.Errorf("expected 6 distinct recordIds, got %d: %v", len(seen), firstIDs)
	}
	wantNoDetail := bbRecID(bbTestID, "marker", ts, "throttled")
	if got := firstIDs[5]; got != wantNoDetail {
		t.Errorf("no-detail marker recordId = %q, want old formula %q", got, wantNoDetail)
	}
	// BL-1060: a known detail gives fixed words; a note with none has no detail field.
	if got := firstMarkers[0].(map[string]any)["detail"]; got != blackbox.MarkerWords("throttled", details[0]) || got == "" {
		t.Errorf("marker detail = %q", got)
	}
	if got, ok := firstMarkers[5].(map[string]any)["detail"]; ok {
		t.Errorf("marker without a detail carries %q", got)
	}
	rawJSON, err := json.Marshal(firstOut)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range details {
		if strings.Contains(string(rawJSON), d) {
			t.Errorf("output leaked marker detail %q: %s", d, string(rawJSON))
		}
	}
}

// BL-1060: the sentences must not push markers out of the answer: the most markers, each with the longest one, all come back.
func TestBL1060LongestMarkerDetailsFit(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		markers := make([]any, bbMaxMarkers)
		for i := range markers {
			markers[i] = map[string]any{"t": time.Date(2026, 12, 1, 10, 0, i, 0, time.UTC).Format(time.RFC3339), "kind": "throttled", "detail": "read-cap:proc10"}
		}
		s["markers"] = markers
		return s
	}
	out := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())
	if got := len(out["markers"].([]any)); got != bbMaxMarkers || out["truncation"] != nil {
		t.Errorf("markers = %d, truncation = %v", got, out["truncation"])
	}
}

// bbWalkIDs visits every string stored under a key called recordId.
func bbWalkIDs(prefix string, v any, visit func(path, id string)) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if s, ok := e.(string); ok && k == "recordId" {
				visit(prefix, s)
				continue
			}
			bbWalkIDs(prefix+"."+k, e, visit)
		}
	case []any:
		for i, e := range x {
			bbWalkIDs(fmt.Sprintf("%s[%d]", prefix, i), e, visit)
		}
	}
}

func TestBBSeriesLineIDsFollowTheLineKey(t *testing.T) {
	f := newBBFake(t)
	out := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(nil))
	for _, l := range out["lines"].([]any) {
		line := l.(map[string]any)
		if line["recordId"] != bbTestID+":line:"+line["key"].(string) {
			t.Errorf("line id %v for key %v", line["recordId"], line["key"])
		}
	}
	gaps := out["gaps"].([]any)
	if len(gaps) != 1 || gaps[0].(map[string]any)["recordId"] != bbTestID+":gap:2026-12-01T10:10:00Z" {
		t.Errorf("gaps: %v", gaps)
	}
}

// ---- gaps ----

func bbMs(t time.Time) float64 { return float64(t.UnixMilli()) }

func TestBBStretches(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	at := func(min int) int64 { return start.Add(time.Duration(min) * time.Minute).UnixMilli() }
	run := func(skip ...int) []int64 { // a reading at each minute of the hour except the skipped ones
		var out []int64
		for m := 0; m < 60; m++ {
			if !slices.Contains(skip, m) {
				out = append(out, at(m))
			}
		}
		return out
	}
	between := func(lo, hi int) []int64 { // a reading at each minute from lo up to but not including hi
		var out []int64
		for m := lo; m < hi; m++ {
			out = append(out, at(m))
		}
		return out
	}
	rev := func(in []int64) []int64 {
		out := slices.Clone(in)
		slices.Reverse(out)
		return out
	}
	for name, tc := range map[string]struct {
		times []int64
		want  [][2]int // from and to, in minutes from the start
	}{
		"no readings is the whole window": {nil, [][2]int{{0, 60}}},
		"every bucket present":            {run(), nil},
		"one missing bucket":              {run(1), [][2]int{{1, 2}}},
		"two missing in a row":            {run(5, 6), [][2]int{{5, 7}}},
		"a hole in the middle":            {append(between(0, 2), between(30, 60)...), [][2]int{{2, 30}}},
		"late start":                      {between(10, 60), [][2]int{{0, 10}}},
		"first bucket missing":            {between(1, 60), [][2]int{{0, 1}}},
		"stops early":                     {between(0, 58), [][2]int{{58, 60}}},
		"last bucket missing":             {between(0, 59), [][2]int{{59, 60}}},
		"unsorted input":                  {rev(run(20)), [][2]int{{20, 21}}},
		"a single reading":                {[]int64{at(30)}, [][2]int{{0, 30}, {31, 60}}},
	} {
		got := bbStretches(bbTestID, "linegap", "k", tc.times, start, end, 60)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %d stretches, want %d: %v", name, len(got), len(tc.want), got)
			continue
		}
		for i, g := range got {
			from, to := start.Add(time.Duration(tc.want[i][0])*time.Minute), start.Add(time.Duration(tc.want[i][1])*time.Minute)
			if !g.From.Equal(from) || !g.To.Equal(to) || g.Seconds != int(to.Sub(from)/time.Second) || g.From.Location() != time.UTC {
				t.Errorf("%s: stretch %d is %v to %v (%ds), want %v to %v", name, i, g.From, g.To, g.Seconds, from, to)
			}
			// The id is keyed on the time the recorder's data fixes: the stretch start, except for the stretch before the first reading (BL-963),
			// which is keyed on its end, because its start is only the start of whatever window was asked for.
			idAt := from
			if i == 0 && len(tc.times) > 0 && tc.want[0][0] == 0 {
				idAt = to
			}
			if !strings.HasPrefix(g.RecordID, bbTestID+":linegap:"+idAt.Format(time.RFC3339)+":") {
				t.Errorf("%s: id %s, want it keyed on %v", name, g.RecordID, idAt)
			}
		}
	}
	// A leading stretch gets the same id when the window is read from earlier, so a citation survives a second read (BL-963).
	wide := bbStretches(bbTestID, "linegap", "k", between(10, 60), start.Add(-3*time.Hour), end, 60)
	narrow := bbStretches(bbTestID, "linegap", "k", between(10, 60), start, end, 60)
	if len(wide) != 1 || len(narrow) != 1 || wide[0].RecordID != narrow[0].RecordID || wide[0].Seconds == narrow[0].Seconds {
		t.Errorf("leading stretch ids differ by window: %v / %v", wide, narrow)
	}
	// A first bucket that is missing is one whole bucket (1 bucket is enough, it does not need 1.5), and is reported (BL-963).
	if got := bbStretches(bbTestID, "linegap", "k", between(1, 60), start, end, 60); len(got) != 1 || got[0].Seconds != 60 || !got[0].From.Equal(start) {
		t.Errorf("first bucket missing: %v", got)
	}
	// A bucket size of 0 (an answer that says nothing) is read as 1 second, never a division by zero.
	if got := bbStretches(bbTestID, "linegap", "k", []int64{at(0)}, start, end, 0); len(got) != 1 || got[0].Seconds != 3599 {
		t.Errorf("bucket 0: %v", got)
	}
}

func bbMinute(i int) float64 {
	return bbMs(time.Date(2026, 12, 1, 10, i, 0, 0, time.UTC))
}

func TestBBSeriesReportsAMissingStretchAsAGapNeverZero(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		s["lines"] = []any{
			map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "pct", "points": [][]float64{{bbMinute(0), 5, 4, 6}, {bbMinute(1), 5, 4, 6}, {bbMinute(30), 7, 6, 8}, {bbMinute(31), 7, 6, 8}}},
			map[string]any{"key": "mem", "group": "host", "label": "Memory", "unit": "pct", "points": [][]float64{}},
		}
		return s
	}
	out := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(nil))
	lines := out["lines"].([]any)
	cpu, mem := lines[0].(map[string]any), lines[1].(map[string]any)
	// The points stay exactly the points the recorder had: nothing is filled in.
	if n := len(cpu["points"].([]any)); n != 4 {
		t.Errorf("%d points: gaps must not be filled", n)
	}
	for _, p := range cpu["points"].([]any) {
		if p.([]any)[1].(float64) == 0 {
			t.Errorf("a zero reading was invented: %v", p)
		}
	}
	gaps := cpu["gaps"].([]any)
	if len(gaps) != 2 {
		t.Fatalf("cpu gaps: %v", gaps)
	}
	g0 := gaps[0].(map[string]any)
	if g0["from"] != "2026-12-01T10:02:00Z" || g0["to"] != "2026-12-01T10:30:00Z" || g0["seconds"].(float64) != 28*60 {
		t.Errorf("first stretch: %v", g0)
	}
	if g1 := gaps[1].(map[string]any); g1["from"] != "2026-12-01T10:32:00Z" || g1["to"] != "2026-12-01T11:00:00Z" {
		t.Errorf("last stretch: %v", g1)
	}
	// A line with no reading at all is one stretch across the whole window.
	mg := mem["gaps"].([]any)
	if len(mg) != 1 || mg[0].(map[string]any)["from"] != "2026-12-01T10:00:00Z" || mg[0].(map[string]any)["to"] != "2026-12-01T11:00:00Z" {
		t.Errorf("empty line gaps: %v", mg)
	}
}

func TestBBLineGapsAreCappedAtTwentyAndGapsKeyAlwaysExists(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		var pts [][]float64
		for i := 0; i < 60; i += 2 { // a reading every other minute: each hole is a stretch
			pts = append(pts, []float64{bbMinute(i), 1, 0, 2})
		}
		full := [][]float64{}
		for i := 0; i < 60; i++ {
			full = append(full, []float64{bbMinute(i), 1, 0, 2})
		}
		s["lines"] = []any{
			map[string]any{"key": "holes", "group": "host", "label": "h", "unit": "pct", "points": pts},
			map[string]any{"key": "full", "group": "host", "label": "f", "unit": "pct", "points": full},
		}
		return s
	}
	lines := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(nil))["lines"].([]any)
	if n := len(lines[0].(map[string]any)["gaps"].([]any)); n != 20 {
		t.Errorf("%d stretches, want the cap of 20", n)
	}
	// A line with every bucket has an empty list, not a missing key or null.
	raw, _ := json.Marshal(lines[1])
	if !strings.Contains(string(raw), `"gaps":[]`) {
		t.Errorf("a line with no holes: %s", raw)
	}
}

// ---- coverage: overview ----

func bbCoverageBridge(f *bbFake) *Bridge {
	b := f.bridge()
	b.now = func() time.Time { return bbClock }
	return b
}

func TestBBCoverageOverviewComesFromTheListAlone(t *testing.T) {
	f := newBBFake(t)
	f.facts = map[string]any{"firstSample": "2026-11-25T00:00:00Z", "lastSample": "2026-12-01T11:58:00Z", "gaps": 2, "sql": map[string]any{"enabled": true, "state": "ok", "lastOK": "2026-12-01T11:50:00Z"}}
	other := bbOther("UK-WEB-02")
	other["facts"] = map[string]any{"name": "x", "intervalSeconds": 10, "state": "running", "files": 1, "samples": 1, "gaps": 0, "firstSample": "2026-11-30T00:00:00Z", "lastSample": "2026-12-01T11:00:00Z"}
	f.extra = []map[string]any{other, func() map[string]any {
		o := bbOther("EMPTY")
		o["id"] = "bb-bbbbbbbbbbbbbbbbbbbbbbbb"
		delete(o, "facts")
		return o
	}()}
	b := bbCoverageBridge(f)
	out := bbCallMap(t, b, "blackbox_get_coverage", json.RawMessage(`{}`))
	if f.hitList() != "GET /api/blackbox" {
		t.Fatalf("the overview must read only the list: %s", f.hitList())
	}
	if out["timeZone"] != "UTC" || out["now"] != "2026-12-01T12:00:00Z" || out["staleAfterSeconds"].(float64) != 300 {
		t.Errorf("header: %v %v %v", out["timeZone"], out["now"], out["staleAfterSeconds"])
	}
	items := out["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("%d items", len(items))
	}
	a := items[0].(map[string]any)
	if a["id"] != bbTestID || a["name"] != "Recorder A" || a["detailed"] != false || a["gapsScope"] != "retained" || a["gaps"].(float64) != 2 {
		t.Errorf("first item: %v", a)
	}
	if a["newest"] != "2026-12-01T11:58:00Z" || a["lagSeconds"].(float64) != 120 || a["stale"] != false || a["retainedFrom"] != "2026-11-25T00:00:00Z" {
		t.Errorf("first item times: %v", a)
	}
	types := a["dataTypes"].([]any)
	if len(types) != 2 || types[0].(map[string]any)["type"] != "host_metrics" || types[1].(map[string]any)["type"] != "sql" {
		t.Fatalf("data types: %v", types)
	}
	if sql := types[1].(map[string]any); sql["last"] != "2026-12-01T11:50:00Z" || sql["lagSeconds"].(float64) != 600 || sql["stale"] != false || sql["recorded"] != true {
		t.Errorf("sql: %v", sql)
	}
	// The second one stopped an hour ago: stale. The third has no facts at all: nothing recorded is stale, with no lag to quote.
	if o := items[1].(map[string]any); o["stale"] != true || o["lagSeconds"].(float64) != 3600 {
		t.Errorf("second item: %v", o)
	}
	c := items[2].(map[string]any)
	if c["stale"] != true || c["newest"] != nil || c["lagSeconds"] != nil {
		t.Errorf("third item: %v", c)
	}
	if ct := c["dataTypes"].([]any)[0].(map[string]any); ct["recorded"] != false || ct["first"] != nil || ct["stale"] != true {
		t.Errorf("third item type: %v", ct)
	}
}

func TestBBCoverageOverviewIsCachedLikeStatus(t *testing.T) {
	f := newBBFake(t)
	b := bbCoverageBridge(f)
	for i := 0; i < 5; i++ {
		bbCallMap(t, b, "blackbox_get_coverage", json.RawMessage(`{}`))
		bbCallMap(t, b, "blackbox_get_status", json.RawMessage(`{}`))
	}
	if f.count() != 1 {
		t.Errorf("%d requests for ten cached reads", f.count())
	}
}

// ---- coverage: stale rule ----

// bbTail returns a series answer in which only the host line has points, at the given ages before bbClock.
func bbSeriesAt(f *bbFake, long, tail []time.Duration) func(map[string]any) map[string]any {
	return func(req map[string]any) map[string]any {
		s := f.series()
		start, _ := time.Parse(time.RFC3339, req["start"].(string))
		end, _ := time.Parse(time.RFC3339, req["end"].(string))
		ages := long
		bucket := 720
		if end.Sub(start) <= time.Hour {
			ages, bucket = tail, 5
		}
		pts := [][]float64{}
		for _, a := range ages {
			pts = append(pts, []float64{bbMs(bbClock.Add(-a)), 1, 0, 2})
		}
		s["bucketSeconds"], s["gaps"], s["eventIds"], s["dumps"], s["markers"], s["hostBreaks"], s["processes"] = bucket, []any{}, []any{}, []any{}, []any{}, []any{}, []any{}
		s["lines"] = []any{map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "pct", "points": pts}}
		// The recorder's own first and last sample of the range are exact, as the real answer has them.
		delete(s, "first")
		delete(s, "last")
		if len(ages) > 0 {
			s["first"] = bbClock.Add(-slices.Max(ages)).Format(time.RFC3339Nano)
			s["last"] = bbClock.Add(-slices.Min(ages)).Format(time.RFC3339Nano)
		}
		return s
	}
}

func bbCoverageHostType(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	for _, d := range out["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
		if d.(map[string]any)["type"] == "host_metrics" {
			return d.(map[string]any)
		}
	}
	t.Fatalf("no host_metrics type: %v", out)
	return nil
}

func TestBBStaleIsMoreThanFiveMinutes(t *testing.T) {
	for _, tc := range []struct {
		age   time.Duration
		stale bool
	}{
		{0, false}, {30 * time.Second, false}, {299 * time.Second, false}, {300 * time.Second, false}, {301 * time.Second, true}, {time.Hour, true},
	} {
		f := newBBFake(t)
		f.seriesFn = bbSeriesAt(f, []time.Duration{5 * time.Hour}, []time.Duration{tc.age})
		out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
		host := bbCoverageHostType(t, out)
		item := out["items"].([]any)[0].(map[string]any)
		if host["stale"] != tc.stale || item["stale"] != tc.stale || int(host["lagSeconds"].(float64)) != int(tc.age/time.Second) {
			t.Errorf("age %v: stale %v/%v lag %v", tc.age, host["stale"], item["stale"], host["lagSeconds"])
		}
	}
}

func TestBBClockAheadOfTheRecorderIsNotNegativeLag(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = bbSeriesAt(f, nil, []time.Duration{-2 * time.Minute})
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
	if host := bbCoverageHostType(t, out); host["lagSeconds"].(float64) != 0 || host["stale"] != false {
		t.Errorf("a record from the future: %v", host)
	}
}

// ---- coverage: detail ----

func TestBBCoverageDetailPerDataType(t *testing.T) {
	f := newBBFake(t)
	f.facts = map[string]any{"firstSample": "2026-11-25T00:00:00Z", "sql": map[string]any{"enabled": true, "state": "ok"}}
	age := func(d time.Duration) float64 { return bbMs(bbClock.Add(-d)) }
	f.seriesFn = func(req map[string]any) map[string]any {
		s := f.series()
		start, _ := time.Parse(time.RFC3339, req["start"].(string))
		end, _ := time.Parse(time.RFC3339, req["end"].(string))
		s["first"], s["last"] = nil, nil
		if end.Sub(start) <= time.Hour {
			s["first"], s["last"] = bbClock.Add(-30*time.Second).Format(time.RFC3339Nano), bbClock.Add(-30*time.Second).Format(time.RFC3339Nano)
		} else {
			// The recorder's own first sample sits inside the first bucket; its last is the newest sample before the tail.
			s["first"], s["last"] = bbClock.Add(-20*time.Hour+7*time.Minute).Format(time.RFC3339Nano), bbClock.Add(-60*time.Second).Format(time.RFC3339Nano)
		}
		s["gaps"] = []any{map[string]any{"from": "2026-12-01T03:00:00Z", "to": "2026-12-01T03:20:00Z", "seconds": 1200, "cause": "stopped"}, map[string]any{"from": "2026-12-01T05:00:00Z", "to": "2026-12-01T05:10:00Z", "seconds": 600, "cause": "stopped"}}
		s["eventIds"] = []any{map[string]any{"channel": 1, "eventId": 7, "level": 2, "count": 1}}
		s["processes"] = []any{}
		s["dumps"], s["markers"], s["hostBreaks"] = []any{}, []any{}, []any{}
		if end.Sub(start) <= time.Hour { // the tail: the host is fresh, processes are not seen
			s["bucketSeconds"] = 5
			s["lines"] = []any{map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "pct", "points": [][]float64{{age(30 * time.Second), 1, 0, 2}}}}
			return s
		}
		s["bucketSeconds"] = 720
		s["lines"] = []any{
			map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "pct", "points": [][]float64{{age(20 * time.Hour), 1, 0, 2}, {age(20*time.Hour) + 720000, 1, 0, 2}, {age(2 * time.Hour), 1, 0, 2}, {age(60 * time.Second), 1, 0, 2}}},
			map[string]any{"key": "p.cpu", "group": "proc10", "label": "p", "unit": "pct", "points": [][]float64{{age(2 * time.Hour), 1, 0, 2}}},
		}
		return s
	}
	f.extra = nil
	b := bbCoverageBridge(f)
	out := bbCallMap(t, b, "blackbox_get_coverage", bbArgsOf(map[string]any{"host": "recorder a"}))
	// One list call to find the host, then the 24 hour read, the 10 minute read of the tail and the facts read.
	if got := f.hitList(); got != "GET /api/blackbox,POST /api/blackbox/"+bbTestID+"/series,POST /api/blackbox/"+bbTestID+"/series,POST /api/blackbox/"+bbTestID+"/facts" {
		t.Fatalf("requests: %s", got)
	}
	items := out["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("%d items", len(items))
	}
	it := items[0].(map[string]any)
	if it["detailed"] != true || it["gapsScope"] != "window" || it["name"] != "Recorder A" || it["id"] != bbTestID || it["bucketSeconds"].(float64) != 720 {
		t.Errorf("item: %v", it)
	}
	if it["windowStart"] != "2026-11-30T12:00:00Z" || it["windowEnd"] != "2026-12-01T12:00:00Z" || it["retainedFrom"] != "2026-11-25T00:00:00Z" {
		t.Errorf("window: %v %v %v", it["windowStart"], it["windowEnd"], it["retainedFrom"])
	}
	// The recorder's own gaps count for the Blackbox as a whole.
	if it["gaps"].(float64) != 2 {
		t.Errorf("recorder gaps: %v", it["gaps"])
	}
	// The newest record of any type is the host sample 30 seconds ago, so the Blackbox is fresh.
	if it["newest"] != "2026-12-01T11:59:30Z" || it["lagSeconds"].(float64) != 30 || it["stale"] != false {
		t.Errorf("freshness: %v %v %v", it["newest"], it["lagSeconds"], it["stale"])
	}
	byType := map[string]map[string]any{}
	order := []string{}
	for _, d := range it["dataTypes"].([]any) {
		m := d.(map[string]any)
		byType[m["type"].(string)] = m
		order = append(order, m["type"].(string))
	}
	if strings.Join(order, ",") != "host_metrics,processes,events,sql,iis_log,queue,services,redis,mongo,host_config,paths,extra_counters" {
		t.Fatalf("types: %v", order)
	}
	host := byType["host_metrics"]
	if host["recorded"] != true || host["first"] != "2026-11-30T16:07:00Z" || host["last"] != "2026-12-01T11:59:30Z" || host["stale"] != false {
		t.Errorf("host_metrics: %v", host)
	}
	// Gaps of a type are the holes of at least a bucket: after the first two readings, then up to the one 2 hours ago, and on to the one a minute ago.
	if host["gaps"].(float64) != 3 {
		t.Errorf("host_metrics gaps: %v", host["gaps"])
	}
	// Processes were last seen 2 hours ago: stale on its own, though the Blackbox as a whole is fresh. They are bucket-accurate: first is the
	// start of the oldest bucket and last the end of the newest one (the 12 minute bucket that starts 2 hours ago).
	proc := byType["processes"]
	if proc["recorded"] != true || proc["first"] != "2026-12-01T10:00:00Z" || proc["last"] != "2026-12-01T10:12:00Z" || proc["stale"] != true || proc["lagSeconds"].(float64) != 6480 {
		t.Errorf("processes: %v", proc)
	}
	// The event id counts have no time, so the type is recorded with no last or lag; it is not stale while the host heartbeat is fresh.
	ev := byType["events"]
	if ev["recorded"] != true || ev["last"] != nil || ev["stale"] != false || ev["lagSeconds"] != nil {
		t.Errorf("events: %v", ev)
	}
	// ...and with no time there is no stretch to measure: recorded and gaps must not contradict each other (BL-963).
	if ev["gaps"].(float64) != 0 {
		t.Errorf("a type with only event id counts has gaps: %v", ev)
	}
	if it["truncated"] != false {
		t.Errorf("truncated: %v", it["truncated"])
	}
	// SQL is enabled but nothing is in the window: not recorded, not stale while the host heartbeat is fresh, no gap count to invent.
	sql := byType["sql"]
	if sql["recorded"] != false || sql["first"] != nil || sql["last"] != nil || sql["stale"] != false || sql["gaps"].(float64) != 0 {
		t.Errorf("sql: %v", sql)
	}
	if !strings.Contains(out["note"].(string), "24 hours") {
		t.Errorf("note: %v", out["note"])
	}
}

func TestBBCoverageDetailDropsSQLWhenItIsNotRecorded(t *testing.T) {
	f := newBBFake(t)
	f.facts = map[string]any{"sql": map[string]any{"enabled": false, "state": "off"}}
	f.seriesFn = bbSeriesAt(f, []time.Duration{time.Hour}, []time.Duration{time.Minute})
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"host": "Recorder A"}))
	var names []string
	for _, d := range out["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
		names = append(names, d.(map[string]any)["type"].(string))
	}
	if strings.Join(names, ",") != strings.Join(coverage.DetailTypes(), ",") {
		t.Errorf("types %v", names)
	}
	// A recorder that has SQL points in the window shows the type even when the list says nothing about it.
	f2 := newBBFake(t)
	f2.facts = map[string]any{"sql": map[string]any{"enabled": false, "state": "off"}}
	base := bbSeriesAt(f2, []time.Duration{time.Hour}, []time.Duration{time.Minute})
	f2.seriesFn = func(req map[string]any) map[string]any {
		s := base(req)
		s["lines"] = append(s["lines"].([]any), map[string]any{"key": "sql.x", "group": "sqlHost", "label": "x", "unit": "n", "points": [][]float64{{bbMs(bbClock.Add(-time.Minute)), 1, 0, 2}}})
		return s
	}
	out = bbCallMap(t, bbCoverageBridge(f2), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
	var has bool
	for _, d := range out["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
		has = has || d.(map[string]any)["type"] == "sql"
	}
	if !has {
		t.Errorf("sql points were recorded but the type is missing: %v", out)
	}
}

func TestBBCoverageDetailWithNothingRecordedIsStaleNotFresh(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = bbSeriesAt(f, nil, nil)
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
	it := out["items"].([]any)[0].(map[string]any)
	if it["stale"] != true || it["newest"] != nil || it["lagSeconds"] != nil {
		t.Errorf("an empty recording: %v", it)
	}
	if host := bbCoverageHostType(t, out); host["recorded"] != false || host["gaps"].(float64) != 0 {
		t.Errorf("host_metrics of nothing: %v", host)
	}
}

func TestBBCoverageSharesTheRateCounter(t *testing.T) {
	f := newBBFake(t)
	b := bbCoverageBridge(f)
	// A detail by id is two counted calls; three of them use the six of the minute. The list read for the saved entry is not counted
	// and is cached, so it adds one request; the facts read of each detail (BL-1177) is not counted either.
	for i := 0; i < 3; i++ {
		if _, err := b.call(context.Background(), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID})); err != nil {
			t.Fatalf("detail %d: %v", i+1, err)
		}
	}
	if f.count() != 10 {
		t.Fatalf("%d requests", f.count())
	}
	for _, tool := range []string{"blackbox_get_coverage", "blackbox_get_events", "blackbox_get_status"} {
		args := bbArgsOf(map[string]any{"id": bbTestID})
		if tool == "blackbox_get_events" {
			args = bbEventsArgs()
		}
		if _, err := b.call(context.Background(), tool, args); Code(err) != CodeBusy {
			t.Errorf("%s over the limit: %v", tool, err)
		}
	}
	if f.count() != 10 {
		t.Errorf("the limit let %d requests through", f.count())
	}
}

func TestBBCoverageRefusedOnAScopedBridge(t *testing.T) {
	f := newBBFake(t)
	for _, b := range []*Bridge{f.bridge(WithSources([]string{"s1"})), f.bridge(WithSources(nil))} {
		for _, args := range []json.RawMessage{json.RawMessage(`{}`), bbArgsOf(map[string]any{"id": bbTestID}), bbArgsOf(map[string]any{"host": "Recorder A"}), json.RawMessage(`{"nonsense":1}`)} {
			_, err := b.call(context.Background(), "blackbox_get_coverage", args)
			var ce *CodedError
			if !errors.As(err, &ce) || ce.Wire != WirePermissionRequired || ce.Msg != bbScopeRefused {
				t.Errorf("%s: %v", args, err)
			}
		}
	}
	if f.count() != 0 {
		t.Fatalf("the dashboard received %d requests", f.count())
	}
}

func TestBBCoverageRefusesUnknownArgumentsAndBadIDs(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	for name, args := range map[string]json.RawMessage{
		"unknown field": json.RawMessage(`{"window":"24h"}`),
		"bad id":        json.RawMessage(`{"id":"bb-zz"}`),
		"id as number":  json.RawMessage(`{"id":3}`),
		"not an object": json.RawMessage(`[]`),
	} {
		if _, err := b.call(context.Background(), "blackbox_get_coverage", args); Code(err) != CodeInvalidArguments {
			t.Errorf("%s: %v", name, err)
		}
	}
	if f.count() != 0 {
		t.Fatalf("requests: %s", f.hitList())
	}
}

// ---- coverage and host text on the wire ----

func TestBBCoverageAnswerHoldsNoSecretAndMatchesItsSchema(t *testing.T) {
	var tool BindingTool
	for _, bt := range BindingTools() {
		if bt.Name == "blackbox_get_coverage" {
			tool = bt
		}
	}
	if tool.Name == "" {
		t.Fatal("no binding for blackbox_get_coverage")
	}
	sc := compileSchema(t, strict(tool.Output))
	f := newBBFake(t)
	f.facts = map[string]any{"firstSample": "2026-11-25T00:00:00Z", "lastSample": "2026-12-01T11:58:00Z", "sql": map[string]any{"enabled": true, "state": "ok", "lastOK": "2026-12-01T11:50:00Z"}}
	b := bbCoverageBridge(f)
	for name, args := range map[string]json.RawMessage{"overview": json.RawMessage(`{}`), "by id": bbArgsOf(map[string]any{"id": bbTestID}), "by host": bbArgsOf(map[string]any{"host": "Recorder A"})} {
		body, isErr := b.CallEnvelope(context.Background(), "blackbox_get_coverage", args)
		if isErr {
			t.Fatalf("%s: %s", name, body)
		}
		for _, bad := range bbPlanted {
			if strings.Contains(string(body), bad) {
				t.Errorf("%s: the answer holds %q", name, bad)
			}
		}
		if err := validate(t, sc, body); err != nil {
			t.Errorf("%s: the answer does not match its schema: %v\n%.600s", name, err, body)
		}
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		m["undeclared"] = 1
		raw, _ := json.Marshal(m)
		if validate(t, sc, raw) == nil {
			t.Errorf("%s: an undeclared field passed", name)
		}
		// The input schema takes id or host and nothing else.
		_ = args
	}
}

func TestBBToolsDescribeHostUTCAndRecordIDs(t *testing.T) {
	for _, def := range blackboxTools() {
		name := def["name"].(string)
		desc := def["description"].(string)
		props := def["inputSchema"].(map[string]any)["properties"].(map[string]any)
		if _, ok := props["host"]; !ok {
			t.Errorf("%s has no host argument", name)
		}
		if _, ok := props["id"]; !ok {
			t.Errorf("%s has no id argument", name)
		}
		for _, want := range []string{"UTC", "6 Blackbox calls a minute", "Example"} {
			if !strings.Contains(desc, want) {
				t.Errorf("%s: the description does not mention %q", name, want)
			}
		}
		required, _ := def["inputSchema"].(map[string]any)["required"].([]string)
		for _, r := range required {
			if r == "id" || r == "host" {
				t.Errorf("%s requires %s: exactly one of the two is chosen at run time", name, r)
			}
		}
	}
}
