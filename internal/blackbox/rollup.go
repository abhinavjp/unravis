package blackbox

import (
	"math"
	"time"
)

// MinuteBin holds the statistics for a populated UTC bucket (BL-1009).
type MinuteBin struct {
	T     time.Time
	Count uint64
	Sum   float64
	Min   float64
	Max   float64
	First float64
	Last  float64
}

// RollupFigure holds a figure's bins in time order. Sum and First are absent
// for percentile figures and their fields are left unset.
type RollupFigure struct {
	Percentile bool
	// Entity: the figure belongs to a named list item (a pool, a site, a disk, an instance), not to the machine or the group.
	// A reader with a line limit gives those up first.
	Entity bool
	Bins   []MinuteBin
}

// Rollup groups bins by series figure key.
type Rollup map[string]*RollupFigure

// MergeRollup combines one-minute bins into fixed-width UTC buckets. It returns
// an empty rollup for a step that cannot be represented as a positive duration.
func MergeRollup(minutes Rollup, stepMinutes int) Rollup {
	merged := make(Rollup)
	if stepMinutes <= 0 || int64(stepMinutes) > math.MaxInt64/int64(time.Minute) {
		return merged
	}
	step := time.Duration(stepMinutes) * time.Minute
	for key, figure := range minutes {
		out := RollupFigure{Percentile: figure.Percentile, Entity: figure.Entity}
		for _, bin := range figure.Bins {
			if bin.Count == 0 {
				continue
			}
			bin.T = bin.T.UTC().Truncate(step)
			if out.Percentile {
				bin.Sum, bin.First = 0, 0
			}
			out.addBin(bin)
		}
		if len(out.Bins) > 0 {
			merged[key] = &out
		}
	}
	return merged
}

func (f *RollupFigure) addBin(bin MinuteBin) {
	if len(f.Bins) == 0 || !f.Bins[len(f.Bins)-1].T.Equal(bin.T) {
		f.Bins = append(f.Bins, bin)
		return
	}
	current := &f.Bins[len(f.Bins)-1]
	current.Count += bin.Count
	if !f.Percentile {
		current.Sum += bin.Sum
	}
	current.Min = math.Min(current.Min, bin.Min)
	current.Max = math.Max(current.Max, bin.Max)
	current.Last = bin.Last
}
