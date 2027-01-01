package blackbox

import (
	"errors"
	"os"
	"runtime"
	"runtime/metrics"
	"sync/atomic"
	"time"
)

// diagErrCode is the fixed word for why a round gave no sample. Never err.Error().
func diagErrCode(err error) string {
	switch {
	case errors.Is(err, errHostBusy):
		return codeHostBusy
	case errors.Is(err, errGroupPanic):
		return "panic"
	case errors.Is(err, os.ErrPermission):
		return "permission-denied"
	case isDiskFull(err):
		return "disk-full"
	default:
		return codeCollectFailed
	}
}

// diagRound takes one finished round into the log: a line of its own when it
// was notable, the totals for the next heartbeat always. Cheap by design: one
// small struct add per round, a line only when something was off.
func (r *Recorder) diagRound(now time.Time, rd roundDiag, start time.Time, paused bool) {
	d := r.o.Diag
	if d == nil {
		return
	}
	rd.Total = time.Since(start)
	interval := time.Duration(r.o.Config.IntervalSeconds) * time.Second
	if r.agg.since.IsZero() {
		r.agg.since = now
		r.lastBeat = now
	}
	if !paused {
		r.agg.add(rd)
	} else {
		r.agg.missed += rd.Missed
		if rd.HK > r.agg.maxHK {
			r.agg.maxHK = rd.HK
		}
	}
	r.win.add(rd)
	if r.firstSeen.IsZero() {
		r.firstSeen = now
	}
	r.diagBudget(now)

	notable := rd.Err != "" || rd.Missed > 0 || rd.Lag >= diagNotableMin || rd.HK >= diagNotableMin ||
		rd.Total >= diagNotableMin && rd.Total >= interval/2
	for _, g := range rd.Groups {
		// A group that ran out of time or was still busy is news. One that always
		// answers "error" or "empty" (no IIS or SQL on this PC) is not.
		if g.Outcome == "timeout" || g.Outcome == "busy" {
			notable = true
		}
	}
	if notable {
		// At most diagLinesPerMin lines a minute; the rest are only counted.
		if m := now.Truncate(time.Minute); !m.Equal(r.noteMinute) {
			r.noteMinute, r.noteCount = m, 0
		}
		if r.noteCount < diagLinesPerMin {
			r.noteCount++
			d.Line("round", "seq", rd.Seq, "total", rd.Total, "lag", rd.Lag, "missed", rd.Missed,
				"hk", rd.HK, "feed", rd.Feed, "collect", rd.Collect, "host", rd.Host, "resolve", rd.Resolve, "groupsAll", rd.GroupsAll, "append", rd.Append,
				"groups", rd.groupsText(), "err", rd.Err, "paused", paused)
		} else {
			r.agg.suppressed++
		}
	}
	if now.Sub(r.lastBeat) >= diagBeatEvery || now.Before(r.lastBeat) {
		r.diagBeat(now)
	}
}

// diagBeat writes the totals since the last heartbeat and starts the next.
func (r *Recorder) diagBeat(now time.Time) {
	d := r.o.Diag
	a := &r.agg
	avg := time.Duration(0)
	if a.rounds > 0 {
		avg = a.sumTotal / time.Duration(a.rounds)
	}
	base := r.o.Config.IntervalSeconds
	eff := base
	if r.o.Budget != nil {
		eff = r.o.Budget.OptionalInterval()
	}
	r.mu.Lock()
	free, known := r.freePct, r.freeKnown
	r.mu.Unlock()
	freeText := "-"
	if known {
		freeText = diagValue(round1(free))
	}
	// Totals of this run, so a recorder that lived only a short while still says what it cost (BL-1676).
	writes, bytes := r.o.Store.ManifestWritten()
	d.Line("beat", "rounds", a.rounds, "avg", avg, "max", a.maxTotal, "lagmax", a.maxLag,
		"missed", a.missed, "errs", a.errs, "hkmax", a.maxHK, "appendmax", a.maxAppend,
		"suppressed", a.suppressed, "slow", a.slowText(), "interval", base, "effective", base, "optionalInterval", eff,
		"cpu", round1(r.lastSelf.CPUPct), "heapMB", toMB(r.lastSelf.HeapInUse), "privateMB", toMB(r.lastSelf.Private),
		"handles", r.lastSelf.Handles, "free", freeText, "cores", runtime.NumCPU(),
		"cpuSec", round1(r.cpuSeconds), "manifestWrites", writes, "manifestKB", bytes>>10)
	*a = diagAgg{since: now}
	r.lastBeat = now
}

// diagBudget logs what the light budget decided: each finished window with its
// numbers, any change of the interval with the reason, for optional groups.
func (r *Recorder) diagBudget(now time.Time) {
	b, d := r.o.Budget, r.o.Diag
	if b == nil || d == nil {
		return
	}
	if seq := b.WindowSeq(); seq != r.lastWinSeq {
		r.lastWinSeq = seq
		w := b.LastWindow()
		kind := map[WindowKind]string{WindowCalm: "calm", WindowBand: "band", WindowOver: "over"}[w.Kind]
		// Calm and band windows are routine; only an over window or a change is written.
		if w.Kind == WindowOver || w.Action != "" {
			d.Line("budget", "window", kind, "reason", w.Reason, "cpu", w.CPUPct, "heapMB", w.HeapMB,
				"privateMB", w.Private, "action", w.Action, "from", w.From, "to", w.To)
		}
		if w.Kind == WindowOver {
			// What ran in the window, in wall milliseconds, so a window over the limit can be explained.
			x := r.win
			d.Line("overwork", "upSec", int(now.Sub(r.firstSeen).Seconds()), "rounds", x.rounds,
				"resolveMs", x.resolve.Milliseconds(), "hostMs", x.host.Milliseconds(), "groupsMs", x.groups.Milliseconds(),
				"appendMs", x.append.Milliseconds(), "housekeepMs", x.hk.Milliseconds(),
				"summaryMs", time.Duration(r.sumNanos.Load()).Milliseconds(), "requests", servedRequests.Load()-x.requests,
				"sourcesMs", time.Duration(sourcesNanos.Load()-x.sources).Milliseconds(), "gcMs", int((gcCPU()-x.gc)*1000),
				"slow", x.slowest)
		}
		r.win = windowWork{requests: servedRequests.Load(), sources: sourcesNanos.Load(), gc: gcCPU()}
		r.sumNanos.Store(0)
	}
}

// diagEvent writes an event the manifest also records. detail is already a fixed
// code or a number-only sentence.
func (r *Recorder) diagEvent(kind, detail string) {
	r.o.Diag.Line("event", "kind", kind, "detail", detail)
}

// diagStart and diagStop bracket a run in the log.
func (r *Recorder) diagStart() {
	groups := 0
	if g, ok := r.o.Collector.(interface{ GroupCount() int }); ok {
		groups = g.GroupCount()
	}
	r.o.Diag.Line("start", "run", r.o.RunID, "os", runtime.GOOS, "cores", runtime.NumCPU(),
		"interval", r.o.Config.IntervalSeconds,
		"groups", groups, "keepDays", r.o.Config.KeepDays, "maxGB", r.o.Config.MaxGB)
}

// servedRequests counts the requests the status server has answered.
var servedRequests atomic.Int64

// windowWork adds up the rounds of one budget window.
type windowWork struct {
	rounds                            int
	resolve, host, groups, append, hk time.Duration
	requests                          int64
	sources                           int64   // sourcesNanos when the window began
	gc                                float64 // gcCPU when the window began
	slowest                           string  // the group list of the longest round that had a slow or failed group
	longest                           time.Duration
}

func (w *windowWork) add(rd roundDiag) {
	w.rounds++
	w.resolve += rd.Resolve
	w.host += rd.Host
	w.groups += rd.GroupsAll
	w.append += rd.Append
	w.hk += rd.HK
	if len(rd.Groups) > 0 && rd.Total >= w.longest {
		w.longest, w.slowest = rd.Total, rd.groupsText()
	}
}

// gcCPU is the Go runtime GC CPU seconds so far (all GC worker threads), brought up to date at each collection. Under the
// soft memory limit a heap near it is collected over and over, which no phase time of a round shows.
func gcCPU() float64 {
	s := []metrics.Sample{{Name: "/cpu/classes/gc/total:cpu-seconds"}}
	metrics.Read(s)
	if s[0].Value.Kind() == metrics.KindFloat64 {
		return s[0].Value.Float64()
	}
	return 0
}
