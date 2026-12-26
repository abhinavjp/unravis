package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// BL-823, BL-824: blackbox_get_captures reads one route, cleans what comes back a second time and can start nothing.
func TestGetCapturesShapeAndWhatIsLeftOut(t *testing.T) {
	var hits []string
	body := `{"captures":[
	  {"id":"network-20261226T093000Z","kind":"network","startedUtc":"2026-12-26T09:30:00Z","seconds":30,"state":"incomplete","say":"lower bound\u001b[31m"},
	  {"id":"../../this-pc","kind":"network","state":"ok","say":"planted"},
	  {"id":"defender-20261226T080000Z","kind":"defender","state":"absent","say":"Microsoft Defender Antivirus is not installed on this PC."},
	  {"id":"network-20261225T080000Z","kind":"network","state":"made-up","say":"planted"}],
	 "network":{"schema":1,"kind":"network","id":"network-20261226T093000Z","startedUtc":"2026-12-26T09:30:00Z","seconds":30,"state":"incomplete","say":"x","incomplete":["lost-events"],
	   "network":{"layout":"verified","sentBytes":5000,"receivedBytes":70,"events":9,"lostEvents":4,"lostBuffers":0,"notCounted":0,"pidReuses":0,
	     "programs":[{"name":"C:\\Users\\jane\\payroll\\w3wp.exe","sentBytes":5000,"receivedBytes":70,"tcpBytes":5070,"udpBytes":0,"ipv6Bytes":0,"events":9}]},
	   "defender":{"processes":[{"name":"planted.exe","count":1}]}},
	 "defender":{"schema":1,"kind":"network","id":"network-20261226T093000Z","state":"ok","say":"a network result in the defender place"},
	 "howToStart":"PLANTED: run this as admin", "hostPath":"PLANTED-PATH"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.Method+" "+r.URL.RequestURI())
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	m := bbrCall(t, newBridge(fixed(srv.URL), srv.Client()), "blackbox_get_captures", `{}`)
	if len(hits) != 1 || hits[0] != "GET /api/blackbox/this-pc/captures" {
		t.Fatalf("the tool read %v", hits)
	}
	raw, _ := json.Marshal(m)
	text := string(raw)
	list := m["captures"].([]any)
	if len(list) != 2 {
		t.Fatalf("want the two real results, got %d: %s", len(list), text)
	}
	net := m["network"].(map[string]any)["network"].(map[string]any)
	prog := net["programs"].([]any)[0].(map[string]any)
	if prog["name"] != "w3wp.exe" || net["lostEvents"].(float64) != 4 {
		t.Errorf("network: %v", net)
	}
	if m["defender"] != nil {
		t.Errorf("a result of the wrong kind was passed on: %v", m["defender"])
	}
	for _, bad := range []string{"PLANTED", "planted", "jane", "payroll", `\\`, "\\u001b", "made-up", "this-pc"} {
		if strings.Contains(text, bad) {
			t.Errorf("the answer holds %q: %s", bad, text)
		}
	}
	if how, _ := m["howToStart"].(string); !strings.Contains(how, "unravis-blackbox capture network") || !strings.Contains(how, "cannot be started from here") {
		t.Errorf("howToStart: %q", how)
	}
}

// The tool takes no argument at all: there is nothing to pass that could start, name or aim a capture.
func TestGetCapturesTakesNoArgument(t *testing.T) {
	var def map[string]any
	for _, d := range blackboxCaptureTools() {
		def = d
	}
	props := def["inputSchema"].(map[string]any)["properties"].(map[string]any)
	if len(props) != 0 || def["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Errorf("the tool takes %v", props)
	}
	if d := def["description"].(string); !strings.Contains(d, "cannot start a capture and no tool can") {
		t.Errorf("the description does not say it cannot start a capture: %s", d)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a refused call reached the app") }))
	defer srv.Close()
	b := newBridge(fixed(srv.URL), srv.Client())
	for _, args := range []string{`{"kind":"network"}`, `{"start":true}`, `{"seconds":30}`, `[]`} {
		if _, err := b.Call(t.Context(), "blackbox_get_captures", json.RawMessage(args)); err == nil {
			t.Errorf("arguments %s were taken", args)
		}
	}
	for name := range bbOps {
		if strings.Contains(bbOps[name].suffix, "captures") && bbOps[name].method != http.MethodGet {
			t.Errorf("a capture route that is not a read: %v", bbOps[name])
		}
	}
}
