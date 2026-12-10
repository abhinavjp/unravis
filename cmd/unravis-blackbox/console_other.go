//go:build !windows

package main

import "errors"

// consoleStdin is always false off Windows: standard input is read as it always was.
func consoleStdin() bool { return false }

func readLineWithEcho(string, int) ([]byte, error) { return nil, errors.New("no console") }

func readSecretNoEcho(string, int) ([]byte, error) { return nil, errors.New("no console") }
