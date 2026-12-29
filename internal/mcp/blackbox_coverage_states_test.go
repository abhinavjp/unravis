package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
)

// BL-1177: through the tool itself: every data type has its state and a sentence, every SQL kind stays listed, and the settings that are off or
// the rights that are missing are named, for the recorder on this PC (whose settings the app sends) and for another server (whose it cannot).
func TestBL1177CoverageDetailGivesEveryCollectionAState(t *testing.T) {
	total := len(coverage.SQLKindStates(coverage.SQLKindInput{}))
	for _, c := range []struct {
		name   string
		pc     map[string]any
		series map[string]any
		want   map[string]string
		std    string // state of a kind every profile records
		extra  string // state of a kind only a profile adds
	}{
		{
			name: "this PC, all down",
			pc: map[string]any{"sqlInstalled": false, "sqlState": "not-installed", "redisState": "down", "mongoState": "denied",
				"settings": map[string]any{"sql": map[string]any{"profile": "standard"}, "collectors": map[string]any{"web.iislog": map[string]any{"on": false}}}},
			series: map[string]any{"notRead": []any{"redis", "mongo"}, "groups": []any{map[string]any{"group": "redis", "read": 9}, map[string]any{"group": "http", "read": 0}}},
			want: map[string]string{"redis": "service_unavailable/cannot_connect/", "mongo": "insufficient_permissions//mongo read-only user", "iis_log": "disabled//web.iislog",
				"extra_counters": "disabled//counters.extra", "queue": "no_data//", "sql": "service_unavailable/not_installed/", "host_config": "stale_or_failed/stale/"},
			std: "service_unavailable", extra: "disabled",
		},
		{
			name:   "another server, web service stopped, Redis not read",
			series: map[string]any{"notRead": []any{"redis"}, "w3svc": float64(blackbox.ServiceStopped), "groups": []any{map[string]any{"group": "events", "read": 0}}},
			want: map[string]string{"redis": "service_unavailable/unknown/", "iis_log": "service_unavailable/stopped/", "queue": "service_unavailable/stopped/",
				"services": "observed//", "mongo": "no_data//", "events": "no_data//", "sql": "service_unavailable/unknown/"},
			std: "service_unavailable", extra: "service_unavailable",
		},
		{
			name:   "another server without IIS",
			series: map[string]any{"notHere": []any{"iis_log", "queue"}},
			want:   map[string]string{"iis_log": "service_unavailable/not_installed/", "queue": "service_unavailable/not_installed/"},
			std:    "service_unavailable", extra: "service_unavailable",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newBBFake(t)
			f.pcExtra = c.pc
			base := bbSeriesAt(f, []time.Duration{time.Hour, time.Minute}, []time.Duration{30 * time.Second})
			f.seriesFn = func(req map[string]any) map[string]any {
				s := base(req)
				s["sql"] = map[string]any{"samples": 0}
				for k, v := range c.series {
					if k == "w3svc" {
						s["lines"] = append(s["lines"].([]any), map[string]any{"key": "services.W3SVC.state", "group": "services", "label": "x", "unit": "state",
							"points": [][]float64{{bbMs(bbClock.Add(-20 * time.Second)), v.(float64), 1, 4}}})
						continue
					}
					s[k] = v
				}
				return s
			}
			out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
			seen := map[string]bool{}
			for _, x := range out["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
				m := x.(map[string]any)
				typ := m["type"].(string)
				seen[typ] = true
				str := func(k string) string { s, _ := m[k].(string); return s }
				if str("state") == "" || str("say") == "" {
					t.Errorf("%s: no state or say: %v", typ, m)
				}
				if want, ok := c.want[typ]; ok {
					if got := str("state") + "/" + str("stateReason") + "/" + str("setting") + str("missing"); got != want {
						t.Errorf("%s: %s, want %s (%s)", typ, got, want, str("say"))
					}
				}
				if typ == "redis" && c.series["notRead"] != nil && m["rows"] != float64(0) {
					t.Errorf("blocks that only say Redis could not be read are no readings: %v", m["rows"])
				}
				if typ != "sql" {
					continue
				}
				kinds := m["kinds"].([]any)
				if len(kinds) != total || m["rows"] != float64(0) {
					t.Fatalf("%d SQL kinds, want all %d; rows %v", len(kinds), total, m["rows"])
				}
				for _, k := range kinds {
					k := k.(map[string]any)
					want := map[any]string{coverage.StandardSQLKinds()[0]: c.std, "qhash": c.extra, "blocking": c.extra}[k["kind"]]
					if k["rows"] != float64(0) || want != "" && k["state"] != want || (k["state"] == "disabled") != (k["setting"] != nil) {
						t.Errorf("%v, want %s", k, want)
					}
				}
			}
			for _, typ := range coverage.DetailTypes() {
				if !seen[typ] {
					t.Errorf("%s is not listed", typ)
				}
			}
			raw, _ := json.Marshal(out)
			bbCovNoLeak(t, c.name, string(raw))
		})
	}
}

// The overview holds rows it cannot show: recorded_not_exposed, not "no record of this kind".
func TestBL1177CoverageOverviewSaysRecordedNotExposed(t *testing.T) {
	last := bbClock.Add(-30 * time.Second)
	it := BlackboxItem{ID: bbTestID, Facts: &BlackboxFacts{FirstSample: &last, LastSample: &last, SQL: &BlackboxSQL{Enabled: true, State: "on", LastOK: &last}}}
	for _, d := range bbCoverageOverview(bbClock, it).DataTypes {
		if d.Type == bbTypeSQL && d.State != "recorded_not_exposed" {
			t.Errorf("sql in the overview: %s (%s)", d.State, d.Say)
		}
	}
}

// BL-1178: clumsy input to blackbox_get_suspects: refused before any request, with words that say what to give instead.
func TestBL1178SuspectsRefusesClumsyInput(t *testing.T) {
	const a, b = "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z"
	for name, c := range map[string]struct {
		args map[string]any
		say  []string
	}{
		"no window":         {map[string]any{"id": bbTestID}, []string{"start"}},
		"a bad time":        {map[string]any{"id": bbTestID, "start": "yesterday", "end": b}, []string{"start", "RFC3339"}},
		"no zone":           {map[string]any{"id": bbTestID, "start": "2026-12-01T10:00:00", "end": b}, []string{"start", "zone"}},
		"from after to":     {map[string]any{"id": bbTestID, "start": b, "end": a}, []string{"end after start"}},
		"an empty window":   {map[string]any{"id": bbTestID, "start": a, "end": a}, []string{"end after start"}},
		"too long":          {map[string]any{"id": bbTestID, "start": "2026-11-29T10:00:00Z", "end": b}, []string{"24 hours"}},
		"half a comparison": {map[string]any{"id": bbTestID, "start": a, "end": b, "compareStart": "2026-12-01T08:00:00Z"}, []string{"compareEnd", "go together"}},
		"overlapping":       {map[string]any{"id": bbTestID, "start": a, "end": b, "compareStart": "2026-12-01T09:30:00Z", "compareEnd": "2026-12-01T10:30:00Z"}, []string{"not overlapping"}},
		"a malformed id":    {map[string]any{"id": "box-1", "start": a, "end": b}, []string{"blackbox_get_status"}},
		"no target":         {map[string]any{"start": a, "end": b}, []string{"blackbox_get_status", "host"}},
	} {
		f := newBBFake(t)
		_, err := bbCoverageBridge(f).call(t.Context(), "blackbox_get_suspects", bbArgsOf(c.args))
		if Code(err) != CodeInvalidArguments || f.count() != 0 {
			t.Errorf("%s: %v after %d requests", name, err, f.count())
			continue
		}
		for _, w := range c.say {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q does not say %q", name, err, w)
			}
		}
	}
	f := newBBFake(t)
	_, err := bbCoverageBridge(f).call(t.Context(), "blackbox_get_suspects", bbArgsOf(map[string]any{"id": bbOtherID, "start": a, "end": b}))
	if err == nil || !strings.Contains(err.Error(), "blackbox_get_status") {
		t.Errorf("an unknown id: %v has no next step", err)
	}
}

// A Blackbox that cannot be read is said in fixed words with the next step, never with the app's own text.
func TestBL1178UnreadableBlackboxNamesTheNextStep(t *testing.T) {
	for name, c := range map[string]struct{ body, code, say string }{
		"service down":   {`{"error":"PLANTED","reason":"timeout","state":{"state":"unreachable"}}`, CodeBackendUnavailable, "Blackbox service is running"},
		"refused key":    {`{"error":"PLANTED","reason":"key","state":{"state":"unreachable"}}`, CodeBackendUnavailable, "Type the key again"},
		"busy":           {`{"error":"PLANTED","reason":"busy","state":{"state":"unreachable"}}`, CodeBusy, "Try again in a minute"},
		"never recorded": {`{"error":"PLANTED","reason":"not-found","state":{"state":"not-found"}}`, CodeBackendUnavailable, "blackbox_get_status"},
	} {
		err := bbReadFailure(bbTestID, 422, []byte(c.body))
		if Code(err) != c.code || !strings.Contains(err.Error(), c.say) || strings.Contains(err.Error(), "PLANTED") {
			t.Errorf("%s: %s %v", name, Code(err), err)
		}
	}
	if err := bbReadFailure(bbTestID, 422, []byte(`{"reason":"bad-spec"}`)); err != nil {
		t.Errorf("another refusal keeps the bridge's words: %v", err)
	}
}
