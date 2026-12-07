//go:build !windows

package auditlog

import (
	"os"
	"path/filepath"
)

// ensureDir makes the folder (mode 0700) when it is not there, and refuses a leaf that is a link or not a folder. The product targets
// Windows; this keeps the package whole elsewhere.
func ensureDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil { //nolint:gosec,nolintlint // G703: the fixed audit folder of this reader, not a request path; non-Windows stub for tests
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) { //nolint:gosec,nolintlint // G703: the fixed audit folder of this reader, not a request path; non-Windows stub for tests
		return err
	}
	if err := checkDir(dir); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700) //nolint:gosec // G302: the fixed audit folder of this reader, not a request path; non-Windows stub for tests
}

// checkDir says whether the folder exists and is a plain folder (not a link). A missing folder is an error that matches os.ErrNotExist.
func checkDir(dir string) error {
	info, err := os.Lstat(dir) //nolint:gosec,nolintlint // G703: the fixed audit folder of this reader, not a request path; non-Windows stub for tests
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return &UnsafeDirError{Reason: "the path is not a folder, or it is a link"}
	}
	return nil
}
