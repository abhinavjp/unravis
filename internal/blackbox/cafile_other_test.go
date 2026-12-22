//go:build !windows

package blackbox

import (
	"os"
	"path/filepath"
	"testing"
)

// SWP-1213-5: off Windows the helper's CA file open is an ordinary open; the local-disk rules are tested on Windows.
func TestSWP12135OpenCAFileOffWindowsIsAnOrdinaryOpen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := OpenCAFile(p)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := OpenCAFile(filepath.Join(t.TempDir(), "missing.pem")); err == nil {
		t.Fatal("a missing file must not open")
	}
}
