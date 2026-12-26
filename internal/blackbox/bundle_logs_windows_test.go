//go:build windows

package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// BL-697, against the real Windows file calls: a log another program holds with no sharing is "locked", a missing one is "missing",
// and a log its server still has open for writing (how SQL Server holds the ERRORLOG) is read, UTF-16 included.
func TestBL697LogTailRealFileSharing(t *testing.T) {
	dir := logTempDir(t)
	path := filepath.Join(dir, "ERRORLOG")
	raw := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune("2026-12-26 01:02:03.45 spid51      Error: 18456, Severity: 14, State: 8.\r\n")) {
		raw = append(raw, byte(u), byte(u>>8)) //nolint:gosec // G115: the two halves of a UTF-16 unit
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	h := lockLog(t, path)
	_, reason := readLogTail(path, bundleLogBytes)
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	if reason != BundleLogLocked {
		t.Errorf("held with no sharing: %q", reason)
	}
	if _, reason := readLogTail(filepath.Join(dir, "none"), bundleLogBytes); reason != BundleLogMissing {
		t.Errorf("missing file: %q", reason)
	}
	w, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // G304: a file this test made
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	d, reason := readSQLTail(sqlLogInstance{Label: "MSSQLSERVER", LogPath: path}, time.UTC, time.Date(2026, 12, 26, 2, 0, 0, 0, time.UTC))
	if reason != "" || len(d.Lines) != 1 || d.Lines[0].Number != 18456 {
		got, _ := json.Marshal(d)
		t.Errorf("open for writing elsewhere: %q %s", reason, got)
	}
}
