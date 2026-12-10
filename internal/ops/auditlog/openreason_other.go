//go:build !windows

package auditlog

func windowsAccessDenied(error) bool { return false }
