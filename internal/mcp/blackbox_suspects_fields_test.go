package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/correlate"
)

// BL-1178: the reason code of a suspect that cannot be told, and the count of readings behind a cut evidence list, reach the tool's
// answer as the app sent them; a list this reader cuts itself is said to be cut.
func TestSuspectsCarryTheReasonCodeAndSayWhenEvidenceWasCut(t *testing.T) {
	var many []any
	for range bbSuspectsMaxEvidence + 3 {
		many = append(many, map[string]any{"t": "2026-12-01T10:05:00Z", "collection": "host", "say": "A disk transfer took 80 ms on average."})
	}
	f := newBBFake(t)
	f.suspects = map[string]any{"start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z", "compareStart": "2026-12-01T09:00:00Z", "compareEnd": "2026-12-01T10:00:00Z",
		"state": map[string]any{"state": "recording", "label": "Recording"}, "read": map[string]any{}, "links": []any{}, "ruledOut": []any{},
		"suspects": []any{
			map[string]any{"id": "webRequests", "title": "Web requests", "verdict": "named", "why": "w", "evidence": many[:8], "evidenceTotal": 40, "evidenceCut": true, "collections": []any{"http", "iisLog"}},
			map[string]any{"id": "redis", "title": "Redis was slow", "verdict": "cannot_tell", "why": "w", "reason": correlate.ReasonNotRecorded, "evidence": []any{}, "evidenceTotal": 0, "evidenceCut": false, "collections": []any{"redis"}},
			map[string]any{"id": "hostDisk", "title": "Disks", "verdict": "named", "why": "from an older app: no count, a long list", "evidence": many, "collections": []any{"host"}},
		}}
	res, err := bbCoverageBridge(f).call(t.Context(), "blackbox_get_suspects", bbArgsOf(map[string]any{"id": bbTestID, "start": "2026-12-01T10:00:00Z", "end": "2026-12-01T11:00:00Z"}))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	var got struct {
		Suspects []BlackboxSuspect `json:"suspects"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || len(got.Suspects) != 3 {
		t.Fatalf("%v: %s", err, raw)
	}
	web, redis, disk := got.Suspects[0], got.Suspects[1], got.Suspects[2]
	if web.Reason != "" || web.EvidenceTotal != 40 || !web.EvidenceCut || len(web.Evidence) != 8 {
		t.Errorf("webRequests = %+v", web)
	}
	if redis.Reason != correlate.ReasonNotRecorded || redis.EvidenceTotal != 0 || redis.EvidenceCut || !strings.Contains(string(raw), `"evidenceCut":false`) {
		t.Errorf("redis = %+v", redis)
	}
	if len(disk.Evidence) != bbSuspectsMaxEvidence || !disk.EvidenceCut || disk.EvidenceTotal != len(many) {
		t.Errorf("hostDisk = %d readings, total %d, cut %v", len(disk.Evidence), disk.EvidenceTotal, disk.EvidenceCut)
	}
}

// The tool description is the help: it names every reason code of the engine, the count of suspects and the two evidence fields.
func TestSuspectsToolDescriptionNamesEveryReasonCode(t *testing.T) {
	desc := ""
	for _, tool := range allTools() {
		if tool["name"] == "blackbox_get_suspects" {
			desc, _ = tool["description"].(string)
		}
	}
	for _, w := range append([]string{"The 16 suspects", "web requests", "evidenceTotal", "evidenceCut", "reason (only when cannot_tell"}, correlate.Reasons()...) {
		if !strings.Contains(desc, w) {
			t.Errorf("the description does not say %q", w)
		}
	}
	if len(correlate.IDs()) != 16 {
		t.Errorf("the engine has %d suspects: say that number in the description test above", len(correlate.IDs()))
	}
}

// The events tool passes each row's first and last time on, in UTC.
func TestEventsCarryTheFirstAndLastTimeOfEachRow(t *testing.T) {
	f := newBBFake(t)
	res, err := bbCoverageBridge(f).call(t.Context(), "blackbox_get_events", bbEventsArgs())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	if !strings.Contains(string(raw), `"firstAt":"2026-12-01T10:05:00Z"`) || !strings.Contains(string(raw), `"lastAt":"2026-12-01T10:40:00Z"`) {
		t.Fatalf("eventIds = %s", raw)
	}
}
