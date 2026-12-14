package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// GAP-37 (BL-834): servers_check against the fake dashboard of servers_test.go. The real handler of the audit check runs in
// internal/clisrv/servers_check_test.go.

func TestServersCheckRefusesBadArgumentsBeforeAnyRequest(t *testing.T) {
	f := newSrvFake(t)
	b := f.bridge()
	for _, a := range []string{`{}`, `{"check":"nope"}`, `{"check":"connection"}`, `{"check":"connection","id":"srv-1"}`, `{"check":"audit","id":"` + srvTestID + `"}`,
		`{"check":"audit","machine":"web1"}`, `{"check":"connection","id":"` + srvTestID + `","machine":"a\nb"}`, `{"check":"connection","id":"` + srvTestID + `","extra":1}`} {
		if _, err := b.call(context.Background(), "servers_check", json.RawMessage(a)); err == nil {
			t.Errorf("%s was accepted", a)
		}
	}
	if f.count() != 0 {
		t.Fatalf("requests were made: %s", f.hitList())
	}
}

func TestServersCheckConnectionKeepsOnlyWhatWorked(t *testing.T) {
	f := newSrvFake(t)
	got, err := f.bridge().call(context.Background(), "servers_check", json.RawMessage(`{"check":"connection","id":"`+srvTestID+`","machine":"web1"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if f.hitList() != "POST /api/servers/"+srvTestID+"/test" || !strings.Contains(f.bodies["POST /api/servers/"+srvTestID+"/test"], `"machine":"web1"`) {
		t.Errorf("hits %s bodies %v", f.hitList(), f.bodies)
	}
	for _, bad := range []string{"PLANTED", "/root", `"path"`, `"error"`} {
		if strings.Contains(s, bad) {
			t.Errorf("%s leaked: %s", bad, s)
		}
	}
	for _, want := range []string{`"check":"connection"`, `"os":"linux"`, `"clockOffsetSeconds":1.5`, `"kind":"iis","ok":true,"files":12`, `"failed":"The folder could not be listed."`, `"state":"recording"`, `"writeOK":true`} {
		if !strings.Contains(s, want) {
			t.Errorf("answer lacks %s: %s", want, s)
		}
	}
}

func TestServersCheckAuditChain(t *testing.T) {
	f := newSrvFake(t)
	got, err := f.bridge().call(context.Background(), "servers_check", json.RawMessage(`{"check":"audit"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if f.hitList() != "GET /api/servers/audit/verify" || !strings.Contains(s, `"ok":false`) || !strings.Contains(s, `"firstBadLine":4`) || !strings.Contains(s, `"records":9`) {
		t.Errorf("hits %s answer %s", f.hitList(), s)
	}
}

func TestServersCheckFailureIsAFixedSentenceAndScopedBridgeIsRefused(t *testing.T) {
	f := newSrvFake(t)
	f.status, f.reason, f.errMsg = 502, "need-host-key", "PLANTED-ERR"
	_, err := f.bridge().call(context.Background(), "servers_check", json.RawMessage(`{"check":"connection","id":"`+srvTestID+`"}`))
	if err == nil || strings.Contains(err.Error(), "PLANTED") || !strings.Contains(err.Error(), "host key") {
		t.Errorf("failure: %v", err)
	}
	f2 := newSrvFake(t)
	b := f2.bridge()
	b.scoped = true
	if _, err := b.call(context.Background(), "servers_check", json.RawMessage(`{"check":"audit"}`)); err == nil || f2.count() != 0 {
		t.Errorf("a scoped bridge reached the app: %v %d", err, f2.count())
	}
}

// machine comes from the server list (typed by the person who saved it), so the envelope must name it as untrusted.
func TestServersCheckNamesMachineAsUntrusted(t *testing.T) {
	if !listed(toolShapes["servers_check"].untrusted, "machine") {
		t.Errorf("servers_check does not list machine as untrusted: %v", toolShapes["servers_check"].untrusted)
	}
}
