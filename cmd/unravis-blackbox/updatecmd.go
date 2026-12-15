package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"api-audit-explorer/internal/blackbox"
)

// The only two messages update-status prints for a failure.
const updateStatusUnreadable = "The program folder could not be read. Run this as administrator."

const updateStatusNotInstalled = "The recorder program is not installed here, so there is no update state to show."

// runUpdateStatus is `update-status`: read-only, no network. It looks at the installed program folder only: whether the
// program is there, whether a previous copy (.old) was kept, whether an update was asked for and not yet confirmed
// (the pending marker), whether Unravis manages updates, and the update mode in the settings. Nothing is printed
// but fixed words and yes or no; no path leaves this function.
func runUpdateStatus(configPath string, d deps, ans answer) int {
	progDir, err := d.mgr.Env.ProgramDir()
	installed, serr := fileState(filepath.Join(progDir, blackbox.InstalledExeName))
	if err != nil || (serr == nil && !installed) {
		return failUpdateStatus(ans, updateStatusNotInstalled, "not-installed")
	}
	previous, e1 := fileState(filepath.Join(progDir, blackbox.InstalledExeName+blackbox.OldProgramSuffix))
	pending, e2 := fileState(filepath.Join(progDir, "updates", "pending.json"))
	managed, e3 := fileState(filepath.Join(progDir, blackbox.ManagedMarkerName))
	if serr != nil || e1 != nil || e2 != nil || e3 != nil {
		return failUpdateStatus(ans, updateStatusUnreadable, "unreadable")
	}
	mode := "unknown"
	if cfg, lerr := blackbox.LoadConfigForRead(configPath); lerr == nil {
		mode = cfg.UpdateMode()
	}
	fields := map[string]any{
		"version": version, "installed": true, "previousCopy": previous, "updatePending": pending,
		"managedByUnravis": managed, "updateMode": mode,
	}
	return ans.ok(updateStatusText(previous, pending, managed, mode), fields)
}

func updateStatusText(previous, pending, managed bool, mode string) string {
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	return "Unravis Blackbox " + version + "\n" +
		"Previous program copy kept (.old): " + yes(previous) + "\n" +
		"An update is waiting to be confirmed: " + yes(pending) + "\n" +
		"Updated together with Unravis: " + yes(managed) + "\n" +
		"Self-update mode in the settings: " + mode + "\n" +
		"This only reads the program folder. It does not look for new versions."
}

// fileState says whether the file is there. Only a missing file is no; any other failure (no right to look) is an error,
// so a locked folder is never reported as an empty one.
func fileState(p string) (bool, error) {
	_, err := os.Stat(p)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func failUpdateStatus(ans answer, message, reason string) int {
	if ans.asJSON {
		_ = json.NewEncoder(ans.out).Encode(map[string]any{"ok": false, "reason": reason, "message": message})
	} else {
		_, _ = fmt.Fprintln(ans.err, message)
	}
	return exitFail
}
