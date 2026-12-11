package server

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/statuscards"
)

const (
	restartApply    = "apply"
	restartUpdate   = "update"
	restartStart    = "start"
	restartStop     = "stop"
	restartLevel    = "level"
	restartHandover = "keeper-handover"
	restartService  = "service-restart"
	restartExpiry   = 5 * time.Minute
)

// restartState has one writer at a time (the action holding pcMu). Status
// readers can observe recovery independently of the elevated helper.
type restartState struct {
	mu                 sync.Mutex
	now                func() time.Time
	active, awaiting   *statuscards.Restarting
	generation         uint64
	recovered, sawDown bool
	lastID, lastRun    string
	lastFacts          *bbFacts
	lastPC             *bbThisPC
}

func (s *restartState) clock() time.Time {
	if s.now == nil {
		return time.Now()
	}
	return s.now()
}

func (s *restartState) Begin(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	s.active = &statuscards.Restarting{Since: s.clock().UTC(), Reason: reason, GraceSeconds: statuscards.RestartGraceSeconds}
	s.awaiting = nil
	s.recovered, s.sawDown = false, false
}

func (s *restartState) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = nil
}

// expectReading bridges the interval between SCM reporting Running and the
// first status read. Only a helper that reports starting the recorder can
// leave this follow-up behind when its action marker is cleared.
func (s *restartState) expectReading() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil && !s.recovered && s.clock().Sub(s.active.Since) < restartExpiry {
		next := *s.active
		next.WaitingForWindows = false
		s.awaiting = &next
	}
}

func (s *restartState) windows(waiting bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil {
		s.active.WaitingForWindows = waiting
	}
}

func (s *restartState) markerLocked() *statuscards.Restarting {
	m := s.active
	if m == nil {
		m = s.awaiting
	}
	if m == nil || s.recovered {
		return nil
	}
	elapsed := s.clock().Sub(m.Since)
	if elapsed >= restartExpiry {
		s.active, s.awaiting = nil, nil
		return nil
	}
	out := *m
	out.ElapsedSeconds = int(max(0, elapsed) / time.Second)
	return &out
}

func (s *restartState) snapshot() (*statuscards.Restarting, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.markerLocked(), s.generation
}

func (b *blackboxHub) beginRestart(ctx context.Context, reason string) context.Context {
	b.restart.Begin(reason)
	return blackbox.WithWindowsPermissionObserver(ctx, b.restart.windows)
}

type bbRestartStatus struct {
	Restarting  *statuscards.Restarting `json:"restarting,omitempty"`
	RestartNote string                  `json:"restartNote,omitempty"`
}

// statusItem is the status-only read. Series, diagnostics and other reads
// keep their own failure semantics.
func (b *blackboxHub) statusItem(ctx context.Context, e bbsaved.Entry, found *blackbox.LocalFound) bbItem {
	_, generation := b.restart.snapshot()
	l := b.lookEntry(ctx, e, found)
	return b.restartStatus(b.item(e, l), l, generation)
}

func (b *blackboxHub) restartStatus(it bbItem, l bbLook, generation uint64) bbItem {
	if !it.ThisPC {
		return it
	}
	s := &b.restart
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.markerLocked()
	if l.State.State == blackbox.SNotPlaced {
		// A service that is not installed is not restarting: a removal behind
		// the app's back must not leave a neutral card for five minutes.
		return it
	}
	var readErr *blackbox.ReadError
	unreachable := errors.As(l.Err, &readErr) && readErr.Kind == blackbox.ReadUnreachable
	offline := unreachable || l.State.State == blackbox.SStopped
	if l.Reading != nil && !offline && generation == s.generation {
		run := ""
		if runs := l.Reading.Manifest.Runs; len(runs) != 0 {
			run = runs[len(runs)-1].ID
		}
		// While the permission window is up, or before the helper has done
		// anything, the old recorder can still answer: a good read alone is not
		// a recovery (BL-1049). Recovery needs a poll that saw the outage, a
		// start reported by the helper, or a changed run id.
		if m != nil && m.Reason != restartStop && !m.WaitingForWindows &&
			(s.sawDown || s.awaiting != nil || (run != "" && s.lastRun != "" && run != s.lastRun)) {
			s.recovered, s.awaiting = true, nil
			m = nil
			it.RestartNote = statuscards.RestartedMessage
		}
		s.lastID, s.lastFacts, s.lastRun = it.ID, it.Facts, run
	}
	if m == nil {
		return it
	}
	it.Restarting = m
	if offline && m.ElapsedSeconds >= m.GraceSeconds {
		it.State = blackbox.StateInfo{State: blackbox.SUnreachable, Label: "Unreachable", Tone: blackbox.ToneBad,
			Readiness: blackbox.WordCannotTestYet, Detail: statuscards.RestartUnreachable}
		it.StateReason = ""
	} else if offline || m.WaitingForWindows {
		if offline && generation == s.generation {
			s.sawDown = true
		}
		it.State = blackbox.StateInfo{State: statuscards.StateRestarting, Label: statuscards.RestartHeadline, Tone: blackbox.ToneIdle,
			Readiness: blackbox.WordPartlyReady, Detail: m.Message()}
		it.StateReason = ""
		if it.Facts == nil && s.lastID == it.ID {
			it.Facts = s.lastFacts
		}
	}
	return it
}

// statusPC preserves the databases' last reported states through the outage.
// The recorder facts are kept separately, keyed by the local list entry.
func (b *blackboxHub) statusPC(ctx context.Context, pc bbThisPC, item *bbItem) bbThisPC {
	if item != nil && item.State.State == statuscards.StateRestarting {
		b.restart.mu.Lock()
		defer b.restart.mu.Unlock()
		if b.restart.lastID == item.ID && b.restart.lastPC != nil {
			return *b.restart.lastPC
		}
		return pc
	}
	b.fillSQL(ctx, &pc)
	b.fillRedis(ctx, &pc)
	b.fillMongo(ctx, &pc)
	if item != nil && item.Facts != nil && item.State.State != blackbox.SStopped {
		b.restart.mu.Lock()
		if b.restart.lastFacts == item.Facts {
			b.restart.lastPC = &pc
		}
		b.restart.mu.Unlock()
	}
	return pc
}

func bbRestartCards(it bbItem, pc bbThisPC) (*statuscards.Headline, []statuscards.Card) {
	data, err := json.Marshal(struct {
		Item bbItem
		PC   bbThisPC
	}{it, pc})
	var input struct {
		Item statuscards.Item
		PC   statuscards.ThisPC
	}
	if err != nil || json.Unmarshal(data, &input) != nil {
		return nil, nil
	}
	cards := statuscards.Build(input.Item, input.PC)
	head := statuscards.HeadlineOf(cards, input.Item)
	return &head, cards
}
