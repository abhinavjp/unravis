//go:build !windows

package blackbox

import "errors"

// OSShares reads real shares. Only Windows is supported.
type OSShares struct{}

// Read is not available off Windows.
func (OSShares) Read(path string) (DiskInfo, error) {
	return DiskInfo{}, errors.New("shares are read only on Windows")
}

// runLowPriority runs f. Priority is a Windows notion here.
func runLowPriority(f func()) { f() }
