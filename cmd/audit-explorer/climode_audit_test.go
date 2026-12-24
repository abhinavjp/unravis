package main

import (
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/remote/audit"
)

// A --demo app must not write audit lines into the real profile.
func TestDemoCaseAuditStaysOutOfTheRealProfile(t *testing.T) {
	profile := t.TempDir()
	for _, name := range []string{"AppData", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(name, profile)
	}
	log := casesAudit(func(string) string { return "" }, true)
	if err := log.Append(audit.Record{Time: "2026-01-02T03:04:05Z", Verb: "case-create-start", Server: "cases", Path: "a", Transport: audit.ActorCLI, Actor: audit.ActorCLI, Outcome: audit.OK}); err != nil {
		t.Fatal(err)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "APIAuditExplorer", "cases-audit.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("the demo wrote into the profile: %v", err)
	}
}
