//go:build !windows

package logread

// diskOf is not reported on other systems (the reader is a Windows tool; this keeps the package building).
func diskOf(dir string) *Disk { return nil }
