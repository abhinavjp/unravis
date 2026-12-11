package clisrv

import (
	"context"
	"io"
	"net/http"
	"testing"
)

// BL-1049: the recorder program may read the app's restart marker, and only that: one fixed GET of the this-PC route.
func TestBL1049InternalGETAllowsOnlyTheRestartView(t *testing.T) {
	var seen []string
	dash := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		_, _ = io.WriteString(w, `{}`)
	})
	get := NewInternalGET(dash, caseToken)
	if st, _, err := get(context.Background(), "/api/blackbox/this-pc?view=restart"); err != nil || st != 200 {
		t.Fatalf("the restart view: %d %v", st, err)
	}
	for _, p := range []string{"/api/blackbox/this-pc", "/api/blackbox/this-pc?view=other", "/api/blackbox/this-pc?view=restart&x=1", "/api/blackbox/this-pc/start",
		"/api/blackbox", "/api/blackbox/this-pc?view=restart#x", "//api/blackbox/this-pc?view=restart", "/api/blackbox/this-pc?view=Restart"} {
		if _, _, err := get(context.Background(), p); err == nil {
			t.Errorf("%q was allowed", p)
		}
	}
	if len(seen) != 1 || seen[0] != "GET /api/blackbox/this-pc?view=restart" {
		t.Errorf("the handler saw %v", seen)
	}
}
