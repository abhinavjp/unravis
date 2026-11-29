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
	case hostGroup, "diskCpu", "memPressure", "iis", "redis", "sqlHost":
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
func (w *workerSlot) wait(limit time.Duration) {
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
	c.marks, c.gt = c.marks[:0], c.gt[:0]
	c.groupsDur, c.hostDur, c.slowName, c.slowDur = 0, 0, "", 0
	clockBack := !c.last.IsZero() && now.Before(c.last)
	c.last = now

	host := &c.innerW
	host.thisRound = false
	host.wait(0)
	if !host.busy && !host.ready {
		host.start(now, func() (any, error) {
			if gate != nil {
				gate.resolve(now)
			}
			return c.inner.Collect(now)
		})
		host.wait(min(hostSerialWait, time.Until(deadline)/time.Duration(len(c.groups)+1)))
	}
	if host.ready && host.out.err != nil {
		out := host.take()
		c.hostDur = out.dur
		return Sample{}, out.err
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
		switch {
		case now.Before(w.retry) && !coreTier(name):
			skipped = append(skipped, name)
			c.mark(throttleFailing, name)
			c.gt = append(c.gt, groupTime{Name: name, Outcome: "skipped"})
		case c.ownSkip(g, now, w.last):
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
			w.wait(min(groupSerialWait, time.Until(deadline)/time.Duration(len(c.groups)-i)))
		}
	}

	var s Sample
	var hostErr error
	if host.thisRound {
		host.wait(time.Until(deadline))
	} else {
		host.wait(0)
	}
	if host.ready {
		out := host.take()
		c.hostDur = out.dur
		hostErr = out.err
		if hostErr == nil {
			s, _ = out.v.(Sample)
		}
	} else {
		hostErr = errHostBusy
		c.mark(throttleStillRunning, hostGroup)
		s.Missing = append(s.Missing, MissingHostBusy)
	}
	s.Missing = append(s.Missing, skipped...)
	groupRead := false
	for i, g := range c.groups {
		w := &c.slots[i]
		if w.thisRound {
			w.wait(time.Until(deadline))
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
	if hostErr != nil && (!errors.Is(hostErr, errHostBusy) || !groupRead) {
		return Sample{}, hostErr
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
	if errors.Is(out.err, errNotApplicable) {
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
		c.gt = append(c.gt, groupTime{Name: name, Dur: out.dur, Outcome: outcome})
		return false
	}
	if out.dur >= diagGroupMin {
		c.gt = append(c.gt, groupTime{Name: name, Dur: out.dur, Outcome: "ok"})
	}
	applyGroup(s, name, out.v)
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
