package blackbox

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"syscall"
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

// errEventsQueryInvalid and errEventsXMLMalformed are the event service's refusals of a query (ERROR_EVT_INVALID_QUERY,
// ERROR_EVT_MALFORMED_XML_TEXT in winerror.h). Kept as numbers here so the fallback runs under test off Windows.
const (
	errEventsQueryInvalid = syscall.Errno(15001)
	errEventsXMLMalformed = syscall.Errno(15008)
)

// eventsQueryRefused reports whether err is the event service refusing the query itself (not access, not a missing log).
func eventsQueryRefused(err error) bool {
	return errors.Is(err, errEventsQueryInvalid) || errors.Is(err, errEventsXMLMalformed)
}

// eventsOpenWithFallback opens a channel in the designed structured query and, only while the event service refuses the query,
// in each fallback form in turn (eventsQueryForms, R-10). Any other error, or a refusal of the last form, is returned as it is,
// so the group still reports the failure. When a fallback form opens, note (if set) records it in the manifest with the fixed
// detail "<form>:<channel>", for example "flat:1". The source keeps its form for every later re-subscribe.
func eventsOpenWithFallback(open func(channel uint8, form eventsQueryForm) (eventSource, error), note func(kind, detail string)) func(uint8) (eventSource, error) {
	return func(channel uint8) (eventSource, error) {
		var err error
		for _, form := range eventsQueryForms {
			var src eventSource
			src, err = open(channel, form)
			if err == nil {
				if form != eventsQueryStructured && note != nil {
					note(EventEventsQueryFallback, form.code()+":"+strconv.Itoa(int(channel)))
				}
				return src, nil
			}
			if !eventsQueryRefused(err) {
				return nil, err
			}
		}
		return nil, err
	}
}

// eventChannelState is one channel's subscription plus what the reader holds for
// it between rounds.
type eventChannelState struct {
	src    eventSource
	buf    []eventFetch // taken off the subscription, not yet acknowledged
	served int          // prefix included in the last successful query
	broken bool         // the last read failed: re-create before the next read
	gap    uint64       // records possibly lost by a log clear or tail restart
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
func (s *eventSubscriptions) query(channel uint8, afterID uint64, _ time.Time, budget int) (eventChannelRead, error) {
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

	served := min(len(st.buf), budget)
	for served < budget {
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
	cleared := false
	for _, f := range st.buf[:served] {
		res.attempted++
		if f.ev.RecordID != 0 {
			lastServed = f.ev.RecordID
			if afterID > 0 && f.ev.RecordID < afterID {
				cleared = true // an ID below the cursor: the log was cleared and IDs restarted
			}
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
	if cleared {
		res.reset, res.lost = true, afterID
	}

	// Log clear: a round that fetched nothing while the cursor is above zero may
	// mean record IDs restarted. One newest-record read decides. The subscription
	// normally survives a clear and is kept.
	if afterID > 0 && served == 0 && st.gap == 0 {
		if newest, ok := st.src.newestID(); ok && newest < afterID {
			st.gap = afterID
		}
	}
	if st.gap > 0 {
		res.reset, res.lost = true, st.gap
		res.lastID = lastServed
	}
	st.served = served
	return res, nil
}

// ack drops the prefixes included in the stored batch, even if their last
// record IDs were absent or unchanged. A failed round keeps both buffers and
// their loss markers for the retry.
func (s *eventSubscriptions) ack() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.ch {
		st := &s.ch[i]
		n := copy(st.buf, st.buf[st.served:])
		clear(st.buf[n:])
		st.buf = st.buf[:n]
		st.served, st.gap = 0, 0
	}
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
