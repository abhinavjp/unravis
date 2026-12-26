//go:build windows

package blackbox

import (
	"errors"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetProcessHandleCount = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")

func processHandleCount(t *testing.T) uint32 {
	t.Helper()
	var n uint32
	h, err := windows.GetCurrentProcess()
	if err != nil {
		t.Fatalf("GetCurrentProcess: %v", err)
	}
	if r, _, e := procGetProcessHandleCount.Call(uintptr(h), uintptr(unsafe.Pointer(&n))); r == 0 {
		t.Fatalf("GetProcessHandleCount: %v", e)
	}
	return n
}

// Smoke test of the real subscription on the real System log. It asserts only
// that opening, polling twice and closing work and that repeating that 20 times
// leaks no handle. It says nothing about event counts or timing: the host's log
// content is not ours to depend on.
func TestEventsSubscriptionSmokeSystemLog(t *testing.T) {
	if err := eventsSupported(); err != nil {
		t.Skipf("wevtapi not available: %v", err)
	}
	cycle := func() {
		src, err := openEventSource(1)
		if err != nil {
			t.Fatalf("openEventSource: %v", err)
		}
		for i := 0; i < 2; i++ {
			if _, err := src.next(eventsPullBatch); err != nil {
				t.Fatalf("next %d: %v", i, err)
			}
		}
		src.close()
		src.close() // twice is safe
	}
	for i := 0; i < 3; i++ {
		cycle() // warm up lazy DLL loads before counting handles
	}
	batch := func() (before, after uint32) {
		before = processHandleCount(t)
		for i := 0; i < 40; i++ {
			cycle()
		}
		return before, processHandleCount(t)
	}
	// Go runtime threads and lazy loads add a few handles on their own. A leak would add 40 or more per handle kind (each cycle holds a
	// subscription, a render context and a signal event), and it adds them in every batch: what a busy runner adds once does not come back.
	before, after := batch()
	if after <= before+12 {
		return
	}
	t.Logf("process handles grew from %d to %d; running a second batch", before, after)
	if before, after = batch(); after > before+12 {
		t.Fatalf("process handles grew from %d to %d over a second batch of 40 open/close cycles", before, after)
	}
}

// renderEventRow must read the four numeric fields of a real record. It guards
// the EvtRender flag and the 16-bit EventID: a wrong flag makes every record
// "unreadable" and a wide read returns undefined upper bits. It asserts the shape
// of the numbers only, never which record or how many.
func TestRenderEventRowReadsARealRecord(t *testing.T) {
	if err := eventsSupported(); err != nil {
		t.Skipf("wevtapi not available: %v", err)
	}
	np, _ := windows.UTF16PtrFromString("Application")
	q, _, e := procEvtQuery.Call(0, uintptr(unsafe.Pointer(np)), 0, evtQueryChannelPath|evtQueryReverseDirection)
	if q == 0 {
		t.Skipf("EvtQuery: %v", e)
	}
	defer procEvtClose.Call(q)
	var hs [1]uintptr
	var got uint32
	if r, _, _ := procEvtNext.Call(q, 1, uintptr(unsafe.Pointer(&hs[0])), 0, 0, uintptr(unsafe.Pointer(&got))); r == 0 || got == 0 {
		t.Skip("Application log is empty")
	}
	defer procEvtClose.Call(hs[0])
	paths := renderPaths
	ctx, _, e := procEvtCreateContext.Call(uintptr(len(paths)), uintptr(unsafe.Pointer(&paths[0])), evtRenderContextValues)
	if ctx == 0 {
		t.Fatalf("EvtCreateRenderContext: %v", e)
	}
	defer procEvtClose.Call(ctx)
	row, ok := renderEventRow(ctx, hs[0], 2)
	if !ok || row.RecordID == 0 || row.EventID > 0xFFFF || row.T.IsZero() || row.Channel != 2 {
		t.Fatalf("renderEventRow = %+v ok=%v, want a readable record with a record ID, an EventID up to 65535 and a time", row, ok)
	}
}

// The re-create paths on the real System log: from the opening position, from a
// real bookmark, and from a record that no longer exists (the stale error must
// become errSubscribedFromNow, not a plain error).
func TestEventsResubscribePathsOnTheSystemLog(t *testing.T) {
	if err := eventsSupported(); err != nil {
		t.Skipf("wevtapi not available: %v", err)
	}
	src, err := openEventSource(1)
	if err != nil {
		t.Fatalf("openEventSource: %v", err)
	}
	defer src.close()
	w := src.(*winEventSource)
	if w.origin == 0 {
		t.Skip("could not read the newest System record")
	}
	if err := src.resubscribeAfter(0); err != nil {
		t.Fatalf("resubscribe from the opening position: %v", err)
	}
	if _, err := src.next(eventsPullBatch); err != nil {
		t.Fatalf("read after replay: %v", err)
	}
	if err := src.resubscribeAfter(w.origin); err != nil {
		t.Fatalf("resubscribe from a real bookmark: %v", err)
	}
	if err := src.resubscribeAfter(999999999999); !errors.Is(err, errSubscribedFromNow) {
		t.Fatalf("resubscribe from a missing record = %v, want errSubscribedFromNow", err)
	}
	if _, err := src.next(eventsPullBatch); err != nil {
		t.Fatalf("read after restart at the end: %v", err)
	}
	if id, ok := src.newestID(); !ok || id == 0 {
		t.Fatalf("newestID = %d, %v", id, ok)
	}
}

// The event service must accept the generated structured query for every
// channel: a query it judges too deep or too large fails with "The specified
// query is invalid" (15001) and would leave the channel blind.
func TestEventsSubscribeQueryAcceptedByTheEventLog(t *testing.T) {
	if err := eventsSupported(); err != nil {
		t.Skipf("wevtapi not available: %v", err)
	}
	// Every form, the fallbacks included (R-10): a fallback the service refuses would be no fallback.
	for _, ch := range eventsChannels {
		for _, form := range eventsQueryForms {
			qp, err := windows.UTF16PtrFromString(eventsQuery(ch.num, form))
			if err != nil {
				t.Fatal(err)
			}
			// A structured XML query ignores the path argument; the flat XPath needs the channel.
			var path uintptr
			if form == eventsQueryFlat {
				np, err := windows.UTF16PtrFromString(ch.name)
				if err != nil {
					t.Fatal(err)
				}
				path = uintptr(unsafe.Pointer(np))
			}
			q, _, e := procEvtQuery.Call(0, path, uintptr(unsafe.Pointer(qp)), evtQueryChannelPath)
			if q == 0 {
				t.Fatalf("EvtQuery refused the %s %s subscription query: %v", ch.name, form.code(), e)
			}
			procEvtClose.Call(q)
		}
	}
}
