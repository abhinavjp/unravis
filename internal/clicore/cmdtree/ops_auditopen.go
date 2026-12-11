package cmdtree

import (
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/ops"
	"api-audit-explorer/internal/ops/auditlog"
)

// opsAuditOpenError turns the reason an audit log could not be opened into one error with fixed words: a reason word and an action. Nothing
// of the cause itself (its text, a path, an account) is ever printed. A full folder or a broken chain never gets advice to delete audit
// files: a manual delete skips the anchor that retention writes first and turns a full folder into a broken chain.
func opsAuditOpenError(err error) *clicore.Error {
	reason := auditlog.OpenReason(err)
	switch reason {
	case "access-denied":
		return clicore.NewError(clicore.CodePermissionDenied, "The audit log folder could not be opened with this account (access-denied), so nothing is returned.", "Run this command in a PowerShell opened with Run as administrator (or as SYSTEM, as Salt does). If it already runs that way, an administrator must check what else holds the audit folder, such as a backup or antivirus program.")
	case "missing":
		return clicore.NewError(clicore.CodePermissionDenied, "The audit log folder was not found and could not be created (missing), so nothing is returned.", "Run this command in a PowerShell opened with Run as administrator, and check that the ProgramData folder of this server exists.")
	case "locked":
		return clicore.NewError(ops.CodeFor(ops.Busy), "Another ops call or a backup or antivirus scan holds the audit log (locked). Try again in a few seconds.", "Run the command again in a few seconds.")
	case "full":
		return clicore.NewError(clicore.CodeInternal, "The audit log folder or its disk is full (reason: full), so nothing is returned.", "Do not delete or edit audit files. An administrator must free space elsewhere on the drive, or find what stops the old audit files from being cleared (a backup or antivirus program holding them).")
	case "chain-broken":
		return clicore.NewError(clicore.CodeInternal, "The audit log chain is broken (reason: chain-broken), so nothing is returned.", "Do not delete or edit the audit folder: a broken chain is evidence. An administrator must review it first.")
	default:
		return clicore.NewError(clicore.CodeInternal, "The audit log could not be opened, so nothing is returned. (reason: "+reason+")", "Ask an administrator to investigate; nothing was read.")
	}
}
