package clisrv

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// BL-AUD-061: the accept posts the one allowed route with the key, maps the app's answers, and refuses a bad key before any call.
func TestMongoVersionsAcceptPostsTheOneRouteAndMapsTheAnswer(t *testing.T) {
	var calls []string
	answer := http.StatusOK
	call := func(_ context.Context, method, path string, body []byte) (int, []byte, error) {
		calls = append(calls, method+" "+path+" "+string(body))
		return answer, []byte(`{"server":{"key":"0123456789abcdef"},"note":"Accepted."}`), nil
	}
	if _, cerr := mongoVersionsAccept(context.Background(), call, json.RawMessage(`{"key":"0123456789abcdef"}`)); cerr != nil {
		t.Fatalf("accept: %+v", cerr)
	}
	if len(calls) != 1 || calls[0] != `POST /api/mongo-versions/accept {"key":"0123456789abcdef"}` {
		t.Fatalf("calls %v", calls)
	}
	answer = http.StatusNotFound
	if _, cerr := mongoVersionsAccept(context.Background(), call, json.RawMessage(`{"key":"0123456789abcdef"}`)); cerr == nil || cerr.Code != "NOT_FOUND" {
		t.Fatalf("404 = %+v", cerr)
	}
	saveFailed := func(_ context.Context, _, _ string, _ []byte) (int, []byte, error) {
		return http.StatusServiceUnavailable, []byte(`{"error":"The change could not be saved. Nothing was changed; try again."}`), nil
	}
	if _, cerr := mongoVersionsAccept(context.Background(), saveFailed, json.RawMessage(`{"key":"0123456789abcdef"}`)); cerr == nil || cerr.Code != "ENDPOINT_UNAVAILABLE" || cerr.Message != "The change could not be saved. Nothing was changed; try again." {
		t.Fatalf("503 save failure = %+v; want the app's own reason", cerr)
	}
	calls = nil
	for _, bad := range []string{`{"key":"../../x"}`, `{"key":"0123456789ABCDEF"}`, `{}`, `{"key":"0123456789abcdef","x":1}`} {
		if _, cerr := mongoVersionsAccept(context.Background(), call, json.RawMessage(bad)); cerr == nil || cerr.Code != "INVALID_ARGUMENT" {
			t.Errorf("%s = %+v", bad, cerr)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("a bad key reached the app: %v", calls)
	}
	if !allowedServersCall(http.MethodPost, mongoVersionsAcceptPath) || allowedServersCall(http.MethodGet, mongoVersionsAcceptPath) || allowedServersCall(http.MethodPost, "/api/mongo-versions") {
		t.Fatal("the internal door allows the wrong mongo-versions shapes")
	}
}
