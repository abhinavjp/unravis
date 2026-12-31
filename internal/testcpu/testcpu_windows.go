//go:build windows

package testcpu

import (
	"syscall"
	"testing"
	"time"
)

// Process is the CPU time (kernel and user) this process has used so far: itself only, never a child or another process.
func Process(t testing.TB) time.Duration {
	t.Helper()
	var creation, exit, kernel, user syscall.Filetime
	self, err := syscall.GetCurrentProcess()
	if err == nil {
		err = syscall.GetProcessTimes(self, &creation, &exit, &kernel, &user)
	}
	if err != nil {
		t.Fatalf("the CPU time of this process cannot be read: %v", err)
	}
	// 100 ns ticks. Filetime.Nanoseconds is not used: it counts from 1970, which is wrong for a duration.
	ticks := func(f syscall.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(ticks(kernel)+ticks(user)) * 100
}
