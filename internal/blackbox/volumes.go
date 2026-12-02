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

// volumesWait is the longest get holds the tick for a drive read. A fixed drive
// that hangs (a dead SAN or iSCSI target) must not stall the samples.
var volumesWait = 2 * time.Second

// volumeCache reuses one reading for volumesEvery. Used by the tick goroutine only.
type volumeCache struct {
	lister  VolumeLister
	at      time.Time
	have    bool
	vols    []VolumeFree
	pending chan []VolumeRead // the one read in flight, nil when none
}

// get returns the fixed volumes, reading them again only when the cached
// reading is a minute old (or the clock went back). The read runs in its own
// goroutine, at most one at a time: when it does not finish within volumesWait
// the previous volumes are returned and the read is kept, its late result
// being taken by a later get. A later get never waits for a read still running.
func (c *volumeCache) get(now time.Time) []VolumeFree {
	if c.lister == nil {
		return nil
	}
	if c.pending != nil {
		select {
		case in := <-c.pending:
			c.pending = nil
			c.vols, c.at, c.have = fixedVolumes(in), now, true
		default:
		}
		return c.vols
	}
	if c.have && now.Sub(c.at) < volumesEvery && !now.Before(c.at) {
		return c.vols
	}
	ch := make(chan []VolumeRead, 1)
	c.pending = ch
	go func(l VolumeLister) { ch <- l.Volumes() }(c.lister)
	t := time.NewTimer(volumesWait)
	defer t.Stop()
	select {
	case in := <-ch:
		c.pending = nil
		c.vols, c.at, c.have = fixedVolumes(in), now, true
	case <-t.C:
	}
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
