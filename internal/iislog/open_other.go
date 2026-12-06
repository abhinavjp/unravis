//go:build !windows

package iislog

import "os"

// openShared opens a log file for reading. Other platforms let a file that is
// open be renamed or deleted, so the plain open is enough.
func openShared(path string) (*os.File, error) { return os.Open(path) }

// openDirShared opens a folder for listing.
func openDirShared(path string) (*os.File, error) { return os.Open(path) }
