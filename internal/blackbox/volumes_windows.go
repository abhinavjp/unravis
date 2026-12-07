//go:build windows

package blackbox

import "golang.org/x/sys/windows"

// OSVolumes lists the real drive letters.
type OSVolumes struct {
	// Skip, when set, names letters that need not even be classified (FID-22: with "recording" or "selected" the other drives
	// are left alone). Nil keeps the BL-802 read of every letter.
	Skip func(letter string) bool
	// Labels asks for the volume label of each fixed drive (one more call per fixed drive, once a minute). Off keeps the
	// BL-802 read exactly: only set when "diskDrives" is present.
	Labels bool
}

// Volumes reads the drive letters with GetLogicalDrives and GetDriveType; only
// fixed drives are asked for their space.
func (o OSVolumes) Volumes() []VolumeRead {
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
		if o.Skip != nil && o.Skip(letter) {
			continue
		}
		out = append(out, readLocalDrive(letter, o.Labels))
	}
	return out
}

// readLocalDrive classifies one drive letter and, when it is fixed, reads its free space (and its label when asked). A removable,
// network or optical drive is never asked for space, so a sleeping share or an empty drive cannot stall the sample.
func readLocalDrive(letter string, labels bool) VolumeRead {
	root := letter + `:\`
	p, perr := windows.UTF16PtrFromString(root)
	if perr != nil {
		return VolumeRead{Letter: letter, Type: DiskTypeOther}
	}
	switch windows.GetDriveType(p) {
	case windows.DRIVE_FIXED:
	case windows.DRIVE_REMOVABLE:
		return VolumeRead{Letter: letter, Type: DiskTypeRemovable}
	case windows.DRIVE_REMOTE:
		return VolumeRead{Letter: letter, Type: DiskTypeNetwork}
	case windows.DRIVE_CDROM:
		return VolumeRead{Letter: letter, Type: DiskTypeOptical}
	default:
		return VolumeRead{Letter: letter, Type: DiskTypeOther}
	}
	var free, total, totalFree uint64
	v := VolumeRead{Letter: letter, Fixed: true, Type: DiskTypeFixed}
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree); err != nil {
		v.Err = err
	} else {
		v.Info = DiskInfo{Free: free, Total: total}
	}
	if labels && v.Err == nil {
		var name [windows.MAX_PATH + 1]uint16
		if windows.GetVolumeInformation(p, &name[0], uint32(len(name)), nil, nil, nil, nil, 0) == nil {
			v.Label = windows.UTF16ToString(name[:])
		}
	}
	return v
}
