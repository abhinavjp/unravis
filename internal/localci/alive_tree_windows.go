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
	if holderAlive(pid, since) {
		return true
	}
	// When the id was given to another program, what that program started is not the holder's: only what began before it counts.
	reusedAt, reused := time.Time{}, false
	if processAlive(pid) {
		reusedAt, reused = processStartTime(pid)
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
			if reused && parent == uint32(pid) { //nolint:gosec // a process id fits in 32 bits
				if began, ok := processStartTime(int(c)); ok && !began.Before(reusedAt) {
					continue
				}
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
	began, ok := processStartTime(int(pid))
	return ok && began.Before(t.Add(-startSlack))
}

// processStartTime is when the process began; false when the system does not tell.
func processStartTime(pid int) (time.Time, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)) //nolint:gosec // a process id fits in 32 bits
	if err != nil {
		return time.Time{}, false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return time.Time{}, false
	}
	return time.Unix(0, creation.Nanoseconds()), true
}
