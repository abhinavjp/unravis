//go:build windows

package blackbox

import "golang.org/x/sys/windows"

// OSVolumes lists the real drive letters.
type OSVolumes struct{}

// Volumes reads the drive letters with GetLogicalDrives and GetDriveType; only
// fixed drives are asked for their space.
func (OSVolumes) Volumes() []VolumeRead {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []VolumeRead
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root := letter + `:\`
		p, perr := windows.UTF16PtrFromString(root)
		if perr != nil || windows.GetDriveType(p) != windows.DRIVE_FIXED {
			out = append(out, VolumeRead{Letter: letter})
			continue
		}
		var free, total, totalFree uint64
		v := VolumeRead{Letter: letter, Fixed: true}
		if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
			v.Err = err
		} else {
			v.Info = DiskInfo{Free: free, Total: total}
		}
		out = append(out, v)
	}
	return out
}
