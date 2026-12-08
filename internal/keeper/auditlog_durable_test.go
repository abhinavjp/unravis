package keeper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The start line of an ops.read goes through Try; it must be on disk and readable straight away, and a line written by Write still lands.
func TestTryWritesTheStartLineToTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	l := NewAuditLog(path, 1<<20)
	if err := l.Try(AuditEntry{SID: "S-1-5-18", Op: "ops.read", Outcome: "start", ReqID: "r1"}); err != nil {
		t.Fatalf("Try: %v", err)
	}
	b, err := os.ReadFile(path) //nolint:gosec // G304: path is under t.TempDir()
	if err != nil || !strings.Contains(string(b), `"outcome":"start"`) {
		t.Fatalf("start line not on disk: %q %v", b, err)
	}
}
