package blackbox

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Recorder states a running recorder reports (decision A36). The other states
// (Not found, Unreachable, Clock differs, Incomplete, Not placed) are decided by
// the reader.
const (
	StateRunning     = "running"
	StateRunningLate = "running-late"
	StateDiskLow     = "disk-low"
	StateStopped     = "stopped"
)

// Timing of the work around the samples.
const (
	housekeepEvery = 60 * time.Second
	logsEvery      = 5 * time.Minute
	// freeMemEvery is how often the heap is handed back to the OS, right after a
	// housekeeping pass (the Go scavenger alone returns it late).
	freeMemEvery = 10 * time.Minute
	// clockJumpSeconds: when the wall clock moves this much more (or less) than
	// the steady clock between two ticks, it is recorded as an event.
	clockJumpSeconds = 2.0
	// failureEventEvery is the least time between two events of one failure
	// kind (collect or write), so a long outage or a flapping one stays a few
	// lines in the 200-event window.
	failureEventEvery = 15 * time.Minute
)

// Fixed event codes (C10): events never carry err.Error(), driver text, file
// paths or instance names — the manifest is persisted and ships in snapshots.
const (
	codeCollectFailed      = "collect-failed"
	codeWriteFailed        = "write-failed"
	codeHousekeepingFailed = "housekeeping-failed"
	codeHostSlow           = "host-slow"
	codeHostBusy           = "host-busy"
)

// eventCode maps a failure to a fixed event code: a known cause gets a
// specific code, anything else the generic collect code (the write and
// housekeeping paths substitute their own generic code). It never returns
// err.Error().
func eventCode(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "permission-denied"
	case isDiskFull(err):
		return "disk-full"
	default:
		return codeCollectFailed
	}
}

// housekeepFn is the housekeeping pass, unchanged. Tests replace it to stand
// for a pass that fails outright (Store.Housekeep reports blocked removals via
// Skipped and does not itself return errors).
var housekeepFn = (*Store).Housekeep

// RecorderOptions wire the recorder to its parts. Tests replace Now, Mono and
// Ticks; the service uses the defaults.
type RecorderOptions struct {
	Config    Config
	Store     *Store
	Collector Collector
	Disk      DiskSpace
	// Volumes lists the drives for the per-volume free space. Optional: nil records none.
	Volumes VolumeLister
	// Shares reads the shares and folders named by Config.DiskDrives.Shares, each on its own low-priority goroutine (FID-22).
	// Optional: nil reads none, and /status then lists no share row.
	Shares ShareReader
	RunID  string
	Now    func() time.Time
	// Mono is a steady clock (never moved by the user). Default: time since start.
	Mono func() time.Duration
	// Ticks drives the loop. Default: a ticker at the configured interval.
	Ticks <-chan time.Time
	// Budget throttles the loop when the Blackbox itself costs too much.
	// Optional: nil keeps the configured interval.
	Budget *Budget
	// SelfUsage reads the Blackbox's own cost: CPU percent of one core since the
	// last reading, Go heap in use, private bytes and handles. Optional: nil
	// skips the measurement. ok=false is a missing reading (counted as calm).
	SelfUsage func() (SelfReading, bool)
	// Diag is the diagnostics log. Optional: nil writes nothing.
	Diag *DiagLog
	// ExtraLogRoots names more folders for the logs catalogue, for example the IIS site folders the sources manifest
	// found. Optional: nil uses only the configured folders. It is called on the logs walk's own goroutine
	// (SWP-1129-1), never on the tick, so it must be safe for concurrent use; SourcesKeeper.LogRoots is.
	ExtraLogRoots func() []string
}

// RecorderStatus is a snapshot of the recorder for the status page.
type RecorderStatus struct {
	State       string
	RunID       string
	Seq         uint64
	LastSample  time.Time
	Started     time.Time
	FreePercent float64
	FreeKnown   bool
	WriteOK     bool
	// Disks is the per-drive rows (FID-22). Nil unless Config.DiskDrives is set.
	Disks *DiskStatus
}

// Recorder is the sampling loop.
type Recorder struct {
	o   RecorderOptions
	now func() time.Time

	mu         sync.Mutex
	started    time.Time
	seq        uint64
	lastSample time.Time
	paused     bool
	stopped    bool
	freePct    float64
	freeKnown  bool
	writeOK    bool
	collectOK  bool
	collectF   failureTrack // tick goroutine only
	writeF     failureTrack // tick goroutine only
	hostF      failureTrack // slow host reads; tick goroutine only

	lastTickWall  time.Time
	lastTickMono  time.Duration
	haveTick      bool
	lastHK        time.Time
	lastLogs      time.Time
	logsSeq       uint64      // completed catalogue walks already carried by a sample
	logsTruncated bool        // the last logs scan stopped at its entry budget
	logs          []LogEntry  // the last completed walk; tick goroutine only
	walk          *logsWalk   // the catalogue walk, on its own goroutine
	vols          volumeCache // tick goroutine only (its rows have their own lock)
	sel           diskSel     // what Config.DiskDrives selects; fixed at start
	shares        *shareWatch // nil without shares to read
	auto          *autoSnap   // nil unless a trigger of Config.AutoSnapshot is on
	resumedFlag   bool        // next sample follows a disk-low pause
	forceHK       bool
	lastSkipMsg   string
	floorHeldMsg  bool // the keep-floor event was raised and the floor still holds
	clockFwd      bool // the wall clock jumped forward since the last housekeeping pass
	lastFreeMem   time.Time
	self          selfTracker // this run's own cost; tick goroutine only

	// Diagnostics of the rounds, kept cheap: these fields are the tick goroutine's alone. The logs catalogue walk
	// writes its own two fixed lines (a panic, a walk in flight too long) from its own goroutine.
	sched         schedInfo // set by Run just before each Tick
	agg           diagAgg
	lastBeat      time.Time
	lastWinSeq    int
	roundDeadline time.Time
	noteMinute    time.Time
	noteCount     int
	lastSelf      SelfReading
	cpuSeconds    float64 // processor time of this run since its first self reading

	// The per-minute summaries (BL-1009): one pass at a time on its own low-priority goroutine. lastSum is the tick
	// goroutine's alone.
	lastSum time.Time
	// sumShort: the last housekeeping pass found the drive at or near its free-space limit, so no summary is built.
	sumShort bool
	sumBusy  atomic.Bool
	// sumNanos and win say what ran in the budget window in hand, for the line an over window writes (BL-1676).
	sumNanos  atomic.Int64
	win       windowWork
	firstSeen time.Time
	sumStop   atomic.Bool
	sumWG     sync.WaitGroup
}

// schedInfo is how the round was scheduled: how late it started and how many
// deadlines were skipped before it.
type schedInfo struct {
	lag    time.Duration
	missed int
}

// NewRecorder makes a recorder. The caller opened the store and the collector.
func NewRecorder(o RecorderOptions) *Recorder {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Mono == nil {
		start := time.Now()
		o.Mono = func() time.Duration { return time.Since(start) }
	}
	r := &Recorder{o: o, now: o.Now, started: o.Now().UTC(), writeOK: true, collectOK: true}
	r.walk = newLogsWalk(o.Diag)
	r.vols.lister = o.Volumes
	r.sel = o.Config.diskSelection()
	r.vols.sel = r.sel
	if r.sel.active && len(r.sel.shares) > 0 && o.Shares != nil {
		r.shares = newShareWatch(o.Shares, r.sel.shares, o.Now)
	}
	if o.Store != nil {
		r.auto = newAutoSnap(o.Config, o.Disk, o.Diag)
		// A restart while the drive is still full stays paused until the first
		// housekeeping pass (which runs before the first sample) reads the free
		// space. Without this the stored pause would never be cleared by a
		// recorder that thinks it is running.
		r.paused = o.Store.PausedDiskLow()
	}
	return r
}

// SQLBudgetShare is the divisor of the owner's single maxGB budget reserved for
// the SQL sample folder. The SQL service bounds its own folder to
// Config.MaxBytes()/SQLBudgetShare (cmd/unravis-blackbox/sqlrunner.go's
// sqlBudgetShare MUST equal this constant — see the seam note in the wave-10-11
// data-fix report). The host recorder retains the REMAINING share, so the two
// writers' ADMITTED (housekeeping-enforced) bytes satisfy one documented ceiling:
//
//	host MaxBytes + SQL MaxBytes <= Config.MaxBytes()
//
// Active-hour overshoot allowance: each writer protects its current hour file
// from removal, so between housekeeping passes the retained total can exceed the
// admitted ceiling by up to one active hour of writes per writer (host: one hour
// of samples at the configured interval; SQL: one hour at its sampler cadences).
// That overshoot is bounded by the per-hour write volume, is reclaimed at the
// next pass once the hour rolls, and is the explicit allowance behind the
// "combined cap" claim — not an unbounded 1.25x allocation (W10-02).
const SQLBudgetShare = 4

func (r *Recorder) limits() Limits {
	max := r.o.Config.MaxBytes()
	// Reserve SQL's share; the host keeps the rest so the combined admitted
	// bytes stay within the owner's single ceiling (W10-02).
	host := max - max/SQLBudgetShare
	return Limits{KeepDays: r.o.Config.KeepDays, MaxBytes: host, MinFreePercent: float64(r.o.Config.MinFreePercent)}
}

// Run samples until ctx is done, then closes the run cleanly. The first sample
// is taken at once. A Recorder runs once: the stop at the end closes its store,
// its collector and its logs walk, so a new run needs a new Recorder.
func (r *Recorder) Run(ctx context.Context) error {
	r.diagStart()
	// The collector's waits end early when the recorder stops. A read already
	// in flight is never cancelled; only the wait for it is abandoned.
	if c, ok := r.o.Collector.(interface{ setStop(<-chan struct{}) }); ok {
		c.setStop(ctx.Done())
	}
	if ticks := r.o.Ticks; ticks != nil {
		// Test path: the caller drives the ticks.
		r.Tick(r.now())
		for {
			select {
			case <-ctx.Done():
				return r.stop("stopped")
			case <-ticks:
				r.Tick(r.now())
			}
		}
	}
	// Deadline scheduling: the next tick is the previous DEADLINE plus the
	// interval, not the end of the last tick plus the interval, so the cadence
	// does not drift by the tick duration. Keep the most recent due round when
	// a collection reaches its boundary, and discard older missed deadlines.
	interval := time.Duration(max(1, r.o.Config.IntervalSeconds)) * time.Second
	next := time.Now()
	r.roundDeadline = next.Add(interval)
	r.Tick(r.now())
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		prev := next
		next = nextDeadline(next, time.Now().Add(-interval), interval)
		missed := int(next.Sub(prev)/interval) - 1
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(time.Until(next))
		select {
		case <-ctx.Done():
			return r.stop("stopped")
		case <-timer.C:
			r.sched = schedInfo{lag: time.Since(next), missed: missed}
			r.roundDeadline = next.Add(interval)
			r.Tick(r.now())
		}
	}
}

// nextDeadline is the first deadline after now on the grid prev + k x interval.
// A prev that is already behind now moves forward by whole intervals, so missed
// deadlines are skipped. A non-positive interval is treated as one second.
func nextDeadline(prev, now time.Time, interval time.Duration) time.Time {
	if interval <= 0 {
		interval = time.Second
	}
	next := prev.Add(interval)
	if !next.After(now) {
		missed := now.Sub(next)/interval + 1
		next = next.Add(missed * interval)
	}
	return next
}

// summarize starts a pass over the per-minute summaries when one is due (BL-1009). It never runs on the tick: the pass has
// its own goroutine on a thread one step below normal priority (summaryRunner), one at a time, and rests between slices of work (SummaryOptions.rest).
// Load limits, not timeouts: no pass starts while the recorder is paused for a full drive (Tick returns before this) or while
// the light budget has slowed the optional collectors because the recorder itself costs too much; the hours wait for a later
// pass. On unless blackbox.json switches the summaries off ("summaries": {"minute": false}). A pass builds nothing the folder's
// size limit or the drive's free-space limit has no room for (SummaryOptions.MaxBytes, SpaceShort).
func (r *Recorder) summarize(now time.Time) {
	if !r.o.Config.MinuteSummaries() || time.Duration(r.o.Config.IntervalSeconds)*time.Second >= summarySlowInterval {
		return // at 30 s or slower a summary saves little; a reader names such hours slow-sampling
	}
	if r.lastSum.IsZero() || now.Before(r.lastSum) {
		r.lastSum = now.Add(summaryFirstDelay - summaryPassEvery) // the first pass waits for the start to be over
		return
	}
	if now.Sub(r.lastSum) < summaryPassEvery {
		return
	}
	if b := r.o.Budget; b != nil && !b.Slowed() && b.NoRoom() && now.Sub(r.lastSum) < summaryPassEvery+summaryMaxWait {
		return // due, but not now: tried again on the next round
	}
	r.lastSum = now
	if r.o.Budget != nil && r.o.Budget.Slowed() {
		return
	}
	if !r.sumBusy.CompareAndSwap(false, true) {
		return
	}
	opts := SummaryOptions{Stop: r.sumStop.Load, MaxBytes: r.limits().MaxBytes, SpaceShort: r.sumShort}
	opts.sleep = summarySleep
	r.sumWG.Add(1)
	go func() {
		defer r.sumWG.Done()
		defer r.sumBusy.Store(false)
		summaryRunner(func() {
			r.summaryPass(func() SummaryPass {
				return r.o.Store.SummarizePass(now, opts)
			})
		})
	}()
}

// summaryRunner is the thread the summary pass runs on: one step below normal priority, never background mode, because
// the pass takes the store's lock for a moment and the sampler needs that lock (see runBelowNormal). A variable so a test
// can see the pass go through it.
var summaryRunner = runBelowNormal

// summarySleep is how the recorder's pass rests; nil is time.Sleep. A variable so a test of when summaries are written
// does not depend on how long the load limit rests on a busy machine.
var summarySleep func(time.Duration)

// summaryPass runs one pass and writes its diag line. A panic anywhere in the pass ends that pass and is written to the
// diag file; it never ends the recorder. (A panic in the build of one hour is caught closer, in the store, which marks
// that hour failed and goes on with the others.)
func (r *Recorder) summaryPass(pass func() SummaryPass) {
	started := time.Now()
	defer func() {
		r.sumNanos.Add(int64(time.Since(started)))
		if p := recover(); p != nil && r.o.Diag != nil {
			r.o.Diag.Line("summaries", "panic", fmt.Sprint(p), "ms", time.Since(started).Milliseconds())
		}
	}()
	res := pass()
	if r.o.Diag == nil {
		return
	}
	if res.Panics > 0 {
		r.o.Diag.Line("summaries", "panic", res.Panic, "hours", res.Panics)
	}
	if res.Built > 0 || res.Removed > 0 || res.Failed > 0 {
		r.o.Diag.Line("summaries", "built", res.Built, "rebuilt", res.Rebuilt, "marked", res.Marked, "removed", res.Removed,
			"pending", res.Pending, "held", res.Held, "failed", res.Failed, "bytes", res.Bytes, "ms", time.Since(started).Milliseconds())
	}
}

func (r *Recorder) stop(reason string) error {
	// A summary pass in flight ends at its next line (it rests at most summaryMaxRest at a time) and is waited for, so
	// nothing writes into the folder after the store is closed.
	r.sumStop.Store(true)
	r.sumWG.Wait()
	if r.walk != nil {
		// Ends the catalogue walk at its next batch or folder boundary; it never waits for it.
		r.walk.close()
	}
	r.auto.close()
	if r.o.Diag != nil {
		r.diagBeat(r.now().UTC())
		r.o.Diag.Line("stop", "reason", reason)
	}
	r.mu.Lock()
	r.stopped = true
	r.mu.Unlock()
	err := r.o.Store.Close(reason)
	if cerr := r.o.Collector.Close(); err == nil {
		err = cerr
	}
	return err
}

// Tick does one round: clock check, housekeeping when due, and one sample
// unless the disk is low.
func (r *Recorder) Tick(now time.Time) {
	now = now.UTC()
	roundStart := time.Now()
	rd := roundDiag{Seq: r.seq + 1, Lag: r.sched.lag, Missed: r.sched.missed}
	r.sched = schedInfo{}
	if rd.Lag < 0 {
		rd.Lag = 0
	}
	r.checkClock(now)

	if r.forceHK || r.lastHK.IsZero() || now.Sub(r.lastHK) >= housekeepEvery || now.Before(r.lastHK) {
		hkStart := time.Now()
		r.housekeep(now)
		rd.HK = time.Since(hkStart)
	}
	r.mu.Lock()
	paused, free, freeKnown := r.paused, r.freePct, r.freeKnown
	r.mu.Unlock()
	r.auto.tick(now, free, freeKnown)
	if paused {
		r.diagRound(now, rd, roundStart, true)
		return
	}
	r.summarize(now)

	tickStart := time.Now()
	reading, haveReading := r.feedBudget(now)
	feedDur := time.Since(tickStart)
	rd.Feed = feedDur
	r.lastSelf = reading
	var appendDur time.Duration
	// The self block of this run's record: the reading taken at the top of the
	// tick plus how long the tick took and where it went. In memory; the
	// manifest file picks it up at its next write.
	defer func() {
		st := r.self.note(now, reading, haveReading, time.Since(tickStart))
		c := &r.self.cur
		c.FeedMs = round1(float64(feedDur) / float64(time.Millisecond))
		c.AppendMs = round1(float64(appendDur) / float64(time.Millisecond))
		c.HostMs, c.SlowGroup, c.SlowGroupMs = 0, "", 0
		if t, ok := r.o.Collector.(interface {
			Timings() (time.Duration, string, time.Duration)
		}); ok {
			h, n, d := t.Timings()
			c.HostMs, c.SlowGroup = round1(float64(h)/float64(time.Millisecond)), n
			c.SlowGroupMs = round1(float64(d) / float64(time.Millisecond))
		}
		st = *c
		r.o.Store.SetSelf(st)
		rd.Append = appendDur
		if gt, ok := r.o.Collector.(interface{ GroupTimings() []groupTime }); ok {
			rd.Groups = append(rd.Groups[:0], gt.GroupTimings()...)
		}
		r.diagRound(now, rd, roundStart, false)
	}()
	if r.o.Budget != nil {
		r.o.Store.SetBudget(r.o.Budget.Persisted())
	}

	collectStart := time.Now()
	var s Sample
	var err error
	if c, ok := r.o.Collector.(interface {
		collectUntil(time.Time, time.Time) (Sample, error)
	}); ok {
		s, err = c.collectUntil(now, r.roundDeadline)
	} else {
		s, err = r.o.Collector.Collect(now)
	}
	rd.Collect = time.Since(collectStart)
	if c, ok := r.o.Collector.(interface{ ThrottleMarks() []throttleMark }); ok {
		r.o.Store.recordThrottled(now, c.ThrottleMarks())
	}
	if c, ok := r.o.Collector.(interface{ ScheduledMarks() []scheduledMark }); ok {
		r.o.Store.recordScheduled(now, c.ScheduledMarks())
	}
	if t, ok := r.o.Collector.(interface {
		Timings() (time.Duration, string, time.Duration)
	}); ok {
		rd.Host, _, _ = t.Timings()
	}
	if t, ok := r.o.Collector.(interface{ ResolveTime() time.Duration }); ok {
		rd.Resolve = t.ResolveTime()
	}
	if t, ok := r.o.Collector.(interface{ GroupsTime() time.Duration }); ok {
		rd.GroupsAll = t.GroupsTime()
	}
	if err != nil {
		rd.Err = diagErrCode(err)
		if errors.Is(err, errHostBusy) {
			// A pending host read and no sibling data means there is no row
			// to append yet. The in-flight marker describes the omission.
			return
		}
		r.failureEvent(&r.collectF, now, eventCode(err), EventCollectFailed, EventCollectStillFailing)
		r.collectOK = false
		return
	}
	var hostErr error
	if c, ok := r.o.Collector.(interface{ HostError() error }); ok {
		hostErr = c.HostError()
	}
	if hostErr == nil {
		r.collectOK = true
		r.recoveredEvent(&r.collectF, now, EventCollectRecovered)
	}
	switch {
	case hostErr != nil:
		// The host read ended in a real error but the group readings were kept.
		// The error goes through the collect-failed events; the sample is still
		// appended below with its host fields absent.
		rd.Err = eventCode(hostErr)
		r.collectOK = false
		r.failureEvent(&r.collectF, now, eventCode(hostErr), EventCollectFailed, EventCollectStillFailing)
	case s.HostSkipped():
		// The groups were read but the host was not: the sample is kept, its host
		// fields are absent (a gap in the host lines, never 0), and this says why.
		code := codeHostSlow
		if hostBusyWord(s) {
			code = codeHostBusy
		}
		rd.Err = code
		r.failureEvent(&r.hostF, now, code, EventHostSlow, EventHostStillSlow)
	default:
		r.recoveredEvent(&r.hostF, now, EventHostRecovered)
	}

	r.mu.Lock()
	r.seq++
	s.Run, s.Seq, s.T = r.o.RunID, r.seq, now
	if r.freeKnown {
		p := r.freePct
		s.DiskFreePct = &p
	}
	r.mu.Unlock()
	s.Volumes = r.vols.get(now)
	if r.shares != nil {
		r.shares.poll(now) // starts the due reads on their own goroutines; never waits for one
	}
	if r.o.Config.Record.LogsCatalogue {
		// The last COMPLETED walk is read BEFORE a new one is started, so a walk this tick starts can never land on
		// this tick: the sample that starts a walk never carries the catalogue that walk produced. The order is the
		// guarantee — reading it after the start would make it a coin flip.
		entries, st, seq := r.walk.snapshot()
		if r.lastLogs.IsZero() || now.Sub(r.lastLogs) >= logsEvery || now.Before(r.lastLogs) {
			// The catalogue walk runs on its own goroutine (SWP-1129-1): a slow share or a huge folder can never
			// delay this tick. A walk that is still running is skipped, never queued, and the next round tries again.
			if r.walk.start(r.logRoots) {
				r.lastLogs = now
			}
		}
		// The tick only carries the last completed walk, and only when it is new. A walk that panics or is cancelled
		// publishes nothing, so the previous catalogue stays.
		if seq != r.logsSeq {
			r.logsSeq, r.logs = seq, entries
			if st.Truncated != r.logsTruncated {
				// A very large log folder was only partly read: say so once, and again when that changes.
				r.logsTruncated = st.Truncated
				r.o.Diag.Line("logs", "truncated", st.Truncated, "visited", st.Visited)
			}
			s.Logs = r.logs
		}
		// A walk Windows never answers freezes the catalogue for the life of the process and cannot say so itself:
		// the tick says it, rate limited and in fixed words.
		r.walk.slowNote(logsEvery)
	}
	hint := ""
	if r.resumedFlag {
		hint = CauseDiskLow
	}
	appendStart := time.Now()
	err = r.o.Store.Append(s, hint)
	appendDur = time.Since(appendStart)
	r.auto.sample(now, &s) // only looks and remembers; a bundle is made on a goroutine of its own
	if err != nil {
		r.mu.Lock()
		r.writeOK = false
		r.forceHK = true // a full disk is the usual reason: free some space now
		r.mu.Unlock()
		rd.Err = "write-failed"
		code := eventCode(err)
		if code == codeCollectFailed {
			code = codeWriteFailed
		}
		r.failureEvent(&r.writeF, now, code, EventWriteFailed, EventWriteStillFailing)
		return
	}
	// The sample is durably accepted: only now may the event read cursor
	// advance. A failure anywhere above leaves the batch pending (W6-06).
	s.Events.Ack()
	s.SQLLog.Ack()
	r.mu.Lock()
	r.writeOK = true
	r.resumedFlag = false
	r.lastSample = now
	r.mu.Unlock()
	r.recoveredEvent(&r.writeF, now, EventWriteRecovered)
}

// logRoots are the folders the next catalogue walk reads: the configured ones plus the folders the sources manifest
// found (BL-764). It runs on the walk goroutine, never on the tick.
func (r *Recorder) logRoots() []string {
	roots := r.o.Config.LogPaths
	if r.o.ExtraLogRoots != nil {
		roots = MergeLogRoots(roots, r.o.ExtraLogRoots())
	}
	return roots
}

// failureTrack follows one kind of failure (collect or write) across rounds:
// since when it fails, how many rounds failed, and when it last raised an event.
// Tick goroutine only.
type failureTrack struct {
	failing   bool
	announced bool // an event for this outage was raised, so a recovered event is owed
	start     time.Time
	lastEvent time.Time
	total     int // failed rounds of this outage
	since     int // failed rounds since the last event of this outage
}

// failureEvent notes one failed round. The first failure raises `first` (the
// fixed code as detail, as before). While the failure goes on, `again` is raised
// at most once per failureEventEvery with the newest code and the number of
// rounds that failed since the last event. A failure that starts within
// failureEventEvery of the kind's last event raises nothing yet; the next due
// event carries it.
func (r *Recorder) failureEvent(f *failureTrack, now time.Time, code, first, again string) {
	if !f.failing {
		*f = failureTrack{failing: true, start: now, lastEvent: f.lastEvent}
	}
	f.total++
	f.since++
	if d := now.Sub(f.lastEvent); !f.lastEvent.IsZero() && d >= 0 && d < failureEventEvery {
		return
	}
	if f.announced {
		r.event(again, fmt.Sprintf("code=%s rounds=%d", code, f.since))
	} else {
		r.event(first, code)
		f.announced = true
	}
	f.lastEvent, f.since = now, 0
}

// recoveredEvent closes an outage that was announced: the total failed rounds
// and how long it lasted. An outage that raised no event (a quick flap inside
// failureEventEvery of the last one) closes silently.
func (r *Recorder) recoveredEvent(f *failureTrack, now time.Time, kind string) {
	if !f.failing {
		return
	}
	if f.announced {
		secs := int(now.Sub(f.start) / time.Second)
		if secs < 0 {
			secs = 0
		}
		r.event(kind, fmt.Sprintf("rounds=%d seconds=%d", f.total, secs))
		f.lastEvent = now
	}
	*f = failureTrack{lastEvent: f.lastEvent}
}

// feedBudget measures the Blackbox's own cost and advances the budget one
// cycle, before the collector runs. A missing reading (ok=false) is never
// 0-as-fact: it counts as calm and never blocks the tick. The reading is
// returned for the self block.
func (r *Recorder) feedBudget(now time.Time) (SelfReading, bool) {
	var rd SelfReading
	ok := false
	if r.o.SelfUsage != nil {
		rd, ok = r.o.SelfUsage()
		if ok {
			r.cpuSeconds += rd.CPUPct / 100 * rd.WallSeconds
		}
	}
	if b := r.o.Budget; b != nil {
		b.Cycle(now, rd, ok)
	}
	return rd, ok
}

// event records an event in the manifest and in the diagnostics log.
func (r *Recorder) event(kind, detail string) {
	r.o.Store.Event(kind, detail)
	r.diagEvent(kind, detail)
}

// checkClock compares how far the wall clock moved with how far the steady
// clock moved, and records a clock-jump event when they differ.
func (r *Recorder) checkClock(now time.Time) {
	mono := r.o.Mono()
	if r.haveTick {
		wall := now.Sub(r.lastTickWall).Seconds()
		steady := (mono - r.lastTickMono).Seconds()
		if d := wall - steady; math.Abs(d) > clockJumpSeconds {
			dir := "forward"
			if d < 0 {
				dir = "back"
			} else {
				r.clockFwd = true // housekeeping leaves the age rule out once
			}
			r.event(EventClockJump, fmt.Sprintf("clock moved %s by %.1f s", dir, math.Abs(d)))
		}
	}
	r.lastTickWall, r.lastTickMono, r.haveTick = now, mono, true
}

func (r *Recorder) housekeep(now time.Time) {
	r.forceHK = false
	r.lastHK = now
	lim := r.limits()
	if r.clockFwd {
		// By a clock that just jumped forward every file may look old. Leave
		// the age rule out for this pass; size and free space still apply.
		lim.SkipAge, r.clockFwd = true, false
	}
	// Hand the heap back to the OS every freeMemEvery, right after the pass.
	defer func() {
		if r.lastFreeMem.IsZero() || now.Before(r.lastFreeMem) {
			r.lastFreeMem = now
		} else if now.Sub(r.lastFreeMem) >= freeMemEvery {
			r.lastFreeMem = now
			debug.FreeOSMemory()
		}
	}()
	res, err := housekeepFn(r.o.Store, lim, r.o.Disk, now)
	// No summary is built while the drive is within summaryFreeMargin of its free-space limit: housekeeping would take it back.
	r.sumShort = res.DiskLow || res.DiskKnown && lim.MinFreePercent > 0 && res.FreePercent < lim.MinFreePercent+summaryFreeMargin
	if len(res.Removed) > 0 || len(res.Skipped) > 0 || res.Summaries > 0 || err != nil {
		r.o.Diag.Line("housekeeping", "removed", len(res.Removed), "summaries", res.Summaries, "skipped", len(res.Skipped),
			"free", round1(res.FreePercent), "diskKnown", res.DiskKnown, "low", res.DiskLow, "failed", err != nil)
	}
	if err != nil {
		code := eventCode(err)
		if code == codeCollectFailed {
			code = codeHousekeepingFailed
		}
		r.event(EventHousekeeping, code)
	}
	if res.Incomplete() {
		// A file held open by a reader cannot be removed; it is tried again
		// next round. Say so once per set of files, not every minute.
		if msg := "could not remove " + strings.Join(res.Skipped, ", ") + " (in use), will retry"; msg != r.lastSkipMsg {
			r.lastSkipMsg = msg
			r.event(EventHousekeeping, msg)
		}
	} else {
		r.lastSkipMsg = ""
	}
	// The keep floor stopped a removal the free-space rule wanted: say so once,
	// not every minute, and again only after the floor stopped holding.
	switch {
	case res.FloorHeld && !r.floorHeldMsg:
		r.floorHeldMsg = true
		r.event(EventHousekeeping, FloorHeldMessage)
	case !res.FloorHeld && err == nil && !res.Incomplete() && res.DiskKnown:
		// Only a fresh disk reading says the floor stopped holding; a failed read
		// says nothing, so it must not re-arm the event.
		r.floorHeldMsg = false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	fresh, freshPct := false, 0.0
	if res.DiskKnown {
		r.freePct, r.freeKnown = res.FreePercent, true
		fresh, freshPct = true, res.FreePercent
	} else if r.o.Disk != nil {
		if info, derr := r.o.Disk.Free(r.o.Store.Dir()); derr == nil {
			r.freePct, r.freeKnown = info.FreePercent(), true
			fresh, freshPct = true, info.FreePercent()
		}
	}
	// A pass that could not remove everything says nothing about whether the
	// disk is still full, unless the free space was read fresh after it. With
	// no fresh reading, or after a failed pass, the pause state stays as it is.
	if err != nil || (res.Incomplete() && !res.DiskKnown) {
		// One exception: a recorder that is paused (maybe seeded as paused by a
		// restart) must not stay paused only because this pass failed. A fresh
		// successful reading with enough free space is proof the drive is fine.
		if r.paused && fresh && freshPct >= float64(r.o.Config.MinFreePercent) {
			r.paused = false
			r.resumedFlag = true
			r.event(EventResumed, fmt.Sprintf("free space %.1f%%", freshPct))
		}
		return
	}
	switch {
	case res.DiskLow && !r.paused:
		r.paused = true
		why := "nothing older can be removed"
		if res.Kept {
			why = KeptHistoryWhy
		}
		r.event(EventPausedDiskLow, fmt.Sprintf("free space %.1f%% is below %d%% and %s", res.FreePercent, r.o.Config.MinFreePercent, why))
	case !res.DiskLow && r.paused:
		// Only a reading that says there is room ends the pause. A pass that could not read the drive at all also has
		// DiskLow false: "not read" is not "enough", and resuming on it wrote onto the drive just judged too full and
		// said "free space 0.0%" (BL-1502). Without any disk reader there is no rule to pause on, so the pause ends.
		if r.o.Disk != nil && (!fresh || freshPct < float64(r.o.Config.MinFreePercent)) {
			break
		}
		r.paused = false
		r.resumedFlag = true
		r.event(EventResumed, fmt.Sprintf("free space %.1f%%", freshPct))
	}
}

// Status is a snapshot for the status page. now is the time the state is judged
// at: Running late is decided from the age of the newest sample.
func (r *Recorder) Status(now time.Time) RecorderStatus {
	disks := r.diskStatus(now)
	r.mu.Lock()
	defer r.mu.Unlock()
	st := RecorderStatus{RunID: r.o.RunID, Seq: r.seq, LastSample: r.lastSample, Started: r.started,
		FreePercent: r.freePct, FreeKnown: r.freeKnown, WriteOK: r.writeOK, Disks: disks}
	ref := r.lastSample
	if ref.IsZero() {
		ref = r.started
	}
	switch {
	case r.stopped:
		st.State = StateStopped
	case r.paused:
		st.State = StateDiskLow
	case IsLate(ref, now.UTC(), r.o.Config.IntervalSeconds):
		st.State = StateRunningLate
	default:
		st.State = StateRunning
	}
	return st
}
