//go:build !windows

package cmdtree

// callerInfo has no meaning off Windows: the audit line says "unknown" for both.
func callerInfo() (sid string, parentImage string) { return "unknown", "unknown" }
