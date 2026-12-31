package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/capture"
)

// BL-823, BL-824: the captures route reads saved results and nothing else; no method of it and no route beside it starts a capture.
func TestBBCapturesReadsSavedResults(t *testing.T) {
	dir := t.TempDir()
	old := bbCaptureStore
	bbCaptureStore = func() capture.Store { return capture.Store{Dir: dir} }
	t.Cleanup(func() { bbCaptureStore = old })
	get := func(h *handler) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.bbCaptures(rec, httptest.NewRequest(http.MethodGet, "/api/blackbox/this-pc/captures", nil))
		return rec
	}
	if rec := get(&handler{}); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no hub: status %d", rec.Code)
	}
	h := &handler{bb: newBlackboxHub(BlackboxDeps{})}

	// Nothing saved: an empty list that says how a capture is started.
	rec := get(h)
	var o capture.Overview
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &o) != nil || o.Captures == nil || len(o.Captures) != 0 || o.Network != nil ||
		!strings.Contains(o.HowToStart, "unravis-blackbox capture network") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("empty: %d %s", rec.Code, rec.Body)
	}

	at := time.Date(2026, 12, 26, 9, 30, 0, 0, time.UTC)
	lost := uint64(3)
	net := capture.SavedCapture{Schema: 1, Kind: capture.KindNetwork, ID: capture.NewID(capture.KindNetwork, at), StartedUTC: at.Format(time.RFC3339), Seconds: 30,
		State: capture.StateIncomplete, Say: "lower bound", Incomplete: []string{capture.WhyLostEvents},
		Network: &capture.NetworkBytes{Layout: "verified", LostEvents: &lost, SentBytes: 10, Programs: []capture.ProgramBytes{{Name: "w3wp.exe", SentBytes: 10}}}}
	def := capture.SavedCapture{Schema: 1, Kind: capture.KindDefender, ID: capture.NewID(capture.KindDefender, at), StartedUTC: at.Format(time.RFC3339), Seconds: 30,
		State: capture.StateAbsent, Say: "Microsoft Defender Antivirus is not installed on this PC."}
	for _, r := range []capture.SavedCapture{net, def} {
		if err := (capture.Store{Dir: dir}).Save(r, at); err != nil {
			t.Fatal(err)
		}
	}
	rec = get(h)
	o = capture.Overview{}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &o) != nil || len(o.Captures) != 2 || o.Network == nil || o.Defender == nil ||
		o.Network.Network.LostEvents == nil || *o.Network.Network.LostEvents != 3 || o.Network.Network.Programs[0].Name != "w3wp.exe" || o.Defender.State != capture.StateAbsent {
		t.Fatalf("saved: %d %s", rec.Code, rec.Body)
	}

	// The route table has the read and only the read.
	found := false
	for _, line := range strings.Split(readParityRoutesForTest(t), "\n") {
		if strings.Contains(line, "/captures") {
			found = true
			if !strings.HasPrefix(line, "GET /api/blackbox/this-pc/captures\t") {
				t.Errorf("a capture route that is not the read: %q", line)
			}
		}
	}
	if !found {
		t.Error("the captures route is not in parity-routes.txt")
	}
}

func readParityRoutesForTest(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(parityFile)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
