package cmdtree

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"api-audit-explorer/internal/locator"
)

// GAP-11 (BL-953): the local checks of `cases tracing|suspects|timeline` run before any call, the zoom is read as FROM:TO, and the tables say
// what the answer says (the real route runs in internal/clisrv/cases_timeline_test.go).

func TestCasesTimelineLocalChecksBeforeAnyCall(t *testing.T) {
	o := newOwner(t, nil)
	_ = os.Remove(locator.FilePath(o.runDir, false))
	id := "abcdefghijklmnopqrstuvwxyz"
	for name, args := range map[string][]string{
		"bad id":       {"cases", "tracing", "nope"},
		"from alone":   {"cases", "suspects", id, "--from", "2026-12-01T06:00:00Z"},
		"zoom shape":   {"cases", "tracing", id, "--zoom", "5"},
		"zoom order":   {"cases", "tracing", id, "--zoom", "9:3"},
		"zoom letters": {"cases", "tracing", id, "--zoom", "a:b"},
		"no zoom here": {"cases", "suspects", id, "--zoom", "1:3"},
	} {
		r := o.run(append(args, "--json")...)
		if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestCasesZoomIsFromColonTo(t *testing.T) {
	z, err := parseZoom("10:30")
	if err != nil || z["from"] != 10 || z["to"] != 30 {
		t.Fatalf("%v %v", z, err)
	}
	for _, bad := range []string{"", "3", "3:3", "4:2", "-1:4", "1:x", "1:2:3"} {
		if _, err := parseZoom(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestCasesTimelineTables(t *testing.T) {
	var b bytes.Buffer
	tracing := `{"window":{"start":"2026-12-01T06:00:00Z","end":"2026-12-01T07:00:00Z","bucketSeconds":60,"defaulted":false},
"lanes":[{"key":"iis","state":"events","why":"","total":120},{"key":"sql","state":"empty","why":"No file was imported for this source.","total":0}],
"bars":[{"lane":"iis","index":0,"at":"2026-12-01T06:00:00Z","count":60,"errors":2,"p95Ms":120,"complete":true},{"lane":"iis","index":1,"at":"2026-12-01T06:01:00Z","count":0,"complete":false}],
"zoom":{"from":0,"to":2,"bars":60},"truncated":true,"sourceNotes":[],"warnings":["a warning"]}`
	if err := casesTracingTable(&b, []byte(tracing)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Zoom: bars 0 up to 2 of 60", "No file was imported", "not read in full", "cut at the app's read limits", "a warning"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("tracing table lacks %q:\n%s", want, b.String())
		}
	}
	b.Reset()
	suspects := `{"window":{"start":"2026-12-01T06:00:00Z","end":"2026-12-01T07:00:00Z","bucketSeconds":60},
"suspects":[{"id":"s1","title":"The web tier","colour":"orange","result":"consistent","why":"It rose.","check":"Look at the pool.","rank":1},{"id":"s2","title":"The disk","colour":"green","result":"ruled out","why":"No reading.","check":"X","rank":2}],
"counts":{"red":0,"orange":1,"grey":0,"green":1},"lanes":[{"key":"iis","state":"events","total":5}],"warnings":[]}`
	if err := casesSuspectsTable(&b, []byte(suspects)); err != nil {
		t.Fatal(err)
	}
	if s := b.String(); !strings.Contains(s, "Orange (consistent) 1") || !strings.Contains(s, "Check: Look at the pool.") || strings.Contains(s, "Check: X") {
		t.Errorf("suspects table:\n%s", s)
	}
	b.Reset()
	timeline := `{"window":{"start":"2026-12-01T06:00:00Z","end":"2026-12-01T07:00:00Z","bucketSeconds":0},
"timeline":{"enabled":false,"reason":"The timeline needs two sources.","sources":[{"name":"iis","hosts":["h1"],"validated":false,"files":1}],"unlisted":3},"rows":[],"truncated":false}`
	if err := casesTimelineTable(&b, []byte(timeline)); err != nil {
		t.Fatal(err)
	}
	if s := b.String(); !strings.Contains(s, "The timeline is off: The timeline needs two sources.") || !strings.Contains(s, "time zone rule not checked") || !strings.Contains(s, "3 events read") {
		t.Errorf("timeline table:\n%s", s)
	}
}
