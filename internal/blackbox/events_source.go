package blackbox

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Persistent event subscriptions. The first design ran an EvtQuery with a
// record-ID filter every round, and the event service evaluated that filter by
// scanning the whole log: 6.4 to 6.7 s of its work per round on BG-SRV-UK-01
// (System + Application, every 15 s). One pull-mode subscription per channel,
// held open between rounds, does that filtering as events are written, so a
// round only drains what is already queued.
//
// Budget: an idle round is one non-blocking read per channel and no log scan.
// Enforced by TestEventsIdleRoundIsOneReadPerChannel. The native calls live
// behind eventSource (events_windows.go); everything here is plain Go and runs
// under test with a fake.

// eventsPullBatch is the most records one native read takes off a subscription.
const eventsPullBatch = 64

// errSubscribedFromNow is returned by resubscribeAfter when the bookmark could
// not be used and the subscription now starts at the end of the log. The source
// is usable; events written between the bookmark and now are not delivered.
var errSubscribedFromNow = errors.New("event subscription restarted at the end of the log")

var errEventsClosed = errors.New("event subscriptions are closed")

// eventFetch is one record taken off a subscription. readable=false means it was
// fetched but could not be rendered; ev.RecordID is still set when known, so the
// cursor can pass it.
type eventFetch struct {
	ev       rawEvent
	readable bool
}

// eventSource is one channel's open subscription.
//
// next takes at most max (<=eventsPullBatch) queued records without blocking and
// returns none when nothing is queued. Records already fetched when an error
// happens are returned with it. newestID reads the newest record ID in the
// channel (the log-clear probe); ok=false on any failure. resubscribeAfter
// re-creates the subscription so that it delivers every record after record id
// again (id==0: every record after the position the source first opened at). It
// returns nil only when it can replay that way. It returns errSubscribedFromNow
// when it had to start at the end of the log instead (the position was gone, or
// unknown), so records may have been missed.
// close releases every native handle and is safe to call twice.
type eventSource interface {
	next(max int) ([]eventFetch, error)
	newestID() (uint64, bool)
	resubscribeAfter(id uint64) error
	close()
}

// eventChannelState is one channel's subscription plus what the reader holds for
// it between rounds.
type eventChannelState struct {
	src    eventSource
	buf    []eventFetch // taken off the subscription, not yet acknowledged
	broken bool         // the last read failed: re-create before the next read
	gap    uint64       // records possibly lost by a restart at the end of the log
}

// trimAcked drops the buffered records up to and including the acknowledged
// cursor. The recorder acknowledges a batch only after it is stored (W6-06), so
// until then the records stay here and a failed round on another channel does
// not lose them.
func (st *eventChannelState) trimAcked(afterID uint64) {
	if afterID == 0 {
		return
	}
	for i := len(st.buf) - 1; i >= 0; i-- {
		if st.buf[i].ev.RecordID == afterID {
			st.buf = append(st.buf[:0], st.buf[i+1:]...)
			return
		}
	}
}

// eventSubscriptions owns one lazily opened subscription per channel and serves
// them through the eventChannelQuery signature.
type eventSubscriptions struct {
	mu     sync.Mutex
	open   func(channel uint8) (eventSource, error)
	ch     [2]eventChannelState
	closed bool
}

func newEventSubscriptions(open func(channel uint8) (eventSource, error)) *eventSubscriptions {
	return &eventSubscriptions{open: open}
}

// query is an eventChannelQuery over the subscriptions. afterID is the last
// ACKNOWLEDGED record ID of the channel; it is the resume point if the
// subscription has to be re-created. At most one re-create is tried per call and
// a failure is returned for the round, so a persistent fault never loops.
func (s *eventSubscriptions) query(channel uint8, afterID uint64, _ time.Time, budget int, deadline time.Time) (eventChannelRead, error) {
	res := eventChannelRead{lastID: afterID}
	if budget <= 0 {
		return res, nil
	}
	idx := int(channel) - 1
	if idx < 0 || idx >= len(s.ch) {
		return res, fmt.Errorf("unknown event channel %d", channel)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return res, errEventsClosed
	}
	st := &s.ch[idx]
	st.trimAcked(afterID)

	switch {
	case st.src == nil:
		src, err := s.open(channel) // first read: from the end of the log, no backfill
		if err != nil {
			return res, err
		}
		st.src = src
	case st.broken:
		err := st.src.resubscribeAfter(afterID)
		switch {
		case err == nil:
			// The subscription replays everything after the last acknowledged
			// record (or after its opening position when none is), so what is
			// buffered comes again: drop it.
			st.buf = nil
			st.broken = false
		case errors.Is(err, errSubscribedFromNow):
			// Restarted at the end of the log: the buffer is not replayed, keep it.
			st.broken = false
			st.gap = afterID
			if st.gap == 0 {
				st.gap = 1 // nothing acknowledged yet: loss is possible, count unknown
			}
		default:
			return res, err
		}
	}

	served := len(st.buf)
	if served > budget {
		served = budget
	}
	for served < budget {
		if time.Now().After(deadline) {
			res.truncated = true // cooperative elapsed-work budget (W6-02)
			break
		}
		n := budget - served
		if n > eventsPullBatch {
			n = eventsPullBatch
		}
		got, err := st.src.next(n)
		st.buf = append(st.buf, got...)
		served += len(got)
		if err != nil {
			st.broken = true
			return res, err
		}
		if len(got) < n {
			break // nothing more queued
		}
	}
	if served >= budget {
		res.truncated = true // budget used by full batches: backlog may remain
	}

	var lastServed uint64
	idless := 0
	cleared := false
	for _, f := range st.buf[:served] {
		res.attempted++
		if f.ev.RecordID != 0 {
			lastServed = f.ev.RecordID
			if afterID > 0 && f.ev.RecordID < afterID {
				cleared = true // an ID below the cursor: the log was cleared and IDs restarted
			}
		} else {
			idless++
		}
		if f.readable {
			res.rows = append(res.rows, f.ev)
		} else {
			res.failed++
		}
	}
	if lastServed != 0 {
		res.lastID = lastServed
	}
	if idless > 0 {
		// Records without a usable ID cannot be matched to an acknowledgement:
		// let them go rather than serve (and count) them again.
		kept := st.buf[:0]
		for i, f := range st.buf {
			if i < served && f.ev.RecordID == 0 {
				continue
			}
			kept = append(kept, f)
		}
		st.buf = kept
	}
	if cleared {
		res.reset, res.lost = true, afterID
	}

	// Log clear: a round that fetched nothing while the cursor is above zero may
	// mean record IDs restarted. One newest-record read decides. The subscription
	// normally survives a clear and is kept.
	if afterID > 0 && served == 0 && st.gap == 0 {
		if newest, ok := st.src.newestID(); ok && newest < afterID {
			res.reset, res.lost = true, afterID
			res.lastID = 0
		}
	}
	if st.gap > 0 {
		res.reset, res.lost = true, st.gap
		res.lastID = lastServed
		st.gap = 0
	}
	return res, nil
}

// Close closes every open source once and makes later reads fail. Safe to call
// twice.
func (s *eventSubscriptions) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	for i := range s.ch {
		if src := s.ch[i].src; src != nil {
			src.close()
		}
		s.ch[i] = eventChannelState{}
	}
	return nil
}
