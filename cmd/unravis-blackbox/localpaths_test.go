package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// blackbox.Default() names Windows folders (D:\UnravisBlackbox and the logs folder C:\inetpub\logs\LogFiles). Off
// Windows they are not full paths, so an install or apply built on them is refused before the step a test is about.
// The helpers below give those tests folders of this system instead. On Windows they change nothing, so there the
// tests run exactly as they always did.

// localLogPaths is the logs folder of a test off Windows, or the default logs folder on Windows.
func localLogPaths(t *testing.T) []string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return blackbox.DefaultLogPaths()
	}
	return []string{filepath.Join(t.TempDir(), "logs")}
}

// localDefault is blackbox.Default() with, off Windows, a logs folder of this system.
func localDefault(t *testing.T) blackbox.Config {
	t.Helper()
	c := blackbox.Default()
	c.LogPaths = localLogPaths(t)
	return c
}

// writeLocalDraft puts, off Windows, a blackbox.json in dir that names only a logs folder of this system, standing
// for the pack's settings file that an install next to the program reads. Every other field keeps its default, as
// with no file at all. On Windows it writes nothing, so the install takes the defaults as before.
func writeLocalDraft(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	b, err := json.Marshal(map[string][]string{"logPaths": localLogPaths(t)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, defaultConfigName), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// localJSON puts, off Windows, a recording folder and a logs folder of this system at the front of the blackbox.json
// text doc, so the keys doc sets itself still win (the last of two equal keys is the one read). Text that is not a
// JSON object, and any text on Windows, is returned as it is.
func localJSON(t *testing.T, doc string) []byte {
	t.Helper()
	if runtime.GOOS == "windows" || !strings.HasPrefix(doc, "{") {
		return []byte(doc)
	}
	folder, err := json.Marshal(filepath.Join(t.TempDir(), "UnravisBlackbox"))
	if err != nil {
		t.Fatal(err)
	}
	logs, err := json.Marshal(localLogPaths(t))
	if err != nil {
		t.Fatal(err)
	}
	keys := `"folder":` + string(folder) + `,"logPaths":` + string(logs)
	rest := doc[1:]
	if !strings.HasPrefix(strings.TrimSpace(rest), "}") {
		keys += ","
	}
	return []byte("{" + keys + rest)
}
