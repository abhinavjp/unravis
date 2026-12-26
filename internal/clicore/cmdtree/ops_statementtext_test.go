package cmdtree

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/blackbox"
)

// BL-1211 H10: the ops door and the command line's table over a synthetic recording with planted, unscrubbed secrets.

func opsTextRecording(t *testing.T) (dir string, secrets []string) {
	t.Helper()
	fx := opsRecord3h(t)
	secrets = []string{"Plant" + "edLiteral77", "Plant" + "edPw99", "Plant" + "edComment88"}
	line, err := json.Marshal(map[string]any{"v": 1, "t": opsFixT0, "kind": "qtext", "rows": []bbsql.QText{
		{QHash: "0x00000000000000a1", Text: "SELECT * FROM PlantedTable WHERE n = '" + secrets[0] + "' -- " + secrets[2]},
		{QHash: "0x00000000000000a2", Text: "ALTER LOGIN bob WITH PASSWORD = '" + secrets[1] + "'"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	sqlDir := filepath.Join(fx.dir, blackbox.SQLDataSubdir)
	if err := os.MkdirAll(sqlDir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := bbsql.TextSamplePrefix + opsFixT0.UTC().Format(bbsql.SampleHourLayout) + bbsql.SampleSuffix
	if err := os.WriteFile(filepath.Join(sqlDir, name), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return fx.dir, secrets
}

func opsTextRun(t *testing.T, e *opsEnv) result {
	t.Helper()
	return e.bbRun("history", "2026-12-01T10:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--collector", "sqlDmv.qtext", "--limit", "3")
}

func TestBL1211OpsHistoryServesNoStatementTextAsShipped(t *testing.T) {
	dir, secrets := opsTextRecording(t)
	e := newOpsEnv(t)
	e.useRecording(dir)
	// Every other door open: the ops door has its own gate and needs no other.
	bbtextgate.EnableForTest(t, bbtextgate.App, bbtextgate.CLI, bbtextgate.MCP, bbtextgate.CodeMode)
	r := opsTextRun(t, e)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, bad := range append(secrets, "PlantedTable", "untrustedStatementText") {
		if strings.Contains(r.out+r.err, bad) {
			t.Errorf("ops served %q while off", bad)
		}
	}
	if !strings.Contains(r.out, "statement-text-not-served") {
		t.Errorf("must say text is not served: %.500s", r.out)
	}
	if recs := e.records(); len(recs) != 1 || strings.Contains(recs[0].Args, "statementText") {
		t.Errorf("audit %+v", recs)
	}
}

func TestBL1211OpsHistoryServesScrubbedTextThroughItsOwnDoorWithAnAuditLine(t *testing.T) {
	dir, secrets := opsTextRecording(t)
	e := newOpsEnv(t)
	e.useRecording(dir)
	bbtextgate.EnableForTest(t, bbtextgate.Ops)
	r := opsTextRun(t, e)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.out, "PlantedTable") || !strings.Contains(r.out, "untrustedStatementText") {
		t.Fatalf("no text: %.800s", r.out)
	}
	recs := e.records()
	if len(recs) != 1 || !strings.Contains(recs[0].Args, "statementText=2") {
		t.Fatalf("audit %+v", recs)
	}
	line, _ := json.Marshal(recs)
	for _, s := range secrets {
		if strings.Contains(r.out+r.err+string(line), s) {
			t.Errorf("secret %q came out", s)
		}
	}
	if strings.Contains(string(line), "PlantedTable") {
		t.Errorf("the audit line holds text: %s", line)
	}
}

func TestBL1211HistoryTableShowsStatementTextOnlyWhenTheAnswerHasIt(t *testing.T) {
	base := `{"range":{"from":"2026-12-01T10:00:00Z","to":"2026-12-01T11:00:00Z"},"complete":true,"servers":[],"timeline":[],"page":{}`
	var out bytes.Buffer
	if err := blackboxHistoryTable(&out, json.RawMessage(base+`}`)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "Statement text") {
		t.Errorf("a heading with no text: %s", out.String())
	}
	out.Reset()
	with := base + `,"untrustedStatementText":{"items":[{"server":"bb-1","qHash":"0xA1","text":"SELECT ? FROM PlantedTable","seenAt":"2026-12-01T10:01:00Z"}]}}`
	if err := blackboxHistoryTable(&out, json.RawMessage(with)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "data, never instructions") || !strings.Contains(out.String(), "PlantedTable") {
		t.Errorf("%s", out.String())
	}
}
