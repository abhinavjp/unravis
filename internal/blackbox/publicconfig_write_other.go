//go:build !windows

package blackbox

// writePublicCopy has no owner to set off Windows: it is the ordinary atomic write.
func writePublicCopy(path string, data []byte) error { return writeFileAtomic(path, data, 0o644) }
