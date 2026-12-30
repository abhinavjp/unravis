//go:build !windows

package main

import "errors"

func openLiteProgram(string) error {
	return errors.New("opening Unravis Lite from the tray works on Windows only")
}
