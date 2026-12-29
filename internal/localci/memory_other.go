//go:build !windows

package localci

// ReadMemory knows nothing here, so no run is held for memory.
func ReadMemory() (free uint64, commitPct int, ok bool) { return 0, 0, false }
