package server

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

// BL-612 (owner report 2026-11-26): an IIS file was loaded into a case and the investigation timeline showed no IIS lane. The lane is always in
// the answer; what was missing was the reason it was empty. These tests pin every way the lane can be empty to a reason.

// seedIISRule imports IIS events under the given time zone rule and host label, so a test can pick a rule the lane does not confirm.
func seedIISRule(t *testing.T, store casestore.Store, caseID, rule, host string, evs []evidence.Event) casestore.ImportRecord {
	t.Helper()
	c, err := store.Open(context.Background(), casestore.CaseID(caseID))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	events := make([]evidence.Event, len(evs))
	copy(events, evs)
	for i := range events {
		line := int64(i + 2)
		events[i].Source = "iis-w3c"
		events[i].Line = line
		events[i].EvidenceID = evidence.EventID(caseID, "iis-w3c", "u_ex.log", line, 0)
	}
	run := func(r io.Reader, emit func(evidence.Event) error) (importer.Report, error) {
		rep := importer.Report{Importer: "iis-w3c"}
		if _, err := io.Copy(io.Discard, r); err != nil {
			return rep, err
		}
		for _, ev := range events {
			rep.Rows++
			if err := emit(ev); err != nil {
				return rep, err
			}
			rep.Emitted++
		}
		return rep, nil
	}
	res, err := c.Import(context.Background(), casestore.ImportMeta{Importer: "iis-w3c", FileName: "u_ex.log", HostLabel: host, TZRule: rule, AckGating: true, AckText: "ack"},
		strings.NewReader("body"), run)
	if err != nil {
		t.Fatal(err)
	}
	return res.Record
}

// A host-local file with no host label has no confirmed rule: the lane is there, switched off, and says why (path 2 of OPS-F2).
func TestBL612HostLocalFileWithNoHostLabelSaysTheClockIsUnconfirmed(t *testing.T) {
	forEachTracingStore(t, func(t *testing.T, e *caseEnv, id string) {
		seedIISRule(t, e.store, id, clock.RuleHostLocal, "", tracingEvents(3))
		res := e.json(http.MethodPost, tracingPath(id), tracingBody(""))
		var out tracingResponse
		decodeBody(t, res, &out)
		l := tracingLaneOf(t, out, "iis")
		if l.State != "clock-unchecked" || l.Disabled != tracingDisabledTZ || l.Reason != tracingClockMsg {
			t.Errorf("iis lane = %q %q %q", l.State, l.Disabled, l.Reason)
		}
	})
}

// A request with no duration is still counted by the lane, so a file of point events is not the cause (path 1 of OPS-F2 is the timeline
// route, not this lane builder).
func TestBL612PointEventsWithNoDurationAreStillCounted(t *testing.T) {
	forEachTracingStore(t, func(t *testing.T, e *caseEnv, id string) {
		evs := tracingEvents(5)
		for i := range evs {
			evs[i].End = evs[i].Start // a point: no length
		}
		seedIISRule(t, e.store, id, clock.RuleUTCField, "web-a", evs)
		body := `{"incident":{"start":"2001-02-03T04:00:00Z","end":"2001-02-03T05:00:00Z"}}`
		res := e.json(http.MethodPost, tracingPath(id), body)
		var out tracingResponse
		decodeBody(t, res, &out)
		l := tracingLaneOf(t, out, "iis")
		if l.State != "events" || l.Scanned != 5 {
			t.Errorf("iis lane = %q scanned %d, want events 5", l.State, l.Scanned)
		}
	})
}

// Files that sit outside the window give an empty lane, never events (path 4 of OPS-F2).
func TestBL612FilesOutsideTheWindowAreNotEvents(t *testing.T) {
	forEachTracingStore(t, func(t *testing.T, e *caseEnv, id string) {
		seedIISRule(t, e.store, id, clock.RuleUTCField, "web-a", tracingEvents(5))
		body := `{"incident":{"start":"2030-01-01T00:00:00Z","end":"2030-01-01T01:00:00Z"}}`
		res := e.json(http.MethodPost, tracingPath(id), body)
		var out tracingResponse
		decodeBody(t, res, &out)
		l := tracingLaneOf(t, out, "iis")
		// This import carries no coverage range, so the lane reads none-seen; with a range the lane reads out-of-range (see internal/clisrv/cases_lanes_test.go).
		if l.State != "none-seen" && l.State != "out-of-range" {
			t.Fatalf("a window with no file in it: lane state %q", l.State)
		}
	})
}

// The reason of an empty lane, by cause, and in the order of importance.
func TestEmptyLaneReasonNamesEveryCause(t *testing.T) {
	cappedIIS := tracingSelection{Capped: []tracingRef{{SourceID: "cs_9", Label: "u_ex.log", Capped: true}}, Importers: map[string][]string{"cs_9": {"iis-w3c"}}, KindOf: map[string]string{}}
	cappedSQLTag := tracingSelection{Capped: []tracingRef{{SourceID: "cs_8", Label: "q.xel", Capped: true}}, Importers: map[string][]string{}, KindOf: map[string]string{"cs_8": "sql-xel"}}
	setAside := tracingSelection{SetAside: map[string]int{"iis": 1}}
	cases := []struct {
		name string
		key  string
		src  laneSources
		sel  tracingSelection
		code string
	}{
		{"capped web-server file", "iis", laneSources{}, cappedIIS, tracingReasonCapped},
		{"capped database tag", "sql", laneSources{}, cappedSQLTag, tracingReasonCapped},
		{"capped file of the other lane says nothing", "sql", laneSources{}, cappedIIS, ""},
		{"set aside import the default call did not list", "iis", laneSources{}, setAside, tracingReasonSkipped},
		{"never imported wins over the cap", "iis", laneSources{notImported: map[string]int{"iis": 1}}, cappedIIS, tracingReasonNotImported},
		{"nothing known", "iis", laneSources{}, tracingSelection{}, ""},
	}
	for _, c := range cases {
		code, text := emptyLaneReason(c.key, c.src, c.sel)
		if code != c.code || (code != "" && text == "") || (code == "" && text != "") {
			t.Errorf("%s: code %q text %q, want code %q", c.name, code, text, c.code)
		}
	}
}
