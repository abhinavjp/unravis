//go:build windows

package blackbox

import (
	"os"
	"path/filepath"
	"testing"
)

// SWP-1213-5: the elevated helper opens a CA file only when it is a file on a local disk.
func TestOpenCAFileOpensOnlyAFileOnALocalDisk(t *testing.T) {
	dir := longTempDir(t)
	ca := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(ca, []byte("-----BEGIN CERTIFICATE-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := OpenCAFile(ca)
	if err != nil {
		t.Fatalf("a file on the local disk must open: %v", err)
	}
	_ = f.Close()

	for name, p := range map[string]string{
		"a device name on a drive": `C:\con`,
		"the null device":          `C:\nul`,
		"a folder":                 dir,
		"a share":                  `\\server\share\ca.pem`,
		"a missing drive":          `B:\ca.pem`,
		"a stream":                 ca + ":s",
	} {
		if f, err := OpenCAFile(p); err == nil {
			_ = f.Close()
			t.Errorf("%s (%s) was opened", name, p)
		}
	}

	link := filepath.Join(dir, "link.pem")
	if err := os.Symlink(ca, link); err != nil {
		t.Logf("no symbolic link on this run (needs a privilege): %v", err)
		return
	}
	if f, err := OpenCAFile(link); err == nil {
		_ = f.Close()
		t.Error("a link was followed")
	}
}
