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

// After an update restart the old page asks the new copy whether it is back (POST /api/ui/returned). It sends a nonce and a proof that it
// holds the return secret, the copy proves the same back with a salt, and both work out the single-use /launch code from that. The code, the
// secret and the tokens are never in the exchange, because another program may have had the address, or may be relaying it.

const (
	returnedPort = 8765 // the address the page knows
	newPort      = 49999
	ownSecret    = "own-return-secret-0123456789abcdef0123456789" //nolint:gosec // G101: a made-up test value
	handedSecret = "handed-return-secret-0123456789abcdef0123456"
)

func returnedHandler(told *atomic.Int32, until time.Time) http.Handler {
	return New(audit.NewDemo(time.Now()), nil, testToken, true, WithReturnSecret(ownSecret), WithReturningPages(handedSecret, until, func() { told.Add(1) }))
}

type returnedAnswer struct {
	Proof, Salt string
	Port        int
}

// oldAddress is what the new copy serves on the address the page knows.
func oldAddress(h http.Handler) http.Handler { return OldAddressHandler(h, newPort) }

// comeBack does what the page does with the handed secret and returns the launch code.
func comeBack(t *testing.T, h http.Handler, nonce string) string {
	t.Helper()
	res := returnedRequest(t, oldAddress(h), nonce, sessionproof.ReturnClientProof(handedSecret, returnedPort, nonce), nil)
	var out returnedAnswer
	if err := json.Unmarshal(res.Body.Bytes(), &out); res.Code != http.StatusOK || err != nil {
		t.Fatalf("got %d: %s", res.Code, res.Body.String())
	}
	if out.Salt == "" || out.Port != newPort || out.Proof != sessionproof.ReturnServerProof(handedSecret, returnedPort, nonce, out.Salt, newPort) {
		t.Fatalf("the answer must prove the copy, its salt and its new port: %+v", out)
	}
	code := sessionproof.ReturnLaunchCode(handedSecret, returnedPort, nonce, out.Salt)
	for _, hidden := range []string{code, testToken, handedSecret, ownSecret} {
		if strings.Contains(res.Body.String(), hidden) {
			t.Fatal("the answer must not carry the code, a secret or the token")
		}
	}
	return code
}

func openLaunch(h http.Handler, code string) *httptest.ResponseRecorder {
	return request(h, http.MethodGet, "/launch?c="+code, "", false)
}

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

func TestAReturningPageGetsTheNewSessionOnceThroughTheLaunchLink(t *testing.T) {
	var told atomic.Int32
	h := returnedHandler(&told, time.Now().Add(time.Minute))
	code := comeBack(t, h, newReturnNonce(t))
	if told.Load() != 0 {
		t.Fatal("a proof alone may be a relay: only an opened code means that a page is here")
	}
	res := openLaunch(h, code)
	if res.Code != http.StatusFound || !strings.HasPrefix(res.Header().Get("Location"), "/#t="+testToken) || told.Load() != 1 {
		t.Fatalf("got %d %q told=%d", res.Code, res.Header().Get("Location"), told.Load())
	}
	if res := openLaunch(h, code); res.Code != http.StatusNotFound || told.Load() != 1 {
		t.Fatalf("a second use got %d", res.Code)
	}
}

func TestTheCopyThatLaunchedTheUpdateProvesItselfAndArmsNothing(t *testing.T) {
	var told atomic.Int32
	h := returnedHandler(&told, time.Now().Add(time.Minute))
	nonce := newReturnNonce(t)
	res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(ownSecret, returnedPort, nonce), nil)
	var out returnedAnswer
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil || out.Salt != "" || out.Proof != sessionproof.ReturnServerProof(ownSecret, returnedPort, nonce, "", 0) || out.Port != 0 {
		t.Fatalf("%d %s", res.Code, res.Body.String())
	}
	if res := openLaunch(h, sessionproof.ReturnLaunchCode(ownSecret, returnedPort, nonce, "")); res.Code != http.StatusNotFound {
		t.Fatalf("no code may be armed, got %d", res.Code)
	}
}

// A program that had the port keeps the page's nonce and proof, lets the port go, and replays them to the new copy.
func TestARelayedOrReplayedProofGivesNothingUsable(t *testing.T) {
	var told atomic.Int32
	h := returnedHandler(&told, time.Now().Add(time.Minute))
	nonce := newReturnNonce(t)
	proof := sessionproof.ReturnClientProof(handedSecret, returnedPort, nonce)
	res := returnedRequest(t, oldAddress(h), nonce, proof, nil)
	var out returnedAnswer
	_ = json.Unmarshal(res.Body.Bytes(), &out)
	for _, guess := range []string{out.Proof, out.Salt, nonce, proof} {
		if got := openLaunch(h, guess); got.Code != http.StatusNotFound {
			t.Fatalf("something in the exchange opened a session: %d", got.Code)
		}
	}
	if told.Load() != 0 {
		t.Fatal("a relay must not stop the app opening its own page")
	}
	if res := returnedRequest(t, oldAddress(h), nonce, proof, nil); res.Code != http.StatusUnauthorized {
		t.Fatalf("the same nonce again got %d, want 401", res.Code)
	}
	// The real page is not disturbed, and neither is a second tab.
	first, second := comeBack(t, h, newReturnNonce(t)), comeBack(t, h, newReturnNonce(t))
	for _, code := range []string{second, first} {
		if res := openLaunch(h, code); res.Code != http.StatusFound {
			t.Fatalf("a real page got %d", res.Code)
		}
	}
}

func TestAReturningPageDoesNotSpendTheStartLinkAndTheStartLinkDoesNotSpendItsCode(t *testing.T) {
	const start = "start-link-code-0123456789"
	h := New(audit.NewDemo(time.Now()), nil, testToken, true, WithLaunchCode(start, time.Now().Add(time.Minute)), WithReturningPages(handedSecret, time.Now().Add(time.Minute), nil))
	code := comeBack(t, h, newReturnNonce(t))
	if res := openLaunch(h, start); res.Code != http.StatusFound {
		t.Fatalf("the start link got %d", res.Code)
	}
	if res := openLaunch(h, code); res.Code != http.StatusFound {
		t.Fatalf("the page got %d", res.Code)
	}
}

func TestTheHandedSecretAndItsCodesRunOut(t *testing.T) {
	var told atomic.Int32
	h := returnedHandler(&told, time.Now().Add(-time.Second))
	nonce := newReturnNonce(t)
	if res := returnedRequest(t, oldAddress(h), nonce, sessionproof.ReturnClientProof(handedSecret, returnedPort, nonce), nil); res.Code != http.StatusUnauthorized {
		t.Fatalf("after its time the secret got %d, want 401", res.Code)
	}
	var p returningPages
	p.arm("n", "code", time.Now().Add(-time.Second))
	if p.take("code") {
		t.Fatal("an expired code opened a session")
	}
}

func TestOnlyALaunchedReplyCarriesTheReturnSecret(t *testing.T) {
	h := New(audit.NewDemo(time.Now()), testAssets(), testToken, true, WithUpdateCheckDemo(), WithReturnSecret(ownSecret), WithReturningPages(handedSecret, time.Now().Add(time.Minute), nil))
	for _, state := range []string{"available", "downloading", "ready", "failed", "launched"} {
		res := request(h, http.MethodGet, "/api/update/status?preview="+state, "", true)
		if got := strings.Contains(res.Body.String(), ownSecret); res.Code != http.StatusOK || got != (state == "launched") {
			t.Errorf("%s: %d, secret given=%v", state, res.Code, got)
		}
		if strings.Contains(res.Body.String(), handedSecret) {
			t.Errorf("%s: the handed secret must never be given out", state)
		}
	}
	if res := request(h, http.MethodGet, "/api/update/status?preview=launched", "", false); res.Code != http.StatusUnauthorized {
		t.Errorf("without the session: %d", res.Code)
	}
}

func TestTheHandedSecretWorksOnlyOnTheOldAddressAndTheOldAddressServesNothingElse(t *testing.T) {
	h := returnedHandler(new(atomic.Int32), time.Now().Add(time.Minute))
	nonce := newReturnNonce(t)
	if res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(handedSecret, returnedPort, nonce), nil); res.Code != http.StatusUnauthorized {
		t.Errorf("on the app's own address the handed secret got %d", res.Code)
	}
	old := oldAddress(h)
	if res := returnedRequest(t, old, nonce, sessionproof.ReturnClientProof(ownSecret, returnedPort, nonce), nil); res.Code != http.StatusUnauthorized {
		t.Errorf("on the old address the copy's own secret got %d", res.Code)
	}
	code := comeBack(t, h, newReturnNonce(t))
	for _, path := range []string{"/", "/launch?c=" + code, "/api/version", "/api/update/status", "/assets/app.js", "/sw.js"} {
		res := request(old, http.MethodGet, path, "", true)
		if res.Code != http.StatusNotFound || res.Header().Get("Cache-Control") != "no-store" || res.Header().Get("Clear-Site-Data") != `"cache", "storage"` {
			t.Errorf("%s: %d %v", path, res.Code, res.Header())
		}
	}
	nonce = newReturnNonce(t)
	proof := sessionproof.ReturnClientProof(handedSecret, returnedPort, nonce)
	for name, mutate := range map[string]func(*http.Request){
		"a rebound host":   func(r *http.Request) { r.Host = "evil.example:8765" },
		"another origin":   func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:1") },
		"a same-site page": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") },
	} {
		if res := returnedRequest(t, old, nonce, proof, mutate); res.Code != http.StatusForbidden {
			t.Errorf("%s: got %d", name, res.Code)
		}
	}
	if res := returnedRequest(t, old, nonce, proof, nil); res.Code != http.StatusOK || res.Header().Get("Clear-Site-Data") != `"storage"` {
		t.Errorf("the page: %d %v", res.Code, res.Header())
	}
}

func TestPageReturnedRefusesAPageThatDoesNotHoldTheSessionAndStaysQuiet(t *testing.T) {
	var told atomic.Int32
	h := returnedHandler(&told, time.Now().Add(time.Minute))
	nonce := newReturnNonce(t)
	cases := map[string]string{
		"another secret":     sessionproof.ReturnClientProof("another-secret-0123456789abcdef012345678", returnedPort, nonce),
		"the session token":  sessionproof.ReturnClientProof(testToken, returnedPort, nonce),
		"another port":       sessionproof.ReturnClientProof(handedSecret, returnedPort+1, nonce),
		"the server's proof": sessionproof.ReturnServerProof(handedSecret, returnedPort, nonce, "", 0),
		"nothing":            "",
		"not hex":            strings.Repeat("z", 64),
	}
	for name, proof := range cases {
		if res := returnedRequest(t, oldAddress(h), nonce, proof, nil); res.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, res.Code)
		}
	}
	if told.Load() != 0 {
		t.Fatal("a refused request must not tell the starter that a page is here")
	}
}

func TestPageReturnedKeepsTheHostOriginMethodAndBodyChecks(t *testing.T) {
	h := returnedHandler(new(atomic.Int32), time.Now().Add(time.Minute))
	nonce := newReturnNonce(t)
	proof := sessionproof.ReturnClientProof(ownSecret, returnedPort, nonce)
	check := func(name string, want int, mutate func(*http.Request)) {
		t.Helper()
		if res := returnedRequest(t, h, nonce, proof, mutate); res.Code != want {
			t.Errorf("%s: got %d, want %d", name, res.Code, want)
		}
	}
	// The route by name: a bare post with no proof at all is turned away.
	if res := request(h, http.MethodPost, "/api/ui/returned", "", false); res.Code == http.StatusOK {
		t.Error("a post without a proof was answered")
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

func TestPageReturnedIsSafeUnderManyPagesAtOnce(t *testing.T) {
	var told atomic.Int32
	h := returnedHandler(&told, time.Now().Add(time.Minute))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		nonce := newReturnNonce(t)
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := returnedRequest(t, oldAddress(h), nonce, sessionproof.ReturnClientProof(handedSecret, returnedPort, nonce), nil)
			var out returnedAnswer
			_ = json.Unmarshal(res.Body.Bytes(), &out)
			if got := openLaunch(h, sessionproof.ReturnLaunchCode(handedSecret, returnedPort, nonce, out.Salt)); got.Code != http.StatusFound {
				t.Errorf("got %d then %d", res.Code, got.Code)
			}
		}()
	}
	wg.Wait()
	if told.Load() != 8 {
		t.Fatalf("told %d times, want 8: the hook itself is what makes it once", told.Load())
	}
}

func TestPageReturnedLimitsFailuresButAFloodOfJunkNeverMakesAValidProofAnswer429(t *testing.T) {
	h := returnedHandler(new(atomic.Int32), time.Now().Add(time.Minute))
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
	res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(ownSecret, returnedPort, nonce), nil)
	if res.Code != http.StatusOK {
		t.Fatalf("a valid proof got %d after a junk flood, want 200 (the page would read 429 as the app being down)", res.Code)
	}
}

func TestPageReturnedNeverLimitsValidProofs(t *testing.T) {
	h := returnedHandler(new(atomic.Int32), time.Now().Add(time.Minute))
	for i := 0; i < 3*returnProofsPerWindow; i++ {
		nonce := newReturnNonce(t)
		if res := returnedRequest(t, h, nonce, sessionproof.ReturnClientProof(ownSecret, returnedPort, nonce), nil); res.Code != http.StatusOK {
			t.Fatalf("valid proof %d got %d, want 200", i, res.Code)
		}
	}
}
