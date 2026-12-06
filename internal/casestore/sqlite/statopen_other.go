//go:build !windows

package sqlite

import "os"

// openForStat opens a file only to read its size and time.
func openForStat(path string) (*os.File, error) {
	return os.Open(path) //nolint:gosec // G304: path is joined from the case folder the store listed, never from the caller
}
