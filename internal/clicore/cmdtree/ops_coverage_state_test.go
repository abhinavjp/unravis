package cmdtree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	bbstate "api-audit-explorer/internal/blackbox/state"
	"api-audit-explorer/internal/mcp"
)

func TestOpsCoverageSQLStateContractTable(t *testing.T) {
	now := opsFixNow
	recent := now.Add(-30 * time.Second)
	old := now.Add(-10 * time.Minute)

	// Feed the same 7-scenario facts table to coverage.SQLState and verify that
	// both opsCoverageType and mcp.BlackboxCoverageType carry identical state,
	// stateReason, serviceState, profile, readable, and say.
	cases := []struct {
		name string
		in   coverage.SQLStateInput
	}{
		{
			name: "sql not installed",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceNotInstalled, Profile: "standard", AgeSeconds: -1, Now: now},
		},
		{
			name: "needs grant",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceNeedsGrant, MissingGrant: "permission", Profile: "everything", AgeSeconds: -1, Now: now},
		},
		{
			name: "working with rows",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceWorking, Profile: "deep", Recorded: true, Readable: true, RowCount: 5, NewestAt: &recent, AgeSeconds: 30, Now: now},
		},
		{
			name: "working but no rows in window",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceWorking, Profile: "standard", Recorded: false, Readable: false, AgeSeconds: -1, Now: now},
		},
		{
			name: "turned off",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceTurnedOff, Profile: "standard", AgeSeconds: -1, Now: now},
		},
		{
			name: "stopped or stale",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceStopped, Profile: "standard", SQLStale: true, HostStale: true, NewestAt: &old, AgeSeconds: 600, Now: now},
		},
		{
			name: "status file unreadable",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceUnknown, Profile: "unknown", AgeSeconds: -1, Now: now},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shared := coverage.SQLState(tc.in)
			opsRow := opsCoverageType{
				Type:         mcp.BlackboxTypeSQL,
				Recorded:     tc.in.Recorded,
				Readable:     shared.Readable,
				State:        string(shared.State),
				StateReason:  shared.StateReason,
				Say:          shared.Say,
				ServiceState: shared.ServiceState,
				Profile:      shared.Profile,
			}
			mcpRow := mcp.BlackboxCoverageType{
				Type:         mcp.BlackboxTypeSQL,
				Recorded:     tc.in.Recorded,
				Readable:     shared.Readable,
				State:        string(shared.State),
				StateReason:  shared.StateReason,
				Say:          shared.Say,
				ServiceState: shared.ServiceState,
				Profile:      shared.Profile,
			}
			if opsRow.State != mcpRow.State || opsRow.StateReason != mcpRow.StateReason ||
				opsRow.ServiceState != mcpRow.ServiceState || opsRow.Profile != mcpRow.Profile ||
				opsRow.Readable != mcpRow.Readable || opsRow.Say != mcpRow.Say {
				t.Fatalf("ops vs mcp mismatch: ops=%+v mcp=%+v", opsRow, mcpRow)
			}
			if opsRow.State == "" || opsRow.ServiceState == "" || opsRow.Profile == "" || opsRow.Say == "" {
				t.Fatalf("empty required field in %+v", opsRow)
			}
		})
	}
}

func TestOpsCoverageReadsSQLServiceStateAndProfileEndToEnd(t *testing.T) {
	writePublicSQL := func(t *testing.T, dir string, p blackbox.SQLPublic) {
		t.Helper()
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, blackbox.SQLPublicFile), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeCfg := func(t *testing.T, profile string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "blackbox.json")
		// The settings parser wants full paths for the folder and the log folders, and its default log folder is a Windows
		// path that is not a full path off Windows; the folders are only parsed here, never opened.
		dir := filepath.ToSlash(t.TempDir())
		body := `{"name":"box","folder":"` + dir + `","logPaths":["` + dir + `"],"sql":{"profile":"` + profile + `"}}`
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	sqlRowOf := func(t *testing.T, d map[string]any) map[string]any {
		t.Helper()
		for _, dt := range d["dataTypes"].([]any) {
			m := dt.(map[string]any)
			if m["type"] == "sql" {
				return m
			}
		}
		t.Fatalf("no sql row in %v", d["dataTypes"])
		return nil
	}

	t.Run("sqlHost only is recorded true, readable false, never observed", func(t *testing.T) {
		fx := opsRecord3h(t)
		e := newOpsEnv(t)
		e.useRecording(fx.dir)
		oldCfg := opsConfigPath
		t.Cleanup(func() { opsConfigPath = oldCfg })
		cfgPath := writeCfg(t, "everything")
		opsConfigPath = func() string { return cfgPath }

		lastOK := opsFixNow.Add(-30 * time.Second)
		writePublicSQL(t, fx.dir, blackbox.SQLPublic{
			V: 1, State: "on", LastOK: &lastOK, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow,
		})

		d := bbData(t, e.bbRun("coverage", bbFrom, bbTo))
		sql := sqlRowOf(t, d)
		if sql["recorded"] != true || sql["readable"] != false {
			t.Errorf("expected recorded=true readable=false, got %v", sql)
		}
		if sql["state"] == string(bbstate.StateObserved) {
			t.Errorf("sqlHost-only must never be observed: %v", sql)
		}
		if sql["serviceState"] != coverage.ServiceWorking || sql["profile"] != coverage.ProfileEverything {
			t.Errorf("serviceState/profile mismatch: %v", sql)
		}
		if say, _ := sql["say"].(string); !strings.Contains(say, "sqlHost") {
			t.Errorf("expected sqlHost note in say: %q", say)
		}
	})

	t.Run("missing sql folder and status file is unknown, never a guessed not_installed", func(t *testing.T) {
		fx := opsRecord3h(t)
		e := newOpsEnv(t)
		e.useRecording(fx.dir)
		oldCfg := opsConfigPath
		t.Cleanup(func() { opsConfigPath = oldCfg })
		opsConfigPath = func() string { return filepath.Join(t.TempDir(), "missing.json") }

		d := bbData(t, e.bbRun("coverage", "2026-11-30T10:00:00Z", "2026-11-30T11:00:00Z"))
		sql := sqlRowOf(t, d)
		if sql["recorded"] != false || sql["readable"] != false {
			t.Errorf("expected recorded=false readable=false, got %v", sql)
		}
		if sql["state"] != string(bbstate.StateServiceUnavailable) || sql["stateReason"] != "unknown" ||
			sql["serviceState"] != coverage.ServiceUnknown || sql["profile"] != coverage.ProfileUnknown {
			t.Errorf("unexpected sql state: %v", sql)
		}
	})

	// BL-630 review round 3 (finding 1b): a key the reader does not know (crashReport, or whatever a newer SQL service
	// adds next) must not make this CLI report a working SQL service as unknown.
	t.Run("status file with a newer runner's keys is still working", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(blackbox.SQLDataDir(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(blackbox.SQLDataDir(dir), "status.json")
		lastOK := opsFixNow.Add(-time.Minute).Format(time.RFC3339)
		body := `{"enabled":true,"state":"on","failures":0,"lastOK":"` + lastOK + `","crashReport":{"count":1,"newestUTC":"2026-12-01T12:00:00Z"},"futureKey":1}`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, opsFixNow, opsFixNow); err != nil {
			t.Fatal(err)
		}
		svc, _, got := opsReadSQLServiceStatus(dir, opsFixNow)
		if svc != coverage.ServiceWorking || got == nil {
			t.Errorf("got %q %v, want %q", svc, got, coverage.ServiceWorking)
		}
	})

	t.Run("corrupt status file is unknown, never not_installed", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(blackbox.SQLDataDir(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(blackbox.SQLDataDir(dir), "status.json"), []byte("{bad json"), 0o600); err != nil {
			t.Fatal(err)
		}
		svc, _, _ := opsReadSQLServiceStatus(dir, opsFixNow)
		if svc != coverage.ServiceUnknown {
			t.Errorf("got %q, want %q", svc, coverage.ServiceUnknown)
		}
	})
}
