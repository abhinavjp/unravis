package blackbox

import (
	"slices"
	"strings"
)

// Process starts and exits per interval (research C20). The recorder already lists every process each sample to rank the
// top lists; the same list is compared with the one of the previous successful read, keyed on (PID, creation time), so a
// PID that Windows hands to a new process counts as one exit and one start. Nothing more is read from the system.
//
// What it cannot see: a process that starts and ends between two reads (a short scheduled script, a child that lives
// under one interval) is in neither list and is never counted. A start or an exit needs a stable creation time (review
// R-21): when either read of a PID has no readable creation time, the PID is taken as the same process, so a creation
// time that flips between readable and unreadable never fakes an exit and a start; the price is that a reuse of that PID
// is not told apart. Only the image base name is kept (as in Procs), never a path, a command line or a user.
//
// The baseline: production never calls Prime, so the first successful Collect is the baseline (ProcBaseline, no counts);
// a test that calls Prime makes the Prime read the baseline instead. Either way no count is taken without a previous read.
//
// Names follow the owner's process scope (record.processScope, review R-12): the image names of started processes are
// written only when the scope is "all", the one level that already records the name of every process. With a top-N
// scope the owner chose to keep only the names of the busiest processes, so a started process (often a short-lived
// admin tool, installer or script) is counted in ProcStarts but not named. With record.processes off the process list
// is not read at all, so there are no counts either (a count would need a read the owner switched off).

// MaxProcStartNames is how many distinct image names of started processes one sample lists. Further distinct names are
// counted in Sample.ProcStartNamesMore; ProcStarts always counts every start.
const MaxProcStartNames = 10

// procChurn fills the start and exit fields of s from h.procs against the previous successful read, then makes h.procs
// the new baseline. It runs only after a successful process read. The very first read after the recorder starts has
// nothing to compare with: it is marked ProcBaseline and gives no counts (a count there would call every running
// process "started").
func (h *HostCollector) procChurn(s *Sample) {
	if h.seenNow == nil {
		h.seenNow = map[uint32]int64{}
	}
	clear(h.seenNow)
	baseline := !h.haveSeen
	starts, kept := 0, 0
	started := h.startedBuf[:0]
	for i := range h.procs {
		p := &h.procs[i]
		if p.PID == 0 {
			continue // Idle is not a process that starts or ends
		}
		start := idOf(p).start // 0 when the creation time could not be read
		h.seenNow[p.PID] = start
		if baseline {
			continue
		}
		// The same process: the PID was there before with the same creation time, or one of the two reads has no
		// creation time (unstable, so not counted as churn). Both known and different: the PID was reused.
		if prev, ok := h.seenPrev[p.PID]; ok && (prev == start || prev == 0 || start == 0) {
			kept++
			continue
		}
		starts++
		started = append(started, i)
	}
	h.startedBuf = started
	if baseline {
		s.ProcBaseline = true
	} else {
		exits := len(h.seenPrev) - kept
		s.ProcStarts, s.ProcExits = &starts, &exits
		if h.allProcs { // names only where the scope already records every process name (R-12)
			s.ProcStartNames, s.ProcStartNamesMore = h.startNames(started)
		}
	}
	h.seenPrev, h.seenNow = h.seenNow, h.seenPrev
	h.haveSeen = true
}

// startNames lists the distinct image names of the started processes, earliest creation first (then by name), up to
// MaxProcStartNames, and how many distinct names were left out. A process with no readable name is counted, not named.
func (h *HostCollector) startNames(started []int) ([]string, int) {
	if len(started) == 0 {
		return nil, 0
	}
	procs := h.procs
	slices.SortFunc(started, func(a, b int) int {
		pa, pb := &procs[a], &procs[b]
		if c := pa.Start.Compare(pb.Start); c != 0 {
			return c
		}
		if c := strings.Compare(pa.Image, pb.Image); c != 0 {
			return c
		}
		return int(pa.PID) - int(pb.PID)
	})
	var names []string
	var left map[string]struct{} // distinct names left out; made only when the list is full
	for _, i := range started {
		n := procs[i].Image
		if n == "" || slices.Contains(names, n) {
			continue
		}
		if len(names) < MaxProcStartNames {
			names = append(names, n)
			continue
		}
		if left == nil {
			left = map[string]struct{}{}
		}
		left[n] = struct{}{}
	}
	more := len(left)
	return names, more
}
