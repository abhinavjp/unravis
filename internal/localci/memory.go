package localci

import "fmt"

// A PC that is nearly out of memory must not be given more heavy work: what already runs is left alone, and new runs
// wait. The limits are the ones tools/ci/heavy-slot.mjs uses, with a margin before work starts again.
const (
	memoryMinFree      = 8 << 30
	memoryResumeFree   = 10 << 30
	memoryMaxCommit    = 88
	memoryResumeCommit = 85
)

// judgeMemory says whether to hold new runs and why ("" when it need not). held is the answer of the last look.
func judgeMemory(free uint64, commitPct int, held bool) (hold bool, note string) {
	minFree, maxCommit := uint64(memoryMinFree), memoryMaxCommit
	if held {
		minFree, maxCommit = memoryResumeFree, memoryResumeCommit
	}
	if free >= minFree && commitPct <= maxCommit {
		return false, ""
	}
	return true, fmt.Sprintf("memory is short (%.1f GB free, %d%% committed); claiming nothing until there is room", float64(free)/(1<<30), commitPct)
}

// memoryHold applies judgeMemory and logs each change between holding and not.
func (a *Agent) memoryHold() bool {
	if a.Memory == nil {
		return false
	}
	free, commit, ok := a.Memory()
	if !ok {
		return false
	}
	was := a.memoryHeld.Load()
	hold, note := judgeMemory(free, commit, was)
	a.memoryHeld.Store(hold)
	switch {
	case hold && !was:
		a.logf("%s", note)
	case !hold && was:
		a.logf("memory has room again")
	}
	return hold
}
