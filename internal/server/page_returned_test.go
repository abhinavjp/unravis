package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/sessionproof"
)

// After an update restart the old page asks the new copy whether it is back (POST /api/ui/returned). The page never sends its session
// token there: the address was free for a moment, so whatever answers may not be the app. It sends a nonce and a proof that it holds the
// token, the copy proves the same back, and the copy's answer is what tells the starter not to open a second page.

const returnedPort = 8765

func returnedRequest(t *testing.T, h http.Handler, nonce, proof string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"nonce": nonce, "proof": proof})
	req := httptest.NewRequest(http.MethodPost, "/api/ui/returned", strings.NewReader(string(body)))
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: returnedPort}))
	if mutate != nil {
		mutate(req)
	}
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	return res
}

func newReturnNonce(t *testing.T) string {
	t.Helper()
	nonce, err := sessionproof.NewNonce()
	if err != nil {
		t.Fatal(err)
	}
	return nonce
}

func TestPageReturnedAnswersWithoutTheTokenHeaderAndProvesTheCopyBack(t *testing.T) {
	var told atomic.Int32
	h := New(audit.NewDemo(time.Now()), nil, testToken, true, WithPageReturned(func() { told.Add(1) }))
	nonce := newReturnNonce(t)
	res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(testToken, returnedPort, nonce), nil)
	if res.Code != http.StatusOK {
		t.Fatalf("got %d, want 200: %s", res.Code, res.Body.String())
	}
	var out struct{ Proof string }
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil || out.Proof != sessionproof.ReturnServerProof(testToken, returnedPort, nonce) {
		t.Fatalf("the copy must answer with its proof for this nonce and port: %q %v", res.Body.String(), err)
	}
	if out.Proof == sessionproof.ReturnClientProof(testToken, returnedPort, nonce) {
		t.Fatal("the two proofs must differ, or the page's own proof could be echoed back")
	}
	if strings.Contains(res.Body.String(), testToken) {
		t.Fatal("the token must never be in the answer")
	}
	if told.Load() != 1 {
		t.Fatalf("the starter was told %d times, want 1", told.Load())
	}
}

func TestPageReturnedRefusesAPageThatDoesNotHoldTheSessionAndStaysQuiet(t *testing.T) {
	var told atomic.Int32
	h := New(audit.NewDemo(time.Now()), nil, testToken, true, WithPageReturned(func() { told.Add(1) }))
	nonce := newReturnNonce(t)
	cases := map[string]string{
		"another token":      sessionproof.ReturnClientProof("another-token-0123456789abcdef0123456789", returnedPort, nonce),
		"another port":       sessionproof.ReturnClientProof(testToken, returnedPort+1, nonce),
		"the server's proof": sessionproof.ReturnServerProof(testToken, returnedPort, nonce),
		"nothing":            "",
		"not hex":            strings.Repeat("z", 64),
	}
	for name, proof := range cases {
		if res := returnedRequest(t, h, nonce, proof, nil); res.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, res.Code)
		}
	}
	if told.Load() != 0 {
		t.Fatal("a refused request must not tell the starter that a page is here")
	}
}

func TestPageReturnedKeepsTheHostOriginMethodAndBodyChecks(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	nonce := newReturnNonce(t)
	proof := sessionproof.ReturnClientProof(testToken, returnedPort, nonce)
	check := func(name string, want int, mutate func(*http.Request)) {
		t.Helper()
		if res := returnedRequest(t, h, nonce, proof, mutate); res.Code != want {
			t.Errorf("%s: got %d, want %d", name, res.Code, want)
		}
	}
	check("a rebound host name", http.StatusForbidden, func(r *http.Request) { r.Host = "evil.example:8765" })
	check("another origin", http.StatusForbidden, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") })
	check("a cross-site fetch", http.StatusForbidden, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") })
	check("a same-site fetch", http.StatusForbidden, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") })
	check("a form post", http.StatusUnsupportedMediaType, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	check("GET", http.StatusMethodNotAllowed, func(r *http.Request) { r.Method = http.MethodGet })
	check("the page's own fetch", http.StatusOK, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") })
	for _, bad := range []string{"", "short", strings.Repeat("A", 64)} {
		if res := returnedRequest(t, h, bad, proof, nil); res.Code != http.StatusBadRequest {
			t.Errorf("nonce %q: got %d, want 400", bad, res.Code)
		}
	}
	if res := returnedRequest(t, h, strings.Repeat("a", 64), proof, func(r *http.Request) { r.Body = http.NoBody }); res.Code != http.StatusBadRequest {
		t.Errorf("an empty body got %d, want 400", res.Code)
	}
}

func TestPageReturnedWithNoListenerStillAnswersOK(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	nonce := newReturnNonce(t)
	if res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(testToken, returnedPort, nonce), nil); res.Code != http.StatusOK {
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
			nonce := newReturnNonce(t)
			if res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(testToken, returnedPort, nonce), nil); res.Code != http.StatusOK {
				t.Errorf("got %d", res.Code)
			}
		}()
	}
	wg.Wait()
	if told.Load() != 8 {
		t.Fatalf("told %d times, want 8: the hook itself is what makes it once", told.Load())
	}
}

func TestPageReturnedLimitsFailuresButAFloodOfJunkNeverMakesAValidProofAnswer429(t *testing.T) {
	var told atomic.Int32
	h := New(audit.NewDemo(time.Now()), nil, testToken, true, WithPageReturned(func() { told.Add(1) }))
	junk := newReturnNonce(t)
	last := 0
	for i := 0; i < 2*returnProofsPerWindow+80; i++ {
		last = returnedRequest(t, h, junk, "not-the-proof", nil).Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("got %d at the end of a junk flood, want 429", last)
	}
	// Other junk shapes are limited too, and still do not touch a valid proof.
	if code := returnedRequest(t, h, "short", "x", nil).Code; code != http.StatusTooManyRequests {
		t.Fatalf("got %d for a malformed nonce during a flood, want 429", code)
	}
	nonce := newReturnNonce(t)
	res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(testToken, returnedPort, nonce), nil)
	if res.Code != http.StatusOK {
		t.Fatalf("a valid proof got %d after a junk flood, want 200 (the page would read 429 as the app being down)", res.Code)
	}
	if told.Load() != 1 {
		t.Fatalf("the starter was told %d times, want 1", told.Load())
	}
}

func TestPageReturnedNeverLimitsValidProofs(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), nil, testToken, true)
	for i := 0; i < 3*returnProofsPerWindow; i++ {
		nonce := newReturnNonce(t)
		if res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(testToken, returnedPort, nonce), nil); res.Code != http.StatusOK {
			t.Fatalf("valid proof %d got %d, want 200", i, res.Code)
		}
	}
}
