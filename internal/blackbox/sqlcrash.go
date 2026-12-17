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

// sqlCrashFolderLeftText is the fixed setup warning for an existing crash folder that failed verification. It names the
// folder and what happens, never the cause: the cause can name a file in that folder.
func sqlCrashFolderLeftText(path string) string {
	return "Unravis could not prove this SQL crash folder is private, so it did not adopt or lock it, and SQL crash capture stays off. SQL recording is not affected. (" + path + ")"
}

// sqlCrashFolderSetup is install-sql's and enable-sql's decision for an existing sql\crash folder, after
// verifySQLCrashFolder looked at it (BL-630 review round 3, finding 2). A folder that passed every check is adopted with
// the children it verified. A folder that failed ANY check (an unexpected child such as desktop.ini, a folder or file
// owned by an account it does not trust, a folder it could not open or read, a path that changed under it) is never
// adopted, never locked and never trusted: setup leaves it as it is and returns a warning instead of failing the whole
// SQL setup. Crash capture then stays off, because the service's own SecureSQLCrashDir refuses the same folder at start
// and the runner neither lists nor renames anything in a refused folder. A reparse point in the folder's place is
// refused before this decision is reached, and still fails the setup.
func sqlCrashFolderSetup(path string, children []string, verifyErr error) (crashDir string, adopt []string, warning *SetupWarning) {
	if verifyErr == nil {
		return path, children, nil
	}
	return "", nil, &SetupWarning{Code: "sql-crash-folder-left", Kind: "warning", Path: path, Text: sqlCrashFolderLeftText(path)}
}
