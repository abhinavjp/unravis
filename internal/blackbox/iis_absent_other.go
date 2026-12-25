//go:build !windows

package blackbox

// platformIISAbsent is false off Windows: not knowing is never read as "absent", so a group keeps its old answer.
func platformIISAbsent() bool { return false }
