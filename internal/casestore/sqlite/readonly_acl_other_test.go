//go:build !windows

package sqlite

import "testing"

// aclText has no ACL off Windows; the mode bits are in the tree snapshot.
func aclText(t *testing.T, path string) string { return "" }
