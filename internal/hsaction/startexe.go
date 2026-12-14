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
	// On Windows exec.Command adds a PATHEXT extension to a path that has none (C:\x\unravis-ci runs C:\x\unravis-ci.bat or
	// .cmd when one is there), so the file checked here would not be the program that runs. Only an .exe is checked as itself.
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(exe), ".exe") {
		return errors.New("the program is not an .exe")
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

// riskyStartFlags are the serve flags that decide whose code a run uses or which pull requests are trusted. The start file is
// only text in the state folder, so a start from it never passes one of them (the agent is started by hand with them once).
var riskyStartFlags = []string{"origin", "trusted-base", "workflow-for", "push-workflow", "allow-env", "protect", "schedule", "context", "var"}

// checkStartInfo is checkStartExe plus two more rules for what a .start file may make the Start button run (SWP-1129-4):
// the program must not sit inside the state folder (the same place the file is read from, so whatever can write the file
// could put a program next to it), and the arguments must not carry one of riskyStartFlags.
func checkStartInfo(exe string, args []string, stateDir string) error {
	if err := checkStartExe(exe); err != nil {
		return err
	}
	if stateDir != "" {
		if abs, err := filepath.Abs(stateDir); err == nil {
			rel, rerr := filepath.Rel(abs, exe)
			if runtime.GOOS == "windows" {
				rel, rerr = filepath.Rel(strings.ToLower(abs), strings.ToLower(exe))
			}
			if rerr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return errors.New("the program is inside the state folder")
			}
		}
		// The same folder can be spelled another way (a symbolic link or junction, a Windows 8.3 short name such as
		// C:\PROGRA~3, a subst drive), which the comparison of the text above does not see. So a folder of the program's
		// path that is the state folder itself, by file identity, refuses it too, both on the path as written and on the
		// path it resolves to: a link to a folder inside the state folder, or a link to the program file itself, is only
		// seen on the resolved path.
		if insideByIdentity(stateDir, exe) {
			return errors.New("the program is inside the state folder")
		}
		if real, err := filepath.EvalSymlinks(exe); err == nil && insideByIdentity(stateDir, real) {
			return errors.New("the program is inside the state folder")
		}
	}
	for _, a := range args {
		name := strings.TrimLeft(a, "-")
		if name == a { // not a flag
			continue
		}
		if i := strings.IndexByte(name, '='); i >= 0 {
			name = name[:i]
		}
		for _, r := range riskyStartFlags {
			if strings.EqualFold(name, r) {
				return fmt.Errorf("the arguments carry --%s", r)
			}
		}
	}
	return nil
}

// insideByIdentity says whether one of the folders on the way from exe up to the root is the folder dir, compared by file
// identity (os.SameFile), not by its text.
func insideByIdentity(dir, exe string) bool {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return false
	}
	for d := filepath.Dir(exe); ; {
		if fi, err := os.Stat(d); err == nil && os.SameFile(fi, st) {
			return true
		}
		parent := filepath.Dir(d)
		if parent == d {
			return false
		}
		d = parent
	}
}
