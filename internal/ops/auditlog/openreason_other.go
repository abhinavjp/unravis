//go:build !windows

package auditlog

func windowsReason(error) string { return "" }
