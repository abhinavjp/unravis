package blackbox

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// WO04-F01: the install probe carries the read key in a header, so it must never go through a proxy from the
// environment (a recorder bound to a LAN address is not loopback) and never follow a redirect with the key.
func TestProbeClientUsesNoProxy(t *testing.T) {
	tr, ok := probeClient().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the probe client has no transport of its own, so it uses the default one, which reads HTTP_PROXY")
	}
	if tr.Proxy != nil {
		t.Fatalf("the probe transport has a proxy function; the read key could reach a proxy")
	}
}

func TestProbeNeverFollowsARedirectWithTheKey(t *testing.T) {
	var keyed atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(KeyHeader) != "" {
			keyed.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer elsewhere.Close()
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/status", http.StatusFound)
	}))
	defer redirecting.Close()

	if err := probeOnce(probeClient(), redirecting.URL+"/status", "the-read-key"); err == nil {
		t.Fatal("a redirect was accepted as a healthy recorder")
	}
	if n := keyed.Load(); n != 0 {
		t.Fatalf("the read key was sent to the redirect target %d time(s)", n)
	}
}
