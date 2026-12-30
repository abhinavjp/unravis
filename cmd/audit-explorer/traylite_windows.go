//go:build windows

package main

import "golang.org/x/sys/windows"

// openLiteProgram starts Lite through the shell, so it gets its own console window with real handles: its link and any error stay
// readable, and closing the window stops it. exec.Command from this window-less app would send its words to nowhere.
func openLiteProgram(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString("--open")
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, args, nil, windows.SW_SHOWNORMAL)
}
