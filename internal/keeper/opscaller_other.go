//go:build !windows

package keeper

// NewWindowsOpsOS is Windows only: elsewhere there is no SYSTEM caller to trust, so no probe, and ops.read refuses everyone.
func NewWindowsOpsOS() OpsOS { return nil }
