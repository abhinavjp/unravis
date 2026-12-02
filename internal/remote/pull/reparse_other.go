//go:build !windows

package pull

import "io/fs"

// isReparsePoint is false here: a symbolic link shows in the file mode, which isLinkLike already checks.
func isReparsePoint(fs.FileInfo) bool { return false }
