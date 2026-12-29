package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// Every SQL setup stage prints its own fixed sentence on the CLI, as text and as JSON, and never the cause behind it.
func TestFailSQLPrintsTheStageSentenceNeverTheCause(t *testing.T) {
	cause := errors.New(`open C:\Users\bob\blackbox.json: password=hunter2 access is denied`)
	stages := []string{"config-path", "config-invalid", "probe-port", "service-query", "sql-platform", "service-account", "program-dir",
		"program-folder", "config-missing", "config-lock", "data-folder", "grant", "record-write", "record-lock", "record-read", "folder-mismatch",
		"service-create", "state-write", "service-stop", "service-start", "service-remove", "login-cleanup", "text-cleanup", "delete-data", "launch-cleanup",
		"not-admin", "already-installed", "not-installed", "confirm-name", "login-invalid", "login-save", "login-handover", "sample-wait",
		"data-folder-denied", "data-folder-busy", "data-folder-account"}
	generic, _ := blackbox.SQLStageWords("helper-result")
	for _, stage := range stages {
		want, ok := blackbox.SQLStageWords(stage)
		if !ok || want == generic {
			t.Fatalf("%s: no specific sentence", stage)
		}
		err := &blackbox.InstallError{Stage: stage, Reason: blackbox.ReasonOther, Message: "raw message " + cause.Error(), Cause: cause}
		var out, errb bytes.Buffer
		if code := (answer{out: &out, err: &errb}).failSQL(err); code != exitFail {
			t.Fatalf("%s: exit %d", stage, code)
		}
		if got := strings.TrimSpace(errb.String()); got != want {
			t.Errorf("%s: text answer %q, want %q", stage, got, want)
		}
		out.Reset()
		errb.Reset()
		(answer{out: &out, err: &errb, asJSON: true}).failSQL(err)
		var doc map[string]any
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
		if doc["ok"] != false || doc["stage"] != stage || doc["message"] != want {
			t.Errorf("%s: json %v", stage, doc)
		}
		for _, text := range []string{out.String(), errb.String()} {
			if strings.Contains(text, "hunter2") || strings.Contains(text, "bob") || strings.Contains(text, "raw message") {
				t.Errorf("%s: the cause reached the answer: %q", stage, text)
			}
		}
	}
}

// Mongo and Redis failures with a reason this build has no sentence for still say what to do.
func TestUnknownMongoAndRedisReasonStillSaysWhatToDo(t *testing.T) {
	var out, errb bytes.Buffer
	(answer{out: &out, err: &errb}).failMongo("something-new")
	if got := strings.TrimSpace(errb.String()); got != mongoUnknownReasonSentence || !strings.Contains(got, "Run it again") {
		t.Errorf("mongo fallback: %q", got)
	}
	out.Reset()
	errb.Reset()
	(answer{out: &out, err: &errb, asJSON: true}).failRedis("something-new")
	if !strings.Contains(out.String(), "Run it again") {
		t.Errorf("redis fallback: %q", out.String())
	}
}

// A wide Mongo login is saved with a warning that reaches the text answer too.
func TestSetMongoWideWarningPrintsInTextAnswer(t *testing.T) {
	var out, errb bytes.Buffer
	a := answer{out: &out, err: &errb}
	a.ok("The Mongo login was saved.", map[string]any{"warnings": []blackbox.SetupWarning{{Code: "wide-rights", Text: "This MongoDB user can do more than read server figures. Unravis still only reads."}}})
	if s := out.String(); !strings.Contains(s, "Warning:") || !strings.Contains(s, "Unravis still only reads") {
		t.Errorf("text answer: %q", s)
	}
}

// The CLI's JSON answer always carries "warnings" as an array ([] when empty, never null) and cuts a long list to 20 plus one notice.
// (The web answer omits the field when empty; the CLI never does.)
func TestCLIAnswerWarningsAreAnArrayAndCapped(t *testing.T) {
	run := func(fields map[string]any) map[string]any {
		var out, errb bytes.Buffer
		if code := (answer{out: &out, err: &errb, asJSON: true}).ok("done", fields); code != exitOK {
			t.Fatalf("exit %d", code)
		}
		if strings.Contains(out.String(), `"warnings":null`) {
			t.Fatalf("warnings is null: %s", out.String())
		}
		var doc map[string]any
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	var none []blackbox.SetupWarning
	for _, fields := range []map[string]any{
		{"service": "x", "warnings": none},
		{"service": "x", "warnings": []blackbox.SetupWarning{}},
		{"service": "x", "warnings": []blackbox.SetupWarning(nil), "started": true},
	} {
		doc := run(fields)
		list, ok := doc["warnings"].([]any)
		if !ok || len(list) != 0 || doc["ok"] != true {
			t.Fatalf("warnings = %#v", doc["warnings"])
		}
	}
	var many []blackbox.SetupWarning
	for i := 0; i < 500; i++ {
		many = append(many, blackbox.SetupWarning{Code: "permissions-left-as-is", Kind: "notice", Text: strings.Repeat("t", 100)})
	}
	doc := run(map[string]any{"warnings": many})
	list, _ := doc["warnings"].([]any)
	last, _ := list[len(list)-1].(map[string]any)
	if len(list) != 21 || last["code"] != "more-warnings" || last["text"] != "and 480 more similar entries" {
		t.Fatalf("warnings = %d, last %v", len(list), last)
	}
	// The text answer prints the same capped list.
	var out, errb bytes.Buffer
	(answer{out: &out, err: &errb}).ok("done", map[string]any{"warnings": many})
	if !strings.Contains(out.String(), "and 480 more similar entries") || strings.Count(out.String(), "\n") > 25 {
		t.Fatalf("text answer: %q", out.String())
	}
}

// The Mongo wide-login sentence is true on this version and on an older helper that still refuses with the same reason.
func TestMongoTooWideSentenceIsTrueOnBothVersions(t *testing.T) {
	s := mongoReasonSentences["mongo-role-too-wide"]
	for _, want := range []string{"can do more than read (for example write)", "Unravis only reads", "On this version the login is accepted and saved; on an older version run the command again after updating."} {
		if !strings.Contains(s, want) {
			t.Errorf("sentence %q lacks %q", s, want)
		}
	}
}

// BL-1103: an unreadable settings file (not ErrNotExist and not ErrInvalidConfig) still gets its own stage sentence, never helper-result.
func TestLoadInstalledConfigUnreadableHasConfigMissingStage(t *testing.T) {
	dir := t.TempDir()
	_, err := loadInstalledConfig(dir)
	if err == nil {
		t.Fatal("expected error reading directory as config")
	}
	var out, errb bytes.Buffer
	if code := (answer{out: &out, err: &errb, asJSON: true}).failSQL(err); code != exitFail {
		t.Fatalf("code = %d, want %d", code, exitFail)
	}
	var doc map[string]any
	if uerr := json.Unmarshal(out.Bytes(), &doc); uerr != nil {
		t.Fatal(uerr)
	}
	want, _ := blackbox.SQLStageWords("config-missing")
	if doc["stage"] != "config-missing" || doc["message"] != want {
		t.Fatalf("got %v, want stage=config-missing message=%q", doc, want)
	}
}

// BL-1103: install-sql, enable-sql and remove-sql check administrator rights before reading settings.
func TestSQLCommandsCheckAdminBeforeReadingSettings(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(broken, []byte(`{invalid`), 0o600); err != nil {
		t.Fatal(err)
	}
	wantMsg, _ := blackbox.SQLStageWords("not-admin")
	for _, cmd := range []string{"install-sql", "enable-sql", "remove-sql"} {
		t.Run(cmd, func(t *testing.T) {
			env := &memEnv{prog: t.TempDir(), admin: false}
			d := deps{
				mgr:    &blackbox.Manager{Env: env},
				sqlMgr: &blackbox.SQLManager{Svc: &memSvc{}, Env: env},
				exeDir: func() string { return env.prog },
			}
			var out, errb bytes.Buffer
			code := run([]string{cmd, "--config", broken, "--json"}, &out, &errb, d)
			if code != exitFail {
				t.Fatalf("%s: code = %d, want %d", cmd, code, exitFail)
			}
			var doc map[string]any
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("%s: invalid json %q: %v", cmd, out.String(), err)
			}
			if doc["reason"] != string(blackbox.ReasonNoAdmin) || doc["stage"] != "not-admin" || doc["message"] != wantMsg {
				t.Fatalf("%s: got %v, want not-admin (%q)", cmd, doc, wantMsg)
			}
		})
	}
}
