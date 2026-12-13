package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/tracingview"
)

func suspectsPath(id string) string { return fmt.Sprintf("/api/cases/%s/suspects", id) }

// GAP-09: the route takes the body of /tracing, refuses what /tracing refuses (with the same words), and answers the verdicts, not the bars.
func TestSuspectsRouteAnswersVerdictsAndRefusesLikeTracing(t *testing.T) {
	forEachTracingStore(t, func(t *testing.T, e *caseEnv, id string) {
		imp := seedTracingImport(t, e.store, id, "iis-w3c", "a.log", tracingEvents(3))
		seedTracingTag(t, e.store, id, casestore.SourceTag{Kind: "iis", Label: "web-a logs", ImportID: imp.ID})

		res := e.json(http.MethodPost, fmt.Sprintf("/api/cases/%s/suspects", id), tracingBody(""))
		if res.Code != http.StatusOK {
			t.Fatalf("suspects = %d %s", res.Code, res.Body)
		}
		var got tracingview.Answer
		decodeBody(t, res, &got)
		if got.CaseID != id {
			t.Errorf("caseId = %q, want %q", got.CaseID, id)
		}
		if got.CatalogueTotal != tracingview.CatalogueTotal || len(got.Suspects) == 0 || len(got.Suspects) > got.CatalogueTotal {
			t.Errorf("answered %d verdicts, the catalogue holds %d", len(got.Suspects), got.CatalogueTotal)
		}
		if len(got.Lanes) == 0 {
			t.Errorf("the lane states are missing, so a reader cannot see what the verdicts stand on")
		}
		if strings.Contains(res.Body.String(), `"buckets":[`) || strings.Contains(res.Body.String(), `"events":[`) {
			t.Errorf("the answer repeats the bars or the events of the lanes")
		}

		// A request the tracing route refuses is refused here with the same status and words.
		for name, body := range map[string]string{
			"no window":     `{}`,
			"unknown field": `{"route":"/x",` + tracingWindowBody + `}`,
			"bad source id": tracingBody(`"sourceIds":["  "]`),
		} {
			want := e.json(http.MethodPost, tracingPath(id), body)
			have := e.json(http.MethodPost, suspectsPath(id), body)
			if have.Code != want.Code || have.Body.String() != want.Body.String() {
				t.Errorf("%s: suspects answered %d %s, tracing answered %d %s", name, have.Code, have.Body, want.Code, want.Body)
			}
			if have.Code != http.StatusBadRequest {
				t.Errorf("%s: status %d, want 400", name, have.Code)
			}
		}
		// Only POST; and an unknown case is the same 404 as tracing gives.
		if res := e.json(http.MethodGet, suspectsPath(id), ""); res.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET = %d, want 405", res.Code)
		}
		want := e.json(http.MethodPost, tracingPath("zzzzzzzzzzzzzzzzzzzzzzzzzz"), tracingBody(""))
		have := e.json(http.MethodPost, suspectsPath("zzzzzzzzzzzzzzzzzzzzzzzzzz"), tracingBody(""))
		if have.Code != want.Code || have.Body.String() != want.Body.String() {
			t.Errorf("unknown case: suspects answered %d %s, tracing answered %d %s", have.Code, have.Body, want.Code, want.Body)
		}
		// No token, no answer.
		req := httptest.NewRequest(http.MethodPost, suspectsPath(id), strings.NewReader(tracingBody("")))
		req.Header.Set("Content-Type", "application/json")
		if res := e.serve(req); res.Code != http.StatusUnauthorized {
			t.Errorf("no token = %d, want 401", res.Code)
		}
	})
}
