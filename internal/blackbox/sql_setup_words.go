package blackbox

import (
	"errors"
	"strings"
)

var sqlStageWords = map[string]string{
	"config-path":         "The SQL service needs the absolute path of its settings file. Pass that file with --config.",
	"config-invalid":      "The SQL service could not read valid recorder settings. Run unravis-blackbox config show to check them, then correct the failing setting with unravis-blackbox config set.",
	"probe-port":          "The SQL Server port must be between 1 and 65535. Set the port for your instance, for example unravis-blackbox config set probe.port 1655.",
	"service-query":       "Windows would not report the SQL service status. Open Services in an administrator PowerShell with Get-Service UnravisBlackboxSql, then retry the command.",
	"sql-platform":        "SQL recording needs the Windows service manager and Windows file access controls. Run unravis-blackbox setup-sql on the Windows recorder.",
	"service-account":     "The SQL service account identity could not be resolved. Reinstall the Windows Blackbox package before running unravis-blackbox setup-sql again.",
	"program-dir":         "Windows did not provide a Program Files location for the recorder. Reinstall the Windows Blackbox package on this PC.",
	"program-folder":      "The installed recorder executable is missing. Run unravis-blackbox install in an administrator PowerShell.",
	"config-missing":      "The SQL service settings file could not be read. Run unravis-blackbox install to restore the recorder settings, or pass the existing file with --config.",
	"config-lock":         "The SQL service cannot verify the settings file path or read its access list. Use a regular settings file on a local drive and run the SQL command in an administrator PowerShell.",
	"data-folder":         "The SQL service could not open or write its data folder. Set folder to an available local recordings directory in Blackbox settings, then run unravis-blackbox setup-sql again.",
	"data-folder-denied":  "Windows kept denying access while locking the SQL data folder, after 4 tries. A security scanner may be holding it. Wait a minute, then run unravis-blackbox install-sql in an administrator PowerShell.",
	"data-folder-busy":    "Another program kept the SQL data folder in use, after 4 tries. It is often a security scanner. Wait a minute, then run unravis-blackbox install-sql in an administrator PowerShell.",
	"data-folder-account": "Windows kept failing to look up an account while locking the SQL data folder, after 4 tries. Restart Windows, then run unravis-blackbox install-sql in an administrator PowerShell.",
	"grant":               "Windows could not give the SQL service read and execute access to the recorder program, read access to its settings and traversal on their folders. Run unravis-blackbox install-sql in an administrator PowerShell.",
	"record-write":        "The SQL install record could not be written in the recorder program folder. Run unravis-blackbox install-sql in an administrator PowerShell.",
	"record-lock":         "Windows could not verify the private SQL install record. Run unravis-blackbox install-sql in an administrator PowerShell after removing the incomplete SQL installation.",
	"record-read":         "The SQL install record is missing or unreadable. Run unravis-blackbox install-sql to recreate it.",
	"folder-mismatch":     "The settings path or recordings folder differs from the one registered for the SQL service. Use the original --config and folder, or remove and install the SQL service again.",
	"service-create":      "Windows could not register the SQL service. Run unravis-blackbox install-sql in an administrator PowerShell and check the Service Control Manager log if it fails again.",
	"state-write":         "The SQL service state could not be saved in the recordings folder. Free space on that drive and retry the SQL command.",
	"service-stop":        "Windows could not stop the SQL service. Run Stop-Service UnravisBlackboxSql in an administrator PowerShell, then retry.",
	"service-start":       "Windows could not start the SQL service. Check the UnravisBlackboxSql events in Event Viewer, then run unravis-blackbox enable-sql in an administrator PowerShell.",
	"service-remove":      "Windows could not remove the SQL service. Close any open Services windows, then rerun unravis-blackbox remove-sql in an administrator PowerShell.",
	"login-cleanup":       "Windows removed the SQL service but could not delete its saved SQL sign-in. Close programs using the SQL data folder, then delete login.sealed from it in an administrator PowerShell.",
	"text-cleanup":        "Windows removed the SQL service but could not delete all kept query text. Close programs using the SQL data folder, then delete its bb-sqlq- files.",
	"delete-data":         "The SQL service was taken out of Windows, but its SQL data folder could not be cleared. Close programs using that folder, then clear it in an administrator PowerShell.",
	"launch-cleanup":      "Windows removed the SQL service but could not finish cleaning up its own launch grants. Close programs using the installed recorder files, then retry unravis-blackbox remove-sql.",
	"not-admin":           "Windows requires an administrator to change the SQL service. Run the command in an administrator PowerShell.",
	"already-installed":   "The SQL service is already installed. Run unravis-blackbox enable-sql to start it.",
	"not-installed":       "The SQL service is missing. Run unravis-blackbox setup-sql --windows-signin in an administrator PowerShell.",
	"confirm-name":        "The confirmation does not match the recorder name. Run unravis-blackbox remove-sql --confirm-name with the exact name shown by unravis-blackbox status.",
	"login-invalid":       "The SQL sign-in source is invalid. Select Windows sign-in or supply one valid saved or typed SQL sign-in.",
	"login-save":          "The SQL sign-in could not be saved or cleared in the SQL data folder. Verify the recordings drive has free space, then retry SQL setup in an administrator PowerShell.",
	"login-handover":      "The helper could not retrieve the one-time SQL sign-in. Enter or select the sign-in again and approve the Windows prompt.",
	"helper-result":       "The SQL helper gave no usable result. Check unravis-blackbox sql-status, then retry from an administrator PowerShell.",
	"sample-wait":         "The SQL service is running, but it has not written a reading yet. Check that SQL Server is running and check the grant in SSMS, then run unravis-blackbox sql-status.",
}

// SQLStageWords returns the same fixed answer on all setup surfaces.
func SQLStageWords(stage string) (string, bool) {
	words, ok := sqlStageWords[stage]
	return words, ok
}

func SQLStageError(stage string, cause error) error {
	words, _ := SQLStageWords(stage)
	return &InstallError{Reason: ReasonOther, Stage: stage, Message: words, Cause: cause}
}

// SQLConfigError turns a settings problem into the SQL setup answer. Its reason is the one every surface reported before the stage
// sentences existed: a settings file or value that is not valid is "invalid-config" (the probe port only adds its own stage sentence,
// it is not a reason of its own). An error that is NOT a validation problem (the file could not be read, say) is returned untouched,
// so it keeps the reason it always had and is never reported as an invalid file.
func SQLConfigError(err error) error {
	if err == nil || !errors.Is(err, ErrInvalidConfig) {
		return err
	}
	stage := "config-invalid"
	if strings.Contains(err.Error(), "\"probe.port\" must") {
		stage = "probe-port"
	}
	return &InstallError{Reason: ReasonInvalid, Stage: stage, Message: sqlStageWords[stage], Cause: err}
}
