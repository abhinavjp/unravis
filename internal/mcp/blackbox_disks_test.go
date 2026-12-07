package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// FID-22: the two Blackbox disk tools against a fake dashboard that counts every request it receives.

type bbdFake struct {
	srv    *httptest.Server
	mu     sync.Mutex
	hits   []string
	bodies map[string]string
	status int
	body   map[string]any // the failure body, when status is set
}

func newBbdFake(t *testing.T) *bbdFake {
	f := &bbdFake{bodies: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *bbdFake) bridge() *Bridge { return newBridge(fixed(f.srv.URL), f.srv.Client()) }

func (f *bbdFake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.hits)
}

func (f *bbdFake) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	key := r.Method + " " + r.URL.Path
	f.hits = append(f.hits, key)
	f.bodies[key] = string(raw)
	status, body := f.status, f.body
	f.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
		return
	}
	sel := map[string]any{"mode": "selected", "letters": []any{"E"}, "shares": []any{`\\fileserver\backups`}}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/blackbox/this-pc/disks":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"saved": true, "selection": sel, "recordingDrive": "D", "recorderTakesIt": true, "hostPath": "PLANTED-PATH",
			"drives": []any{map[string]any{"letter": "D", "label": "Data\x1b[31m", "type": "fixed", "system": false, "freeBytes": 5, "totalBytes": 10, "pickable": true, "recording": true}},
			"disks": map[string]any{"mode": "selected", "rows": []any{
				map[string]any{"path": `\\fileserver\backups`, "type": "share", "state": "waiting", "freePercent": 43.9, "freeBytes": 439, "totalBytes": 1000, "lastGoodAt": "2026-12-06T09:56:15Z"},
				map[string]any{"path": `\\old\share`, "type": "share", "state": "unreachable", "reason": "notFound"},
			}},
		})
	case r.Method == http.MethodPost && r.URL.Path == "/api/blackbox/this-pc/disks/plan":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"changed": true, "before": map[string]any{"mode": "recording", "letters": []any{}, "shares": []any{}}, "after": sel, "saved": false,
			"addedLetters": []any{"E"}, "removedLetters": []any{}, "addedShares": []any{`\\fileserver\backups`}, "removedShares": []any{},
			"watching": 3, "recordingDrive": "D", "notes": []any{"Saving restarts the recorder, so recording pauses for a few seconds."},
			"paths":    []any{map[string]any{"path": `\\fileserver\backups`, "type": "share", "state": "waiting"}},
			"settings": map[string]any{"diskDrives": sel}, "qtext": "PLANTED-QTEXT",
		})
	default:
		w.WriteHeader(404)
	}
}

func TestFID22GetDisksShapeAndWhatIsLeftOut(t *testing.T) {
	f := newBbdFake(t)
	m := bbrCall(t, f.bridge(), "blackbox_get_disks", `{}`)
	if m["saved"] != true || m["recorderTakesIt"] != true || m["recordingDrive"] != "D" || m["tooOld"] != nil {
		t.Fatalf("answer = %v", m)
	}
	if sel, _ := m["selection"].(map[string]any); sel["mode"] != "selected" {
		t.Fatalf("selection = %v", m["selection"])
	}
	raw, _ := json.Marshal(m)
	for _, bad := range []string{"PLANTED", "hostPath", "\x1b", "\\u001b"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("the answer holds %q: %s", bad, raw)
		}
	}
	rows := m["disks"].(map[string]any)["rows"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["state"] != "waiting" || rows[1].(map[string]any)["reason"] != "notFound" {
		t.Fatalf("rows = %v", rows)
	}
	if got := f.hits; len(got) != 1 || got[0] != "GET /api/blackbox/this-pc/disks" {
		t.Fatalf("requests = %v", got)
	}
}

func TestFID22PlanDisksPlansAndNeverApplies(t *testing.T) {
	f := newBbdFake(t)
	m := bbrCall(t, f.bridge(), "blackbox_plan_disks", `{"mode":"selected","letters":["E"],"shares":["\\\\fileserver\\backups"],"check":true}`)
	if m["applied"] != false || m["changed"] != true || m["watching"] != float64(3) {
		t.Fatalf("answer = %v", m)
	}
	if raw, _ := json.Marshal(m); strings.Contains(string(raw), "PLANTED") {
		t.Errorf("planted text came back: %s", raw)
	}
	if p, _ := m["paths"].([]any); len(p) != 1 || p[0].(map[string]any)["state"] != "waiting" {
		t.Fatalf("paths = %v", m["paths"])
	}
	for _, h := range f.hits {
		if h != "POST /api/blackbox/this-pc/disks/plan" {
			t.Errorf("the tool called %s: only the plan route may be reached (saving is window-only)", h)
		}
	}
	body := f.bodies["POST /api/blackbox/this-pc/disks/plan"]
	if !strings.Contains(body, `"check":true`) || !strings.Contains(body, `"mode":"selected"`) {
		t.Errorf("body = %s", body)
	}
	// Empty lists are sent as lists, so the plan replaces the whole choice.
	bbrCall(t, f.bridge(), "blackbox_plan_disks", `{"mode":"all"}`)
	if body = f.bodies["POST /api/blackbox/this-pc/disks/plan"]; !strings.Contains(body, `"letters":[]`) || !strings.Contains(body, `"shares":[]`) || strings.Contains(body, "check") {
		t.Errorf("body = %s", body)
	}
}

func TestFID22DisksBadInputIsRefusedWithZeroRequests(t *testing.T) {
	f := newBbdFake(t)
	b := f.bridge()
	many := `["` + strings.Repeat(`a","`, 16) + `a"]`
	bad := map[string][]string{
		"blackbox_get_disks":  {`{"x":1}`, `[]`},
		"blackbox_plan_disks": {`{}`, `{"mode":""}`, `{"mode":"some"}`, `{"mode":"ALL"}`, `{"mode":"selected","letters":["EE"]}`, `{"mode":"selected","letters":["1"]}`, `{"mode":"selected","letters":"E"}`, `{"mode":"all","shares":` + many + `}`, `{"mode":"all","save":true}`, `{"mode":"all","check":"yes"}`},
	}
	for tool, list := range bad {
		for _, args := range list {
			if _, err := b.call(context.Background(), tool, json.RawMessage(args)); Code(err) != CodeInvalidArguments {
				t.Errorf("%s %s: %v", tool, args, err)
			}
		}
	}
	if f.count() != 0 {
		t.Fatalf("the dashboard received %d requests", f.count())
	}
}

func TestFID22DisksFailuresAreFixedSentences(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   map[string]any
		code   string
		text   string
	}{
		{"too old", 409, map[string]any{"reason": "recorder-too-old", "what": bbdOld, "error": "PLANTED"}, CodeBackendUnavailable, bbdOld},
		{"too old for ticks is not this", 409, map[string]any{"reason": "recorder-too-old", "what": "PLANTED-WHAT"}, "", ""},
		{"bad path", 422, map[string]any{"reason": "bad-disks", "what": "x", "problems": []any{map[string]any{"field": "shares", "index": 1, "message": "That looks like a script, not a path."}}}, CodeInvalidArguments, "shares entry 2: That looks like a script, not a path."},
		{"not installed", 422, map[string]any{"reason": "not-installed", "what": "PLANTED"}, CodeBackendUnavailable, "No Blackbox is installed on this PC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newBbdFake(t)
			f.status, f.body = tc.status, tc.body
			_, err := f.bridge().call(context.Background(), "blackbox_plan_disks", json.RawMessage(`{"mode":"all"}`))
			var ce *CodedError
			if tc.code == "" {
				if errors.As(err, &ce) && strings.Contains(ce.Msg, "PLANTED") {
					t.Fatalf("planted text came back: %v", err)
				}
				return
			}
			if !errors.As(err, &ce) || ce.Code != tc.code || !strings.Contains(ce.Msg, tc.text) {
				t.Fatalf("error: %v", err)
			}
			if strings.Contains(err.Error(), "PLANTED") {
				t.Errorf("the error repeats server text: %v", err)
			}
		})
	}
}

func TestFID22DisksToolsAreReadOnlyAndRefusedOnAScopedBridge(t *testing.T) {
	defs := blackboxDisksTools()
	if len(defs) != 2 || defs[0]["name"] != "blackbox_get_disks" || defs[1]["name"] != "blackbox_plan_disks" {
		t.Fatalf("tools = %v", defs)
	}
	for _, d := range defs {
		ann := d["annotations"].(map[string]any)
		if ann["readOnlyHint"] != true || ann["destructiveHint"] != false {
			t.Errorf("%v is not read-only", d["name"])
		}
		if !strings.Contains(d["description"].(string), "Read-only") {
			t.Errorf("%v does not say it is read-only", d["name"])
		}
	}
}
