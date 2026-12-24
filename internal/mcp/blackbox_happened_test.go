package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// BL-1067: the tool sends the chart's own series request, reads it after the list, and repeats no recorded note text. The sentences themselves are checked against the screen's in internal/blackboxwords.
func TestBlackboxHappenedReadsTheScreensWords(t *testing.T) {
	f := newBBFake(t)
	got, err := f.bridge().call(context.Background(), "blackbox_get_happened", bbEventsArgs())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var res struct {
		HostName string `json:"hostName"`
		Screen   struct {
			RecordedSpan string `json:"recordedSpan"`
			Items        []struct {
				Title string `json:"title"`
			} `json:"items"`
		} `json:"screen"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	if res.HostName != "Recorder A" || len(res.Screen.Items) == 0 || res.Screen.RecordedSpan != "Recorded from 2026-11-27 00:00 UTC to 2026-12-01 11:58 UTC." {
		t.Errorf("answer: %s", raw)
	}
	// Planted in a note's detail and in the names of unread files. The state sentence is the app's own and is on the screen, so it stays.
	for _, planted := range []string{"changed ", "ProgramData", "a.bin"} {
		if strings.Contains(string(raw), planted) {
			t.Errorf("the answer repeats %q: %s", planted, raw)
		}
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/blackbox/"+bbTestID+"/series"]), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["shape"] != "m4" || sent["width"] != float64(600) || sent["viewLines"] != true {
		t.Errorf("series body: %v", sent)
	}
	if _, err := f.bridge().call(context.Background(), "blackbox_get_happened", bbArgsOf(map[string]any{"id": bbTestID, "start": "2026-12-01T00:00:00Z", "end": "2026-12-08T00:00:01Z"})); err == nil {
		t.Error("a window over 7 days was accepted")
	}
}
