package blackbox

import (
	"sort"
	"strconv"
)

// The figures of bb:blocking (BL-1172): the full blocking chain, one row per blocked task, with its depth, head and cycle
// state already added at read time by bbsql.ChainDepth (SQLSample.Blocking). One pure function turns one sample into the
// named figures every door serves alike (internal/clioffline for ops/CLI/MCP/Salt, internal/server for the chart): how many
// tasks and distinct chains (heads) were blocked, the longest wait and the deepest chain, the busiest head blockers by how
// many tasks they held up, the query fingerprint of those head blockers when it is known, and the resource classes the
// blocked tasks were on. A session number and a query fingerprint are the only "names" here: never a login, host, program,
// database or statement text.

// SQLMaxBlockingHeadLines is how many head blockers (and, in step, head query fingerprints) get lines of their own, the
// busiest first, ties broken by the lower session number so the same rows always give the same lines.
const SQLMaxBlockingHeadLines = 5

// blockingHeadAgg is what one head blocker's rows add up to inside a sample.
type blockingHeadAgg struct {
	blocked   float64
	maxWaitMs uint64
	maxDepth  uint32
	// hash is the head's own query hash: the BlockerQHash of a depth-1 row of this head (that row's Blocker IS the head, so
	// its BlockerQHash is the hash of what the head session is running). nil when no depth-1 row of this head carries one.
	hash *string
}

// SQLBlockingFigures turns one bb:blocking sample into its figures. A reading the service did not take, or one with no
// blocked tasks, gives no figures at all, never a zero. blocking.maxDepth and blocking.cycles (and the per-head maxDepth)
// are never given for a sample the service cut at its row cap: the statement orders by wait duration, not by depth or
// chain membership, so a cut can drop the very rows that make a chain deeper or close a cycle. blocking.maxWaitMs is always
// right even when cut, because the statement orders by wait duration descending, so a cut can only drop the shortest waits.
func SQLBlockingFigures(s *SQLSample) map[string]float64 {
	if len(s.Blocking) == 0 {
		return nil
	}
	f := map[string]float64{}
	f["blocking.tasks"] = float64(len(s.Blocking))

	heads := map[uint32]bool{}
	byClass := map[string]float64{}
	byHead := map[uint32]*blockingHeadAgg{}
	var maxWait uint64
	for _, r := range s.Blocking {
		maxWait = max(maxWait, r.WaitMs)
		byClass[r.Class]++
		if r.Cycle {
			continue
		}
		heads[r.Head] = true
		a := byHead[r.Head]
		if a == nil {
			a = &blockingHeadAgg{}
			byHead[r.Head] = a
		}
		a.blocked++
		a.maxWaitMs = max(a.maxWaitMs, r.WaitMs)
		a.maxDepth = max(a.maxDepth, r.Depth)
		if r.Depth == 1 && a.hash == nil && r.BlockerQHash != nil {
			a.hash = r.BlockerQHash
		}
	}
	f["blocking.heads"] = float64(len(heads))
	f["blocking.maxWaitMs"] = float64(maxWait)

	if !s.Truncated {
		var maxDepth uint32
		var cycles float64
		for _, r := range s.Blocking {
			if r.Cycle {
				cycles++
				continue
			}
			maxDepth = max(maxDepth, r.Depth)
		}
		if maxDepth > 0 {
			f["blocking.maxDepth"] = float64(maxDepth)
		}
		f["blocking.cycles"] = cycles
	}

	for class, n := range byClass {
		f["blockingByClass."+class+".tasks"] = n
	}

	hashBlocked := map[string]float64{}
	for _, head := range topBlockingHeads(byHead, SQLMaxBlockingHeadLines) {
		a := byHead[head]
		key := "s" + strconv.FormatUint(uint64(head), 10)
		f["blockingByHead."+key+".blocked"] = a.blocked
		f["blockingByHead."+key+".maxWaitMs"] = float64(a.maxWaitMs)
		if !s.Truncated {
			f["blockingByHead."+key+".maxDepth"] = float64(a.maxDepth)
		}
		if a.hash != nil {
			hashBlocked[*a.hash] += a.blocked
		}
	}
	for hash, n := range hashBlocked {
		f["blockingByHeadQuery."+hash+".blocked"] = n
	}
	return f
}

// topBlockingHeads returns the head sessions of byHead with the most blocked tasks, at most n, ties broken by the lower
// session number, so the same rows always give the same lines.
func topBlockingHeads(byHead map[uint32]*blockingHeadAgg, n int) []uint32 {
	heads := make([]uint32, 0, len(byHead))
	for h := range byHead {
		heads = append(heads, h)
	}
	sort.Slice(heads, func(i, j int) bool {
		bi, bj := byHead[heads[i]].blocked, byHead[heads[j]].blocked
		if bi != bj {
			return bi > bj
		}
		return heads[i] < heads[j]
	})
	if len(heads) > n {
		heads = heads[:n]
	}
	return heads
}
