//go:build windows

package main

import "golang.org/x/sys/windows"

// confirmBox shows one page in a Windows box with Yes and No; No is the default button.
func confirmBox(title, text string) bool {
	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	const flags = windows.MB_YESNO | windows.MB_DEFBUTTON2 | windows.MB_ICONWARNING | windows.MB_SETFOREGROUND | windows.MB_TOPMOST
	const yes = 6 // IDYES
	answer, err := windows.MessageBox(0, body, t, flags)
	return err == nil && answer == yes
}
