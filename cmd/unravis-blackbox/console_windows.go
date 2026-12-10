//go:build windows

package main

import (
	"bytes"
	"errors"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// consoleStdin is true when standard input is a Windows console (not a pipe or a file).
func consoleStdin() bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode) == nil // winok: Windows-only file
}

// readLineWithEcho reads one console line, leaving echo enabled and excluding the line ending from the answer.
func readLineWithEcho(prompt string, limit int) ([]byte, error) {
	_, _ = os.Stderr.WriteString(prompt)
	out := make([]byte, 0, limit+1)
	var one [1]byte
	for {
		if _, err := io.ReadFull(os.Stdin, one[:]); err != nil {
			wipe(out)
			return nil, err
		}
		if one[0] == '\n' {
			return bytes.TrimSuffix(out, []byte{'\r'}), nil
		}
		// Allow a CR after the last byte in case the line ends in CRLF.
		if len(out) > limit || (len(out) == limit && one[0] != '\r') {
			wipe(out)
			return nil, errors.New("input too long")
		}
		out = append(out, one[0])
	}
}

// readSecretNoEcho prompts on standard error and reads one line from the console with echo off. The console mode is
// restored on every exit path and a newline is printed after the answer. At most limit bytes are taken: a longer line
// is an error. The line end is not part of the result.
func readSecretNoEcho(prompt string, limit int) ([]byte, error) {
	h := windows.Handle(os.Stdin.Fd()) // winok: Windows-only file
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return nil, err
	}
	if err := windows.SetConsoleMode(h, mode&^windows.ENABLE_ECHO_INPUT); err != nil {
		return nil, err
	}
	defer func() {
		_ = windows.SetConsoleMode(h, mode)
		_, _ = os.Stderr.WriteString("\r\n")
	}()
	_, _ = os.Stderr.WriteString(prompt)
	out := make([]byte, 0, 64)
	one := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				return out, nil
			}
			if one[0] != '\r' {
				if len(out) >= limit {
					wipe(out)
					return nil, errors.New("input too long")
				}
				out = append(out, one[0])
			}
		}
		if err != nil {
			return out, nil // end of input ends the line
		}
	}
}
