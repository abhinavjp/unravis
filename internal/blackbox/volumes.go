package blackbox

import (
	"math"
	"time"
)

// Volume limits (BL-802).
const (
	// MaxVolumes bounds the volumes listed in one sample.
	MaxVolumes = 16
	// volumesEvery is how long a volume reading is reused. The drives are read
	// at most this often, however short the sample interval is.
	volumesEvery = time.Minute
)

// VolumeFree is the free space of one fixed local volume. D is the drive
// letter only, never a path.
type VolumeFree struct {
	D string  `json:"d"`
	P float64 `json:"p"` // free percent, one decimal
	F uint64  `json:"f"` // free bytes
}

// VolumeRead is one drive as the lister sees it. A drive that is not Fixed
// (removable, network, optical) is never read for space.
type VolumeRead struct {
	Letter string
	Fixed  bool
	Info   DiskInfo
	Err    error
}

// VolumeLister lists the drives of this PC. Tests use a fake.
type VolumeLister interface {
	Volumes() []VolumeRead
}

// volumeCache reuses one reading for volumesEvery. Used by the tick goroutine only.
type volumeCache struct {
	lister VolumeLister
	at     time.Time
	have   bool
	vols   []VolumeFree
}

// get returns the fixed volumes, reading them again only when the cached
// reading is a minute old (or the clock went back).
func (c *volumeCache) get(now time.Time) []VolumeFree {
	if c.lister == nil {
		return nil
	}
	if c.have && now.Sub(c.at) < volumesEvery && !now.Before(c.at) {
		return c.vols
	}
	c.vols, c.at, c.have = fixedVolumes(c.lister.Volumes()), now, true
	return c.vols
}

// fixedVolumes keeps the fixed volumes that were read without error, at most
// MaxVolumes. A volume that errors or reports no size is left out, never
// written as zero.
func fixedVolumes(in []VolumeRead) []VolumeFree {
	var out []VolumeFree
	for _, v := range in {
		if !v.Fixed || v.Err != nil || v.Letter == "" || v.Info.Total == 0 {
			continue
		}
		if len(out) == MaxVolumes {
			break
		}
		out = append(out, VolumeFree{D: v.Letter, P: math.Round(v.Info.FreePercent()*10) / 10, F: v.Info.Free})
	}
	return out
}
