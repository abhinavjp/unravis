package blackbox

import (
	"strconv"
	"strings"
	"time"
)

// A scheduled marker (EventScheduled) says a group is read slower than the snapshot interval on purpose, so a gap
// between its readings is not a fault. It is not a throttle: nothing is held back under pressure. The detail is the
// fixed format "<group>:<seconds>", checked by parseScheduledDetail, and never carries free text.
// See docs/blackbox/SCHEDULED-CADENCE.md.

const (
	// scheduledMarkEvery is the longest a group goes between two scheduled markers while its cadence is unchanged.
	scheduledMarkEvery = time.Hour
	// scheduledMaxSeconds is the largest cadence a marker can state (one day).
	scheduledMaxSeconds = 86400
	// maxScheduledEvents keeps the scheduled markers from using up the manifest's event window: past this many, the
	// oldest scheduled marker goes first, so older rare events (a clock jump, a repaired file) stay.
	maxScheduledEvents = 60
)

// scheduledMark is one group's declared cadence, in whole seconds.
type scheduledMark struct {
	group   string
	seconds int
}

func (m scheduledMark) detail() string { return m.group + ":" + strconv.Itoa(m.seconds) }

// parseScheduledDetail accepts only "<group>:<seconds>": a group of one to 32 letters or digits and a canonical
// positive integer up to 86400 (no sign, no leading zero, no spaces).
func parseScheduledDetail(detail string) (scheduledMark, bool) {
	group, secs, ok := strings.Cut(detail, ":")
	if !ok || !validGroupName(group) || secs == "" || len(secs) > 5 || secs[0] == '0' {
		return scheduledMark{}, false
	}
	for _, c := range secs {
		if c < '0' || c > '9' {
			return scheduledMark{}, false
		}
	}
	n, err := strconv.Atoi(secs)
	if err != nil || n < 1 || n > scheduledMaxSeconds {
		return scheduledMark{}, false
	}
	return scheduledMark{group: group, seconds: n}, true
}

// cadenceGroup is implemented by a group that is read slower than the snapshot interval on purpose.
type cadenceGroup interface{ declaredCadence() time.Duration }

// cadenceActiveGroup is implemented by a group that can say it is really reading (for example SQL Server found) even
// when its reads come back quiet, so a quiet but present source still gets its marker.
type cadenceActiveGroup interface{ cadenceActive() bool }

func cadenceOf(g Group) time.Duration {
	if c, ok := g.(cadenceGroup); ok {
		return c.declaredCadence()
	}
	return 0
}

func cadenceActiveOf(g Group) bool {
	if c, ok := g.(cadenceActiveGroup); ok {
		return c.cadenceActive()
	}
	return false
}

func (g *everyGroup) declaredCadence() time.Duration { return g.every }
func (g *everyGroup) cadenceActive() bool            { return cadenceActiveOf(g.inner) }

func (t *trackedGroup) declaredCadence() time.Duration { return cadenceOf(t.inner) }
func (t *trackedGroup) cadenceActive() bool            { return cadenceActiveOf(t.inner) }

// The placeholder knows nothing until its real group is built. Only the tick goroutine asks, and only while the
// group's slot is idle, so reading real is ordered after the worker that wrote it.
func (g *lazyGroup) declaredCadence() time.Duration {
	if g.real == nil {
		return 0
	}
	return cadenceOf(g.real)
}

func (g *lazyGroup) cadenceActive() bool {
	if g.real == nil {
		return false
	}
	return cadenceActiveOf(g.real)
}

func (g *sqlLogGroup) declaredCadence() time.Duration { return sqlLogPollEvery }
func (g *sqlLogGroup) cadenceActive() bool            { return g.active.Load() }

// ScheduledMarks is the last pass's scheduled-cadence offers. The slice is reused.
func (c *groupCollector) ScheduledMarks() []scheduledMark { return c.scheduled }

func (g *processChangeGate) ScheduledMarks() []scheduledMark {
	if c, ok := g.inner.(*groupCollector); ok {
		return c.ScheduledMarks()
	}
	return nil
}

// offerScheduled lists the groups whose declared cadence is slower than the snapshot interval and that are really
// reading on this host. Core-tier groups never offer. A group that has not produced a real sample in this run offers
// nothing, so a host without the source never claims it is read on a schedule.
func (c *groupCollector) offerScheduled() {
	c.scheduled = c.scheduled[:0]
	for i, g := range c.groups {
		w := &c.slots[i]
		if w.busy {
			continue // a worker may still be writing its group's state
		}
		name := g.Name()
		if coreTier(name) {
			continue
		}
		cadence := cadenceOf(g)
		if cadence <= c.base || (!w.produced && !cadenceActiveOf(g)) || dormantNow(g) {
			continue
		}
		if secs := int(cadence / time.Second); secs >= 1 && secs <= scheduledMaxSeconds {
			c.scheduled = append(c.scheduled, scheduledMark{group: name, seconds: secs})
		}
	}
}

// scheduledSeen is the last scheduled marker written for a group.
type scheduledSeen struct {
	t       time.Time
	seconds int
}

// recordScheduled writes one marker per group on its first offer after a start, again when its declared seconds
// change, and then at most once per scheduledMarkEvery. It rewrites the manifest at most once per call and nothing
// on a held-back round. Markers still in the manifest seed the limiter after a restart. A negative delta (the clock
// stepped back, or a restart seeded the limiter from a future-dated marker) is due.
func (s *Store) recordScheduled(now time.Time, marks []scheduledMark) {
	if len(marks) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastScheduled == nil {
		s.lastScheduled = make(map[string]scheduledSeen)
		for _, event := range s.m.Events {
			if event.Kind != EventScheduled {
				continue
			}
			if mark, ok := parseScheduledDetail(event.Detail); ok && event.T.After(s.lastScheduled[mark.group].t) {
				s.lastScheduled[mark.group] = scheduledSeen{t: event.T, seconds: mark.seconds}
			}
		}
	}
	wrote := false
	for _, mark := range marks {
		if last, ok := s.lastScheduled[mark.group]; ok && last.seconds == mark.seconds {
			if d := now.Sub(last.t); d >= 0 && d < scheduledMarkEvery {
				continue
			}
		}
		s.lastScheduled[mark.group] = scheduledSeen{t: now, seconds: mark.seconds}
		s.makeRoomForScheduledLocked()
		s.event(now, EventScheduled, mark.detail())
		wrote = true
	}
	if wrote {
		_ = s.writeManifestLocked(false)
	}
}

// makeRoomForScheduledLocked is called before a scheduled marker is appended. It keeps the markers within
// maxScheduledEvents and, when the event window is already full, drops the oldest scheduled marker instead of letting
// the window trim drop the oldest event of any kind (which could be a rare one).
func (s *Store) makeRoomForScheduledLocked() {
	n := 0
	for _, e := range s.m.Events {
		if e.Kind == EventScheduled {
			n++
		}
	}
	drop := n - (maxScheduledEvents - 1)
	if len(s.m.Events)-drop >= maxEvents && n > drop {
		drop++
	}
	if drop <= 0 {
		return
	}
	kept := s.m.Events[:0]
	for _, e := range s.m.Events {
		if e.Kind == EventScheduled && drop > 0 {
			drop--
			continue
		}
		kept = append(kept, e)
	}
	s.m.Events = kept
}
