package blackbox

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreSQLLaunchAfterReplace(t *testing.T) {
	t.Run("missing install record", func(t *testing.T) {
		g := newSvcRig(t)
		env := &fakeSQLEnv{fakeEnv: g.env}
		g.m.Env = env
		granted, err := g.m.RestoreSQLLaunchAfterReplace(g.prog)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if granted {
			t.Fatal("expected granted=false when install record is missing")
		}
		if len(env.sqlGranted) != 0 {
			t.Fatalf("expected no GrantSQLLaunchAccess calls, got %v", env.sqlGranted)
		}
	})

	t.Run("custom config path in install record", func(t *testing.T) {
		g := newSvcRig(t)
		env := &fakeSQLEnv{fakeEnv: g.env}
		g.m.Env = env
		if err := writeSQLInstallMarker(sqlInstallMarkerPath(g.prog), g.cfg.Folder, filepath.Join(g.root, "custom.json")); err != nil {
			t.Fatal(err)
		}
		granted, err := g.m.RestoreSQLLaunchAfterReplace(g.prog)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if granted {
			t.Fatal("expected granted=false for custom config path")
		}
		if len(env.sqlGranted) != 0 {
			t.Fatalf("expected no GrantSQLLaunchAccess calls, got %v", env.sqlGranted)
		}
	})

	t.Run("restores launch access for installed config", func(t *testing.T) {
		g := newSvcRig(t)
		env := &fakeSQLEnv{fakeEnv: g.env}
		g.m.Env = env
		if err := writeSQLInstallMarker(sqlInstallMarkerPath(g.prog), g.cfg.Folder, g.p.ConfigPath); err != nil {
			t.Fatal(err)
		}
		granted, err := g.m.RestoreSQLLaunchAfterReplace(g.prog)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !granted {
			t.Fatal("expected granted=true")
		}
		sid, err := sqlServiceSID(SQLServiceName)
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(g.prog, InstalledExeName) + " " + g.p.ConfigPath + " " + sid
		if len(env.sqlGranted) != 1 || env.sqlGranted[0] != want {
			t.Fatalf("sqlGranted = %v, want [%q]", env.sqlGranted, want)
		}
	})

	t.Run("grant failure returns error", func(t *testing.T) {
		g := newSvcRig(t)
		env := &fakeSQLEnv{fakeEnv: g.env, grantErr: errors.New("access denied")}
		g.m.Env = env
		if err := writeSQLInstallMarker(sqlInstallMarkerPath(g.prog), g.cfg.Folder, g.p.ConfigPath); err != nil {
			t.Fatal(err)
		}
		granted, err := g.m.RestoreSQLLaunchAfterReplace(g.prog)
		if err == nil || !strings.Contains(err.Error(), "access denied") {
			t.Fatalf("err = %v, want access denied", err)
		}
		if granted {
			t.Fatal("expected granted=false on error")
		}
	})
}
