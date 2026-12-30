//go:build !windows

package main

import "errors"

func openLiteProgram(string) error {
	return errors.New("Unravis Lite can be opened from the tray on Windows only")
}
