package blackbox

import (
	"strings"
	"time"
)

type throttleReason string

const (
	throttleOwnCPU       throttleReason = "own-cpu"
	throttleOwnHeap      throttleReason = "own-heap"
	throttleOwnPrivate   throttleReason = "own-private"
	throttleStillRunning throttleReason = "still-running"
	throttleFailing      throttleReason = "failing"
	throttleReadCap      throttleReason = "read-cap"
	throttleMarkEvery                   = 10 * time.Minute
)

func (r throttleReason) ownUsage() bool {
	switch r {
	case throttleOwnCPU, throttleOwnHeap, throttleOwnPrivate:
		return true
	default:
		return false
	}
}

type throttleMark struct {
	reason throttleReason
	group  string
}

func (m throttleMark) detail() string { return string(m.reason) + ":" + m.group }

// validGroupName is the shared rule for a group name inside a marker detail: one to 32 letters or digits, so the
// detail can never carry free text.
func validGroupName(group string) bool {
	if group == "" || len(group) > 32 {
		return false
	}
	for _, c := range group {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

func parseThrottleDetail(detail string) (throttleMark, bool) {
	word, group, ok := strings.Cut(detail, ":")
	reason := throttleReason(word)
	if !ok || !validGroupName(group) {
		return throttleMark{}, false
	}
	switch reason {
	case throttleReadCap:
		if group != "events" && group != "iisLog" {
			return throttleMark{}, false
		}
	case throttleStillRunning, throttleFailing, throttleOwnCPU, throttleOwnHeap, throttleOwnPrivate:
	default:
		return throttleMark{}, false
	}
	return throttleMark{reason: reason, group: group}, true
}

// Record a batch with one manifest rewrite at most. Prior markers still in the
// manifest seed the limiter after a restart.
func (s *Store) recordThrottled(now time.Time, marks []throttleMark) {
	if len(marks) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastThrottle == nil {
		s.lastThrottle = make(map[throttleMark]time.Time)
		for _, event := range s.m.Events {
			if event.Kind == EventThrottled {
				if mark, ok := parseThrottleDetail(event.Detail); ok && event.T.After(s.lastThrottle[mark]) {
					s.lastThrottle[mark] = event.T
				}
			}
		}
	}
	wrote := false
	for _, mark := range marks {
		// A negative delta (the clock stepped back, or a restart seeded the
		// limiter from a future-dated event) is due: the marker is written.
		if last, ok := s.lastThrottle[mark]; ok {
			if d := now.Sub(last); d >= 0 && d < throttleMarkEvery {
				continue
			}
		}
		s.lastThrottle[mark] = now
		s.event(now, EventThrottled, mark.detail())
		wrote = true
	}
	if wrote {
		_ = s.writeManifestLocked(false)
	}
}
