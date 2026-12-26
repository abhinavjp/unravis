//go:build windows

package blackbox

import "golang.org/x/sys/windows"

var captureProgramData = func() (string, error) { return windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0) }
