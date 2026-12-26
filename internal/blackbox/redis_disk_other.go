//go:build !windows

package blackbox

// onLocalDisk: the recorder runs on Windows. Elsewhere (developer machines, tests) there are no drive letters to check.
func onLocalDisk(string) bool { return true }
