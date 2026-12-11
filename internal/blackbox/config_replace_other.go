//go:build !windows

package blackbox

import "os"

func replaceSettingsFile(from, to string) error { return os.Rename(from, to) }
