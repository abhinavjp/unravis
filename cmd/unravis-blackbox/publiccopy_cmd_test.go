package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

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
	if !strings.Contains(err.Error(), "cannot read the Blackbox settings: access denied") || !strings.Contains(err.Error(), "Ask an administrator, or run this as an administrator.") {
		t.Fatal(err)
	}
}

type osPathErr struct{}

func (*osPathErr) Error() string { return "open x: Access is denied." }
func (*osPathErr) Is(target error) bool { return target == os.ErrPermission }
