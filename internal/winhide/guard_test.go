package winhide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryExecCommandIsHidden fails when a non-test file of the packages that run child processes from
// non-interactive paths creates an exec.Command without hiding its console window. A command is accepted when
// winhide.Hide( or SysProcAttr appears within the next 6 lines; a "// winhide:ok <reason>" comment on the same
// line or the line above opts out.
func TestEveryExecCommandIsHidden(t *testing.T) {
	const window = 6
	for _, dir := range []string{"localci", "cicli", "hscli"} {
		root := filepath.Join("..", dir)
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path) //nolint:gosec // walking this repository's own sources
			if err != nil {
				return err
			}
			lines := strings.Split(string(data), "\n")
			for i, line := range lines {
				if !strings.Contains(line, "exec.Command(") && !strings.Contains(line, "exec.CommandContext(") {
					continue
				}
				if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "//") {
					continue
				}
				if strings.Contains(line, "winhide:ok") || (i > 0 && strings.Contains(lines[i-1], "winhide:ok")) {
					continue
				}
				hidden := false
				for j := i; j < len(lines) && j <= i+window; j++ {
					if strings.Contains(lines[j], "winhide.Hide(") || strings.Contains(lines[j], "SysProcAttr") {
						hidden = true
						break
					}
				}
				if !hidden {
					t.Errorf("%s:%d: exec command without winhide.Hide( or SysProcAttr within %d lines (add winhide.Hide(cmd) or a // winhide:ok <reason> comment)", filepath.ToSlash(path), i+1, window)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
