package blackbox

import (
	"errors"
	"slices"
	"time"

	"api-audit-explorer/internal/sampler"
)

// Extras are the counters the in-app sampler does not read: disk queue and
// network totals. Each may fail on its own; a failure leaves that measurement
// out of the sample and names it in Missing.
type Extras interface {
	DiskQueue() (float64, error)
	// DiskLatencyMs: average seconds per transfer of all disks, in ms, from the same collect as DiskQueue; call it right after DiskQueue.
	DiskLatencyMs() (float64, error)
	Network() (in, out uint64, err error)
	Close() error
}

// NoExtras reads nothing; every extra counter is reported missing.
type NoExtras struct{}

func (NoExtras) DiskQueue() (float64, error)      { return 0, errors.New("not available") }
func (NoExtras) DiskLatencyMs() (float64, error)  { return 0, errors.New("not available") }
func (NoExtras) Network() (uint64, uint64, error) { return 0, 0, errors.New("not available") }
func (NoExtras) Close() error                     { return nil }

// HostCollector reads the host through the sampler's Source (CPU times, memory,
// processes) plus Extras. It reuses internal/sampler as it is.
type HostCollector struct {
	src       sampler.Source
	extras    Extras
	processes bool
	selected  func() []ResolvedTarget

	cores    int
	prevHost sampler.HostTimes
	havePrev bool
	prevAt   time.Time
	// prevProcAt is the time of the last SUCCESSFUL process snapshot. It is
	// tracked separately from prevAt (the host read) so a failed process
	// enumeration never advances the process-rate denominator: the CPU
	// numerator and its wall-time baseline always span the same interval
	// (W6-05). It is zero until the first successful process read.
	prevProcAt time.Time
	prevProc   map[procID]float64
	procs      []sampler.ProcSample
	// infoScratch is the buffer SnapshotProcesses reads into.
	infoScratch []sampler.ProcSample
	// Reused every tick by topProcesses.
	cpuTop, memTop, picked []scored
	// capCPU and capMem are how many rows the top lists keep. They are TopCPU and TopMem for every real recorder; only a
	// measurement test (proccap_measure_test.go) sets other values, through the same fields. Zero means the defaults.
	capCPU, capMem int
	// allProcs is the "all" process scope (record.processScope): every process is listed, up to MaxAllProcRows.
	allProcs bool
	// allBuf is the buffer of the "all" ranking, reused every tick. procsMore is how many processes the last ranking dropped.
	allBuf    []scored
	procsMore int
	// seenPrev holds every process of the last successful process read, PID to creation time in Unix seconds (0: not
	// readable), seenNow the one being read; they swap each read. A PID appears once per read. haveSeen is false until the
	// first successful read (that sample is the baseline). startedBuf is the reused list of started rows (procchurn.go).
	seenPrev, seenNow map[uint32]int64
	haveSeen          bool
	startedBuf        []int
}

// SetProcessScope sets what the process list holds from a level value. "all" lists every process (up to MaxAllProcRows), "top5"/"top10"/"top20"/"top50"/"top100" list the N busiest by processor and (N+1)/2 largest by memory, and empty/"top" means top10 (10 and 5). An unknown value keeps the default (10 and 5). It is read once when the recorder starts.
func (h *HostCollector) SetProcessScope(scope string) {
	lvl, err := ParseProcessScope(scope)
	if err != nil || lvl.Value == "all" {
		h.allProcs = lvl.Value == "all"
		h.capCPU, h.capMem = 0, 0 // default
		return
	}
	h.allProcs = false
	h.capCPU, h.capMem = lvl.CPU, lvl.Mem
}

// caps are the top-list sizes in force: the constants unless a measurement test set its own.
func (h *HostCollector) caps() (cpu, mem int) {
	cpu, mem = h.capCPU, h.capMem
	if cpu <= 0 {
		cpu = TopCPU
	}
	if mem <= 0 {
		mem = TopMem
	}
	return cpu, mem
}

type procID struct {
	pid   uint32
	start int64
}

// NewHostCollector wraps src and extras. processes says whether the process
// list is recorded. The collector owns src and extras and closes them.
func NewHostCollector(src sampler.Source, extras Extras, processes bool) *HostCollector {
	if extras == nil {
		extras = NoExtras{}
	}
	cores := src.Cores()
	if cores < 1 {
		cores = 1
	}
	return &HostCollector{src: src, extras: extras, processes: processes, cores: cores, prevProc: map[procID]float64{}}
}

// SnapshotProcesses lists the processes as the resolver wants them (PID, parent,
// name, creation identity), read through the same Source the host collector uses.
// On Windows the Source serves a read taken a few milliseconds earlier to this
// second caller, so a tick lists the machine once, not twice (perf finding
// 2026-11-18). It never touches h.procs: the collector's own list is separate.
func (h *HostCollector) SnapshotProcesses() ([]ProcInfo, error) {
	var err error
	h.infoScratch, err = h.src.Processes(h.infoScratch[:0])
	if err != nil {
		return nil, err
	}
	out := make([]ProcInfo, 0, len(h.infoScratch))
	for i := range h.infoScratch {
		p := &h.infoScratch[i]
		pi := ProcInfo{PID: p.PID, ParentPID: p.Parent, Name: p.Image}
		if p.Have&sampler.HaveTimes != 0 && !p.Start.IsZero() {
			pi.Start = p.Start.Unix()
			pi.StartTicks = p.Start.UnixNano()/100 + filetimeUnixEpochDiff
		}
		out = append(out, pi)
	}
	return out, nil
}

// SetSelectedTargets wires the resolver's selected targets: each one is always
// listed in the process rows, even when idle. A nil func lists no extra targets.
func (h *HostCollector) SetSelectedTargets(f func() []ResolvedTarget) { h.selected = f }

// Prime reads the host once so the first Collect has a baseline to take changes
// from. It records nothing.
func (h *HostCollector) Prime(now time.Time) error {
	hs, err := h.src.Host()
	if err != nil {
		return err
	}
	h.prevHost, h.havePrev, h.prevAt = hs.Times, true, now
	if h.processes {
		h.procs, err = h.src.Processes(h.procs[:0])
		if err != nil {
			return err
		}
		h.remember()
		h.procChurn(&Sample{}) // the Prime read is the baseline the first Collect compares with
		h.prevProcAt = now
	}
	return nil
}

func (h *HostCollector) remember() {
	clear(h.prevProc)
	for i := range h.procs {
		p := &h.procs[i]
		if p.Have&sampler.HaveTimes != 0 {
			h.prevProc[idOf(p)] = p.CPUSeconds
		}
	}
}

func idOf(p *sampler.ProcSample) procID {
	id := procID{pid: p.PID}
	if p.Have&sampler.HaveTimes != 0 && !p.Start.IsZero() {
		id.start = p.Start.Unix()
	}
	return id
}

// Collect reads everything once. It fails only when the host itself cannot be
// read; a counter that fails is left out and named in Missing.
func (h *HostCollector) Collect(now time.Time) (Sample, error) {
	var s Sample
	hs, err := h.src.Host()
	if err != nil {
		return s, err
	}
	if h.havePrev {
		dTotal := (hs.Times.Kernel - h.prevHost.Kernel) + (hs.Times.User - h.prevHost.User)
		dIdle := hs.Times.Idle - h.prevHost.Idle
		if hs.Times.Kernel >= h.prevHost.Kernel && hs.Times.User >= h.prevHost.User && hs.Times.Idle >= h.prevHost.Idle && dTotal > 0 && dIdle <= dTotal {
			pct := float64(dTotal-dIdle) / float64(dTotal) * 100
			s.CPU = &pct
		} else {
			s.Missing = append(s.Missing, "cpu")
		}
	}
	avail, commit := hs.AvailableBytes, hs.CommittedBytes
	s.MemAvail, s.MemCommit = &avail, &commit
	hostTotals(&s, hs)

	if q, err := h.extras.DiskQueue(); err == nil {
		s.DiskQueue = &q
	} else {
		s.Missing = append(s.Missing, "diskQueue")
	}
	if ms, err := h.extras.DiskLatencyMs(); err == nil {
		s.DiskMs = &ms
	} else {
		s.Missing = append(s.Missing, "diskMs")
	}
	if in, out, err := h.extras.Network(); err == nil {
		s.NetIn, s.NetOut = &in, &out
	} else {
		s.Missing = append(s.Missing, "network")
	}

	if h.processes {
		var perr error
		h.procs, perr = h.src.Processes(h.procs[:0])
		if perr != nil {
			s.Missing = append(s.Missing, "processes")
			// Leave prevProc and prevProcAt untouched: the CPU baselines keep
			// their own snapshot time, so the next successful read divides a
			// numerator and denominator that span the same interval (W6-05).
			// Host success below must not advance the process-rate clock.
		} else {
			var wall float64
			if !h.prevProcAt.IsZero() {
				wall = now.Sub(h.prevProcAt).Seconds()
			}
			s.Procs = h.topProcesses(wall)
			s.ProcsMore = h.procsMore
			h.procChurn(&s)
			h.remember()
			h.prevProcAt = now
		}
	}
	h.prevHost, h.havePrev, h.prevAt = hs.Times, true, now
	return s, nil
}

// scored is one process with the numbers it is ranked by.
type scored struct {
	i     int
	delta float64
	have  bool
	ws    uint64
}

// cpuBefore ranks by CPU change, then the lower PID first.
func (h *HostCollector) cpuBefore(a, b scored) bool {
	if a.delta != b.delta {
		return a.delta > b.delta
	}
	return h.procs[a.i].PID < h.procs[b.i].PID
}

// memBefore ranks by working set; an unreadable one ranks last.
func (h *HostCollector) memBefore(a, b scored) bool {
	if a.ws != b.ws {
		return a.ws > b.ws
	}
	return h.procs[a.i].PID < h.procs[b.i].PID
}

// insertTop keeps the best k items of a stream in order. dst never grows past k.
func insertTop(dst []scored, k int, x scored, before func(a, b scored) bool) []scored {
	n := len(dst)
	if n == k {
		if !before(x, dst[n-1]) {
			return dst
		}
		n--
	} else {
		dst = append(dst, x)
	}
	j := n
	for j > 0 && before(x, dst[j-1]) {
		dst[j] = dst[j-1]
		j--
	}
	dst[j] = x
	return dst
}

// topProcesses lists the busiest processes: the top TopCPU by CPU change over
// the last interval plus the top TopMem by working set, merged without
// duplicates, plus every selected target even when idle. Idle (PID 0) is never
// listed. All processes are read and ranked; only the listing is smaller. On
// the first sample there is no change to take, so the cumulative CPU time
// orders them and no percent is given.
func (h *HostCollector) topProcesses(wall float64) []ProcRow {
	if h.allProcs {
		return h.allProcesses(wall)
	}
	capCPU, capMem := h.caps()
	// Only TopCPU and TopMem rows are kept, so the whole list is never sorted: a
	// bounded insertion keeps the best k seen so far. Both orders are total (the
	// PID breaks every tie), so the result equals a full sort. The buffers live on
	// the collector and are reused every tick.
	cpu := h.cpuTop[:0]
	mem := h.memTop[:0]
	havePrevProc := h.havePrev && len(h.prevProc) > 0
	for i := range h.procs {
		p := &h.procs[i]
		if p.PID == 0 {
			continue
		}
		sc := scored{i: i}
		if p.Have&sampler.HaveTimes != 0 {
			if prev, ok := h.prevProc[idOf(p)]; ok && p.CPUSeconds >= prev {
				sc.delta, sc.have = p.CPUSeconds-prev, true
			} else if !havePrevProc {
				sc.delta = p.CPUSeconds
			}
		}
		sc.ws = h.workingSet(i)
		cpu = insertTop(cpu, capCPU, sc, h.cpuBefore)
		mem = insertTop(mem, capMem, sc, h.memBefore)
	}
	h.cpuTop, h.memTop = cpu, mem
	picked := h.picked[:0]
	add := func(sc scored) {
		id := idOf(&h.procs[sc.i])
		for _, q := range picked {
			if idOf(&h.procs[q.i]) == id {
				return
			}
		}
		picked = append(picked, sc)
	}
	for _, sc := range cpu {
		add(sc)
	}
	for _, sc := range mem {
		add(sc)
	}
	// Selected targets are always listed, even when idle: a measured zero is
	// a real reading of a running process, not a missing one.
	if h.selected != nil {
		for _, t := range h.selected() {
			if t.PID == 0 {
				continue
			}
			want := procID{pid: t.PID, start: t.Start}
			found := false
			for _, q := range picked {
				if idOf(&h.procs[q.i]) == want {
					found = true
					break
				}
			}
			if found {
				continue
			}
			for i := range h.procs {
				p := &h.procs[i]
				if p.PID == 0 || idOf(p) != want {
					continue
				}
				sc := scored{i: i}
				if p.Have&sampler.HaveTimes != 0 {
					if prev, ok := h.prevProc[want]; ok && p.CPUSeconds >= prev {
						sc.delta, sc.have = p.CPUSeconds-prev, true
					} else if !havePrevProc {
						sc.delta = p.CPUSeconds
					}
				}
				add(sc)
				break
			}
		}
	}
	h.picked = picked
	return h.rowsOf(picked, wall)
}

// rowsOf turns ranked processes into sample rows (the same row for the top lists and for the "all" scope).
func (h *HostCollector) rowsOf(picked []scored, wall float64) []ProcRow {
	rows := make([]ProcRow, 0, len(picked))
	for _, sc := range picked {
		p := &h.procs[sc.i]
		r := ProcRow{PID: p.PID, Name: p.Image, Threads: p.Threads}
		if p.Have&sampler.HaveTimes != 0 {
			cs := p.CPUSeconds
			r.CPUSec = &cs
			if !p.Start.IsZero() {
				r.Start = p.Start.Unix()
			}
			if sc.have && wall > 0 {
				pct := sc.delta / wall / float64(h.cores) * 100
				r.CPUPct = &pct
			}
		}
		if p.Have&sampler.HaveMemory != 0 {
			ws, pb := p.WorkingSet, p.PrivateBytes
			r.WS, r.Private = &ws, &pb
		}
		if p.Have&sampler.HaveHandles != 0 {
			hc := p.Handles
			r.Handles = &hc
		}
		rows = append(rows, r)
	}
	return rows
}

// allProcesses is the "all" scope: every process (never PID 0), ranked by CPU change like the top list, up to MaxAllProcRows.
// Over that, the lowest ones are dropped and counted in h.procsMore, except that the TopMem largest working sets and the
// selected targets are always kept (at most a few dozen rows more), so this scope holds everything the "top" scope would.
func (h *HostCollector) allProcesses(wall float64) []ProcRow {
	havePrevProc := h.havePrev && len(h.prevProc) > 0
	all := h.allBuf[:0]
	for i := range h.procs {
		p := &h.procs[i]
		if p.PID == 0 {
			continue
		}
		sc := scored{i: i}
		if p.Have&sampler.HaveTimes != 0 {
			if prev, ok := h.prevProc[idOf(p)]; ok && p.CPUSeconds >= prev {
				sc.delta, sc.have = p.CPUSeconds-prev, true
			} else if !havePrevProc {
				sc.delta = p.CPUSeconds
			}
		}
		sc.ws = h.workingSet(i)
		all = append(all, sc)
	}
	slices.SortFunc(all, func(a, b scored) int {
		switch {
		case h.cpuBefore(a, b):
			return -1
		case h.cpuBefore(b, a):
			return 1
		}
		return 0
	})
	h.allBuf = all
	h.procsMore = 0
	if len(all) <= MaxAllProcRows {
		return h.rowsOf(all, wall)
	}
	kept := all[:MaxAllProcRows:MaxAllProcRows]
	inKept := func(sc scored) bool {
		id := idOf(&h.procs[sc.i])
		for _, q := range kept {
			if idOf(&h.procs[q.i]) == id {
				return true
			}
		}
		return false
	}
	// Candidates to keep beyond the cap: the biggest working sets of the whole list and the selected targets.
	mem := h.memTop[:0]
	for _, sc := range all {
		mem = insertTop(mem, TopMem, sc, h.memBefore)
	}
	h.memTop = mem
	var extra []scored
	for _, sc := range mem {
		if !inKept(sc) {
			extra = append(extra, sc)
		}
	}
	if h.selected != nil {
		for _, t := range h.selected() {
			if t.PID == 0 {
				continue
			}
			want := procID{pid: t.PID, start: t.Start}
			for _, sc := range all[MaxAllProcRows:] {
				if idOf(&h.procs[sc.i]) != want {
					continue
				}
				dup := false
				for _, e := range extra {
					if e.i == sc.i {
						dup = true
						break
					}
				}
				if !dup {
					extra = append(extra, sc)
				}
				break
			}
		}
	}
	kept = append(kept, extra...)
	h.procsMore = len(all) - len(kept)
	return h.rowsOf(kept, wall)
}

// workingSet is the working set used to rank the memory top; an unreadable
// working set ranks as 0 (ranking only, the row keeps nil).
func (h *HostCollector) workingSet(i int) uint64 {
	p := &h.procs[i]
	if p.Have&sampler.HaveMemory != 0 {
		return p.WorkingSet
	}
	return 0
}

// Close closes the Source and the extras.
func (h *HostCollector) Close() error {
	err1 := h.src.Close()
	err2 := h.extras.Close()
	if err1 != nil {
		return err1
	}
	return err2
}

// hostTotals copies the commit limit and the machine's handle, process and thread totals from the host read (the same
// GetPerformanceInfo call as MemCommit). A value the source did not read (0) stays absent, never 0 (PK-COUNTERS C15/C17).
func hostTotals(s *Sample, hs sampler.HostSample) {
	if hs.CommitLimitBytes > 0 {
		limit := hs.CommitLimitBytes
		s.MemCommitLimit = &limit
		if hs.CommittedBytes > 0 {
			pct := float64(hs.CommittedBytes) / float64(limit) * 100
			s.MemCommitPct = &pct
		}
	}
	for _, f := range []struct {
		v   uint32
		dst **uint64
	}{{hs.Handles, &s.SysHandles}, {hs.Processes, &s.SysProcesses}, {hs.Threads, &s.SysThreads}} {
		if f.v > 0 {
			v := uint64(f.v)
			*f.dst = &v
		}
	}
}
