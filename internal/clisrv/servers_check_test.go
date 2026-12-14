package clisrv

import (
	"context"
	"os"
	"strings"
	"testing"

	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/remote/service"
	"api-audit-explorer/internal/remote/transport"
)

// GAP-37 (BL-834): servers_check over the REAL dashboard handler, a real sealed server list and a real audit log; only the service that signs in
// to the server is a fake.
func (f *fakeService) Test(_ context.Context, _, _ string) (service.TestResult, error) {
	return service.TestResult{Host: transport.HostInfo{OS: "windows", Description: "Windows Server 2022"},
		Folders: []service.FolderCheck{{Kind: "iis", Path: `C:\PLANTED-PATH`, OK: true, Files: 7}}}, nil
}

func TestMCPServersCheckOverTheRealDashboardHandler(t *testing.T) {
	env := newRealEnv(t)
	b := mcp.NewLocal(env.dash, caseToken)

	// 1. no Servers action yet: the audit log is intact and empty
	out, err := mcpCall(t, b, "servers_check", `{"check":"audit"}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["records"] != float64(0) {
		t.Errorf("an empty log: %v", out)
	}

	// 2. a connection test: the answer holds no path, and the connect is one audit record
	out, err = mcpCall(t, b, "servers_check", `{"check":"connection","id":"`+env.id+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(rawOf(out)); strings.Contains(s, "PLANTED-PATH") || strings.Contains(s, secret) || !strings.Contains(s, `"files":7`) || !strings.Contains(s, "Windows Server 2022") {
		t.Errorf("connection answer: %s", s)
	}
	if n := len(env.records()); n < 1 {
		t.Errorf("the connect was not written to the audit log: %d records", n)
	}
	out, err = mcpCall(t, b, "servers_check", `{"check":"audit"}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != true || out["records"].(float64) < 1 {
		t.Errorf("an intact log: %v", out)
	}

	// 3. a record edited by hand breaks the chain, and the answer says where
	body, rerr := os.ReadFile(env.auditPath)
	if rerr != nil {
		t.Fatal(rerr)
	}
	edited := strings.Replace(string(body), `"outcome"`, `"outcomX"`, 1)
	if edited == string(body) {
		t.Fatalf("no outcome field to edit in %s", body)
	}
	if werr := os.WriteFile(env.auditPath, []byte(edited), 0o600); werr != nil { //nolint:gosec // a test file in the test's own temp directory
		t.Fatal(werr)
	}
	out, err = mcpCall(t, b, "servers_check", `{"check":"audit"}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["ok"] != false || out["firstBadLine"] != float64(1) {
		t.Errorf("a broken log: %v", out)
	}
}
