package update

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// runDirPrefix starts the name of a folder a setup program is run from.
const runDirPrefix = "run-"

// freshSetupDir copies the setup program into a new, empty folder beside it and returns the copy's path. A program run as
// administrator loads files that lie next to it (a manifest, a DLL), so it is not run from the download folder, where anything
// running as the person may have put some. Folders of earlier runs are removed first, as far as Windows lets go of them.
// The caller checks the copy's hash, and aloneInFolder, right before starting it.
func freshSetupDir(path string) (string, error) {
	parent := filepath.Dir(path)
	ents, err := os.ReadDir(parent)
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), runDirPrefix) {
			_ = os.RemoveAll(filepath.Join(parent, e.Name()))
		}
	}
	src, err := os.Open(path) //nolint:gosec // G304: the setup file this program downloaded
	if err != nil {
		return "", err
	}
	defer func() { _ = src.Close() }()
	dir, err := os.MkdirTemp(parent, runDirPrefix+"*")
	if err != nil {
		return "", err
	}
	to := filepath.Join(dir, filepath.Base(path))
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700) //nolint:gosec // G302: a program copy the owner must run
	if err != nil {
		return "", err
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return to, nil
}

// aloneInFolder refuses a setup program whose folder holds anything else.
func aloneInFolder(path string) error {
	ents, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(ents) != 1 || ents[0].Name() != filepath.Base(path) {
		return errors.New("something else is in the setup program's folder; it was not started")
	}
	return nil
}
