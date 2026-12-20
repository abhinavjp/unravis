//go:build !windows

package blackbox

// ownPublicCopy has no owner to set off Windows.
func ownPublicCopy(string) error { return nil }
