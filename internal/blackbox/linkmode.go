package blackbox

import "io/fs"

// IsLinkMode says whether a file mode (from Lstat or a directory entry) is a link of
// any kind that must not be followed: a symbolic link (ModeSymlink) or, on Windows,
// a junction or other name-surrogate reparse point, which Go (1.23 and later)
// reports as ModeIrregular and NOT as ModeSymlink. Testing ModeSymlink alone lets
// a junction through (SWP-1123-2, SWP-1126-3). Use the mode of an Lstat or of a
// directory entry, never of a Stat (which follows the link).
func IsLinkMode(m fs.FileMode) bool { return m&(fs.ModeSymlink|fs.ModeIrregular) != 0 }
