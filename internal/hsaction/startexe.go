package hsaction

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// selfExe is the running program; a test replaces it.
var selfExe = os.Executable

// startExeNames are the programs that write a .start file (cicli.Serve) and so may be started from one.
var startExeNames = map[string]bool{"unravis-ci": true, "homestretch": true}

// checkStartExe decides whether the program named by a .start file may be started (SWP-1129-4). The file is only text in the
// state folder, so whatever can write there must not be able to name any program: it has to be an absolute local path (no
// relative, UNC or \?\ path), exactly as the system cleans it (no "..", no "/"), an existing regular file, and either the
// running program or one named unravis-ci or homestretch.
func checkStartExe(exe string) error {
	switch {
	case exe == "":
		return errors.New("the start file names no program")
	case strings.HasPrefix(exe, `\`) || strings.HasPrefix(exe, "//"):
		return errors.New("the program is on a network path")
	case !filepath.IsAbs(exe):
		return errors.New("the program path is not absolute")
	case filepath.Clean(exe) != exe:
		return errors.New("the program path is not in its plain form")
	}
	fi, err := os.Stat(exe)
	if err != nil || !fi.Mode().IsRegular() {
		return errors.New("the program is not a file that exists")
	}
	if self, serr := selfExe(); serr == nil && samePath(self, exe) {
		return nil
	}
	name := strings.ToLower(filepath.Base(exe))
	name = strings.TrimSuffix(name, ".exe")
	if !startExeNames[name] {
		return fmt.Errorf("the program %q is not unravis-ci or homestretch", filepath.Base(exe))
	}
	return nil
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
