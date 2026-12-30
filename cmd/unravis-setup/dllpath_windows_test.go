//go:build windows

package main

import (
	"debug/pe"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// BL-1677: the setup program asks Windows for administrator rights from a folder the person's programs can write. A DLL planted
// beside it must not be loaded by name, neither by us nor by a Windows component running inside the process.
func TestADLLBesideTheSetupProgramIsNotLoadedByName(t *testing.T) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(sys, "version.dll"))
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const name = "unravis_planted_test.dll"
	planted := filepath.Join(filepath.Dir(exe), name)
	if err := os.WriteFile(planted, body, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(planted) })
	h, err := windows.LoadLibrary(name)
	if err == nil {
		_ = windows.FreeLibrary(h)
		t.Fatal("a DLL lying beside the program was loaded by its bare name")
	}
}

// Imports listed in the file are resolved before any of our code runs, so the program may import only kernel32, which Windows
// always takes from System32.
func TestTheSetupProgramImportsOnlyKernel32BeforeItRuns(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f, err := pe.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	syms, err := f.ImportedSymbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range syms {
		if i := strings.LastIndex(s, ":"); i < 0 || !strings.EqualFold(s[i+1:], "kernel32.dll") {
			t.Errorf("imported before main: %s", s)
		}
	}
}
