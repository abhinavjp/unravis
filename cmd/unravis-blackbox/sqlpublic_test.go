package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

func publicFolder(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	if err := os.MkdirAll(blackbox.SQLDataDir(folder), 0o700); err != nil {
		t.Fatal(err)
	}
	return folder
}

func TestPublishSignInWindowsHasNoTime(t *testing.T) {
	folder := publicFolder(t)
	now := time.Now().UTC()
	fields := map[string]any{}
	publishSignIn(deps{now: func() time.Time { return now }}, folder, blackbox.SQLSignInWindows, fields)
	if _, ok := fields["loginSavedAt"]; ok {
		t.Fatalf("windows sign-in printed a time: %v", fields)
	}
	p, ok := blackbox.ReadSQLPublic(folder, now)
	if !ok || p.SignIn != blackbox.SQLSignInWindows || p.LoginSavedAt != nil {
		t.Fatalf("%+v %v", p, ok)
	}
}

func TestPublishSignInSQLPrintsTheSameTimeItWrites(t *testing.T) {
	folder := publicFolder(t)
	now := time.Now().UTC()
	if err := os.WriteFile(filepath.Join(blackbox.SQLDataDir(folder), bbsql.LoginFile), []byte(`{"user":"P@ssw0rd-hunter2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{}
	publishSignIn(deps{now: func() time.Time { return now }}, folder, blackbox.SQLSignInSQL, fields)
	printed, ok := fields["loginSavedAt"].(time.Time)
	if !ok {
		t.Fatalf("no time in the answer: %v", fields)
	}
	p, ok := blackbox.ReadSQLPublic(folder, now)
	if !ok || p.SignIn != blackbox.SQLSignInSQL || p.LoginSavedAt == nil || !p.LoginSavedAt.Equal(printed) {
		t.Fatalf("file %+v, printed %v", p, printed)
	}
	raw, _ := os.ReadFile(filepath.Join(folder, blackbox.SQLPublicFile)) //nolint:gosec // the test's own temp folder
	answer, _ := json.Marshal(fields)
	for _, b := range [][]byte{raw, answer} {
		if strings.Contains(string(b), "hunter2") {
			t.Fatalf("a secret reached %s", b)
		}
	}
}

func TestPublishSignInWithoutLoginWritesNothing(t *testing.T) {
	folder := publicFolder(t)
	fields := map[string]any{}
	publishSignIn(deps{}, folder, blackbox.SQLSignInSQL, fields)
	if len(fields) != 0 {
		t.Fatalf("%v", fields)
	}
	if _, err := os.Stat(filepath.Join(folder, blackbox.SQLPublicFile)); err == nil {
		t.Fatal("a file was written for a login that is not there")
	}
}

func TestSQLStatusObjectAddsOnlyTheTwoFacts(t *testing.T) {
	when := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	w := blackbox.SQLWords{}
	// no facts (an older recorder or no public file): the words as they are
	if _, isMap := sqlStatusObject(w, blackbox.SQLFacts{}).(map[string]any); isMap {
		t.Fatal("added keys with no facts")
	}
	obj, ok := sqlStatusObject(w, blackbox.SQLFacts{SignIn: "sql", LoginSavedAt: &when}).(map[string]any)
	if !ok {
		t.Fatal("not an object")
	}
	if obj["signIn"] != "sql" || obj["loginSavedAt"] == nil {
		t.Fatalf("%v", obj)
	}
	b, _ := json.Marshal(obj)
	if strings.Contains(strings.ToLower(string(b)), "password") {
		t.Fatalf("a password word in %s", b)
	}
}
