package blackbox

import (
	"errors"
	"io"
	"reflect"
	"time"
)

const hostGroup = "host"

// coreTier covers the host counters and process list plus the fixed pressure
// and service counters needed to interpret them under host stress.
func coreTier(name string) bool {
	switch name {
	case hostGroup, "diskCpu", "memPressure", "iis", "redis", "mongo", "sqlHost":
		return true
	default:
		return false
	}
}

var (
	errGroupPanic = errors.New("counter group panicked")
	errHostBusy   = errors.New("host collection still running")
)

const (
	// Give an ordinary read a chance to finish serially. A longer read keeps
	// running while its siblings start, and can still land in this round.
	groupSerialWait = time.Second
	hostSerialWait  = 2 * time.Second
	failureStrikes  = 3
	failureMaxDelay = 15 * time.Minute
	groupCloseGrace = 2 * time.Second
)

type groupOutcome struct {
	v   any
	err error
	dur time.Duration
}

// Only the recorder starts and receives from a slot. A slow worker owns its
// provider until it sends its result. Its buffered result survives the round.
type workerSlot struct {
	ch        chan groupOutcome
	busy      bool
	thisRound bool
	ready     bool
	out       groupOutcome

	produced bool      // a real sample has come from this group in this run
	last     time.Time // start of the last attempt, on the sampling grid
	failures int
	delay    time.Duration
	retry    time.Time
}

func (w *workerSlot) start(now time.Time, fn func() (any, error)) {
	if w.ch == nil {
		w.ch = make(chan groupOutcome, 1)
	}
	ch := w.ch
	w.busy, w.thisRound, w.last = true, true, now
	go func() {
		start := time.Now()
		var out groupOutcome
		defer func() {
			if recover() != nil {
				out.err = errGroupPanic
			}
			out.dur = time.Since(start)
			ch <- out
		}()
		out.v, out.err = fn()
	}()
}

// wait polls first, so a completed read can land even after the round deadline.
func (w *workerSlot) wait(limit time.Duration) { w.waitOr(limit, nil) }

// waitOr is wait that also gives up when stop closes. Only the wait is
// abandoned: the read stays in flight and keeps its slot.
func (w *workerSlot) waitOr(limit time.Duration, stop <-chan struct{}) {
	if !w.busy {
		return
	}
	select {
	case out := <-w.ch:
		w.deliver(out)
		return
	default:
	}
	if limit <= 0 {
		return
	}
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case out := <-w.ch:
		w.deliver(out)
	case <-timer.C:
	case <-stop:
	}
}

func (w *workerSlot) deliver(out groupOutcome) {
	w.out, w.ready, w.busy = out, true, false
}

func (w *workerSlot) take() groupOutcome {
	out := w.out
	w.out, w.ready = groupOutcome{}, false
	return out
}

// Optional groups only (core groups never enter back-off). Retry only on a
// returned error (including a provider timeout). Quiet, empty and successful
// reads clear the streak. Internal factory waits are handled
// by lazyGroup and do not count as attempts.
func (w *workerSlot) noteResult(now time.Time, cadence time.Duration, err error) bool {
	switch {
	case errors.Is(err, errFactoryWaiting):
		return false
	case err == nil, errors.Is(err, errNotApplicable):
		w.failures, w.delay, w.retry = 0, 0, time.Time{}
		return false
	}
	if w.failures < failureStrikes {
		w.failures++
		if w.failures < failureStrikes {
			return false
		}
	}
	w.delay = min(2*max(w.delay, cadence), failureMaxDelay)
	w.retry = now.Add(w.delay)
	return true
}

type groupCollector struct {
	inner  Collector
	innerW workerSlot
	groups []Group
	slots  []workerSlot
	budget *Budget
	base   time.Duration
	last   time.Time
	marks  []throttleMark
	// scheduled is the last pass's scheduled-cadence offers (see offerScheduled).
	scheduled []scheduledMark
	// stop closes when the recorder is stopping: waits end early and no new
	// read starts. A read already in flight is never cancelled.
	stop <-chan struct{}
	// hostErr is a real host read error that did not abort the round: the
	// sample kept its group readings and marks the host as missing.
	hostErr error

	hostDur   time.Duration
	slowName  string
	slowDur   time.Duration
	gt        []groupTime
	groupsDur time.Duration
}

func (c *groupCollector) GroupsTime() time.Duration { return c.groupsDur }

func (c *groupCollector) GroupTimings() []groupTime { return c.gt }

func (c *groupCollector) GroupCount() int { return len(c.groups) }

func (c *groupCollector) Timings() (host time.Duration, slowGroup string, slow time.Duration) {
	return c.hostDur, c.slowName, c.slowDur
}

// HostError is the last round's host read error when the round still kept its
// group readings, or nil.
func (c *groupCollector) HostError() error { return c.hostErr }

// setStop gives the collector the recorder's stop signal.
func (c *groupCollector) setStop(stop <-chan struct{}) { c.stop = stop }

func (c *groupCollector) stopped() bool {
	select {
	case <-c.stop:
		return true
	default:
		return false
	}
}

// ThrottleMarks is the last pass's recorder decisions. The slice is reused.
func (c *groupCollector) ThrottleMarks() []throttleMark { return c.marks }

func NewGroupCollector(inner Collector, groups []Group, b *Budget) Collector {
	base := DefaultIntervalSecond
	if b != nil && b.base > 0 {
		base = b.base
	}
	return &groupCollector{
		inner: inner, groups: groups, slots: make([]workerSlot, len(groups)),
		budget: b, base: time.Duration(base) * time.Second,
	}
}

func (c *groupCollector) Collect(now time.Time) (Sample, error) {
	return c.collectUntil(now, time.Time{})
}

func (c *groupCollector) collectUntil(now, deadline time.Time) (Sample, error) {
	return c.collect(now, nil, deadline)
}

func (c *groupCollector) collect(now time.Time, gate *processChangeGate, deadline time.Time) (Sample, error) {
	start := time.Now()
	if deadline.IsZero() {
		deadline = start.Add(c.base)
	}
	c.marks, c.gt, c.scheduled = c.marks[:0], c.gt[:0], c.scheduled[:0]
	c.groupsDur, c.hostDur, c.slowName, c.slowDur = 0, 0, "", 0
	c.hostErr = nil
	clockBack := !c.last.IsZero() && now.Before(c.last)
	c.last = now

	// One target and process view per round, resolved here on the tick
	// goroutine before any read starts. It does not depend on the host slot, so
	// a host read stuck in flight never freezes the view the groups see.
	if gate != nil {
		gate.resolve(now)
	}

	host := &c.innerW
	host.thisRound = false
	host.wait(0)
	// lateHostErr is a real error from a read started in an earlier round. It
	// takes this round's host slot: the groups still run and keep their readings.
	var lateHostErr error
	switch {
	case host.ready && host.out.err != nil:
		out := host.take()
		c.hostDur = out.dur
		lateHostErr = out.err
	case !host.busy && !host.ready && !c.stopped():
		host.start(now, func() (any, error) { return c.inner.Collect(now) })
		host.waitOr(min(hostSerialWait, time.Until(deadline)/time.Duration(len(c.groups)+1)), c.stop)
		// Only a fast synchronous error (read started and failed within the
		// serial wait) ends the round before the groups run.
		if host.ready && host.out.err != nil {
			out := host.take()
			c.hostDur = out.dur
			return Sample{}, out.err
		}
	}

	groupsStart := time.Now()
	// Share the serial wait across the remaining slots. A stalled earlier read
	// should leave later sources time to land in this round.
	var skipped []string
	for i, g := range c.groups {
		w := &c.slots[i]
		w.thisRound = false
		if clockBack {
			w.last, w.retry = time.Time{}, time.Time{}
		}
		w.wait(0)
		if w.busy || w.ready {
			continue
		}
		name := g.Name()
		// A dormant group keeps its silent applicability probe on the normal
		// cadence: no back-off skip, no Missing entry, no marker.
		dormant := dormantNow(g)
		switch {
		case c.stopped():
			// The recorder is stopping: start nothing new. The group is named
			// as not read, with no marker (this is not a back-off).
			skipped = append(skipped, name)
		case !dormant && now.Before(w.retry) && !coreTier(name):
			skipped = append(skipped, name)
			c.mark(throttleFailing, name)
			c.gt = append(c.gt, groupTime{Name: name, Outcome: "skipped"})
		case !dormant && c.ownSkip(g, now, w.last):
			skipped = append(skipped, name)
			c.mark(c.budget.reason, name)
			c.gt = append(c.gt, groupTime{Name: name, Outcome: "skipped"})
		default:
			var dt float64
			if !w.last.IsZero() {
				dt = max(0, now.Sub(w.last).Seconds())
			}
			// PDH process identities use the actual read start, with the tick
			// time as the clock for deterministic replay and tests.
			readAt := now.Add(time.Since(start))
			w.start(now, func() (any, error) { return g.Collect(readAt, dt) })
			w.waitOr(min(groupSerialWait, time.Until(deadline)/time.Duration(len(c.groups)-i)), c.stop)
		}
	}

	var s Sample
	var hostErr error
	if host.thisRound {
		host.waitOr(time.Until(deadline), c.stop)
	} else {
		host.wait(0)
	}
	switch {
	case lateHostErr != nil:
		hostErr = lateHostErr
		s.Missing = append(s.Missing, MissingHostError)
	case host.ready:
		out := host.take()
		c.hostDur = out.dur
		hostErr = out.err
		if hostErr == nil {
			s, _ = out.v.(Sample)
		} else {
			// A slow read that ended in an error after the groups started.
			s.Missing = append(s.Missing, MissingHostError)
		}
	default:
		hostErr = errHostBusy
		c.mark(throttleStillRunning, hostGroup)
		s.Missing = append(s.Missing, MissingHostBusy)
	}
	s.Missing = append(s.Missing, skipped...)
	groupRead := false
	for i, g := range c.groups {
		w := &c.slots[i]
		if w.thisRound {
			w.waitOr(time.Until(deadline), c.stop)
		} else {
			w.wait(0)
		}
		if w.ready {
			groupRead = c.applyOutcome(g, w, now, &s) || groupRead
		} else if w.busy && !dormantNow(g) {
			name := g.Name()
			s.Missing = append(s.Missing, name+": busy")
			c.mark(throttleStillRunning, name)
			c.gt = append(c.gt, groupTime{Name: name, Outcome: "busy"})
		}
	}
	c.groupsDur = time.Since(groupsStart)
	c.offerScheduled()
	if hostErr != nil {
		if !groupRead {
			return Sample{}, hostErr
		}
		// The groups were read: keep them. A real host error stays visible
		// through HostError, the same way a failed round is reported.
		if !errors.Is(hostErr, errHostBusy) {
			c.hostErr = hostErr
		}
	}
	s.Missing = dedupMissing(s.Missing)
	return s, nil
}

func (c *groupCollector) ownSkip(g Group, now, last time.Time) bool {
	if c.budget == nil || c.budget.reason == "" || !g.Optional() || coreTier(g.Name()) {
		return false
	}
	every := time.Duration(c.budget.OptionalInterval()) * time.Second
	return every > c.normalCadence(g) && !last.IsZero() && now.Sub(last) < every
}

func (c *groupCollector) normalCadence(g Group) time.Duration {
	if tracked, ok := g.(*trackedGroup); ok {
		g = tracked.inner
	}
	if paced, ok := g.(*everyGroup); ok {
		return paced.every
	}
	return c.base
}

func (c *groupCollector) applyOutcome(g Group, w *workerSlot, now time.Time, s *Sample) bool {
	name := g.Name()
	out := w.take()
	// The core tier is the evidence for root cause under host stress, so it is
	// read on every round whatever its sampler returns. Only optional groups
	// enter the failing back-off.
	if !coreTier(name) && w.noteResult(now, c.normalCadence(g), out.err) {
		c.mark(throttleFailing, name)
	}
	if out.err == errNotDue { //nolint:errorlint // the sentinel itself: a wrapped "nothing on this PC" must still be named below
		// Paced group between its periods: nothing to say in this sample, not missing and not absent.
		return false
	}
	if errors.Is(out.err, errNotApplicable) {
		// Not tried and failed: this PC has nothing for the group. Say so in the sample, by the group's fixed name (BL-1230).
		s.Absent = append(s.Absent, name)
		return false
	}
	if name == "events" && out.err == nil && isNilPayload(out.v) {
		// No new Windows events is a successful read with nothing to say, not a missing group.
		return false
	}
	if out.dur > c.slowDur {
		c.slowName, c.slowDur = name, out.dur
	}
	if out.err != nil || isNilPayload(out.v) {
		s.Missing = append(s.Missing, name)
		outcome := "empty"
		if out.err != nil {
			outcome = "error"
		}
		gt := groupTime{Name: name, Dur: out.dur, Outcome: outcome}
		if out.err == nil {
			gt.Reason = emptyReasonOf(g)
		}
		c.gt = append(c.gt, gt)
		return false
	}
	if out.dur >= diagGroupMin {
		c.gt = append(c.gt, groupTime{Name: name, Dur: out.dur, Outcome: "ok"})
	}
	w.produced = true
	applyGroup(s, name, out.v)
	if sh, ok := out.v.(*SQLHostGroup); ok {
		// An instance that could not be read while another could: named by its label, never the provider's text.
		for _, inst := range sh.unreadable {
			s.Missing = append(s.Missing, name+":"+inst)
		}
	}
	if name == "events" && s.Events != nil && s.Events.Truncated {
		c.mark(throttleReadCap, name)
	}
	if name == "iisLog" && s.IISLog != nil && s.IISLog.ReadCapped {
		c.mark(throttleReadCap, name)
	}
	return true
}

func (c *groupCollector) mark(reason throttleReason, group string) {
	c.marks = append(c.marks, throttleMark{reason: reason, group: group})
}

func isNilPayload(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface:
		return rv.IsNil()
	default:
		return false
	}
}

// Never close a source while its worker is inside a native read.
func (c *groupCollector) Close() error {
	deadline := time.Now().Add(groupCloseGrace)
	c.innerW.wait(time.Until(deadline))
	var err error
	if !c.innerW.busy {
		err = c.inner.Close()
	}
	for i, g := range c.groups {
		w := &c.slots[i]
		w.wait(time.Until(deadline))
		if !w.busy {
			if cl, ok := g.(io.Closer); ok {
				if cerr := cl.Close(); cerr != nil && err == nil {
					err = cerr
				}
			}
		}
	}
	return err
}

// restartsGroup holds the restart and install events the what-changed list merges in.
const restartsGroup = "events"
