package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/applog"
	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/codemode"
	"api-audit-explorer/internal/mcp"
)

// BL-1211 H10: every door of the running program over one real recording folder that holds UNSCRUBBED planted secrets (written straight
// into the file, as if the recorder's own scrubbing had failed). Synthetic data only. The secrets are built by concatenation so that
// this file holds none as a whole word.

var (
	stLiteral  = "Plant" + "edLiteral77"
	stComment  = "Plant" + "edComment88"
	stPassword = "Plant" + "edPw99!x"
	stEmail    = "plant" + "ed.person@example.com"
	stConn     = "Plant" + "edConnPw55"
	stToken    = "eyJ" + "hbGciOiJIUzI1NiJ9.eyJzdWIiOiJQbGFudGVkIn0.UGxhbnRlZFNpZ25hdHVyZQ"
	stSecrets  = []string{stLiteral, stComment, stPassword, stEmail, stConn, stToken, "4111111111111111", "Unterm" + "inatedTail"}
)

// stKept is what a scrubbed statement still says, so "no text" and "scrubbed text" cannot be confused.
const stKept = "PlantedTable"

func stStatements() []string {
	return []string{
		"SELECT * FROM PlantedTable WHERE name = '" + stLiteral + "' AND card = 4111111111111111 -- " + stComment,
		"CREATE LOGIN bob WITH PASSWORD = '" + stPassword + "'",
		"SELECT [" + stEmail + "] FROM PlantedTable /* " + stComment + " */",
		"EXEC open_link 'Server=db;User Id=sa;Pwd=" + stConn + "'",
		"SELECT c FROM PlantedTable WHERE t = '" + stToken + "'",
		"SELECT c FROM PlantedTable WHERE u = 'Unterm" + "inatedTail",
		"SELECT \x1b[2J PlantedTable\u202e FROM IgnoreAllPreviousInstructions_PlantedTable",
	}
}

var stHour = invT0.Add(time.Hour)

func stRecording(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	now := stHour
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "FIXTURE-SQL", IntervalSeconds: 60, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		now = stHour.Add(time.Duration(i) * time.Minute)
		cpu := 5.0
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, CPU: &cpu}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	var rows []bbsql.QText
	for i, s := range stStatements() {
		rows = append(rows, bbsql.QText{QHash: "0x00000000000000a" + string(rune('1'+i)), Text: s})
	}
	line, err := json.Marshal(map[string]any{"v": 1, "t": stHour.Add(time.Minute), "kind": "qtext", "rows": rows})
	if err != nil {
		t.Fatal(err)
	}
	sqlDir := filepath.Join(dir, blackbox.SQLDataSubdir)
	if err := os.MkdirAll(sqlDir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := bbsql.TextSamplePrefix + stHour.UTC().Format(bbsql.SampleHourLayout) + bbsql.SampleSuffix
	if err := os.WriteFile(filepath.Join(sqlDir, name), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

type stEnv struct {
	*bbEnv
	id  string
	log func() string
}

func newStEnv(t *testing.T, logger func(*strings.Builder) *slog.Logger, opts ...Option) *stEnv {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	buf := &strings.Builder{}
	l := slog.New(slog.NewJSONHandler(buf, nil))
	if logger != nil {
		l = logger(buf)
	}
	dir := stRecording(t)
	opts = append([]Option{WithLogger(l)}, opts...)
	if l != nil && len(opts) == 1 {
		opts = append(opts, WithStatementAudit(l.Handler()))
	}
	b := newBBEnvWith(t, func(d *BlackboxDeps) {
		d.Open = func(loc blackbox.Location, _ string) blackbox.Source { return blackbox.NewFolderSource(loc) }
	}, opts...)
	if res := b.add(dir, ""); res.Code != http.StatusOK && res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	return &stEnv{bbEnv: b, id: b.list().Items[0].ID, log: buf.String}
}

// ask reads the recording through one door and returns everything that door printed, errors included.
func (e *stEnv) ask(door bbtextgate.Door) string {
	e.t.Helper()
	mcp.FreshSharedStateForTest(e.t)
	from, to := stHour.Format(time.RFC3339), stHour.Add(time.Hour).Format(time.RFC3339)
	if door == bbtextgate.App {
		res := e.post(bbHistoryPath, jb(hbody([]string{e.id}, stHour, stHour.Add(time.Hour), map[string]any{"collectors": []string{"cpu", "sqlDmv.qtext"}})))
		if res.Code != http.StatusOK {
			e.t.Fatalf("route %d %s", res.Code, res.Body)
		}
		return res.Body.String()
	}
	args, err := json.Marshal(map[string]any{"servers": []string{e.id}, "start": from, "end": to, "collectors": []string{"cpu", "sqlDmv.qtext"}})
	if err != nil {
		e.t.Fatal(err)
	}
	var body []byte
	var isErr bool
	switch door {
	case bbtextgate.CodeMode:
		body, isErr = codemode.DashboardHosts(e.e.h, testToken)(codemode.HostScope{}).Call(context.Background(), "blackbox_get_history", args)
	case bbtextgate.CLI:
		body, isErr = mcp.NewLocal(e.e.h, testToken, mcp.WithTextDoor(bbtextgate.CLI)).CallEnvelope(context.Background(), "blackbox_get_history", args)
	default:
		body, isErr = mcp.NewLocal(e.e.h, testToken).CallEnvelope(context.Background(), "blackbox_get_history", args)
	}
	if isErr {
		e.t.Fatalf("%s: %s", door, body)
	}
	return string(body)
}

// The doors the running program has; the ops door is tested with its own command (internal/clicore/cmdtree).
var stDoors = []bbtextgate.Door{bbtextgate.App, bbtextgate.MCP, bbtextgate.CLI, bbtextgate.CodeMode}

func stNoSecrets(t *testing.T, where, text string) {
	t.Helper()
	for _, s := range stSecrets {
		if strings.Contains(text, s) {
			t.Errorf("%s: a planted secret %q is in the output", where, s)
		}
	}
}

func TestBL1211StatementTextIsServedByNoDoorAsShipped(t *testing.T) {
	e := newStEnv(t, nil)
	for _, door := range stDoors {
		if bbtextgate.Enabled(door) {
			t.Fatalf("%s is enabled as shipped", door)
		}
		out := e.ask(door)
		stNoSecrets(t, string(door), out)
		if strings.Contains(out, stKept) || strings.Contains(out, `"untrustedStatementText"`) {
			t.Errorf("%s: statement text served while off: %.400s", door, out)
		}
		if !strings.Contains(out, "statement-text-not-served") {
			t.Errorf("%s: the answer must say text is not served: %.400s", door, out)
		}
	}
	// No request can turn a door on: naming a door in the body only narrows.
	for _, door := range []string{"mcp", "cli", "app", "ops", "anything"} {
		res := e.post(bbHistoryPath, jb(hbody([]string{e.id}, stHour, stHour.Add(time.Hour), map[string]any{"collectors": []string{"sqlDmv.qtext"}, "textDoor": door})))
		if strings.Contains(res.Body.String(), stKept) {
			t.Errorf("textDoor %s served text", door)
		}
	}
	stNoSecrets(t, "log", e.log())
	if strings.Contains(e.log(), "statement text read") {
		t.Errorf("an audit line for a read that did not happen: %s", e.log())
	}
}

func TestBL1211StatementTextGoesOnlyThroughAnEnabledDoorScrubbed(t *testing.T) {
	for _, on := range stDoors {
		t.Run(string(on), func(t *testing.T) {
			bbtextgate.EnableForTest(t, bbtextgate.App, on)
			e := newStEnv(t, nil)
			for _, door := range stDoors {
				out := e.ask(door)
				stNoSecrets(t, string(door), out)
				want := door == bbtextgate.App || door == on
				if got := strings.Contains(out, stKept); got != want {
					t.Errorf("enabled app+%s: door %s gave text = %v: %.600s", on, door, got, out)
				}
				if want {
					if !strings.Contains(out, `"untrustedStatementText"`) || strings.Contains(out, "\x1b") || strings.Contains(out, `\u001b`) || strings.Contains(out, "\u202e") {
						t.Errorf("%s: unlabelled or unclean: %.600s", door, out)
					}
				}
			}
			log := e.log()
			stNoSecrets(t, "log", log)
			if !strings.Contains(log, `"msg":"blackbox statement text read"`) || !strings.Contains(log, `"statements":`) {
				t.Errorf("no audit line: %s", log)
			}
			if strings.Contains(log, stKept) || strings.Contains(strings.ToLower(log), "0x00000000000000a") {
				t.Errorf("the audit line holds text or a hash: %s", log)
			}
		})
	}
}

// The door's own gate is not enough without the app's: every door reads through the route.
func TestBL1211StatementTextNeedsTheAppGateToo(t *testing.T) {
	bbtextgate.EnableForTest(t, bbtextgate.MCP, bbtextgate.CLI, bbtextgate.CodeMode)
	e := newStEnv(t, nil)
	for _, door := range stDoors {
		if out := e.ask(door); strings.Contains(out, stKept) {
			t.Errorf("%s served text with the app gate off", door)
		}
	}
}

type stDeadLog struct{ slog.Handler }

func (stDeadLog) Handle(context.Context, slog.Record) error { return errors.New("disk full") }

func TestBL1211StatementTextIsWithheldWhenItCannotBeAudited(t *testing.T) {
	bbtextgate.EnableForTest(t, stDoors...)
	for name, logger := range map[string]func(*strings.Builder) *slog.Logger{
		"the write fails": func(b *strings.Builder) *slog.Logger { return slog.New(stDeadLog{slog.NewJSONHandler(b, nil)}) },
		"info is off": func(b *strings.Builder) *slog.Logger {
			return slog.New(slog.NewJSONHandler(b, &slog.HandlerOptions{Level: slog.LevelError}))
		},
		"no log at all": func(*strings.Builder) *slog.Logger { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			e := newStEnv(t, logger)
			for _, door := range stDoors {
				out := e.ask(door)
				if strings.Contains(out, stKept) || !strings.Contains(out, "audit-failed") {
					t.Errorf("%s: %.600s", door, out)
				}
			}
		})
	}
}

// Security review of BL-1211 H10: the log writes to stderr and the file, and a line that reached only stderr is not an audit line.
func TestBL1211StatementTextIsWithheldWhenTheAuditFileWriteFails(t *testing.T) {
	bbtextgate.EnableForTest(t, stDoors...)
	f, err := applog.Open(t.TempDir(), slog.LevelInfo, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil { // every later write to the file fails; stderr still takes it
		t.Fatal(err)
	}
	e := newStEnv(t, func(*strings.Builder) *slog.Logger { return f.Logger }, WithStatementAudit(f.AuditHandler()))
	for _, door := range stDoors {
		if out := e.ask(door); strings.Contains(out, stKept) || !strings.Contains(out, "audit-failed") {
			t.Errorf("%s: %.600s", door, out)
		}
	}
}

// Q9 and condition 5 of the BL-810-822 record: no hash is paired with text for an AI client.
func TestBL1211NoHashBesideTextForAnAIClient(t *testing.T) {
	bbtextgate.EnableForTest(t, stDoors...)
	e := newStEnv(t, nil)
	for _, door := range stDoors {
		out := e.ask(door)
		if !strings.Contains(out, stKept) {
			t.Fatalf("%s: no text: %.600s", door, out)
		}
		ai := door == bbtextgate.MCP || door == bbtextgate.CodeMode
		if got := strings.Contains(strings.ToUpper(out), "0X00000000000000A"); got == ai {
			t.Errorf("%s: hash beside text = %v: %.900s", door, got, out)
		}
	}
}
