//go:build windows

package localci

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processTreeAlive reports whether the process pid, or any process that descends from it and was started at or after since, is
// still running. A process keeps the id of its parent after the parent has gone, so the children of a holder that was killed can be
// found; since keeps an unrelated process that was given a reused id from counting.
func processTreeAlive(pid int, since time.Time) bool {
	if processAlive(pid) {
		return true
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true // cannot look: do not call the tree gone
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	children := map[uint32][]uint32{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		children[e.ParentProcessID] = append(children[e.ParentProcessID], e.ProcessID)
	}
	queue := []uint32{uint32(pid)} //nolint:gosec // a process id fits in 32 bits
	seen := map[uint32]bool{uint32(pid): true}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, c := range children[parent] {
			if seen[c] || processStartedBefore(c, since) {
				continue // a process that began before the lock was taken is not its child (a reused id)
			}
			seen[c] = true
			if processAlive(int(c)) {
				return true
			}
			queue = append(queue, c) // a dead child may still have living children of its own
		}
	}
	return false
}

// processStartedBefore reports whether the process was created more than a few seconds before t (so it cannot be a child of a
// process that took a lock at t). An unreadable start time counts as not before, the cautious answer.
func processStartedBefore(pid uint32, t time.Time) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return false
	}
	return time.Unix(0, creation.Nanoseconds()).Before(t.Add(-5 * time.Second))
}
