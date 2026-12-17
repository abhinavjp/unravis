package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// GAP-25: discover_scan against a fake dashboard. The real routes run in internal/server/discover_mcp_test.go.

const dsTestScan = "0123456789abcdef0123456789abcdef"

type dsFake struct {
	t         *testing.T
	srv       *httptest.Server
	mu        sync.Mutex
	hits      []string
	supported bool
	startCode int    // the status of POST /scans; 0 means 202
	running   int    // how many GETs answer "running" first
	forever   bool   // never finish
	body      string // the finished scan
	// cancelBody is what a scan that was running forever answers once it has been cancelled with ?keep=1 ("" means a cancelled scan with no findings).
	cancelBody  string
	stuck       bool // a cancel does not stop the scan
	cancelled   bool
	deleteFails int // how many forgetting DELETEs (without ?keep=1) answer 500 first
}

func newDsFake(t *testing.T, body string) *dsFake {
	f := &dsFake{t: t, supported: true, body: body}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *dsFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	hit := r.Method + " " + r.URL.Path
	if r.URL.RawQuery != "" {
		hit += "?" + r.URL.RawQuery
	}
	f.hits = append(f.hits, hit)
	switch r.Method + " " + r.URL.Path {
	case "GET /api/discover/capabilities":
		_, _ = fmt.Fprintf(w, `{"supported":%v,"elevated":false,"os":"windows"}`, f.supported)
	case "POST /api/discover/scans":
		if f.startCode != 0 {
			w.WriteHeader(f.startCode)
			_, _ = fmt.Fprint(w, `{"reason":"scan-busy","message":"internal detail PLANTED-SECRET C:\\Secret"}`)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintf(w, `{"scanId":%q}`, dsTestScan)
	case "GET /api/discover/scans/" + dsTestScan:
		if f.cancelled && !f.stuck {
			if f.cancelBody != "" {
				_, _ = fmt.Fprint(w, f.cancelBody)
				return
			}
			_, _ = fmt.Fprint(w, `{"state":"cancelled","findings":[],"gaps":[],"host":{"label":"local"},"progress":[{"detector":"iis","state":"failed"}]}`)
			return
		}
		if f.forever || f.running > 0 {
			f.running--
			_, _ = fmt.Fprint(w, `{"state":"running","findings":[],"gaps":[],"host":{"label":"local"},"progress":[{"detector":"iis","state":"running"}]}`)
			return
		}
		_, _ = fmt.Fprint(w, f.body)
	case "DELETE /api/discover/scans/" + dsTestScan:
		if r.URL.Query().Get("keep") == "1" {
			f.cancelled = true
		} else if f.deleteFails > 0 {
			f.deleteFails--
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(404)
	}
}

func (f *dsFake) bridge(opts ...Option) *Bridge {
	b := newBridge(fixed(f.srv.URL), f.srv.Client(), opts...)
	b.cs = &csLimit{}
	b.ds = &csLimit{}
	return b
}

func (f *dsFake) hitList() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.hits, ",")
}

func dsFast(t *testing.T) {
	oldPoll, oldWait, oldCancel := dsPollEvery, dsMaxWait, dsCancelWait
	dsPollEvery, dsMaxWait, dsCancelWait = time.Millisecond, 30*time.Millisecond, 30*time.Millisecond
	t.Cleanup(func() { dsPollEvery, dsMaxWait, dsCancelWait = oldPoll, oldWait, oldCancel })
}

const dsDone = `{"state":"done","complete":true,"elevated":false,"host":{"label":"local","aliases":["PLANTED-MACHINE-NAME"]},
"findings":[
{"id":"abcd1234","detector":"iis","kind":"log-set","display":"IIS site Shop \u202e PLANTED-HOSTILE","shows":"discover.iis.shows","confidence":90,"sizeBytes":3145728,"files":12,"oldest":"2026-12-01T00:00:00Z","newest":"2026-12-02T00:00:00Z","needsAdmin":false,"cost":"small","verified":true},
{"id":"abcd1235","detector":"redis","kind":"log-file","display":"Redis log","shows":"discover.redis.shows","confidence":70,"sizeBytes":100,"files":1,"needsAdmin":true,"cost":"small","verified":false,"unreadable":"discover.cannotopen.shows"},
{"id":"abcd1236","detector":"mongo","kind":"log-file","display":"Mongo log","shows":"discover.mongo.shows","confidence":70,"sizeBytes":0,"files":1,"cost":"small","verified":false,"unreadable":"discover.PLANTED.shows"}],
"gaps":[{"detector":"events","kind":"event-channel","display":"Security","reason":"needs-elevation"},{"detector":"x","display":"Odd","reason":"PLANTED-REASON C:\\Secret"}],
"progress":[{"detector":"iis","state":"done"}]}`

func TestDiscoverScanReadsFindingsGapsAndForgetsTheScan(t *testing.T) {
	dsFast(t)
	f := newDsFake(t, dsDone)
	f.running = 2
	got, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	for _, bad := range []string{"PLANTED-MACHINE-NAME", "PLANTED-REASON", "PLANTED.shows", "abcd1234", "\u202e", `C:\\Secret`} { // winok: a string searched for in the answer, not a path used
		if strings.Contains(s, bad) {
			t.Errorf("the answer holds %q: %s", bad, s)
		}
	}
	for _, want := range []string{`"state":"done"`, `"readable":true`, `"readable":false`, "Unravis could not open this file", "Run Unravis as administrator", `"reason":"other"`, `"host":"local"`, `"needsAdmin":true`, `"files":12`, "Unravis has not checked this file yet"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %s", want, s)
		}
	}
	want := "GET /api/discover/capabilities,POST /api/discover/scans,GET /api/discover/scans/" + dsTestScan + ",GET /api/discover/scans/" + dsTestScan + ",GET /api/discover/scans/" + dsTestScan + ",DELETE /api/discover/scans/" + dsTestScan
	if got := f.hitList(); got != want {
		t.Errorf("requests: %s", got)
	}
}

func TestDiscoverScanCutsAScanThatDoesNotFinishAndForgetsIt(t *testing.T) {
	dsFast(t)
	f := newDsFake(t, dsDone)
	f.forever = true
	f.cancelBody = `{"state":"cancelled","complete":false,"host":{"label":"local"},"findings":[{"detector":"iis","kind":"log-set","display":"IIS site Shop","shows":"discover.iis.shows","files":2}],"gaps":[],"progress":[{"detector":"iis","state":"done"}]}`
	got, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	// the scan is cancelled, read once more, and the answer holds what it had found
	if !strings.Contains(string(raw), `"state":"cancelled"`) || !strings.Contains(string(raw), "IIS site Shop") || !strings.Contains(string(raw), "did not finish") || strings.Contains(string(raw), "No findings: the scan did not finish") {
		t.Errorf("answer: %s", raw)
	}
	hits := f.hitList()
	if !strings.Contains(hits, "DELETE /api/discover/scans/"+dsTestScan+"?keep=1") || !strings.HasSuffix(hits, "DELETE /api/discover/scans/"+dsTestScan) {
		t.Errorf("the scan was not cancelled and then forgotten: %s", hits)
	}
}

func TestDiscoverScanCutWithNothingFoundSaysNoFindingsBecauseItDidNotFinish(t *testing.T) {
	dsFast(t)
	f := newDsFake(t, dsDone)
	f.forever = true
	got, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if !strings.Contains(string(raw), "No findings: the scan did not finish") || !strings.Contains(string(raw), `"state":"cancelled"`) {
		t.Errorf("answer: %s", raw)
	}
	// a scan that ignores the cancel is still answered (state running) and still forgotten
	f = newDsFake(t, dsDone)
	f.forever, f.stuck = true, true
	got, err = f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(got)
	if !strings.Contains(string(raw), `"state":"running"`) || !strings.Contains(string(raw), "No findings: the scan did not finish") || !strings.HasSuffix(f.hitList(), "DELETE /api/discover/scans/"+dsTestScan) {
		t.Errorf("stuck: %s %s", raw, f.hitList())
	}
}

func TestDiscoverScanForgetIsTriedTwice(t *testing.T) {
	dsFast(t)
	f := newDsFake(t, dsDone)
	f.deleteFails = 1
	if _, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(f.hitList(), "DELETE "); n != 2 || f.deleteFails != 0 {
		t.Errorf("deletes = %d: %s", n, f.hitList())
	}
	f = newDsFake(t, dsDone)
	f.deleteFails = 5
	if _, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(f.hitList(), "DELETE "); n != 2 {
		t.Errorf("a failing delete was tried %d times, want 2: %s", n, f.hitList())
	}
}

func TestDiscoverScanAppRateLimitIsAPlainBusyAnswer(t *testing.T) {
	dsFast(t)
	f := newDsFake(t, dsDone)
	f.startCode = http.StatusTooManyRequests
	_, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if Code(err) != CodeBusy || !strings.Contains(err.Error(), "Too many scans") || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("rate limited: %v", err)
	}
}

func TestDiscoverScanUnsupportedAndBusyAndLimits(t *testing.T) {
	dsFast(t)
	f := newDsFake(t, dsDone)
	f.supported = false
	got, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if err != nil || got.(map[string]any)["supported"] != false || strings.Contains(f.hitList(), "POST") {
		t.Errorf("unsupported: %v %v %s", got, err, f.hitList())
	}
	// the app says a scan is running (the Add files window started one): a plain busy answer, nothing leaked
	f = newDsFake(t, dsDone)
	f.startCode = http.StatusConflict
	_, err = f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{}`))
	if Code(err) != CodeBusy || strings.Contains(err.Error(), "PLANTED") || strings.Contains(err.Error(), "Secret") {
		t.Errorf("busy: %v", err)
	}
	// arguments and a scoped bridge are refused before any request
	f = newDsFake(t, dsDone)
	if _, err := f.bridge().call(context.Background(), "discover_scan", json.RawMessage(`{"folder":"C:\\"}`)); err == nil {
		t.Errorf("an argument was accepted")
	}
	if _, err := f.bridge(WithSources([]string{"s1"})).call(context.Background(), "discover_scan", json.RawMessage(`{}`)); err == nil {
		t.Errorf("a scoped bridge was served")
	}
	if f.hitList() != "" {
		t.Errorf("requests were made: %s", f.hitList())
	}
	// three scans in ten minutes
	b := f.bridge()
	for i := 0; i < 3; i++ {
		if _, err := b.call(context.Background(), "discover_scan", json.RawMessage(`{}`)); err != nil {
			t.Fatalf("scan %d: %v", i, err)
		}
	}
	if _, err := b.call(context.Background(), "discover_scan", json.RawMessage(`{}`)); Code(err) != CodeBusy {
		t.Errorf("the fourth scan: %v", err)
	}
}
