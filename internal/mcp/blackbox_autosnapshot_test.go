package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox/statuscards"
)

// BL-697: blackbox_get_status (and so Code mode) lists the automatic snapshots, rebuilt from closed words.
func TestBL697StatusListsAutoSnapshots(t *testing.T) {
	raw := `{"id":"x","name":"UK-WEB-01","autoSnapshots":{"on":["low-disk","hunter2"],"items":[
		{"at":"2026-12-26T01:02:03+04:00","triggers":[{"kind":"low-disk","subject":"E"},{"kind":"SELECT 1"}],"result":"skipped","reason":"free-space-unknown"},
		{"at":"2026-12-26T01:02:03Z","triggers":[],"result":"made","name":"..\\hunter2"}]}}`
	item, err := bbWithCards(json.RawMessage(raw), statuscards.ThisPC{})
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(item.AutoSnapshots)
	want := `{"on":["low-disk"],"items":[{"at":"2026-12-25T21:02:03Z","triggers":[{"kind":"low-disk","subject":"E"}],"result":"skipped","reason":"free-space-unknown"},{"at":"2026-12-26T01:02:03Z","triggers":[],"result":"made"}]}`
	if string(out) != want {
		t.Errorf("got  %s\nwant %s", out, want)
	}
	item, _ = bbWithCards(json.RawMessage(`{"id":"x"}`), statuscards.ThisPC{})
	if b, _ := json.Marshal(item); strings.Contains(string(b), "autoSnapshots") {
		t.Error("absent must stay absent")
	}
}

// BL-697: the doctor door believes the reason only.
func TestBL697DoctorTextNamesAutoSnapshots(t *testing.T) {
	var in bbDoctorIn
	if err := json.Unmarshal([]byte(`{"autoSnapshots":{"reason":"no-space-for-one","say":"hunter2"}}`), &in); err != nil || in.AutoSnapshots == nil {
		t.Fatal(err)
	}
	res := BlackboxDoctorResult{Supported: true, Verdict: "healthy", AutoSnapshots: in.AutoSnapshots}
	if got := bbDocFormatText(res); !strings.Contains(got, "Automatic snapshots (not counted in the verdict)") {
		t.Errorf("%s", got)
	}
}
