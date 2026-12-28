//go:build !windows

package server

import (
	"os"
	"path/filepath"
	"strings"
)

// localFolder accepts only a full path to a folder with no link anywhere in it. The second result is a refusal code.
func localFolder(text string) (string, string) {
	p := cleanFolderText(text)
	switch {
	case strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//"):
		return "", "folder-network"
	case !filepath.IsAbs(p) || strings.ContainsRune(p, 0):
		return "", "folder-path"
	}
	cur := "/"
	for _, part := range pathParts(p[1:]) {
		if part == ".." || part == "." {
			return "", "folder-path"
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		switch {
		case err != nil:
			return "", "folder-missing"
		case fi.Mode()&os.ModeSymlink != 0:
			return "", "folder-link"
		case !fi.IsDir():
			return "", "folder-missing"
		}
	}
	return cur, ""
}
