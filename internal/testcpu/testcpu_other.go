//go:build !windows

package testcpu

import (
	"syscall"
	"testing"
	"time"
)

// Process is the CPU time (kernel and user) this process has used so far: itself only, never a child or another process.
func Process(t testing.TB) time.Duration {
	t.Helper()
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatalf("the CPU time of this process cannot be read: %v", err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}
