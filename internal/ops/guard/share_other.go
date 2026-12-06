//go:build !windows

package guard

import "os"

// OpenShared opens a file read-only. Off Windows a reader never blocks a
// writer or a delete, so os.Open is enough.
func OpenShared(path string) (*os.File, error) { return os.Open(path) }
