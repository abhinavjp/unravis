//go:build !windows

package logread

import "os"

// openShared opens a regular file for reading. A link, a folder or a device is refused. (The Windows build uses every share flag and
// checks the handle; this one exists so the package builds and tests run on other systems.)
func openShared(path string, strict bool) (*os.File, int64, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, ErrDenied
	}
	if !fi.Mode().IsRegular() {
		return nil, 0, ErrDenied
	}
	f, err := os.Open(path) //nolint:gosec // G304: the path is a file this package listed itself
	if err != nil {
		return nil, 0, ErrDenied
	}
	return f, fi.Size(), nil
}

// systemProgramData: there is no system folder to ask for off Windows; the environment is all there is (tests give their own).
func systemProgramData() string { return os.Getenv("ProgramData") }
