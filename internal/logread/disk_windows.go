//go:build windows

package logread

import "golang.org/x/sys/windows"

// diskOf reports the free space of the drive that holds dir (what a person who starts the command sees, not a quota).
func diskOf(dir string) *Disk {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil || total == 0 {
		return nil
	}
	return &Disk{FreeBytes: int64(free), TotalBytes: int64(total), FreePct: float64(free) * 100 / float64(total)}
}
