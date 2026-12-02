//go:build !windows

package blackbox

// osIrregularIsLink: outside Windows only a symbolic link (ModeSymlink) counts as a link; ModeIrregular there is a
// socket, device or similar, which the callers' own checks (folder or file) already handle.
func osIrregularIsLink(string) bool { return false }
