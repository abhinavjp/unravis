//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// The dashboard opens the browser through rundll32. The program must be named by its full path under the Windows system folder, never
// by a bare name that PATH decides.
func TestBrowserCommandUsesRundll32FromTheSystemFolder(t *testing.T) {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatalf("GetSystemDirectory: %v", err)
	}
	const link = "http://127.0.0.1:1/?k=v"
	c := browserCommand("windows", link)
	if !filepath.IsAbs(c.Path) || !filepath.IsAbs(c.Args[0]) {
		t.Fatalf("the program must be an absolute path, got Path %q Args[0] %q", c.Path, c.Args[0])
	}
	if !strings.EqualFold(filepath.Dir(c.Path), filepath.Clean(sys)) {
		t.Fatalf("the program must sit directly in the system folder %q, got %q", sys, c.Path)
	}
	if !strings.EqualFold(filepath.Base(c.Path), "rundll32.exe") {
		t.Fatalf("the program must be rundll32.exe, got %q", c.Path)
	}
	if len(c.Args) != 3 || c.Args[1] != "url.dll,FileProtocolHandler" || c.Args[2] != link {
		t.Fatalf("unexpected arguments %q", c.Args)
	}
}

func plantEdge(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "Microsoft", "Edge", "Application")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "msedge.exe")
	if err := os.WriteFile(p, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

// BL-680: Edge is found only under the roots it is given (the Program Files folders), in order, as a regular file.
func TestFindEdgeInUsesOnlyTheGivenRoots(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	if got := findEdgeIn([]string{a, b}); got != "" {
		t.Fatalf("nothing is installed, got %q", got)
	}
	pb := plantEdge(t, b)
	if got := findEdgeIn([]string{a, b}); got != pb {
		t.Fatalf("got %q, want %q", got, pb)
	}
	pa := plantEdge(t, a)
	if got := findEdgeIn([]string{a, b}); got != pa {
		t.Fatalf("the first root wins: got %q, want %q", got, pa)
	}
	// a relative root is never searched, and a folder named msedge.exe is not Edge
	if got := findEdgeIn([]string{"."}); got != "" {
		t.Fatalf("relative root searched: %q", got)
	}
	c := t.TempDir()
	if err := os.MkdirAll(filepath.Join(c, "Microsoft", "Edge", "Application", "msedge.exe"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := findEdgeIn([]string{c}); got != "" {
		t.Fatalf("a folder is not Edge: %q", got)
	}
}

// A planted msedge.exe on PATH or in %LocalAppData% must not be found.
func TestFindEdgeIgnoresPathAndLocalAppData(t *testing.T) {
	planted := t.TempDir()
	dir := filepath.Join(planted, "bin")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "msedge.exe"), []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	plantEdge(t, local)
	t.Setenv("PATH", dir)
	t.Setenv("LocalAppData", local)
	t.Setenv("ProgramFiles", local)
	t.Setenv("ProgramFiles(x86)", local)
	for _, root := range programFilesFolders() {
		if strings.HasPrefix(strings.ToLower(root), strings.ToLower(planted)) || strings.EqualFold(root, local) {
			t.Fatalf("the Program Files folder follows an environment variable: %q", root)
		}
	}
	if got := findEdge(); strings.HasPrefix(strings.ToLower(got), strings.ToLower(planted)) {
		t.Fatalf("found a planted msedge.exe: %q", got)
	}
}
