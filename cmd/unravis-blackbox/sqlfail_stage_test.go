package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// Every SQL setup stage prints its own fixed sentence on the CLI, as text and as JSON, and never the cause behind it.
func TestFailSQLPrintsTheStageSentenceNeverTheCause(t *testing.T) {
	cause := errors.New(`open C:\Users\bob\blackbox.json: password=hunter2 access is denied`)
	stages := []string{"config-path", "config-invalid", "probe-port", "service-query", "sql-platform", "service-account", "program-dir",
		"program-folder", "config-missing", "config-lock", "data-folder", "grant", "record-write", "record-lock", "record-read", "folder-mismatch",
		"service-create", "state-write", "service-stop", "service-start", "service-remove", "login-cleanup", "text-cleanup", "launch-cleanup",
		"not-admin", "already-installed", "not-installed"}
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
