package server

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
)

// After an update restart the old page asks the new copy whether it is back (POST /api/ui/returned). Only a page with the copy's session
// may get a 200, and that 200 is what tells the starter not to open a second page.

func TestPageReturnedAnswersOnlyAPageHoldingTheSessionAndTellsTheStarterOnce(t *testing.T) {
	var told atomic.Int32
	h := New(audit.NewDemo(time.Now()), nil, testToken, true, WithPageReturned(func() { told.Add(1) }))

	if res := request(h, http.MethodPost, "/api/ui/returned", "", false); res.Code != http.StatusUnauthorized {
		t.Fatalf("a page without the session got %d, want 401: it belongs to another run", res.Code)
	}
	if told.Load() != 0 {
		t.Fatal("a refused request must not tell the starter that a page is here")
	}
	res := request(h, http.MethodPost, "/api/ui/returned", "", true)
	if res.Code != http.StatusOK {
		t.Fatalf("a page with the session got %d, want 200", res.Code)
	}
	if told.Load() != 1 {
		t.Fatalf("the starter was told %d times, want 1", told.Load())
	}
	if res := request(h, http.MethodGet, "/api/ui/returned", "", true); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET got %d, want 405", res.Code)
	}
}

func TestPageReturnedWithNoListenerStillAnswersOK(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	if res := request(h, http.MethodPost, "/api/ui/returned", "", true); res.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", res.Code)
	}
}

func TestPageReturnedIsSafeUnderManyPagesAtOnce(t *testing.T) {
	var told atomic.Int32
	h := New(audit.NewDemo(time.Now()), nil, testToken, true, WithPageReturned(func() { told.Add(1) }))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/ui/returned", nil)
			req.Host = "127.0.0.1:8765"
			req.Header.Set("X-Audit-Token", testToken)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("got %d", rec.Code)
			}
		}()
	}
	wg.Wait()
	if told.Load() != 8 {
		t.Fatalf("told %d times, want 8: the hook itself is what makes it once", told.Load())
	}
}
