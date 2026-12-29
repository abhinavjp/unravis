package codemode

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/remote/registry"
	"api-audit-explorer/internal/server"
)

// BL-1073: a script reaches the settings history through the same tool as the command line and MCP, so what the server wrote into the
// history does not reach a script either.
type historyService struct{ server.ServersService }

func (historyService) ConfigHistory(context.Context, string, string) (blackbox.ConfigHistory, error) {
	return blackbox.ConfigHistory{Lines: []blackbox.AuditLine{{Seq: 1, Who: "PLANTED-WHO", Verb: "services-add", Detail: "services.watch add PLANTED-NAME",
		Result: "applied", Before: "PLANTED-BEFORE", After: "PLANTED-AFTER", Prev: "PLANTED-PREV", Hash: "PLANTED-HASH"}}, Problem: "PLANTED-PROBLEM"}, nil
}

func TestConfigHistoryInAScriptNeverHoldsWhatTheServerWrote(t *testing.T) {
	dir := t.TempDir()
	reg, err := registry.New(filepath.Join(dir, "servers.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	entry, err := reg.Add(registry.AddInput{Name: "web-1", Host: "web-1.example.test", Port: 22, User: "audit", OS: "windows", Auth: "password", Secret: "pw-not-real",
		Transports: []string{"ssh"}})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.New(audit.NewDemo(demoNow), nil, testToken, false,
		server.WithServers(server.ServersDeps{Reg: reg, Svc: historyService{}, StagingRoot: filepath.Join(dir, "pulled"), AuditPath: filepath.Join(dir, "audit", "a.jsonl")}))
	var answer json.RawMessage
	e := newEnv(t, func(w *fakeWorker) {
		answer, _ = w.Call("servers_config_history", map[string]any{"id": entry.ID})
		w.done(1)
	})
	e.hosts = func(scope HostScope) Host { return DashboardHosts(handler, testToken)(scope) }
	res := e.run(`return await unravis.servers_config_history({id: "` + entry.ID + `"})`)
	e.wantStatus(res, casestore.RunOK, "")
	text := string(answer)
	if !strings.Contains(text, "services.watch add (name not shown)") || strings.Contains(text, "PLANTED") {
		t.Errorf("the script was told: %s", text)
	}
}
