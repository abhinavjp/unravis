package cmdtree

import (
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/ops"
	"api-audit-explorer/internal/ops/auditlog"
)

func opsAuditOpenError(err error) *clicore.Error {
	reason := auditlog.OpenReason(err)
	switch reason {
	case "access-denied", "missing":
		return clicore.NewError(clicore.CodePermissionDenied, "The audit log folder could not be opened or created with this account ("+reason+"), so nothing is returned.", "Run this command in a PowerShell opened with Run as administrator.")
	case "locked":
		return clicore.NewError(ops.CodeFor(ops.Busy), "Another ops call holds the audit log (locked). Try again in a few seconds.", "")
	case "full":
		return clicore.NewError(clicore.CodeInternal, "The audit log folder is full (reason: full), so nothing is returned.", "An administrator must free space in or clear old files of the audit folder.")
	case "chain-broken":
		return clicore.NewError(clicore.CodeInternal, "The audit log chain is broken (reason: chain-broken), so nothing is returned.", "Do not delete or edit the audit folder: a broken chain is evidence. An administrator must review it first.")
	default:
		return clicore.NewError(clicore.CodeInternal, "The audit log could not be opened, so nothing is returned. (reason: "+reason+")", "")
	}
}
