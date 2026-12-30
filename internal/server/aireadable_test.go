package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/aireadable"
	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
)

func aiReadableServer(t *testing.T, elevate func(aireadable.Request) ([]byte, error)) func(method, path, body string) (int, string) {
	t.Helper()
	link := history.Recent{ID: "c1", Label: "Orders", URI: "mongodb://db.example:27017", Username: "reader"}
	deps := AIReadableDeps{
		Call: func(_ context.Context, op string, _, out any) error {
			switch op {
			case keeper.OpOpsMarks:
				*out.(*keeper.OpsMarksReply) = keeper.OpsMarksReply{Generation: 7, Marks: []keeper.OpsMarkInfo{{ID: "gone", Database: "hr", Collection: "audit", Ops: []string{"stats"}}}}
			case keeper.OpMongoList:
				*out.(*[]history.Recent) = []history.Recent{link}
			case keeper.OpMongoCatalog:
				return &keeper.WireError{Code: keeper.CodeUnknownOp}
			}
			return nil
		},
		Elevate: func(_ context.Context, args []string) ([]byte, error) {
			r, err := aireadable.Decode(args[1])
			if args[0] != aireadable.Flag || err != nil {
				t.Errorf("helper arguments %q: %v", args, err)
			}
			return elevate(r)
		},
	}
	h := New(audit.NewDemo(time.Now()), nil, testToken, false, WithAIReadable(deps))
	return func(method, path, body string) (int, string) {
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		req.Header.Set("X-Audit-Token", testToken)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
}

func TestAIReadableRoutes(t *testing.T) {
	declined := false
	call := aiReadableServer(t, func(r aireadable.Request) ([]byte, error) {
		if declined {
			return nil, blackbox.ErrDeclined
		}
		return json.Marshal(aireadable.Answer{Result: aireadable.Done, Generation: 8})
	})
	code, body := call(http.MethodGet, "/api/ai-readable", "")
	if code != 200 || !strings.Contains(body, `"state":"ok"`) || !strings.Contains(body, `"status":"off"`) || !strings.Contains(body, `"status":"orphan"`) || strings.Contains(body, "db.example") {
		t.Fatal(code, body)
	}
	mark := `{"databases":["orders"],"collection":"audit","reads":["stats"],"fingerprint":"` + strings.Repeat("a", 64) + `","generation":7}`
	if code, body = call(http.MethodPut, "/api/ai-readable/c1", mark); code != 200 || !strings.Contains(body, `"done"`) {
		t.Fatal(code, body)
	}
	declined = true
	if code, body = call(http.MethodDelete, "/api/ai-readable/c1", ""); code != 200 || !strings.Contains(body, `"cancelled"`) {
		t.Fatal(code, body)
	}
	if code, _ = call(http.MethodPut, "/api/ai-readable/c1", strings.Replace(mark, "orders", "admin", 1)); code != 400 {
		t.Fatal("a database the keeper refuses reached the prompt", code)
	}
	if code, body = call(http.MethodGet, "/api/ai-readable/c1/databases", ""); code != 409 || !strings.Contains(body, `"old"`) {
		t.Fatal(code, body)
	}
}

// BL-1007 "Turn on for this PC": offered only where it is wired, never in the demo, and the word of the run is passed on.
func TestAIReadableTurnOn(t *testing.T) {
	ran := 0
	do := func(context.Context) string { ran++; return "cancelled" }
	call := func(h http.Handler, method, path string) (int, string) {
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader("{}"))
		req.Header.Set("X-Audit-Token", testToken)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	for _, c := range []struct {
		name    string
		demo    bool
		options []Option
		code    int
	}{{"just for me", false, []Option{WithAITurnOn(do)}, 200}, {"demo", true, []Option{WithAITurnOn(do)}, 409}, {"not wired", false, nil, 409}} {
		ran = 0
		h := New(audit.NewDemo(time.Now()), nil, testToken, c.demo, c.options...)
		_, list := call(h, http.MethodGet, "/api/ai-readable")
		code, body := call(h, http.MethodPost, "/api/ai-readable/turn-on")
		on := c.code == 200
		if code != c.code || strings.Contains(list, `"turnOn":true`) != on || (ran == 1) != on || strings.Contains(body, `"cancelled"`) != on {
			t.Error(c.name, code, body, list, ran)
		}
	}
}

// A busy key keeper gives nothing: the list read a moment ago is shown, and an old one is not.
func TestAIReadableBusyShowsTheListReadAMomentAgo(t *testing.T) {
	hub := &aiReadableHub{}
	hub.remember(&aiReadableAnswer{State: "ok", Generation: 7, Connections: []aiReadableRow{{ID: "c1", Status: "on"}}})
	busy := func() aiReadableAnswer {
		a := aiReadableAnswer{State: "busy", Connections: []aiReadableRow{{ID: "c1", Status: "unk"}}}
		hub.remember(&a)
		return a
	}
	if a := busy(); a.State != "busy" || a.Generation != 7 || a.Connections[0].Status != "on" {
		t.Fatal(a)
	}
	hub.lastAt = hub.lastAt.Add(-2 * aiReadableKept)
	if a := busy(); a.Connections[0].Status != "unk" {
		t.Fatal(a)
	}
}

// BL-1007 review MEDIUM-1: a program that holds the token cannot put one Windows box after another in front of the person.
func TestAIReadablePromptsAreLimited(t *testing.T) {
	prompts := 0
	call := aiReadableServer(t, func(aireadable.Request) ([]byte, error) {
		prompts++
		return nil, blackbox.ErrDeclined
	})
	last := 0
	for range connectionTestsPerWindow + 1 {
		last, _ = call(http.MethodDelete, "/api/ai-readable/c1", "")
	}
	if last != http.StatusTooManyRequests || prompts != connectionTestsPerWindow {
		t.Fatal(last, prompts)
	}
}
