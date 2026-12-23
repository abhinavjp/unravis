//go:build !windows

package blackbox

// lockLoginDir has nothing to add here: os.MkdirTemp already made the folder 0700.
func lockLoginDir(string) error { return nil }
