//go:build !windows

package blackbox

import "os"

// OpenCAFile opens a CA certificate file. Off Windows there are no drive letters, devices of that kind or mapped drives to refuse: it is
// an ordinary open (the helper's Windows rules are in cafile_windows.go).
func OpenCAFile(path string) (*os.File, error) {
	return os.Open(path) //nolint:gosec // an administrator names the file on purpose
}
