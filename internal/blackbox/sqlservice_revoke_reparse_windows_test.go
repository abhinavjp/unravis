//go:build windows

package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// BL-1105: revokeSQLLaunchGrants refuses a target path whose ancestor is a
// junction/symlink and returns a fixed error sentence without touching the ACL.
func TestRevokeSQLLaunchGrantsRefusesJunctionAncestorBL1105(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(realDir, "blackbox.json")
	if err := os.WriteFile(cfgFile, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		// Fall back to a directory junction via cmd /c mklink /J (works without Developer Mode).
		cmd := exec.Command("cmd", "/c", "mklink", "/J", linkDir, realDir)
		if out, jerr := cmd.CombinedOutput(); jerr != nil {
			t.Skipf("cannot create symlink or junction: symlink=%v mklink=%v (%s)", err, jerr, string(out))
		}
	}
	t.Cleanup(func() { _ = os.Remove(linkDir) })

	linkedCfg := filepath.Join(linkDir, "blackbox.json")
	sid, err := sqlServiceSID(SQLServiceName)
	if err != nil {
		t.Fatal(err)
	}
	grants, err := sqlSettingsLaunchGrants(linkedCfg, sid)
	if err != nil {
		t.Fatal(err)
	}
	rerr := revokeSQLLaunchGrants(grants)
	if rerr == nil {
		t.Fatalf("expected revokeSQLLaunchGrants to refuse junction path %q", linkedCfg)
	}
	if strings.Contains(rerr.Error(), base) || strings.Contains(rerr.Error(), linkDir) {
		t.Fatalf("error must be a fixed sentence without paths, got %q", rerr.Error())
	}
}
