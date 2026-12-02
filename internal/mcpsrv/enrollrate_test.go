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
