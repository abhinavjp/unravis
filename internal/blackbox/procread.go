package blackbox

import (
	"sync"
	"time"

	"api-audit-explorer/internal/sampler"
)

// The per-process groups (proc10, procIO) read the selected targets from one
// NtQuerySystemInformation read. They used to read the PDH `\Process(*)`
// wildcards: every process on the machine, expanded again whenever any process
// started or exited, to report a handful of targets. On a busy host that cost
// about 170 ms of processor time per group per round, and the rate figures never
// appeared because each expansion restarted their baselines.

// osProcSource is shared by the two groups, so a round reads the machine once
// when they run close together (sampler.Source reuses a read for 250 ms).
var osProcSource = sync.OnceValues(sampler.OSSource)

// procTargetReader is one group's side: the selected targets and, per target
// process, the previous reading the rates are taken from. A group is collected
// by one goroutine at a time.
type procTargetReader struct {
	targets   func() []ResolvedTarget
	processes func([]sampler.ProcSample) ([]sampler.ProcSample, error)
	buf       []sampler.ProcSample
	prev      map[procID]procReading
	// clock stamps each read. A group starts a while after the round's time on a
	// busy host, so rates use the time of the read itself. nil: the round's time.
	clock func() time.Time
}

type procReading struct {
	sampler.ProcSample
	at time.Time
}

// procFound is one target joined to its process.
type procFound struct {
	key     string
	p       sampler.ProcSample
	prev    sampler.ProcSample
	hasPrev bool
	at      time.Time // when the process was read
	secs    float64   // since prev; above 0 when hasPrev
}

func newProcTargetReader(d GroupDeps) (procTargetReader, error) {
	if d.Targets == nil && d.Processes == nil {
		return procTargetReader{}, errNoTargets
	}
	read, clock := d.Processes, (func() time.Time)(nil)
	if read == nil {
		clock = time.Now
		src, err := osProcSource()
		if err != nil {
			return procTargetReader{}, err // not Windows: the group is skipped
		}
		read = src.Processes
	}
	return procTargetReader{targets: d.Targets, processes: read, clock: clock}, nil
}

func (r *procTargetReader) selected() []ResolvedTarget {
	if r.targets == nil {
		return nil
	}
	return r.targets()
}

func anyCreation(targets []ResolvedTarget) bool {
	for _, t := range targets {
		if targetHasCreation(t) {
			return true
		}
	}
	return false
}

// read joins each target to the process with its PID and creation time. A
// process whose creation is unreadable or belongs to another generation is left
// out, never guessed by PID alone (W5-01, W5-04).
func (r *procTargetReader) read(now time.Time, targets []ResolvedTarget) ([]procFound, error) {
	var err error
	r.buf, err = r.processes(r.buf[:0])
	if err != nil {
		return nil, err
	}
	if r.clock != nil {
		now = r.clock()
	}
	next := make(map[procID]procReading, len(targets))
	found := make([]procFound, 0, len(targets))
	for _, t := range targets {
		if !targetHasCreation(t) {
			continue
		}
		for i := range r.buf {
			p := &r.buf[i]
			if p.PID != t.PID || p.Have&sampler.HaveTimes == 0 || p.Start.IsZero() ||
				!targetCreationConfirmed(unixToFiletime(p.Start), t) {
				continue
			}
			f := procFound{key: t.Key, p: *p, at: now}
			id := idOf(p)
			if last, ok := r.prev[id]; ok {
				if secs := now.Sub(last.at).Seconds(); secs > 0 {
					f.prev, f.secs, f.hasPrev = last.ProcSample, secs, true
				}
			}
			next[id] = procReading{ProcSample: *p, at: now}
			found = append(found, f)
			break
		}
	}
	r.prev = next // only the targets of this round are remembered
	return found, nil
}
