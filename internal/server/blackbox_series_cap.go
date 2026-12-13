package server

import (
	"container/heap"
	"sort"
	"strings"
)

// The series answer carries at most bbSeriesMaxKeys lines (review R-02). Which lines fill that budget is fixed by the line's
// rank, never by the order a sample's fields happen to be walked in (Go map order is random), so the same recording always
// gives the same lines, and the host and machine-total lines are never pushed out by many app pools or instances:
//
//	tier 0  the core host lines (cpu, memAvail, memCommit, disk, network: keys with no group)
//	tier 1  a group's own lines, the machine totals (diskCpu.cpu.*, diskCpu.total.*, memPressure.*, http totals, events, tcp)
//	tier 2  per-instance lines of every other group (disks, SQL instances, targets, sites, per-query SQL lines)
//	tier 3  per-pool http lines (APP_POOL_WAS adds 6 per pool, so these are the many-line group; MCP and the CLI rank pools
//	        that need attention first within what is here)
//
// Within a tier, lines are kept by key order (group, then name, then field). Lines that do not fit are counted by group in
// the answer's droppedLines, so a missing line reads as cut, not as not recorded.
//
// Stated limit (R-14): tiers 0 and 1 are well under 150 lines on any recorder this repo writes, so they always fit. The
// rest of the 400 is shared by per-instance lines, then per-pool lines (10 per pool: 4 HTTP.sys queue, 6 APP_POOL_WAS).
// On the test recording (one disk, one SQL instance, every machine-total line) 34 pools keep all their lines; each more
// disk, SQL instance or monitored target leaves fewer, and the pools whose names sort last are the ones cut
// (TestBBSeriesCapKeepsHostLinesAndIsTheSameEveryTime, 45 and 60 pools on a 64-core host). Processor count never adds
// lines: only the busiest-core maxima are recorded.
const (
	bbTierHost = iota
	bbTierGroup
	bbTierInstance
	bbTierPool
)

type bbKeyRank struct {
	tier int
	key  string
}

func (r bbKeyRank) before(o bbKeyRank) bool {
	if r.tier != o.tier {
		return r.tier < o.tier
	}
	return r.key < o.key
}

// bbKeyTier is the tier of a key. entity says the walk reached it through a named list item (a pool, an instance, a disk).
func bbKeyTier(key string, entity bool) int {
	switch {
	case !strings.Contains(key, "."):
		return bbTierHost
	case entity && strings.HasPrefix(key, "http."):
		return bbTierPool
	case entity || strings.HasPrefix(key, bbDmvGroup+".qhash."):
		return bbTierInstance
	}
	return bbTierGroup
}

// bbRankHeap holds the admitted keys with the worst rank on top, so the line to give up is found in O(log n).
type bbRankHeap []bbKeyRank

func (h bbRankHeap) Len() int           { return len(h) }
func (h bbRankHeap) Less(i, j int) bool { return h[j].before(h[i]) }
func (h bbRankHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *bbRankHeap) Push(x any)        { *h = append(*h, x.(bbKeyRank)) }
func (h *bbRankHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// admit decides whether a new key gets a row when the budget is full. The kept set is always the best-ranked keys seen so
// far: a better new key takes the place of the worst kept one (whose rows are dropped). The worst kept rank only improves,
// so a key that was turned away or given up is never wanted again, and every kept key has all of its points. It reports
// whether the key may be added.
func (b *bbBuckets) admit(r bbKeyRank) bool {
	if b.dropped == nil {
		b.dropped = map[string]bool{}
	}
	if b.dropped[r.key] {
		return false
	}
	if len(b.byKey) < b.maxKey {
		heap.Push(&b.ranks, r)
		return true
	}
	b.over = true
	if len(b.ranks) == 0 || !r.before(b.ranks[0]) {
		b.dropped[r.key] = true
		return false
	}
	worst := heap.Pop(&b.ranks).(bbKeyRank)
	delete(b.byKey, worst.key)
	delete(b.edges, worst.key)
	b.dropped[worst.key] = true
	heap.Push(&b.ranks, r)
	return true
}

// bbSeriesDropped is how many lines of one group the budget left out.
type bbSeriesDropped struct {
	Group string `json:"group"`
	Lines int    `json:"lines"`
}

// droppedByGroup counts the given-up keys by group, in group order then name.
func (b *bbBuckets) droppedByGroup() []bbSeriesDropped {
	if len(b.dropped) == 0 {
		return nil
	}
	n := map[string]int{}
	for k := range b.dropped {
		n[bbSeriesGroupOf(k)]++
	}
	out := make([]bbSeriesDropped, 0, len(n))
	for g, c := range n {
		out = append(out, bbSeriesDropped{Group: g, Lines: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Group < out[j].Group })
	return out
}
