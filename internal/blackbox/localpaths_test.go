package blackbox

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Default() holds Windows paths (D:\UnravisBlackbox and C:\inetpub\logs\LogFiles). Off Windows they are not full
// paths, so a config built from them is refused before the field a test is about is even looked at. The helpers
// below give such a test full paths of this system instead. On Windows they change nothing, so there the test runs
// exactly as it always did. A test of the Windows defaults or of Windows path rules uses needWindows instead.

// localDefault is Default() with, off Windows, the recording folder and the logs folder in t.TempDir().
func localDefault(t *testing.T) Config {
	t.Helper()
	c := Default()
	if runtime.GOOS != "windows" {
		root := t.TempDir()
		c.Folder = filepath.Join(root, "UnravisBlackbox")
		c.LogPaths = []string{filepath.Join(root, "logs")}
	}
	return c
}

// localJSON puts, off Windows, the "folder" and "logPaths" of localDefault at the front of the blackbox.json text
// doc, so the keys doc sets itself still win (the last of two equal keys is the one read). Text that is not a JSON
// object is returned as it is.
func localJSON(t *testing.T, doc string) []byte {
	t.Helper()
	if runtime.GOOS == "windows" || !strings.HasPrefix(doc, "{") {
		return []byte(doc)
	}
	c := localDefault(t)
	folder, err := json.Marshal(c.Folder)
	if err != nil {
		t.Fatal(err)
	}
	logs, err := json.Marshal(c.LogPaths)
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

// folderLocation is the Location of the local recordings folder dir. On Windows it is what ParseLocation makes of the
// typed path. ParseLocation reads only drive and share paths (what a person types on Windows), so elsewhere the test
// builds the folder Location the parser would return for a drive path.
func folderLocation(t *testing.T, dir string) Location {
	t.Helper()
	if runtime.GOOS != "windows" {
		return Location{Kind: LocFolder, Path: dir}
	}
	loc, err := ParseLocation(dir)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
