package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BL-1073: every sentence the recorder writes for a change is still recognised, so a new or reworded one fails here and not in the field.
func TestServersHistoryRebuildsEveryRecorderSentence(t *testing.T) {
	on, every := true, 30
	ops := []blackbox.ChangeOp{
		{Verb: blackbox.OpCollector, ID: "host.tcp", On: &on, EverySec: &every},
		{Verb: blackbox.OpCounterAdd, Path: `\Memory\Available MBytes`}, {Verb: blackbox.OpCounterRemove, Path: `\Memory\Available MBytes`},
		{Verb: blackbox.OpRollback}, {Verb: blackbox.OpProbePort, Port: 1433}, {Verb: blackbox.OpProbePort},
		{Verb: blackbox.OpProbeInstance, Instance: "SQLEXPRESS"}, {Verb: blackbox.OpProbeInstance},
		{Verb: blackbox.OpProbeCert, Cert: blackbox.ProbeCertFetched}, {Verb: blackbox.OpProbeCert, Cert: blackbox.ProbeCertOff},
		{Verb: blackbox.OpSQLProfile, Profile: blackbox.SQLProfileDeep}, {Verb: blackbox.OpSQLQueryText, QueryText: "on"},
		{Verb: blackbox.OpSQLQueryStore, QueryStore: "off"}, {Verb: blackbox.OpKeepDays, KeepDays: 30}, {Verb: blackbox.OpKeepMaxGB, MaxGB: 3.5},
		{Verb: blackbox.OpProcessScope, Scope: "top50"},
		{Verb: blackbox.OpServicesAdd, Name: "W3SVC"}, {Verb: blackbox.OpServicesRemove, Name: "W3SVC"},
	}
	for _, trigger := range blackbox.AutoTriggers() {
		ops = append(ops, blackbox.ChangeOp{Verb: blackbox.OpAutoSnapshot, Trigger: trigger, On: &on, Minutes: 5})
	}
	for _, id := range bbsql.ExtraKinds() {
		ops = append(ops, blackbox.ChangeOp{Verb: blackbox.OpSQLExtraAdd, Extra: id}, blackbox.ChangeOp{Verb: blackbox.OpSQLExtraRemove, Extra: id})
	}
	for _, op := range ops {
		for _, result := range []string{"applied", "refused"} {
			detail := op.Describe()
			if result == "refused" {
				detail += " (not applied)"
			}
			if !srvKnownVerb(op.Verb) || srvHistoryDetail(op.Verb, result, detail) == srvHistoryNotShown {
				t.Errorf("%s: %q is not recognised", op.Verb, detail)
			}
		}
	}
	roll := "the change history moved to a new file (" + blackbox.AuditArchiveName(5000) + " holds the earlier lines)"
	if got := srvHistoryDetail(srvVerbRoll, "rolled", roll); got == srvHistoryNotShown {
		t.Errorf("roll: %q", roll)
	}
	for _, p := range []string{blackbox.AuditArchivesCurrentProblem(false, nil), blackbox.AuditAnchorMissing, "line 3 was changed", "line 2 does not follow line 1"} {
		if srvHistoryProblem(p, false) == srvHistoryOtherProblem {
			t.Errorf("problem %q has no sentence", p)
		}
	}
}

// The route's own refusal for a server with no history folder is told in words about that folder, and a bad id asks nothing.
func TestServersHistoryRefusals(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"PLANTED","reason":"folder-not-allowed"}`))
	}))
	defer srv.Close()
	b := newBridge(fixed(srv.URL), srv.Client())
	_, err := b.call(context.Background(), "servers_config_history", json.RawMessage(`{"id":"`+srvTestID+`"}`))
	if err == nil || !strings.Contains(err.Error(), "config-changes") || strings.Contains(err.Error(), "PLANTED") {
		t.Errorf("no history folder: %v", err)
	}
	if _, err := b.call(context.Background(), "servers_config_history", json.RawMessage(`{"id":"`+srvTestID+`/../x"}`)); err == nil || hits != 1 {
		t.Errorf("a bad id: %v, %d requests", err, hits)
	}
	b.scoped = true
	if _, err := b.call(context.Background(), "servers_config_history", json.RawMessage(`{"id":"`+srvTestID+`"}`)); err == nil || hits != 1 {
		t.Errorf("a scoped bridge: %v, %d requests", err, hits)
	}
}
