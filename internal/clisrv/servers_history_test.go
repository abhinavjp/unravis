package clisrv

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/mcp"
)

// BL-1073: the settings history over the REAL dashboard handler; only the service that reads the server is a fake. Every field of the
// history a remote server can fill holds a sentinel, and none may reach the MCP tool or the command line.
func (f *fakeService) ConfigHistory(context.Context, string, string) (blackbox.ConfigHistory, error) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	line := func(seq int, verb, detail, result string, ref int) blackbox.AuditLine {
		return blackbox.AuditLine{Seq: seq, At: at, Who: "PLANTED-WHO", Verb: verb, Detail: detail, Result: result, Ref: ref,
			Before: "PLANTED-BEFORE", After: "PLANTED-AFTER", Prev: "PLANTED-PREV", Hash: "PLANTED-HASH"}
	}
	return blackbox.ConfigHistory{Lines: []blackbox.AuditLine{
		line(1, "collector", "collector host.tcp off, every 30 s", "applied", 7),
		line(2, "counter-add", `counters.extra add \PLANTED-COUNTER(x)\y`, "refused", 0),
		line(3, "services-add", "services.watch add PLANTED-SERVICE", "applied", 0),
		line(4, "keep-days", "keep.days 30 password=PLANTED-TAIL", "applied", 0),
		line(5, "PLANTED-VERB", "PLANTED-DETAIL", "PLANTED-RESULT", 0),
		line(6, "recover", "probe.instance PLANTED-INSTANCE (the process that made it did not finish)", "recovered", 6),
		line(7, "recover", "an unfinished change could not be undone (PLANTED-WHY)", "recover-failed", 99),
		line(8, "certificate check skipped on this PC", "source=sql address=PLANTED-ADDRESS mode=trust", "saved", 0),
	}, Verified: false, Problem: "line 9 was changed PLANTED-PROBLEM", Pending: true}, nil
}

func TestServersConfigHistoryNeverPassesOnWhatTheServerWrote(t *testing.T) {
	env := newRealEnv(t)
	b := mcp.NewLocal(env.dash, caseToken)
	out, err := mcpCall(t, b, "servers_config_history", `{"id":"`+env.id+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	cli := op(t, Handler(Deps{Backend: MCPBackend(mcp.NewLocal(env.dash, caseToken)), Info: func() Info { return Info{} }, Logf: func(string, ...any) {}}),
		"servers.config.history", `{"id":"`+env.id+`"}`)
	if !cli.OK {
		t.Fatalf("cli: %s", cli.Raw)
	}
	for door, text := range map[string]string{"mcp": string(rawOf(out)), "cli": cli.Raw} {
		for _, bad := range []string{"PLANTED", secret, `"who"`, `"before"`, `"after"`, `"prev"`, `"hash"`} {
			if strings.Contains(text, bad) {
				t.Errorf("%s answer holds %q: %s", door, bad, text)
			}
		}
	}
	var got struct {
		Changes           []mcp.ServerConfigChange `json:"changes"`
		Verified, Pending bool
		Problem           string
	}
	if err := json.Unmarshal(rawOf(out), &got); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		verb, result, detail string
		ref                  int
	}{
		{"collector", "applied", "collector host.tcp off, every 30 s", 0},
		{"counter-add", "refused", "counters.extra add (path not shown)", 0},
		{"services-add", "applied", "services.watch add (name not shown)", 0},
		{"keep-days", "applied", "not shown", 0},
		{"unknown", "unknown", "not shown", 0},
		{"recover", "recovered", "probe.instance (name not shown) (the process that made it did not finish)", 6},
		{"recover", "recover-failed", "an unfinished change could not be undone", 0},
		{"certificate check skipped on this PC", "saved", "source=sql mode=trust (address not shown)", 0},
	}
	if len(got.Changes) != len(want) {
		t.Fatalf("%d changes: %s", len(got.Changes), rawOf(out))
	}
	for i, w := range want {
		c := got.Changes[i]
		if c.Seq != i+1 || c.At == nil || c.Verb != w.verb || c.Result != w.result || c.Detail != w.detail || c.Ref != w.ref {
			t.Errorf("row %d: %+v, want %+v", i, c, w)
		}
	}
	if got.Verified || !got.Pending || got.Problem != "The history could not be checked." {
		t.Errorf("state: %+v", got)
	}
	records := env.records()
	if len(records) == 0 {
		t.Error("the read was not written to the Servers audit log")
	}
}
