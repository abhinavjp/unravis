// chain.go: the blocking chain (BL-1172), computed from a bb:blocking sample at
// READ time, never at record time. The recorder only ever writes the flat
// per-row numbers bb:blocking collects (bk_spid, bk_blocker, ...); nothing
// about a chain's depth, its head or a cycle is ever stored. ChainDepth is a
// pure function a reader calls on the decoded rows of one sample.
package bbsql

// ChainRow is one row of a bb:blocking sample with its position in the
// blocking chain added.
type ChainRow struct {
	Blocking
	// Depth is how many hops separate this blocked session from the head of its
	// chain: 1 when its blocker is not itself blocked in this sample (so the
	// blocker is a head), 2 when its blocker is blocked by a head, and so on.
	// 0 inside a cycle, where no such count exists.
	Depth uint32 `json:"depth"`
	// Head is the session at the top of this chain: the blocker this sample
	// shows as not itself blocked. 0 inside a cycle.
	Head uint32 `json:"head"`
	// Cycle is true when walking up the blockers of this row loops back on
	// itself instead of reaching a head: a deadlock-like loop the engine has
	// not yet resolved, or a row whose blocker is its own session. Depth and
	// Head are both 0 then, instead of an arbitrary or endless walk.
	Cycle bool `json:"cycle"`
}

// chainResult is one resolved session's place in the chain, cached in ChainDepth's memo.
type chainResult struct {
	depth uint32
	head  uint32
	cycle bool
}

// ChainDepth adds depth, head and cycle to every row of a bb:blocking sample.
// It is pure (the same rows always give the same chain) and bounded by
// len(rows): every session id is resolved at most once (memoized), the
// recursion it uses cannot go deeper than the number of rows, and a cycle or a
// self-blocking row is detected and flagged rather than walked forever.
//
// A row whose blocker does not itself appear as a blocked row in this sample
// is depth 1, headed by that blocker — whether the blocker really has nothing
// blocking it, or its own row was simply cut by the sample's row cap: either
// way nothing more can be said from this sample alone, so it is treated as a
// head rather than guessed at.
func ChainDepth(rows []Blocking) []ChainRow {
	// One session can appear in several rows (its parallel tasks, or several requests of one connection) with different
	// blockers. The edge that stands for the session is its longest wait, ties to the lower blocker, so the same rows give
	// the same chain whatever their order.
	bySPID := make(map[uint32]int, len(rows))
	for i, r := range rows {
		j, dup := bySPID[r.SPID]
		if !dup || r.WaitMs > rows[j].WaitMs || (r.WaitMs == rows[j].WaitMs && r.Blocker < rows[j].Blocker) {
			bySPID[r.SPID] = i
		}
	}
	memo := make(map[uint32]chainResult, len(rows))
	gray := make(map[uint32]bool, len(rows)) // sessions on the current walk, for cycle detection

	var resolve func(spid uint32) chainResult
	resolve = func(spid uint32) chainResult {
		if r, ok := memo[spid]; ok {
			return r
		}
		gray[spid] = true
		blocker := rows[bySPID[spid]].Blocker
		var r chainResult
		switch {
		case blocker == spid, gray[blocker]:
			r = chainResult{cycle: true}
		default:
			if _, blocked := bySPID[blocker]; !blocked {
				r = chainResult{depth: 1, head: blocker}
			} else {
				up := resolve(blocker)
				if up.cycle {
					r = chainResult{cycle: true}
				} else {
					r = chainResult{depth: up.depth + 1, head: up.head}
				}
			}
		}
		delete(gray, spid)
		memo[spid] = r
		return r
	}

	out := make([]ChainRow, len(rows))
	for i, row := range rows {
		res := resolve(row.SPID)
		out[i] = ChainRow{Blocking: row, Depth: res.depth, Head: res.head, Cycle: res.cycle}
	}
	return out
}
