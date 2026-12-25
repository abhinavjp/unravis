package blackbox

// netRow is one network interface's byte counters since Windows last reset them.
type netRow struct {
	id       uint64
	in, out  uint64
	hardware bool
}

// netTotals turns the per-interface counters into one running total that readers can take a rate from. Adding the raw counters
// is wrong when an interface leaves and comes back, or reads as zero for a moment: its whole history then arrives between two
// samples and shows as a peak that never happened (seen on a real recording, 25 Dec: up to 10.5 GB/s). Only growth of an
// interface already seen is counted.
type netTotals struct {
	seen    map[uint64]netSeen
	in, out uint64
}

type netSeen struct{ in, out netCount }

type netCount struct{ last, high uint64 }

// grow returns how much the counter grew. A value below the highest seen may be a reset (small steps count) or a short false
// reading (the return to the old value does not count).
func (c *netCount) grow(cur uint64) uint64 {
	var d uint64
	switch {
	case cur >= c.high:
		d, c.high = cur-c.high, cur
	case cur >= c.last:
		d = cur - c.last
	}
	c.last = cur
	return d
}

// add takes one reading of the interfaces that are up and returns the totals. When some are physical, only those count.
func (t *netTotals) add(rows []netRow) (uint64, uint64) {
	physical := false
	for _, r := range rows {
		physical = physical || r.hardware
	}
	if t.seen == nil {
		t.seen = map[uint64]netSeen{}
	}
	for _, r := range rows {
		s, known := t.seen[r.id]
		if !known {
			s = netSeen{netCount{r.in, r.in}, netCount{r.out, r.out}}
		}
		in, out := s.in.grow(r.in), s.out.grow(r.out)
		t.seen[r.id] = s
		if r.hardware == physical {
			t.in += in
			t.out += out
		}
	}
	return t.in, t.out
}
