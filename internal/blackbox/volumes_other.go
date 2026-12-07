//go:build !windows

package blackbox

import "errors"

// OSVolumes lists the real drives. Only Windows is supported.
type OSVolumes struct {
	Skip   func(letter string) bool
	Labels bool
}

// Volumes lists nothing off Windows.
func (OSVolumes) Volumes() []VolumeRead { return nil }

// readLocalDrive is not available off Windows.
func readLocalDrive(letter string, labels bool) VolumeRead {
	return VolumeRead{Letter: letter, Fixed: true, Type: DiskTypeFixed, Err: errors.New("disk space is read only on Windows")}
}
