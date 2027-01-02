package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// bundlePC answers the support bundle and records what it was asked.
type bundlePC struct {
	fixFakePC
	calls int
	out   blackbox.BundleOutcome
	err   error
}

func (b *bundlePC) Bundle(context.Context) (blackbox.BundleOutcome, error) {
	b.calls++
	return b.out, b.err
}

// BL-AUD-086: POST /api/blackbox/this-pc/doctor/bundle saves the support bundle and answers only where the zip is, its size and
// its file count; the body is ignored, a refusal keeps the recorder's reason, and another change running is 409.
func TestBBDoctorBundleRoute(t *testing.T) {
	pc := &bundlePC{out: blackbox.BundleOutcome{Path: "/rec/snapshots/web-a-bundle.zip", Manifest: "/rec/snapshots/web-a-bundle.manifest.json", ZipBytes: 42, Files: 3, SHA256: "ab"}}
	h := newFixTestHandler(BlackboxDeps{ThisPC: pc})
	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/bundle", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.bbBundle(rec, req)
		return rec
	}
	rec := post(`{"since":"7d","out":"..\\x"}`)
	if rec.Code != http.StatusOK || pc.calls != 1 {
		t.Fatalf("status %d, calls %d: %s", rec.Code, pc.calls, rec.Body)
	}
	raw, _ := io.ReadAll(rec.Body)
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got["path"] != "/rec/snapshots/web-a-bundle.zip" || got["zipBytes"] != float64(42) || got["files"] != float64(3) {
		t.Fatalf("the answer holds more or other than path, size and file count: %s", raw)
	}

	pc.err = &blackbox.ThisPCError{Reason: blackbox.ReasonDeclined, Message: "You did not approve it."}
	if rec := post(""); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"reason":"declined"`) {
		t.Fatalf("declined: %d %s", rec.Code, rec.Body)
	}

	h.bb.pcMu.Lock()
	rec = post("")
	h.bb.pcMu.Unlock()
	if rec.Code != http.StatusConflict || pc.calls != 2 {
		t.Fatalf("busy: %d calls %d", rec.Code, pc.calls)
	}
}
