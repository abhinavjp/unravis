package blackbox

import (
	"math"
	"sync"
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
	// Type is fixed, removable, network, optical or other (the Disk* type words). Empty reads as fixed or other from Fixed.
	Type string
	// Label is the volume label of a fixed drive, when the lister was asked for labels (FID-22). Never read for any other drive.
	Label string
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
	// sel is what Config.DiskDrives selects (FID-22). The zero value watches every fixed drive, as before.
	sel diskSel
	// rows are the per-drive rows of the last good read (FID-22). They are the only part Status reads from another goroutine,
	// so they have their own lock; everything above is the tick goroutine's.
	rowsMu  sync.Mutex
	rows    []DiskRow
	waiting bool // a read has not answered within volumesWait
}

// accept takes a finished read: the filtered fixed volumes for the sample line and the rows for /status.
func (c *volumeCache) accept(in []VolumeRead, now time.Time) {
	in = c.sel.filterWanted(in)
	c.vols, c.at, c.have = fixedVolumes(in), now, true
	if !c.sel.active {
		return
	}
	rows := c.sel.localRows(in, now)
	c.rowsMu.Lock()
	c.rows, c.waiting = rows, false
	c.rowsMu.Unlock()
}

// markWaiting says a read has outlived volumesWait: the rows keep their last good values and read "waiting".
func (c *volumeCache) markWaiting() {
	c.rowsMu.Lock()
	c.waiting = true
	c.rowsMu.Unlock()
}

// snapshot is the rows as /status shows them. Safe to call from any goroutine.
func (c *volumeCache) snapshot() []DiskRow {
	c.rowsMu.Lock()
	defer c.rowsMu.Unlock()
	out := make([]DiskRow, len(c.rows))
	copy(out, c.rows)
	if c.waiting {
		for i := range out {
			if out[i].State == DiskOK {
				out[i].State = DiskWaiting
			}
		}
	}
	return out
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
			c.accept(in, now)
		default:
		}
		return c.vols
	}
	if c.have && now.Sub(c.at) < volumesEvery && !now.Before(c.at) {
		return c.vols
	}
	ch := make(chan []VolumeRead, 1)
	c.pending = ch
	go func(l VolumeLister) {
		var out []VolumeRead
		// A panic in one read leaves this reading without volumes; it must not end the recorder.
		defer func() { _ = recover(); ch <- out }()
		out = l.Volumes()
	}(c.lister)
	t := time.NewTimer(volumesWait)
	defer t.Stop()
	select {
	case in := <-ch:
		c.pending = nil
		c.accept(in, now)
	case <-t.C:
		c.markWaiting()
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
