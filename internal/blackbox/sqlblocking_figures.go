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
// blocking.cycles counts the blocked tasks that sit in a loop or wait behind one, not only the members of the loop.
func SQLBlockingFigures(s *SQLSample) map[string]float64 {
	if len(s.Blocking) == 0 {
		return nil
	}
	f := map[string]float64{}
	f["blocking.tasks"] = float64(len(s.Blocking))
	byClass := map[string]float64{}
	var maxWait uint64
	for _, r := range s.Blocking {
		maxWait = max(maxWait, r.WaitMs)
		byClass[r.Class]++
	}
	f["blocking.maxWaitMs"] = float64(maxWait)
	for class, n := range byClass {
		f["blockingByClass."+class+".tasks"] = n
	}
	// A cut sample keeps the longest waits, so the retained rows can name as a "head" a session whose own row was dropped (it is
	// blocked by a third one): heads, depth, cycles and everything per head would then be invented. Give none of them.
	if s.Truncated {
		return f
	}

	heads := map[uint32]bool{}
	byHead := map[uint32]*blockingHeadAgg{}
	var maxDepth uint32
	var cycles float64
	for _, r := range s.Blocking {
		if r.Cycle {
			cycles++
			continue
		}
		maxDepth = max(maxDepth, r.Depth)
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
	if maxDepth > 0 {
		f["blocking.maxDepth"] = float64(maxDepth)
	}
	f["blocking.cycles"] = cycles

	// The fingerprint totals are summed over EVERY head first and only then cut to the busiest few, so a query run by many
	// heads is never shown with the total of the five that happened to be listed.
	hashBlocked := map[string]float64{}
	for _, a := range byHead {
		if a.hash != nil {
			hashBlocked[*a.hash] += a.blocked
		}
	}
	hashes := make([]string, 0, len(hashBlocked))
	for h := range hashBlocked {
		hashes = append(hashes, h)
	}
	sort.Slice(hashes, func(i, j int) bool {
		if hashBlocked[hashes[i]] != hashBlocked[hashes[j]] {
			return hashBlocked[hashes[i]] > hashBlocked[hashes[j]]
		}
		return hashes[i] < hashes[j]
	})
	if len(hashes) > SQLMaxBlockingHeadLines {
		hashes = hashes[:SQLMaxBlockingHeadLines]
	}
	for _, h := range hashes {
		f["blockingByHeadQuery."+h+".blocked"] = hashBlocked[h]
	}
	for _, head := range topBlockingHeads(byHead, SQLMaxBlockingHeadLines) {
		a := byHead[head]
		key := "s" + strconv.FormatUint(uint64(head), 10)
		f["blockingByHead."+key+".blocked"] = a.blocked
		f["blockingByHead."+key+".maxWaitMs"] = float64(a.maxWaitMs)
		f["blockingByHead."+key+".maxDepth"] = float64(a.maxDepth)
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
