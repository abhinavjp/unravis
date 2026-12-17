package blackbox

import (
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/crashlog"
)

// SQLCrashMaxBytes reserves finished-dump space inside the SQL budget. At each
// restart raw dumps are read-capped, sanitized and pruned by crashlog; the live
// runtime's currently-open pending dump cannot be byte-capped by SetCrashOutput.
const SQLCrashMaxBytes = crashlog.DefaultMaxBytes

// SQLCrashBudget reserves at most one quarter of the SQL share, so even the
// smallest valid owner budget leaves sample space and fits a capped Go dump.
func SQLCrashBudget(sqlBytes int64) int64 { return min(SQLCrashMaxBytes, sqlBytes/4) }

// knownSQLCrashFile accepts only files produced by the Go SQL service capture.
// No arbitrary subfolders, Rust dumps or loose crash-* names are adopted here.
func knownSQLCrashFile(name string) bool {
	ext := ""
	for _, suffix := range []string{".reported.txt", ".pending", ".txt"} {
		if strings.HasSuffix(name, suffix) {
			ext = suffix
			break
		}
	}
	if ext == "" {
		return false
	}
	stem := strings.TrimSuffix(name, ext)
	if !strings.HasPrefix(stem, "crash-") || !strings.HasSuffix(stem, "-go") {
		return false
	}
	stem = strings.TrimSuffix(strings.TrimPrefix(stem, "crash-"), "-go")
	parts := strings.Split(stem, "-")
	if len(parts) != 2 || len(parts[0]) != len("20060102T150405Z") {
		return false
	}
	if _, err := time.Parse("20060102T150405Z", parts[0]); err != nil {
		return false
	}
	pid, err := strconv.ParseUint(parts[1], 10, 32)
	return err == nil && pid > 0 && strconv.FormatUint(pid, 10) == parts[1]
}
