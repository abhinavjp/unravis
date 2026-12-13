package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// factsAnswer is what the fake app answers on the facts route: hostile text in every host-written field, and a certificate subject that the
// real route never sends (the tool must not pass one on even if a hostile or older app did).
func (f *bbFake) factsAnswer() map[string]any {
	return map[string]any{
		"start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z",
		"state": map[string]any{"state": "recording", "label": "Recording", "detail": "ubk-PLANTEDSECRET"},
		"read":  map[string]any{"files": 1, "samples": 3, "torn": 0, "dropped": []any{}, "missing": []any{}},
		"facts": map[string]any{
			"readings": 2,
			"latest": map[string]any{
				"t": "2026-12-01T10:30:00Z", "os": "Windows Server\u202e 2019\x07", "iis": "10.0", "zone": "GMT Standard Time", "dotNetRelease": 528049,
				"pendingReboot": true, "bootTime": "2026-12-01T10:05:00Z", "subject": "CN=PLANTED-SUBJECT",
				"sql":          []any{map[string]any{"instance": "MSSQLSERVER", "version": "16.0.1000.6"}},
				"services":     []any{map[string]any{"name": "W3SVC", "state": "running", "start": "auto"}},
				"certificates": []any{map[string]any{"id": "aabbccdd", "notAfter": "2026-12-10T00:00:00Z", "daysLeft": 9, "state": "ends-soon", "subject": "CN=PLANTED-SUBJECT"}},
				"unread":       []any{"certs: access denied"},
			},
			"changes": []any{
				map[string]any{"t": "2026-12-01T10:30:00Z", "what": "boot-time", "from": "2026-11-20T03:00:00Z", "to": "2026-12-01T10:05:00Z"},
				map[string]any{"t": "2026-12-01T10:30:00Z", "what": "service-state", "name": "W3SVC", "from": "stopped", "to": "running"},
			},
			"changesMore": 0,
		},
	}
}

func TestBlackboxFactsAnswersLatestAndChanges(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	got, err := b.call(context.Background(), "blackbox_get_facts", bbEventsArgs())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var out struct {
		ID       string `json:"id"`
		TimeZone string `json:"timeZone"`
		Readings int    `json:"readings"`
		Latest   struct {
			OS            string `json:"os"`
			PendingReboot bool   `json:"pendingReboot"`
			Certificates  []struct{ ID, State string }
		} `json:"latest"`
		Changes []struct {
			RecordID string `json:"recordId"`
			What     string `json:"what"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != bbTestID || out.TimeZone != "UTC" || out.Readings != 2 || !out.Latest.PendingReboot || len(out.Latest.Certificates) != 1 || out.Latest.Certificates[0].State != "ends-soon" {
		t.Errorf("answer = %s", raw)
	}
	if strings.ContainsAny(out.Latest.OS, "\u202e\x07") {
		t.Errorf("control and direction characters kept in %q", out.Latest.OS)
	}
	if len(out.Changes) != 2 || !strings.HasPrefix(out.Changes[0].RecordID, bbTestID+":fact:2026-12-01T10:30:00Z:") || out.Changes[0].RecordID == out.Changes[1].RecordID {
		t.Errorf("record ids: %+v", out.Changes)
	}
	// Nothing the tool does not name is passed on: a certificate subject or the state's detail text never reaches the answer.
	for _, bad := range []string{"PLANTED-SUBJECT", "ubk-PLANTEDSECRET", "CN=", `"detail"`} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("answer contains %q: %s", bad, raw)
		}
	}
	if body := f.bodies["POST /api/blackbox/"+bbTestID+"/facts"]; !strings.Contains(body, `"start":"2026-12-01T10:00:00Z"`) || !strings.Contains(body, `"end":"2026-12-01T11:00:00Z"`) {
		t.Errorf("request body to the app: %s", body)
	}
}

func TestBlackboxFactsCapsAndRefusesWrongInput(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	for name, args := range map[string]json.RawMessage{
		"25 hours":      bbArgsOf(map[string]any{"id": bbTestID, "start": "2026-12-01T10:00:00Z", "end": "2026-12-02T11:00:01Z"}),
		"unknown field": bbArgsOf(map[string]any{"id": bbTestID, "start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z", "path": "x"}),
		"no start":      bbArgsOf(map[string]any{"id": bbTestID, "end": "2026-12-01T11:00:00Z"}),
		"no id or host": bbArgsOf(map[string]any{"start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z"}),
		"local time":    bbArgsOf(map[string]any{"id": bbTestID, "start": "2026-12-01T10:00:00", "end": "2026-12-01T11:00:00Z"}),
	} {
		if _, err := b.call(context.Background(), "blackbox_get_facts", args); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if n := f.count(); n != 0 {
		t.Errorf("the app was called %d times for refused input", n)
	}
}

func TestBlackboxFactsListCapsAndNoReading(t *testing.T) {
	l := &BlackboxFactsLatest{}
	for i := 0; i < 300; i++ {
		l.Services = append(l.Services, BlackboxFactsService{Name: "s"})
		l.Certificates = append(l.Certificates, BlackboxFactsCert{ID: "x"})
		l.SQL = append(l.SQL, BlackboxFactsSQL{Instance: "i"})
		l.Unread = append(l.Unread, "u")
	}
	c := bbCleanFactsLatest(l)
	if len(c.Services) != bbFactsMaxServices || len(c.Certificates) != bbFactsMaxCerts || len(c.SQL) != bbFactsMaxSQL || len(c.Unread) != bbFactsMaxUnread {
		t.Errorf("caps: %d %d %d %d", len(c.Services), len(c.Certificates), len(c.SQL), len(c.Unread))
	}
	if bbCleanFactsLatest(nil) != nil {
		t.Error("no reading must stay null")
	}
}
