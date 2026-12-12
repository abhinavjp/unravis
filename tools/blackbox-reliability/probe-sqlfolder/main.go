package main

import (
	"fmt"
	"os"
	"path/filepath"

	"api-audit-explorer/internal/blackbox"
)

// Diagnostic probe for the reliability harness, never shipped.
func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: probe-sqlfolder <dir> <sid>")
		os.Exit(2)
	}
	dir := os.Args[1]
	sid := os.Args[2]

	// Record whether the target directory and its parent existed before.
	_, dirErr := os.Lstat(dir) //nolint:gosec // diagnostic probe run by the reliability harness with its own recordings folder, never shipped
	dirExisted := dirErr == nil
	parent := filepath.Dir(dir)
	_, parentErr := os.Lstat(parent) //nolint:gosec // diagnostic probe run by the reliability harness with its own recordings folder, never shipped
	parentExisted := parentErr == nil

	// Create the directory.
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // diagnostic probe run by the reliability harness with its own recordings folder, never shipped
		fmt.Printf("dir creation error: %v\n", err)
	} else {
		fmt.Println("dir created")
	}

	// Run the SecureSQLDir check.
	err := blackbox.OSEnv{}.SecureSQLDir(dir, sid)
	if err != nil {
		fmt.Printf("SecureSQLDir: %v\n", err)
	} else {
		fmt.Println("SecureSQLDir: ok")
	}

	// Cleanup only what we created.
	if !dirExisted {
		if rmErr := os.RemoveAll(dir); rmErr != nil { //nolint:gosec // diagnostic probe run by the reliability harness with its own recordings folder, never shipped
			fmt.Printf("cleanup error: %v\n", rmErr)
		} else {
			fmt.Println("cleaned up")
		}
		// Remove parent directory if it was created by us and is now empty.
		if !parentExisted {
			// Attempt to remove the parent; ignore error if not empty.
			_ = os.Remove(parent) //nolint:gosec // diagnostic probe run by the reliability harness with its own recordings folder, never shipped
		}
	}
	// Always exit 0 (unless usage error above).
	os.Exit(0)
}
