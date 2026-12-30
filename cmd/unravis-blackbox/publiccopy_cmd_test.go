package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1125: mongo-status, redis-status, status and sql-status read the public settings copy.
//
// publicCopyRig: the primary settings path does not exist (admin-only folder, as seen by a non-admin), and the public copy
// points at the rig's recorder folder. Returns the rig and the missing primary path.
func publicCopyRig(t *testing.T) (*rig, string) {
	t.Helper()
	r, path, _ := redisRig(t, "")
	cfg, err := blackbox.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	pub := t.TempDir()
	if err := blackbox.SaveConfig(filepath.Join(pub, blackbox.PublicConfigName), cfg, false); err != nil {
		t.Fatal(err)
	}
	old := blackbox.PublicConfigDir
	blackbox.PublicConfigDir = func() string { return pub }
	t.Cleanup(func() { blackbox.PublicConfigDir = old })
	// The temporary folder stands for the administrator-only folder the installer makes (SWP-1213-1 checks it on Windows).
	oldCheck := blackbox.PublicConfigTrustCheck
	blackbox.PublicConfigTrustCheck = func(string) error { return nil }
	t.Cleanup(func() { blackbox.PublicConfigTrustCheck = oldCheck })
	writeRedisStatusFile(t, r, path, "password-needed", 7, false, r.d.now())
	writeMongoStatusFile(t, path, "credential-needed", 7, false, r.d.now())
	return r, filepath.Join(t.TempDir(), "blackbox.json") // does not exist
}

func TestMongoStatusUsesPublicCopy(t *testing.T) {
	r, missing := publicCopyRig(t)
	c, out, errs := r.do("mongo-status", "--config", missing, "--json")
	if c != 0 || errs != "" || !strings.Contains(out, `"state":"credential-needed"`) {
		t.Fatalf("%d %s %s", c, out, errs)
	}
}

func TestRedisStatusUsesPublicCopy(t *testing.T) {
	r, missing := publicCopyRig(t)
	c, out, errs := r.do("redis-status", "--config", missing, "--json")
	if c != 0 || errs != "" || !strings.Contains(out, `"state":"password-needed"`) {
		t.Fatalf("%d %s %s", c, out, errs)
	}
}

func TestStatusUsesPublicCopy(t *testing.T) {
	r, missing := publicCopyRig(t)
	c, out, errs := r.do("status", "--config", missing, "--json")
	if strings.Contains(out, "invalid-config") || strings.Contains(errs, "No recording folder is known") {
		t.Fatalf("status did not use the public copy: %d %s %s", c, out, errs)
	}
}

func TestReadConfigErrorWording(t *testing.T) {
	err := readConfigError(&osPathErr{})
	if !strings.Contains(err.Error(), "cannot read the Blackbox settings: access denied") || !strings.Contains(err.Error(), "Ask an administrator, or run this as an administrator: open x: Access is denied.") {
		t.Fatal(err)
	}
}

type osPathErr struct{}

func (*osPathErr) Error() string        { return "open x: Access is denied." }
func (*osPathErr) Is(target error) bool { return target == os.ErrPermission }

// writeSQLPublicJSON puts a sql-status.json in the recorder folder with the given writtenAt, as the recorder would.
func writeSQLPublicJSON(t *testing.T, folder string, writtenAt time.Time) {
	t.Helper()
	body := fmt.Sprintf(`{"v":1,"state":"on","failures":0,"signIn":"windows","writtenAt":%q}`+"\n", writtenAt.UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(folder, blackbox.SQLPublicFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A reader whose primary settings are unreadable, with a readable copy, sees the real SQL state from the public file.
func TestSQLStatusUsesPublicCopyAndFreshFile(t *testing.T) {
	r, missing := publicCopyRig(t)
	cfg, err := blackbox.LoadConfigForRead(missing)
	if err != nil {
		t.Fatal(err)
	}
	r.d.sqlMgr = &blackbox.SQLManager{Svc: &memSvc{state: blackbox.SvcRunning}, Env: r.env}
	writeSQLPublicJSON(t, cfg.Folder, r.d.now().Add(-time.Minute))
	c, fresh, errs := r.do("sql-status", "--config", missing, "--json")
	if c != 0 || errs != "" || !strings.Contains(fresh, `"sql"`) {
		t.Fatalf("%d %s %s", c, fresh, errs)
	}

	// Older than sqlPublicMaxAge (30 min): not shown as a current state.
	writeSQLPublicJSON(t, cfg.Folder, r.d.now().Add(-31*time.Minute))
	c, stale, errs := r.do("sql-status", "--config", missing, "--json")
	if c != 0 || errs != "" {
		t.Fatalf("%d %s %s", c, stale, errs)
	}
	if stale == fresh {
		t.Fatalf("a 31 minute old sql-status.json was shown as a current state: %s", stale)
	}
	if strings.Contains(stale, `"signIn":"windows"`) {
		t.Fatalf("stale sign-in facts were passed through: %s", stale)
	}
}
