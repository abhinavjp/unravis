package blackbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaltLogCounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "minion")
	head := func(level, msg string) string {
		return "2026-12-27 10:00:00,123 [salt.minion      :1234][" + level + "][5678] " + msg + "\r\n"
	}
	if err := os.WriteFile(path, []byte(head("ERROR   ", "before the recorder started")), 0o600); err != nil {
		t.Fatal(err)
	}
	old := saltLogPaths
	t.Cleanup(func() { saltLogPaths = old })
	saltLogPaths = func() []string { return []string{path} }
	g, err := newSaltLogGroup(GroupDeps{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304 -- a file in this test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(head("INFO    ", "Setting up the Salt Minion \"web01\"") +
		head("ERROR   ", "Unable to sign_in to master: secret-host") +
		head("CRITICAL", "The Salt Master has rejected this minion's public key!") +
		head("ERROR   ", "Request failed: SaltReqTimeoutError") +
		head("WARNING ", "The minion function caused an exception") +
		head("INFO    ", "Connection to master secret-host re-established") +
		"Traceback (most recent call last):\r\n")
	_ = f.Close()
	v, err := g.Collect(time.Now(), 15)
	if err != nil {
		t.Fatal(err)
	}
	got := v.(*SaltLogGroup)
	want := SaltLogGroup{Lines: 6, Warnings: 1, Errors: 2, Fatal: 1, Restarts: 1, MasterUnreachable: 1, AuthFailed: 2, JobFailed: 1}
	if *got != want {
		t.Fatalf("got %+v want %+v", *got, want)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "secret") {
		t.Fatalf("message text left the reader: %s", b)
	}
	// A rotated log is not an error, and a quiet log is real zeros.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	v, err = g.Collect(time.Now(), 15)
	if err != nil || *v.(*SaltLogGroup) != (SaltLogGroup{}) {
		t.Fatalf("rotated: %+v %v", v, err)
	}
}

func TestSaltLogNotThereOrUnreadable(t *testing.T) {
	old := saltLogPaths
	t.Cleanup(func() { saltLogPaths = old })
	dir := t.TempDir()
	saltLogPaths = func() []string { return []string{filepath.Join(dir, "minion")} }
	if _, err := newSaltLogGroup(GroupDeps{}); !errors.Is(err, errNotApplicable) {
		t.Fatalf("no Salt minion: %v", err)
	}
	// A folder where the log was cannot be read: never "no errors".
	path := filepath.Join(dir, "minion")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g, err := newSaltLogGroup(GroupDeps{})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Remove(path), os.Mkdir(path, 0o700), os.WriteFile(filepath.Join(path, "x"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if v, err := g.Collect(time.Now(), 15); !errors.Is(err, errGroupUnavailable) {
		t.Fatalf("unreadable log gave %+v %v", v, err)
	}
}
