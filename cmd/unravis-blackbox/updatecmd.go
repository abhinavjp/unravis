package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"api-audit-explorer/internal/blackbox"
)

// updateStatusNotInstalled is the only message update-status prints for a failure.
const updateStatusNotInstalled = "The recorder program is not installed here, so there is no update state to show."

// runUpdateStatus is `update-status`: read-only, no network. It looks at the installed program folder only: whether the
// program is there, whether a previous copy (.old) was kept, whether an update was asked for and not yet confirmed
// (the pending marker), whether Unravis manages updates, and the update mode in the settings. Nothing is printed
// but fixed words and yes or no; no path leaves this function.
func runUpdateStatus(configPath string, d deps, ans answer) int {
	progDir, err := d.mgr.Env.ProgramDir()
	if err != nil || !fileExists(filepath.Join(progDir, blackbox.InstalledExeName)) {
		return failUpdateStatus(ans)
	}
	mode := "unknown"
	if cfg, lerr := blackbox.LoadConfig(configPath); lerr == nil {
		mode = cfg.UpdateMode()
	}
	previous := fileExists(filepath.Join(progDir, blackbox.InstalledExeName+blackbox.OldProgramSuffix))
	pending := fileExists(filepath.Join(progDir, "updates", "pending.json"))
	managed := fileExists(filepath.Join(progDir, blackbox.ManagedMarkerName))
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

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func failUpdateStatus(ans answer) int {
	if ans.asJSON {
		_ = json.NewEncoder(ans.out).Encode(map[string]any{"ok": false, "reason": "not-installed", "message": updateStatusNotInstalled})
	} else {
		_, _ = fmt.Fprintln(ans.err, updateStatusNotInstalled)
	}
	return exitFail
}
