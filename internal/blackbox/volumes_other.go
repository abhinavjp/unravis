//go:build !windows

package blackbox

// OSVolumes lists the real drives. Only Windows is supported.
type OSVolumes struct{}

// Volumes lists nothing off Windows.
func (OSVolumes) Volumes() []VolumeRead { return nil }
