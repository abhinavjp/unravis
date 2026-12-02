package mcpsrv

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func serveWithSource(e *env) *httptest.Server {
	e.g.SetEnrollSource(func(r *http.Request) string { return r.Header.Get("X-Test-Source") })
	mux := http.NewServeMux()
	e.g.EnrollRoutes(mux)
	return httptest.NewServer(mux)
}

func postFrom(t *testing.T, url, source string, body any) int {
	t.Helper()
	rd := strings.NewReader("{}")
	if s, ok := body.(string); ok {
		rd = strings.NewReader(s)
	}
	r, _ := http.NewRequest(http.MethodPost, url, rd)
	r.Header.Set("X-Test-Source", source)
	resp, err := http.DefaultClient.Do(r) //nolint:gosec // the URL of this test's own httptest server
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// BL-650 / SWP-1125-3: one source cannot loop on the routes that need no credential; the others are served, and the source is served again as
// its bucket refills (the clock of the grants).
func TestEnrollAndClaimAreRateLimitedPerSource(t *testing.T) {
	e := newEnv(t)
	srv := serveWithSource(e)
	defer srv.Close()
	// a bad body is cheap and still counts: it is the loop the limit is for (it costs the source a token before the body is read)
	for i := 0; i < DefaultEnrollRate.Burst; i++ {
		url := srv.URL + "/mcp/v1/enroll"
		if i%2 == 1 {
			url = srv.URL + "/mcp/v1/enroll/claim"
		}
		if st := postFrom(t, url, "loop", "{}"); st == http.StatusTooManyRequests {
			t.Fatalf("request %d inside the burst was refused", i)
		}
	}
	st, raw := postBodyFrom(t, srv.URL+"/mcp/v1/enroll", "loop")
	if st != http.StatusTooManyRequests || !strings.Contains(raw, "query_budget_exceeded") || !strings.Contains(raw, "try again") || !strings.Contains(raw, "AI access") {
		t.Fatalf("past the burst: %d %s", st, raw)
	}
	if postFrom(t, srv.URL+"/mcp/v1/enroll/claim", "loop", "{}") != http.StatusTooManyRequests {
		t.Fatal("claim and enroll do not share one bucket")
	}
	if st := postFrom(t, srv.URL+"/mcp/v1/enroll", "calm", "{}"); st == http.StatusTooManyRequests {
		t.Fatal("another source was refused for a neighbour's loop")
	}
	e.clk.Add(3 * time.Second) // 60 a minute: three tokens
	for i := 0; i < 3; i++ {
		if st := postFrom(t, srv.URL+"/mcp/v1/enroll", "loop", "{}"); st == http.StatusTooManyRequests {
			t.Fatalf("not served after the refill (%d)", i)
		}
	}
	if st := postFrom(t, srv.URL+"/mcp/v1/enroll", "loop", "{}"); st != http.StatusTooManyRequests {
		t.Fatalf("a fourth request after three seconds: %d", st)
	}
}

func postBodyFrom(t *testing.T, url, source string) (int, string) {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, url, strings.NewReader("{}"))
	r.Header.Set("X-Test-Source", source)
	resp, err := http.DefaultClient.Do(r) //nolint:gosec // the URL of this test's own httptest server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// Many sources together are held by the global bucket, and the table of sources stays small.
func TestEnrollRateGlobalLimitAndBoundedMemory(t *testing.T) {
	e := newEnv(t)
	srv := serveWithSource(e)
	defer srv.Close()
	refused := 0
	total := 3 * DefaultEnrollGlobal.Burst
	for i := 0; i < total; i++ {
		if postFrom(t, srv.URL+"/mcp/v1/enroll", fmt.Sprintf("src-%04d", i), "{}") == http.StatusTooManyRequests {
			refused++
		}
	}
	if allowed := total - refused; allowed > DefaultEnrollGlobal.Burst+2 || allowed < DefaultEnrollGlobal.Burst-1 {
		t.Fatalf("the global bucket let %d requests through, want about %d", allowed, DefaultEnrollGlobal.Burst)
	}
	if n := len(e.g.enroll.perSource.m); n > maxEnrollSources+1 {
		t.Fatalf("the source table grew to %d", n)
	}
}

// Without a source function every request shares one source: still limited, never unlimited.
func TestEnrollRateWithoutASourceStillLimits(t *testing.T) {
	e := newEnv(t)
	srv := serve(e)
	defer srv.Close()
	hit := 0
	for i := 0; i < 3*DefaultEnrollRate.Burst; i++ {
		resp, err := http.Post(srv.URL+"/mcp/v1/enroll", "application/json", strings.NewReader("{}")) //nolint:gosec // this test's own server
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests {
			hit++
		}
	}
	if hit < DefaultEnrollRate.Burst {
		t.Fatalf("only %d of %d were refused", hit, 3*DefaultEnrollRate.Burst)
	}
}

// SWP-1125-3: a process that gets a fresh source each time (child processes) drains the shared bucket with guesses; the claim of the host
// that enrolled a pending profile, proven by its nonce, does not draw from that bucket and is still answered. Anything not proven does.
func TestProvenPendingClaimIsNotStarvedByTheSharedBucket(t *testing.T) {
	e := newEnv(t)
	srv := serveWithSource(e)
	defer srv.Close()
	n := nonce(t)
	if _, err := e.g.Enroll(ctx, req("waiting", n)); err != nil {
		t.Fatal(err)
	}
	claim := func(source, profile, nonce string) int {
		return postFrom(t, srv.URL+"/mcp/v1/enroll/claim", source, fmt.Sprintf(`{"profile":%q,"claimNonce":%q}`, profile, nonce))
	}
	// the drain: guesses, from a few sources that each spend their own burst (fewer than the table holds, so no source falls into the overflow
	// bucket: that one is shared by design and is not what is tested here)
	for c := 0; c < 2*DefaultEnrollGlobal.Burst/DefaultEnrollRate.Burst+2; c++ {
		for i := 0; i < DefaultEnrollRate.Burst; i++ {
			_ = claim(fmt.Sprintf("child-%02d", c), "waiting", nonce(t))
		}
	}
	if st := postFrom(t, srv.URL+"/mcp/v1/enroll/claim", "child-x", "{}"); st != http.StatusTooManyRequests {
		t.Fatalf("the shared bucket was not drained: %d", st)
	}
	if st := claim("child-y", "waiting", nonce(t)); st != http.StatusTooManyRequests {
		t.Fatalf("a guessed nonce drew no token: %d", st)
	}
	if st := claim("child-z", "no-such-host", n); st != http.StatusTooManyRequests {
		t.Fatalf("a claim for another profile with a real nonce drew no token: %d", st)
	}
	// the real host: served (the answer is "still waiting", not the rate 429), as long as its own source has tokens
	if st := claim("the-host", "waiting", n); st == http.StatusTooManyRequests {
		t.Fatalf("the waiting host was starved by the shared bucket: %d", st)
	}
	// the source's own bucket still holds it
	limited := false
	for i := 0; i < 3*DefaultEnrollRate.Burst; i++ {
		if claim("the-host", "waiting", n) == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("a proven claim escaped its own source's bucket")
	}
	// once the person approved and the secret was handed over, the profile is not pending and a claim draws from the bucket again
	if _, err := e.g.Approve(ctx, "waiting", appr()); err != nil {
		t.Fatal(err)
	}
	if st := claim("the-host-2", "waiting", n); st != http.StatusTooManyRequests {
		t.Fatalf("a claim of an approved profile skipped the shared bucket: %d", st)
	}
}
