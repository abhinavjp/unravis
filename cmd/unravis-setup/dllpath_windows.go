//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// init limits every later load of a DLL by name to System32 (BL-1677). The setup program is run as administrator from a folder
// that programs running as the person can write, also while Windows is still asking for approval, so Windows must not look in
// that folder. It covers our own loads and the ones Windows components make inside this process. It stops at once if Windows
// refuses, because carrying on would search that folder.
func init() {
	if err := windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil {
		_, _ = os.Stderr.WriteString("unravis-setup: could not limit where DLLs are loaded from\n")
		os.Exit(1)
	}
}
