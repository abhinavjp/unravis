package matrix

import "errors"

var (
	errNoSaltTuple   = errors.New("_BLACKBOX_GROUPS tuple not found in tools/salt/_modules/unravis.py")
	errGoModNotFound = errors.New("go.mod not found above the working directory")
)
