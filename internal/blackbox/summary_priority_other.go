//go:build !windows

package blackbox

// runBelowNormal runs f. Priority is a Windows notion here.
func runBelowNormal(f func()) { f() }
