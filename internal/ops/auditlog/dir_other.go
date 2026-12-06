//go:build !windows

package auditlog

// platformDefaultDir is a fixed place for builds off Windows (the product targets Windows; this keeps the package whole elsewhere).
func platformDefaultDir() string { return "/var/lib/unravis/ops-audit" }
