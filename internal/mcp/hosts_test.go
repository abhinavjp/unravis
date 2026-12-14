package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// GAP-13: hosts_list against a fake dashboard. The real route runs in internal/clisrv/hosts_test.go.

const hostsAnswer = `{"version":1,"hosts":[
{"label":"WEB-01","aliases":["PLANTED-RAW-NAME-1","PLANTED-RAW-NAME-2"],"role":"iis","tz":"Europe/London","logicalCores":8,"runtime":"dotnet"},
{"label":"SQL-01","role":"sql"}]}`

func TestHostsListGivesLabelsAndAliasCountsNeverTheAliasNames(t *testing.T) {
	f := newClFake(t)
	f.answer = hostsAnswer
	got, err := f.bridge().call(context.Background(), "hosts_list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	if strings.Contains(s, "PLANTED") {
		t.Fatalf("an alias (a raw host name) was returned: %s", s)
	}
	for _, want := range []string{`"label":"WEB-01"`, `"aliasCount":2`, `"timeZone":"Europe/London"`, `"logicalCores":8`, `"role":"sql"`, `"aliasCount":0`, `"count":2`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in %s", want, s)
		}
	}
	if len(f.hits) != 1 || f.hits[0] != "GET /api/hosts" {
		t.Errorf("hits %v", f.hits)
	}
}

func TestHostsListRefusesArgumentsAndAScopedBridgeBeforeAnyRequest(t *testing.T) {
	f := newClFake(t)
	f.answer = hostsAnswer
	if _, err := f.bridge().call(context.Background(), "hosts_list", json.RawMessage(`{"label":"x"}`)); err == nil {
		t.Errorf("an argument was accepted")
	}
	b := newBridge(fixed(f.srv.URL), f.srv.Client(), WithSources([]string{"s1"}))
	b.cs = &csLimit{}
	_, err := b.call(context.Background(), "hosts_list", json.RawMessage(`{}`))
	var ce *CodedError
	if !errors.As(err, &ce) || ce.Wire != WirePermissionRequired {
		t.Errorf("scoped bridge: %v", err)
	}
	if len(f.hits) != 0 {
		t.Errorf("requests were made: %v", f.hits)
	}
}

func TestHostsListFailureIsFixedWords(t *testing.T) {
	f := newClFake(t)
	f.status = 423
	_, err := f.bridge().call(context.Background(), "hosts_list", json.RawMessage(`{}`))
	if err == nil || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("a refused read: %v", err)
	}
}
