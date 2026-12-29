//go:build windows

package blackbox

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// wevtapi subscription: one pull-mode EvtSubscribe per channel with the
// allowlist XPath (no record-ID or time term), EvtNext in bounded batches with a
// zero timeout, EvtRender of ONLY EventID/Level/TimeCreated/EventRecordID and
// the provider name via a value-path render context (no message, no EventData).
// The provider name is mapped to its fixed numeric code in memory and never
// stored (events_providers.go).
// Nothing here ever scans the log: the event service filters as events arrive.

var (
	wevtapi               = windows.NewLazySystemDLL("wevtapi.dll")
	procEvtQuery          = wevtapi.NewProc("EvtQuery")
	procEvtSubscribe      = wevtapi.NewProc("EvtSubscribe")
	procEvtNext           = wevtapi.NewProc("EvtNext")
	procEvtRender         = wevtapi.NewProc("EvtRender")
	procEvtClose          = wevtapi.NewProc("EvtClose")
	procEvtCreateContext  = wevtapi.NewProc("EvtCreateRenderContext")
	procEvtCreateBookmark = wevtapi.NewProc("EvtCreateBookmark")
)

const (
	evtQueryChannelPath      = 0x1
	evtQueryReverseDirection = 0x200 // newest first: only the reset probe uses it
	evtSubscribeToFuture     = 1
	evtSubscribeAfterMark    = 3
	evtSubscribeStrict       = 0x10000 // fail rather than start at the nearest record
	evtRenderContextValues   = 0
	evtRenderEventValues     = 0
	evtVarTypeString         = 1
	evtVarTypeByte           = 4
	evtVarTypeUInt16         = 6
	evtVarTypeUInt64         = 10
	evtVarTypeFileTime       = 17
)

// Render paths: the only fields ever read out of an event. EventRecordID is the
// stable per-channel identity used for the forward cursor (W6-01).
var (
	renderPathEventID, _  = windows.UTF16PtrFromString("Event/System/EventID")
	renderPathLevel, _    = windows.UTF16PtrFromString("Event/System/Level")
	renderPathTime, _     = windows.UTF16PtrFromString("Event/System/TimeCreated/@SystemTime")
	renderPathRecordID, _ = windows.UTF16PtrFromString("Event/System/EventRecordID")
	renderPathProvider, _ = windows.UTF16PtrFromString("Event/System/Provider/@Name")
	// renderPaths is the render context's value list, in the order
	// renderEventRow reads it.
	renderPaths = [...]*uint16{renderPathEventID, renderPathLevel, renderPathTime, renderPathRecordID, renderPathProvider}
)

// eventsRenderWords is the render buffer in 8-byte words: the five variants
// (16 bytes each) plus room for the provider name string the service copies
// after them. Allowlisted provider names are under 50 characters.
const eventsRenderWords = 64

// evtVariant is EVT_VARIANT: 8-byte value union, Count, Type (16 bytes).
type evtVariant struct {
	val   uint64
	count uint32
	typ   uint32
}

// eventsSupported reports whether wevtapi is loadable (factory probe).
func eventsSupported() error { return wevtapi.Load() }

// eventsChannelName maps the fixed channel enum to its log name.
func eventsChannelName(channel uint8) string {
	for _, ch := range eventsChannels {
		if ch.num == channel {
			return ch.name
		}
	}
	return ""
}

// errNoEventChannel is a channel number outside the fixed enum.
var errNoEventChannel = fmt.Errorf("unknown event channel")

// winEventSource is one channel's pull-mode subscription. It owns the
// subscription handle, the manual-reset signal event EvtSubscribe requires in
// pull mode (never blocked on: rounds poll with a zero timeout) and one render
// context reused for every record.
//
// EvtNext fails with ERROR_INVALID_OPERATION when it is called again after it
// returned ERROR_NO_MORE_ITEMS and before the service signalled new events, so
// once drained the source only calls EvtNext again after the signal event is set.
type winEventSource struct {
	channel uint8
	name    string
	namep   *uint16
	queryp  *uint16
	sig     windows.Handle
	ctx     uintptr
	sub     uintptr
	drained bool // EvtNext returned NO_MORE_ITEMS and the signal has not fired since
	closed  bool
	origin  uint64 // newest record ID when the source first opened (0: unknown): the replay point while nothing is acknowledged
}

// openEventSource opens the channel's subscription in the designed structured
// query form (the tests use it; the group goes through eventsOpenWithFallback).
func openEventSource(channel uint8) (eventSource, error) {
	return openEventSourceQuery(channel, eventsQueryStructured)
}

// openEventSourceQuery opens the channel's subscription, with the query written
// in the given form, at the end of the log, which is the no-historical-backfill
// start. Any failure (e.g. access denied, or ERROR_EVT_INVALID_QUERY for a query
// the service refuses) is returned: the group is omitted for the round, never 0.
func openEventSourceQuery(channel uint8, form eventsQueryForm) (eventSource, error) {
	name := eventsChannelName(channel)
	if name == "" {
		return nil, errNoEventChannel
	}
	np, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	xp, err := windows.UTF16PtrFromString(eventsQuery(channel, form))
	if err != nil {
		return nil, err
	}
	sig, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateEvent: %w", err)
	}
	s := &winEventSource{channel: channel, name: name, namep: np, queryp: xp, sig: sig}
	paths := renderPaths
	ctx, _, e := procEvtCreateContext.Call(uintptr(len(paths)), uintptr(unsafe.Pointer(&paths[0])), evtRenderContextValues)
	if ctx == 0 {
		s.close()
		return nil, fmt.Errorf("EvtCreateRenderContext: %w", e)
	}
	s.ctx = ctx
	// Read the newest record ID BEFORE subscribing, so that a record written in
	// between is replayed (a duplicate at worst) rather than lost.
	if id, ok := newestRecordID(name); ok {
		s.origin = id
	}
	if err := s.subscribe(0); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

// subscribe creates the subscription: at the end of the log (afterID==0) or
// strictly after the bookmarked record afterID. The strict flag makes a missing
// bookmark record an error instead of a silent start at the nearest record.
func (s *winEventSource) subscribe(afterID uint64) error {
	var bookmark uintptr
	flags := uintptr(evtSubscribeToFuture)
	if afterID > 0 {
		xml, err := windows.UTF16PtrFromString(fmt.Sprintf(
			"<BookmarkList><Bookmark Channel='%s' RecordId='%d' IsCurrent='true'/></BookmarkList>", s.name, afterID))
		if err != nil {
			return err
		}
		b, _, e := procEvtCreateBookmark.Call(uintptr(unsafe.Pointer(xml)))
		if b == 0 {
			return fmt.Errorf("EvtCreateBookmark: %w", e)
		}
		bookmark = b
		defer procEvtClose.Call(bookmark)
		flags = evtSubscribeAfterMark | evtSubscribeStrict
	}
	// EvtSubscribe(Session, SignalEvent, ChannelPath, Query, Bookmark, Context, Callback, Flags):
	// pull mode is a non-null SignalEvent with no callback.
	h, _, e := procEvtSubscribe.Call(0, uintptr(s.sig), uintptr(unsafe.Pointer(s.namep)),
		uintptr(unsafe.Pointer(s.queryp)), bookmark, 0, 0, flags)
	if h == 0 {
		return fmt.Errorf("EvtSubscribe: %w", e)
	}
	s.sub = h
	return nil
}

// next takes at most max queued records with a zero timeout and renders only the
// numeric system values. Every fetched record is returned, rendered or not.
func (s *winEventSource) next(max int) ([]eventFetch, error) {
	if s.closed || s.sub == 0 {
		return nil, fmt.Errorf("EvtNext: no open subscription")
	}
	if max > eventsPullBatch {
		max = eventsPullBatch
	}
	if max < 1 {
		return nil, nil
	}
	if s.drained {
		if w, _ := windows.WaitForSingleObject(s.sig, 0); w != windows.WAIT_OBJECT_0 {
			return nil, nil // nothing new since the last drain
		}
		// Reset before reading: an event written after this point signals again.
		windows.ResetEvent(s.sig)
		s.drained = false
	}
	var hs [eventsPullBatch]uintptr
	var got uint32
	r, _, e := procEvtNext.Call(s.sub, uintptr(max), uintptr(unsafe.Pointer(&hs[0])), 0, 0, uintptr(unsafe.Pointer(&got)))
	if r == 0 {
		switch e {
		case windows.ERROR_NO_MORE_ITEMS:
			s.drained = true
			return nil, nil // nothing queued
		case windows.ERROR_TIMEOUT:
			return nil, nil
		}
		return nil, fmt.Errorf("EvtNext: %w", e)
	}
	out := make([]eventFetch, 0, got)
	for i := 0; i < int(got); i++ {
		row, ok := renderEventRow(s.ctx, hs[i], s.channel)
		out = append(out, eventFetch{ev: row, readable: ok})
		procEvtClose.Call(hs[i])
	}
	return out, nil
}

func (s *winEventSource) newestID() (uint64, bool) { return newestRecordID(s.name) }

// resubscribeAfter closes the broken subscription and opens a new one just after
// record id, or just after the opening position when id is 0. If that record is
// gone (the log wrapped or was cleared) or unknown, it starts at the end of the
// log and reports errSubscribedFromNow so the caller can mark the gap. Any other
// failure is returned and the next round tries again.
func (s *winEventSource) resubscribeAfter(id uint64) error {
	if s.closed {
		return errEventsClosed
	}
	s.closeSub()
	windows.ResetEvent(s.sig)
	s.drained = false
	from := id
	if from == 0 {
		from = s.origin
	}
	if from > 0 {
		err := s.subscribe(from)
		if err == nil {
			return nil
		}
		if !isStaleBookmark(err) {
			return err
		}
	}
	if err := s.subscribe(0); err != nil {
		return err
	}
	return errSubscribedFromNow
}

// isStaleBookmark is true when the service says the bookmarked record no longer
// exists in the log (ERROR_EVT_QUERY_RESULT_STALE or _INVALID_POSITION).
func isStaleBookmark(err error) bool {
	var en windows.Errno
	if errors.As(err, &en) {
		return uint32(en) == 15011 || uint32(en) == 15012
	}
	return false
}

func (s *winEventSource) closeSub() {
	if s.sub != 0 {
		procEvtClose.Call(s.sub)
		s.sub = 0
	}
}

// close releases the subscription, render context and signal event. Safe twice.
func (s *winEventSource) close() {
	if s.closed {
		return
	}
	s.closed = true
	s.closeSub()
	if s.ctx != 0 {
		procEvtClose.Call(s.ctx)
		s.ctx = 0
	}
	if s.sig != 0 {
		windows.CloseHandle(s.sig)
		s.sig = 0
	}
}

// newestRecordID probes the channel's newest record ID (reverse, one record) to
// detect a log clear. It reads only EventRecordID; no text. ok=false on any
// failure (the caller then keeps the cursor rather than guessing a reset).
func newestRecordID(name string) (uint64, bool) {
	np, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, false
	}
	q, _, _ := procEvtQuery.Call(0, uintptr(unsafe.Pointer(np)), 0, evtQueryChannelPath|evtQueryReverseDirection)
	if q == 0 {
		return 0, false
	}
	defer procEvtClose.Call(q)
	var hs [1]uintptr
	var got uint32
	r, _, _ := procEvtNext.Call(q, 1, uintptr(unsafe.Pointer(&hs[0])), 0, 0, uintptr(unsafe.Pointer(&got)))
	if r == 0 || got == 0 {
		return 0, false
	}
	defer procEvtClose.Call(hs[0])
	paths := [...]*uint16{renderPathRecordID}
	ctx, _, _ := procEvtCreateContext.Call(1, uintptr(unsafe.Pointer(&paths[0])), evtRenderContextValues)
	if ctx == 0 {
		return 0, false
	}
	defer procEvtClose.Call(ctx)
	var buf [1]evtVariant
	var used, count uint32
	rr, _, _ := procEvtRender.Call(ctx, hs[0], evtRenderEventValues, uintptr(unsafe.Sizeof(buf)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&count)))
	if rr == 0 || count < 1 || buf[0].typ != evtVarTypeUInt64 {
		return 0, false
	}
	return buf[0].val, true
}

// renderEventRow extracts the numeric system values and the provider code;
// anything unexpected is dropped (missing, never 0). The record ID is returned
// even when the other fields are unreadable so the cursor can advance past the
// record. The only string read is the provider name, which is mapped to its
// fixed code here and never kept; a name the table does not list is
// EventProviderUnlisted (System 129 is subscribed from any provider, R-09) and
// an unreadable one is EventProviderUnread (R-17; 0 stays "older recording"),
// not a failed read, because the event already matched the allowlist. An unreadable Level is NOT defaulted to 0 (W6-02): the row is
// dropped and counted as a failed read.
func renderEventRow(ctx, h uintptr, channel uint8) (rawEvent, bool) {
	var buf [eventsRenderWords]uint64
	var used, count uint32
	r, _, _ := procEvtRender.Call(ctx, h, evtRenderEventValues, uintptr(len(buf)*8),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&count)))
	if r == 0 || count < 4 {
		return rawEvent{}, false
	}
	// EVT_VARIANT: an 8-byte value, then Count and Type as two DWORDs.
	variant := func(i int) evtVariant {
		w := buf[2*i+1]
		return evtVariant{val: buf[2*i], count: uint32(w), typ: uint32(w >> 32)}
	}
	var recID uint64
	if rv := variant(3); rv.typ == evtVarTypeUInt64 {
		recID = rv.val
	}
	out := rawEvent{Channel: channel, RecordID: recID}
	id, level, ts := variant(0), variant(1), variant(2)
	if id.typ != evtVarTypeUInt16 || ts.typ != evtVarTypeFileTime || ts.val == 0 {
		return out, false
	}
	if level.typ != evtVarTypeByte {
		return out, false // unreadable Level: missing, never 0
	}
	out.Provider = EventProviderUnread // R-17: a name that cannot be rendered is its own code, never 0 (an older recording)
	if count >= 5 {
		if pv := variant(4); pv.typ == evtVarTypeString {
			out.Provider = renderedProviderCode(renderedString(buf[:], pv.val))
		}
	}
	ft := windows.Filetime{LowDateTime: uint32(ts.val), HighDateTime: uint32(ts.val >> 32)}
	out.EventID = uint32(uint16(id.val)) // UInt16 variant: only the low 16 bits are defined
	out.Level = uint8(level.val)
	out.T = time.Unix(0, ft.Nanoseconds())
	if out.Provider == provUser32 && out.EventID == 1074 {
		out.Reason = shutdownReason(h)
	}
	return out, true
}

// renderedString reads a NUL-terminated UTF-16 string that EvtRender wrote
// inside buf at address ptr. An address outside buf, an odd offset or a missing
// terminator gives "" (unknown), never a read outside the buffer.
func renderedString(buf []uint64, ptr uint64) string {
	words := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[0])), len(buf)*4)
	base := uint64(uintptr(unsafe.Pointer(&buf[0])))
	if ptr < base || (ptr-base)%2 != 0 {
		return ""
	}
	start := (ptr - base) / 2
	if start >= uint64(len(words)) {
		return ""
	}
	for end := start; end < uint64(len(words)); end++ {
		if words[end] == 0 {
			return windows.UTF16ToString(words[start:end])
		}
	}
	return ""
}

// shutdownContext renders only the reason code of a User32 1074 (its fourth value), never its text or user.
var shutdownContext = sync.OnceValue(func() uintptr {
	path, _ := windows.UTF16PtrFromString("Event/EventData/Data[@Name='param4']")
	paths := [...]*uint16{path}
	ctx, _, _ := procEvtCreateContext.Call(1, uintptr(unsafe.Pointer(&paths[0])), evtRenderContextValues) //nolint:gosec // the event log fills a caller buffer
	return ctx
})

func shutdownReason(h uintptr) uint32 {
	ctx := shutdownContext()
	if ctx == 0 {
		return 0
	}
	var buf [eventsRenderWords]uint64
	var used, count uint32
	r, _, _ := procEvtRender.Call(ctx, h, evtRenderEventValues, uintptr(len(buf)*8),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&count))) //nolint:gosec // Windows fills a caller buffer
	if r == 0 || count < 1 || uint32(buf[1]>>32) != evtVarTypeString {
		return 0
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(renderedString(buf[:], buf[0])), "0x"), 16, 32)
	if err != nil {
		return 0
	}
	return uint32(v)
}
