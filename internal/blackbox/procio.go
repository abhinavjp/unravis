package blackbox

import (
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/sampler"
)

// BBX-3-03 per-process I/O, pagefile, virtual bytes and elapsed time for the
// owner-selected targets (any runtime), from the one system-wide process read
// (procread.go). No text, no attach/dump, no goroutine/ticker.

func init() { RegisterGroup("procIO", true, newProcIOGroup) }

// procIOPrefix starts a PDH Process counter path; the CLR and IIS groups still
// read that object and share the parser and identity join below.
const procIOPrefix = `\Process(`

// procIOIdentityCounters are read for every process; procIOMetricCounters only
// for the processes that joined a selected target (see procscope.go).
// filetimeUnixEpochDiff is the FILETIME tick count of the unix epoch
// (1970-01-01) relative to the FILETIME epoch (1601-01-01). Shared by every
// per-process group's creation-time join.
const filetimeUnixEpochDiff int64 = 11644473600 * filetimeTicksPerSecond

// pdhCreationSlack bounds the error of the start time derived from Elapsed Time:
// PDH stamps the sample slightly before or after our own clock read, Elapsed Time
// is whole seconds, and the resolver start is truncated to a second. A different
// process that reused the PID started more than this long ago or later, so it is
// rejected; a PID reused inside this window needs sub-3-second process churn on
// the same PID, which Windows (4-byte, slowly recycled PIDs) does not do.
const pdhCreationSlack = 3 * filetimeTicksPerSecond

// unixToFiletime converts a time to FILETIME ticks (100 ns since 1601).
func unixToFiletime(t time.Time) float64 {
	return float64(t.UnixNano()/100 + filetimeUnixEpochDiff)
}

// creationWindow returns the [lo, hi) FILETIME tick range that the resolver's
// unix-second Start represents. The resolver truncates StartTicks to Start, so
// the true creation lies somewhere in this window.
func creationWindow(startUnix int64) (lo, hi int64) {
	lo = startUnix*filetimeTicksPerSecond + filetimeUnixEpochDiff
	return lo, lo + filetimeTicksPerSecond
}

// creationConfirmed reports whether a derived start (FILETIME ticks as float64)
// confirms the target's unix-second Start within pdhCreationSlack. A Start of 0
// (unreadable creation) never confirms. This is the SECONDS-ONLY fallback join;
// targetCreationConfirmed is the join used when the view carries StartTicks.
func creationConfirmed(creationTicks float64, startUnix int64) bool {
	if startUnix <= 0 {
		return false
	}
	lo, hi := creationWindow(startUnix)
	return creationTicks >= float64(lo-pdhCreationSlack) && creationTicks < float64(hi+pdhCreationSlack)
}

// targetHasCreation reports whether the captured target carries any creation
// identity at all: the lossless ticks when present, otherwise unix seconds.
// A target with neither is unreadable and never joins (missing, never 0).
func targetHasCreation(t ResolvedTarget) bool {
	return t.StartTicks != 0 || t.Start > 0
}

// targetCreationConfirmed reports whether a derived start (FILETIME ticks as
// float64) confirms the captured target's creation identity.
//
// When the view carries the lossless StartTicks, the derived start must match
// those ticks within pdhCreationSlack. When StartTicks is absent (a seconds-only
// view), it falls back to the unix-second window (creationConfirmed). Two
// same-PID lifetimes closer than the slack cannot be told apart; Windows does not
// recycle a PID that fast.
func targetCreationConfirmed(creationTicks float64, t ResolvedTarget) bool {
	if t.StartTicks != 0 {
		d := creationTicks - float64(t.StartTicks)
		return d >= -float64(pdhCreationSlack) && d <= float64(pdhCreationSlack)
	}
	return creationConfirmed(creationTicks, t.Start)
}

type procIOGroup struct {
	reader procTargetReader
}

func newProcIOGroup(d GroupDeps) (Group, error) {
	reader, err := newProcTargetReader(d)
	if err != nil {
		return nil, err
	}
	return &procIOGroup{reader: reader}, nil
}

func (g *procIOGroup) Name() string   { return "procIO" }
func (g *procIOGroup) Optional() bool { return true }

// parseProcIOPath splits an expanded Process path into instance and counter.
func parseProcIOPath(path string) (inst, counter string, ok bool) {
	if !strings.HasPrefix(path, procIOPrefix) {
		return "", "", false
	}
	rest := path[len(procIOPrefix):]
	// Split on ")\", not the first ')': an image name may contain ')'
	// (e.g. "Svc (x86)"), same separator pattern as parseCLRPath.
	end := strings.Index(rest, `)\`)
	if end < 0 {
		return "", "", false
	}
	return rest[:end], rest[end+2:], true
}

func (g *procIOGroup) Collect(now time.Time, _ float64) (any, error) {
	targets := g.reader.selected()
	if len(targets) == 0 || !anyCreation(targets) {
		return nil, nil // nothing selected: nothing sampled, never machine-wide (BL-122)
	}
	found, err := g.reader.read(now, targets)
	if err != nil {
		return nil, err
	}
	var rows []ProcIOTarget
	for _, f := range found {
		row := ProcIOTarget{Target: f.key}
		elapsed := f.at.Sub(f.p.Start).Seconds()
		if elapsed >= 0 {
			row.ElapsedSec = &elapsed
		}
		if f.p.Have&sampler.HaveIO != 0 {
			pf, vb := f.p.PageFileBytes, f.p.VirtualBytes
			row.PageFileBytes, row.VirtualBytes = &pf, &vb
			if f.hasPrev && f.prev.Have&sampler.HaveIO != 0 && f.p.ReadBytes >= f.prev.ReadBytes && f.p.WriteBytes >= f.prev.WriteBytes {
				rd := float64(f.p.ReadBytes-f.prev.ReadBytes) / f.secs
				wr := float64(f.p.WriteBytes-f.prev.WriteBytes) / f.secs
				row.IOReadBytesPerSec, row.IOWriteBytesPerSec = &rd, &wr
			}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, nil // nothing confirmed: group omitted, never zero-filled
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Target < rows[j].Target })
	return &ProcIOGroup{Targets: rows}, nil
}

// procIOIdentity reads the instance -> PID and instance -> creation FILETIME
// maps from the raw sample; the start is at minus Elapsed Time. _Total/Idle and
// non-positive PIDs never map.
func procIOIdentity(readings []CounterReading, at time.Time) (instPID map[string]uint32, instCreation map[string]float64) {
	nowTicks := unixToFiletime(at)
	instPID = make(map[string]uint32)
	instCreation = make(map[string]float64)
	for _, r := range readings {
		if !r.OK || !CounterStatusOK(r.Status) {
			continue
		}
		inst, counter, ok := parseProcIOPath(r.Path)
		if !ok || inst == "_Total" || inst == "Idle" {
			continue
		}
		switch counter {
		case "ID Process":
			if r.Value > 0 {
				instPID[inst] = uint32(r.Value)
			}
		case "Elapsed Time":
			if r.Value >= 0 {
				instCreation[inst] = nowTicks - r.Value*float64(filetimeTicksPerSecond)
			}
		}
	}
	return instPID, instCreation
}
