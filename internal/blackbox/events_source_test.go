package blackbox

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Subscription reader tests: a fake eventSource per channel stands in for the
// native subscription, so nothing here touches the host's real event log.

// fakeSubscription models one open subscription: records are delivered once, in
// order, from pos. Counters record every call the reader makes.
type fakeSubscription struct {
	records    []rawEvent
	pos        int
	unreadable map[uint64]bool

	failNext   error  // returned once by the next read, no records
	partialErr error  // returned once WITH the records that read fetched
	resubErr   error  // returned by every resubscribeAfter while set
	stale      bool   // resubscribeAfter starts at the end of the log
	originID   uint64 // id==0 replays the records after this one (the source's opening position)

	nextCalls, newestCalls, resubCalls, closeCalls int
	maxPull                                        int
	resubArgs                                      []uint64
	delivered                                      map[uint64]int
}

func (f *fakeSubscription) next(limit int) ([]eventFetch, error) {
	f.nextCalls++
	f.maxPull = max(f.maxPull, limit)
	if f.failNext != nil {
		err := f.failNext
		f.failNext = nil
		return nil, err
	}
	var out []eventFetch
	for len(out) < limit && f.pos < len(f.records) {
		r := f.records[f.pos]
		f.pos++
		if f.delivered == nil {
			f.delivered = map[uint64]int{}
		}
		f.delivered[r.RecordID]++
		out = append(out, eventFetch{ev: r, readable: !f.unreadable[r.RecordID]})
	}
	if f.partialErr != nil {
		err := f.partialErr
		f.partialErr = nil
		return out, err
	}
	return out, nil
}

func (f *fakeSubscription) newestID() (uint64, bool) {
	f.newestCalls++
	if len(f.records) == 0 {
		return 0, false
	}
	return f.records[len(f.records)-1].RecordID, true
}

func (f *fakeSubscription) resubscribeAfter(id uint64) error {
	f.resubCalls++
	f.resubArgs = append(f.resubArgs, id)
	if f.resubErr != nil {
		return f.resubErr
	}
	if f.stale {
		f.pos = len(f.records)
		return errSubscribedFromNow
	}
	if id == 0 {
		id = f.originID // nothing acknowledged: replay from the opening position
	}
	f.pos = 0
	for f.pos < len(f.records) && f.records[f.pos].RecordID <= id {
		f.pos++
	}
	return nil
}

func (f *fakeSubscription) close() { f.closeCalls++ }

// add appends records with ascending IDs after the current newest.
func (f *fakeSubscription) add(channel uint8, n int, t time.Time) {
	last := uint64(0)
	if len(f.records) > 0 {
		last = f.records[len(f.records)-1].RecordID
	}
	for i := 1; i <= n; i++ {
		f.records = append(f.records, ev(channel, last+uint64(i), 51, 3, t.Add(time.Duration(len(f.records)+1)*time.Second)))
	}
}

// subsGroup builds a group over fake subscriptions (index 0 System, 1 Application).
func subsGroup(sys, app *fakeSubscription) (*eventsGroup, *eventSubscriptions) {
	subs := newEventSubscriptions(func(channel uint8) (eventSource, error) {
		if channel == 1 {
			return sys, nil
		}
		return app, nil
	})
	return &eventsGroup{query: subs.query, subs: subs}, subs
}

func eventCount(eg *EventsGroup) (n uint32) {
	for _, e := range eg.Events {
		n += e.Count
	}
	return n
}

// Budget: an idle round is one non-blocking read per channel and no log scan.
// With the cursor at zero it makes no log-clear probe and no re-create either.
func TestEventsIdleRoundIsOneReadPerChannel(t *testing.T) {
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	g, _ := subsGroup(sys, app)
	const rounds = 50
	now := time.Unix(1000, 0)
	for i := 0; i < rounds; i++ {
		v, err := g.Collect(now.Add(time.Duration(i)*15*time.Second), 15)
		if err != nil || v != nil {
			t.Fatalf("round %d = (%+v, %v), want (nil, nil)", i, v, err)
		}
	}
	if got := sys.nextCalls + app.nextCalls; got != rounds*2 {
		t.Fatalf("next calls = %d, want %d (one non-blocking read per channel per round)", got, rounds*2)
	}
	if sys.resubCalls+app.resubCalls != 0 || sys.newestCalls+app.newestCalls != 0 {
		t.Fatalf("idle rounds re-created %d and probed %d times, want 0 and 0",
			sys.resubCalls+app.resubCalls, sys.newestCalls+app.newestCalls)
	}
}

// A burst larger than the per-round budget is delivered across rounds, labelled
// truncated until drained, with no record lost or delivered twice.
func TestEventsBurstAcrossRoundsNoLossNoDuplicate(t *testing.T) {
	now := time.Unix(2000, 0)
	sources := [2]*fakeSubscription{{}, {}}
	bursts := [2]int{700, 540}
	for i, src := range sources {
		src.add(uint8(i+1), bursts[i], now)
	}
	g, _ := subsGroup(sources[0], sources[1])

	wantRounds := [][2]uint32{{128, 128}, {128, 128}, {128, 128}, {128, 128}, {128, 28}, {60, 0}}
	for i, want := range wantRounds {
		v, err := g.Collect(now.Add(time.Duration(i)*15*time.Second), 15)
		if err != nil || v == nil {
			t.Fatalf("round %d = (%v, %v), want event batch", i, v, err)
		}
		eg := v.(*EventsGroup)
		var got [2]uint32
		for _, e := range eg.Events {
			got[e.Channel-1] += e.Count
		}
		wantTruncated := i < len(wantRounds)-1
		if got != want || eg.Truncated != wantTruncated {
			t.Fatalf("round %d: counts=%v truncated=%t, want %v and %t", i, got, eg.Truncated, want, wantTruncated)
		}
		eg.Ack()
	}
	if v, err := g.Collect(now.Add(time.Duration(len(wantRounds))*15*time.Second), 15); err != nil || v != nil {
		t.Fatalf("after draining: (%v, %v), want (nil, nil)", v, err)
	}
	for i, src := range sources {
		for id := uint64(1); id <= uint64(bursts[i]); id++ { // #nosec G115 -- small test constants
			if n := src.delivered[id]; n != 1 {
				t.Fatalf("channel %d record %d read %d times, want 1", i+1, id, n)
			}
		}
		if got := g.committed.load().ch[i]; got != uint64(bursts[i]) { // #nosec G115 -- small test constants
			t.Fatalf("channel %d cursor = %d, want %d", i+1, got, bursts[i])
		}
	}
}

// A batch that is not acknowledged is re-emitted and the subscription is not
// read again; after Ack the next read continues where the subscription left off.
func TestEventsUnackedBatchNotReadAgain(t *testing.T) {
	now := time.Unix(3000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 3, now)
	g, _ := subsGroup(sys, app)

	v1, err := g.Collect(now, 15)
	if err != nil || v1 == nil {
		t.Fatalf("first round = (%v, %v)", v1, err)
	}
	reads := sys.nextCalls + app.nextCalls
	v2, err := g.Collect(now.Add(15*time.Second), 15)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v2.(*EventsGroup).Events, v1.(*EventsGroup).Events) {
		t.Fatalf("unacked batch not re-emitted: %+v vs %+v", v2.(*EventsGroup).Events, v1.(*EventsGroup).Events)
	}
	if got := sys.nextCalls + app.nextCalls; got != reads {
		t.Fatalf("subscription read %d more times while a batch was unacknowledged, want 0", got-reads)
	}

	v1.(*EventsGroup).Ack()
	sys.add(1, 2, now.Add(time.Minute))
	v3, err := g.Collect(now.Add(30*time.Second), 15)
	if err != nil || v3 == nil {
		t.Fatalf("round after ack = (%v, %v)", v3, err)
	}
	if n := eventCount(v3.(*EventsGroup)); n != 2 {
		t.Fatalf("round after ack delivered %d events, want only the 2 new ones", n)
	}
	for id := uint64(1); id <= 5; id++ {
		if n := sys.delivered[id]; n != 1 {
			t.Fatalf("record %d read %d times, want 1", id, n)
		}
	}
}

// A failed read returns the error for that round. The next round re-creates the
// subscription once, from the last acknowledged record, and loses nothing.
func TestEventsSubscriptionFailureRecoversFromBookmark(t *testing.T) {
	now := time.Unix(4000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 3, now)
	g, _ := subsGroup(sys, app)

	v, err := g.Collect(now, 15)
	if err != nil || v == nil {
		t.Fatalf("first round = (%v, %v)", v, err)
	}
	v.(*EventsGroup).Ack() // cursor 3
	sys.add(1, 2, now.Add(time.Minute))
	sys.failNext = errors.New("EvtNext: subscription lost")

	v, err = g.Collect(now.Add(15*time.Second), 15)
	if err == nil || v != nil {
		t.Fatalf("failing round = (%v, %v), want (nil, error)", v, err)
	}
	if sys.resubCalls != 0 {
		t.Fatalf("re-created %d times in the failing round, want 0", sys.resubCalls)
	}
	v, err = g.Collect(now.Add(30*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("recovery round = (%v, %v)", v, err)
	}
	eg := v.(*EventsGroup)
	if n := eventCount(eg); n != 2 || eg.Lost != 0 {
		t.Fatalf("recovery delivered %d events with lost=%d, want 2 and 0", n, eg.Lost)
	}
	if sys.resubCalls != 1 || !reflect.DeepEqual(sys.resubArgs, []uint64{3}) {
		t.Fatalf("re-creates = %d %v, want one from the last acknowledged record 3", sys.resubCalls, sys.resubArgs)
	}
	eg.Ack()
	if got := g.committed.load().ch[0]; got != 5 {
		t.Fatalf("cursor = %d, want 5", got)
	}
}

// With nothing acknowledged yet the re-create replays from the source's opening
// position, so what the failed read already fetched comes again once (not twice).
func TestEventsFailureBeforeFirstAckKeepsFetchedRecords(t *testing.T) {
	now := time.Unix(4500, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 3, now)
	sys.partialErr = errors.New("EvtNext: subscription lost")
	g, _ := subsGroup(sys, app)

	if v, err := g.Collect(now, 15); err == nil || v != nil {
		t.Fatalf("failing round = (%v, %v), want (nil, error)", v, err)
	}
	v, err := g.Collect(now.Add(15*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("recovery round = (%v, %v)", v, err)
	}
	eg := v.(*EventsGroup)
	if n := eventCount(eg); n != 3 || eg.Lost != 0 {
		t.Fatalf("recovery delivered %d events with lost=%d, want 3 and 0", n, eg.Lost)
	}
	if !reflect.DeepEqual(sys.resubArgs, []uint64{0}) {
		t.Fatalf("re-creates = %v, want one from the opening position (0)", sys.resubArgs)
	}
	eg.Ack()
	if got := g.committed.load().ch[0]; got != 3 {
		t.Fatalf("cursor = %d, want 3", got)
	}
}

// A failed re-create is tried once per round, returned for that round, and the
// group recovers when it works again.
func TestEventsResubscribeAtMostOncePerRound(t *testing.T) {
	now := time.Unix(5000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 1, now)
	g, _ := subsGroup(sys, app)
	v, _ := g.Collect(now, 15)
	v.(*EventsGroup).Ack()

	sys.failNext = errors.New("EvtNext: subscription lost")
	sys.resubErr = errors.New("EvtSubscribe: busy")
	for i := 1; i <= 3; i++ {
		if _, err := g.Collect(now.Add(time.Duration(i)*15*time.Second), 15); err == nil {
			t.Fatalf("round %d returned no error while the subscription is down", i)
		}
		// round 1 is the failed read itself; rounds 2 and 3 each try once
		if want := i - 1; sys.resubCalls != want {
			t.Fatalf("after round %d: %d re-creates, want %d", i, sys.resubCalls, want)
		}
	}
	sys.resubErr = nil
	if _, err := g.Collect(now.Add(time.Minute), 15); err != nil {
		t.Fatalf("recovery: %v", err)
	}
	if sys.resubCalls != 3 {
		t.Fatalf("re-creates = %d, want 3", sys.resubCalls)
	}
}

// A bookmark that cannot be used falls back to the end of the log and reports the
// gap: reset and lost at the reader, Lost in the emitted batch.
func TestEventsStaleBookmarkReportsLost(t *testing.T) {
	now := time.Unix(6000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 3, now)
	g, subs := subsGroup(sys, app)
	v, _ := g.Collect(now, 15)
	v.(*EventsGroup).Ack() // cursor 3

	sys.add(1, 2, now.Add(time.Minute)) // written while the subscription is down
	sys.stale = true
	sys.failNext = errors.New("EvtNext: subscription lost")
	if _, err := g.Collect(now.Add(15*time.Second), 15); err == nil {
		t.Fatal("failing round returned no error")
	}

	// Reader level: the next read reports reset and lost without a second try.
	subs.ack()
	res, err := subs.query(1, 3, time.Time{}, 128)
	if err != nil {
		t.Fatal(err)
	}
	if !res.reset || res.lost != 3 || res.lastID != 0 || res.attempted != 0 {
		t.Fatalf("stale bookmark read = %+v, want reset, lost 3, nothing fetched", res)
	}
	if sys.resubCalls != 1 {
		t.Fatalf("re-creates = %d, want 1", sys.resubCalls)
	}

	// Group level, same story on a fresh pair.
	sys2, app2 := &fakeSubscription{}, &fakeSubscription{}
	sys2.add(1, 3, now)
	g2, _ := subsGroup(sys2, app2)
	v, _ = g2.Collect(now, 15)
	v.(*EventsGroup).Ack()
	sys2.add(1, 2, now.Add(time.Minute))
	sys2.stale = true
	sys2.failNext = errors.New("EvtNext: subscription lost")
	_, _ = g2.Collect(now.Add(15*time.Second), 15)
	v, err = g2.Collect(now.Add(30*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("stale round = (%v, %v), want a batch carrying the loss marker", v, err)
	}
	if eg := v.(*EventsGroup); eg.Lost != 3 {
		t.Fatalf("Lost = %d, want 3", eg.Lost)
	}
}

// A log clear is found by the one-record probe only when a round fetched nothing
// and the cursor is above zero; the subscription is kept.
func TestEventsLogClearProbe(t *testing.T) {
	now := time.Unix(7000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 1, now)
	sys.records[0].RecordID = 100
	g, _ := subsGroup(sys, app)
	v, _ := g.Collect(now, 15)
	v.(*EventsGroup).Ack()
	if sys.newestCalls != 0 {
		t.Fatalf("probed %d times in a round that fetched a record, want 0", sys.newestCalls)
	}

	// An idle round with the cursor above zero probes once, and the log is intact.
	if v, err := g.Collect(now.Add(15*time.Second), 15); err != nil || v != nil {
		t.Fatalf("idle round = (%v, %v)", v, err)
	}
	if sys.newestCalls != 1 || app.newestCalls != 0 {
		t.Fatalf("probes = %d System, %d Application, want 1 and 0", sys.newestCalls, app.newestCalls)
	}

	// The log is cleared: IDs restart below the cursor.
	sys.records = []rawEvent{ev(1, 2, 51, 3, now.Add(time.Minute))}
	sys.pos = 1
	v, err := g.Collect(now.Add(30*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("clear round = (%v, %v)", v, err)
	}
	eg := v.(*EventsGroup)
	if eg.Lost != 100 {
		t.Fatalf("Lost = %d, want 100", eg.Lost)
	}
	eg.Ack()
	if got := g.committed.load().ch[0]; got != 0 {
		t.Fatalf("cursor after a clear = %d, want 0", got)
	}
	if sys.resubCalls != 0 || sys.closeCalls != 0 {
		t.Fatalf("subscription not kept: %d re-creates, %d closes", sys.resubCalls, sys.closeCalls)
	}
}

// Records taken off System stay buffered when Application fails in the same
// round, so the error does not lose them.
func TestEventsErrorOnOtherChannelLosesNothing(t *testing.T) {
	now := time.Unix(8000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 4, now)
	sys.records = append(sys.records, ev(1, 0, 51, 3, now.Add(time.Second)))
	sys.unreadable = map[uint64]bool{0: true}
	app.failNext = errors.New("EvtNext: boom")
	g, _ := subsGroup(sys, app)

	if v, err := g.Collect(now, 15); err == nil || v != nil {
		t.Fatalf("round = (%v, %v), want (nil, error)", v, err)
	}
	app.records = append(app.records, ev(2, 1, 1000, 2, now.Add(time.Second)))
	v, err := g.Collect(now.Add(15*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("next round = (%v, %v)", v, err)
	}
	eg := v.(*EventsGroup)
	var sysN uint32
	for _, e := range eg.Events {
		if e.Channel == 1 {
			sysN += e.Count
		}
	}
	if sysN != 4 {
		t.Fatalf("System events after the failed round = %d, want all 4", sysN)
	}
	if eg.Unreadable != 1 {
		t.Fatalf("unreadable records after the failed round = %d, want 1", eg.Unreadable)
	}
	for id := uint64(0); id <= 4; id++ {
		if n := sys.delivered[id]; n != 1 {
			t.Fatalf("record %d read from the subscription %d times, want 1", id, n)
		}
	}
}

// Close closes every open source once; a second Close does nothing, and a closed
// group refuses further reads.
func TestEventsCloseClosesEverySourceOnce(t *testing.T) {
	now := time.Unix(9000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	g, _ := subsGroup(sys, app)
	if _, err := g.Collect(now, 15); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := g.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if sys.closeCalls != 1 || app.closeCalls != 1 {
		t.Fatalf("closes = %d System, %d Application, want 1 and 1", sys.closeCalls, app.closeCalls)
	}
	if _, err := g.Collect(now.Add(15*time.Second), 15); err == nil {
		t.Fatal("a closed group still read the log")
	}
}

// A group built around a bare fake query has no subscriptions and closes cleanly.
func TestEventsCloseWithoutSubscriptions(t *testing.T) {
	g := &eventsGroup{}
	if err := g.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// The subscription query is the allowlist and nothing else: no record-ID or time
// term the event service would have to scan for.
func TestEventsSubscribeXPathHasNoCursorTerm(t *testing.T) {
	for _, ch := range eventsChannels {
		q := eventsXPathSubscribe(ch.num)
		for _, bad := range []string{"EventRecordID", "TimeCreated", "timediff"} {
			if strings.Contains(q, bad) {
				t.Fatalf("channel %s subscription query has %q: %s", ch.name, bad, q)
			}
		}
	}
}

// Events written while the subscription is down, before anything was
// acknowledged, are replayed from the opening position: none is lost.
func TestEventsOutageBeforeFirstAckReplaysFromTheOpeningPosition(t *testing.T) {
	now := time.Unix(6000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	g, _ := subsGroup(sys, app)
	if v, err := g.Collect(now, 15); err != nil || v != nil {
		t.Fatalf("empty first round = (%v, %v)", v, err)
	}
	sys.failNext = errors.New("EvtNext: RPC unavailable")
	if _, err := g.Collect(now.Add(15*time.Second), 15); err == nil {
		t.Fatal("want the failing round to return an error")
	}
	sys.add(1, 2, now.Add(20*time.Second)) // written while the subscription was down
	v, err := g.Collect(now.Add(30*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("recovery round = (%v, %v), want the two events", v, err)
	}
	if eg := v.(*EventsGroup); eventCount(eg) != 2 || eg.Lost != 0 {
		t.Fatalf("recovery delivered %d with lost=%d, want 2 and 0", eventCount(eg), eg.Lost)
	}
}

// When the opening position is gone too, the loss is reported even though no
// record was ever acknowledged.
func TestEventsOutageBeforeFirstAckReportsLossWhenThePositionIsGone(t *testing.T) {
	now := time.Unix(6100, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	g, _ := subsGroup(sys, app)
	_, _ = g.Collect(now, 15)
	sys.failNext = errors.New("EvtNext: RPC unavailable")
	_, _ = g.Collect(now.Add(15*time.Second), 15)
	sys.stale = true
	v, err := g.Collect(now.Add(30*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("recovery round = (%v, %v), want a batch carrying the loss marker", v, err)
	}
	if eg := v.(*EventsGroup); eg.Lost == 0 {
		t.Fatal("want Lost > 0 when the opening position is gone")
	}
}

// After a log clear the first new event has an ID below the cursor. It must
// report the reset even though the round served a record.
func TestEventsLogClearWithANewEventInTheSameRound(t *testing.T) {
	now := time.Unix(6200, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 100, now)
	g, _ := subsGroup(sys, app)
	v, err := g.Collect(now, 15)
	if err != nil || v == nil {
		t.Fatalf("first round = (%v, %v)", v, err)
	}
	v.(*EventsGroup).Ack()
	sys.records = []rawEvent{ev(1, 2, 51, 3, now.Add(time.Minute))} // IDs restarted
	sys.pos = 0
	v, err = g.Collect(now.Add(15*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("round after clear = (%v, %v)", v, err)
	}
	if eg := v.(*EventsGroup); eg.Lost == 0 || eventCount(eg) != 1 {
		t.Fatalf("after clear: %d events, lost=%d, want 1 event and Lost > 0", eventCount(eg), eg.Lost)
	}
}

// A fetched record with no usable ID after the last served ID is counted once.
func TestEventsIdlessRecordAfterTheLastIDIsNotServedTwice(t *testing.T) {
	now := time.Unix(6300, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 1, now)
	sys.records = append(sys.records, ev(1, 0, 51, 3, now.Add(time.Second)))
	sys.unreadable = map[uint64]bool{0: true}
	g, _ := subsGroup(sys, app)
	v, err := g.Collect(now, 15)
	if err != nil || v == nil {
		t.Fatalf("first round = (%v, %v)", v, err)
	}
	eg := v.(*EventsGroup)
	failed := eg.Unreadable
	eg.Ack()
	v, err = g.Collect(now.Add(15*time.Second), 15)
	if err != nil {
		t.Fatalf("second round: %v", err)
	}
	if v != nil {
		if e2 := v.(*EventsGroup); e2.Unreadable != 0 {
			t.Fatalf("the ID-less record was counted again (%d, first round %d)", e2.Unreadable, failed)
		}
	}
}
