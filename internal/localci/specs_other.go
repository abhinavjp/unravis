//go:build !linux && !windows

package localci

func totalRAMGb() float64 { return 0 }
