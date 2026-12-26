//go:build windows && (amd64 || arm64)

package capture

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The event session is written against advapi32 and tdh directly: StartTrace, EnableTraceEx2, OpenTrace, ProcessTrace, ControlTrace.
// One session with a fixed name, real-time (no file), at most 4 MB of buffers. It exists only while a capture runs.

const (
	sessionName = "UnravisBlackboxCapture"
	// lockName is a named event the running capture holds. It is how a second capture and the watchdog tell a live capture from a
	// session a crashed one left behind: the event disappears with the process that made it.
	lockName = `Global\UnravisBlackboxCapture`

	wnodeFlagTracedGUID       = 0x00020000
	eventTraceRealTimeMode    = 0x00000100
	processTraceModeRealTime  = 0x00000100
	processTraceModeEventRec  = 0x10000000
	eventTraceControlStop     = 1
	eventControlCodeEnable    = 1
	traceLevelVerbose         = 5 // every level: only the byte events are read, the rest are skipped by id
	errorWMIInstanceNotFound  = windows.Errno(4201)
	invalidProcessTraceHandle = ^uintptr(0)
)

var (
	advapi                     = windows.NewLazySystemDLL("advapi32.dll")
	procStartTrace             = advapi.NewProc("StartTraceW")
	procControlTrace           = advapi.NewProc("ControlTraceW")
	procEnableTraceEx2         = advapi.NewProc("EnableTraceEx2")
	procOpenTrace              = advapi.NewProc("OpenTraceW")
	procProcessTrace           = advapi.NewProc("ProcessTrace")
	procCloseTrace             = advapi.NewProc("CloseTrace")
	tdhDLL                     = windows.NewLazySystemDLL("tdh.dll")
	procTdhGetEventInformation = tdhDLL.NewProc("TdhGetEventInformation")
)

// wnodeHeader and traceProperties are WNODE_HEADER and EVENT_TRACE_PROPERTIES (evntrace.h), 48 and 120 bytes.
type wnodeHeader struct {
	BufferSize, ProviderID uint32
	HistoricalContext      uint64
	TimeStamp              int64
	GUID                   windows.GUID
	ClientContext, Flags   uint32
}

type traceProperties struct {
	Wnode                                                                                         wnodeHeader
	BufferSize, MinimumBuffers, MaximumBuffers, MaximumFileSize                                   uint32
	LogFileMode, FlushTimer, EnableFlags                                                          uint32
	AgeLimit                                                                                      int32
	NumberOfBuffers, FreeBuffers, EventsLost, BuffersWritten, LogBuffersLost, RealTimeBuffersLost uint32
	LoggerThreadID                                                                                uintptr
	LogFileNameOffset, LoggerNameOffset                                                           uint32
}

// propertiesBuffer is the properties followed by room for the two names Windows writes back.
type propertiesBuffer struct {
	P       traceProperties
	Logger  [256]uint16
	LogFile [256]uint16
}

// eventTraceLogfile is EVENT_TRACE_LOGFILEW, 448 bytes. CurrentEvent and LogfileHeader are never read here.
type eventTraceLogfile struct {
	LogFileName, LoggerName *uint16
	CurrentTime             int64
	BuffersRead             uint32
	ProcessTraceMode        uint32
	CurrentEvent            [88]byte
	LogfileHeader           [280]byte
	BufferCallback          uintptr
	BufferSize, Filled      uint32
	EventsLost              uint32
	EventRecordCallback     uintptr
	IsKernelTrace           uint32
	Context                 uintptr
}

type eventDescriptor struct {
	ID                              uint16
	Version, Channel, Level, Opcode uint8
	Task                            uint16
	Keyword                         uint64
}

// eventHeader and eventRecord are EVENT_HEADER and EVENT_RECORD (evntcons.h), 80 and 112 bytes.
type eventHeader struct {
	Size, HeaderType, Flags, EventProperty uint16
	ThreadID, ProcessID                    uint32
	TimeStamp                              int64
	ProviderID                             windows.GUID
	Descriptor                             eventDescriptor
	ProcessorTime                          uint64
	ActivityID                             windows.GUID
}

type eventRecord struct {
	Header                            eventHeader
	BufferContext                     uint32
	ExtendedDataCount, UserDataLength uint16
	ExtendedData                      unsafe.Pointer
	UserData                          *byte
	UserContext                       unsafe.Pointer
}

// structSizesOK is checked before any call: a wrong size would hand Windows a wrong layout.
func structSizesOK() bool {
	return unsafe.Sizeof(traceProperties{}) == 120 && unsafe.Sizeof(eventTraceLogfile{}) == 448 &&
		unsafe.Sizeof(eventHeader{}) == 80 && unsafe.Sizeof(eventRecord{}) == 112
}

func newProperties() *propertiesBuffer {
	b := &propertiesBuffer{}
	b.P.Wnode.BufferSize = uint32(unsafe.Sizeof(*b))
	b.P.Wnode.Flags = wnodeFlagTracedGUID
	b.P.Wnode.ClientContext = 1 // timestamps from the performance counter
	b.P.LogFileMode = eventTraceRealTimeMode
	b.P.BufferSize = 64     // KB per buffer
	b.P.MinimumBuffers = 4  //
	b.P.MaximumBuffers = 64 // so at most 4 MB
	b.P.FlushTimer = 1      // seconds
	b.P.LoggerNameOffset = uint32(unsafe.Offsetof(b.Logger))
	return b
}

var sessionNamePtr = windows.StringToUTF16Ptr(sessionName)

// stopByName stops the session with our fixed name, whoever started it. found is false when there was none.
func stopByName() (found bool, stats SessionStats, err error) {
	b := newProperties()
	b.P.LogFileNameOffset = uint32(unsafe.Offsetof(b.LogFile))
	r, _, _ := procControlTrace.Call(0, uintptr(unsafe.Pointer(sessionNamePtr)), uintptr(unsafe.Pointer(b)), eventTraceControlStop) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
	switch windows.Errno(r) {
	case 0:
		return true, SessionStats{LostEvents: uint64(b.P.EventsLost), LostBuffers: uint64(b.P.RealTimeBuffersLost) + uint64(b.P.LogBuffersLost)}, nil
	case errorWMIInstanceNotFound:
		return false, SessionStats{}, nil
	case windows.ERROR_ACCESS_DENIED:
		return false, SessionStats{}, ErrNoAdmin
	}
	return false, SessionStats{}, &ReasonError{Word: "stop-session", Err: windows.Errno(r)}
}

// StopOrphan stops a capture session that a crashed capture left behind. It refuses while a capture is running.
func StopOrphan() (bool, error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return false, ErrNoAdmin
	}
	lock, err := takeLock()
	if err != nil {
		return false, err
	}
	defer func() { _ = windows.CloseHandle(lock) }()
	found, _, err := stopByName()
	return found, err
}

// takeLock creates the named event, or says ErrBusy when a running capture holds it.
func takeLock() (windows.Handle, error) {
	name, _ := windows.UTF16PtrFromString(lockName)
	h, err := windows.CreateEvent(nil, 1, 0, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return 0, ErrBusy
	}
	if err != nil {
		return 0, &ReasonError{Word: "lock", Err: err}
	}
	return h, nil
}

// lockHeld reports whether some process holds the capture lock.
func lockHeld() bool {
	name, _ := windows.UTF16PtrFromString(lockName)
	h, err := windows.OpenEvent(windows.SYNCHRONIZE, false, name)
	if err != nil {
		return false
	}
	_ = windows.CloseHandle(h)
	return true
}

// RunWatchdog is the body of the small helper process a capture starts beside itself. It waits until the capture process ends or
// until seconds have passed, whichever is first, and then stops the session if it is still there: so a capture whose process was
// killed, or hangs, still ends on time. When the capture ended by itself and a new one already runs, it touches nothing.
func RunWatchdog(pid uint32, seconds int) {
	if seconds < 1 || seconds > MaxSeconds+60 {
		seconds = MaxSeconds + 60
	}
	parentGone := true
	if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid); err == nil {
		ev, _ := windows.WaitForSingleObject(h, uint32(seconds)*1000)
		parentGone = ev != uint32(windows.WAIT_TIMEOUT)
		_ = windows.CloseHandle(h)
	}
	if parentGone && lockHeld() {
		return // another capture runs now: the session is its own
	}
	_, _, _ = stopByName()
}

type layoutState uint8

const (
	layoutUnknown layoutState = iota
	layoutVerified
	layoutDocumented // the manifest could not be read on this PC
	layoutWrong
)

type runState struct {
	event  func(id uint16, payload []byte)
	skip   func(why string)
	layout map[uint16]layoutState // touched by the reader thread only
}

var (
	current      atomic.Pointer[runState]
	callbackOnce sync.Once
	callbackPtr  uintptr
	providerGUID = *(*windows.GUID)(unsafe.Pointer(&KernelNetworkGUID)) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
)

// onEvent is the EventRecordCallback. Windows calls it on the thread that runs ProcessTrace.
func onEvent(rec *eventRecord) uintptr {
	st := current.Load()
	if st == nil || rec == nil || rec.Header.ProviderID != providerGUID {
		return 0
	}
	id := rec.Header.Descriptor.ID
	if !CountsBytes(id) {
		return 0
	}
	state := st.layout[id]
	if state == layoutUnknown {
		state = readLayout(rec)
		st.layout[id] = state
	}
	if state == layoutWrong {
		st.skip(WhyUnknownLayout)
		return 0
	}
	var payload []byte
	if rec.UserData != nil {
		payload = unsafe.Slice(rec.UserData, int(rec.UserDataLength)) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
	}
	st.event(id, payload)
	return 0
}

// readLayout asks tdh for the event's description and checks it starts with the two numbers this capture reads.
func readLayout(rec *eventRecord) layoutState {
	var size uint32
	r, _, _ := procTdhGetEventInformation.Call(uintptr(unsafe.Pointer(rec)), 0, 0, 0, uintptr(unsafe.Pointer(&size))) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
	if windows.Errno(r) != windows.ERROR_INSUFFICIENT_BUFFER || size == 0 || size > 1<<16 {
		return layoutDocumented
	}
	buf := make([]byte, size)
	r, _, _ = procTdhGetEventInformation.Call(uintptr(unsafe.Pointer(rec)), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
	if r != 0 || int(size) > len(buf) {
		return layoutDocumented
	}
	if CheckNetLayout(buf[:size]) != nil {
		return layoutWrong
	}
	return layoutVerified
}

type etwSession struct {
	watchdog func(seconds int) error
}

// NewSession returns the real event session. watchdog starts the helper process that stops the session when this process dies
// (see RunWatchdog); a capture refuses to start without it. Only a test passes nil.
func NewSession(watchdog func(seconds int) error) Session { return etwSession{watchdog: watchdog} }

func (s etwSession) Run(ctx context.Context, event func(uint16, []byte), skip func(string)) (SessionStats, error) {
	if !structSizesOK() || procTdhGetEventInformation.Find() != nil || procEnableTraceEx2.Find() != nil {
		return SessionStats{}, ErrUnsupported
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return SessionStats{}, ErrNoAdmin
	}
	lock, err := takeLock()
	if err != nil {
		return SessionStats{}, err
	}
	defer func() { _ = windows.CloseHandle(lock) }()

	// A session with our name and nobody holding the lock is what a crashed capture left behind.
	orphan, _, err := stopByName()
	if err != nil {
		return SessionStats{}, err
	}
	left := MaxSeconds
	if dl, ok := ctx.Deadline(); ok {
		left = int(time.Until(dl)/time.Second) + 1
	}
	if s.watchdog != nil {
		if err := s.watchdog(left + 15); err != nil {
			return SessionStats{}, &ReasonError{Word: "watchdog", Err: err}
		}
	}

	props := newProperties()
	var session uintptr
	r, _, _ := procStartTrace.Call(uintptr(unsafe.Pointer(&session)), uintptr(unsafe.Pointer(sessionNamePtr)), uintptr(unsafe.Pointer(props))) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
	switch windows.Errno(r) {
	case 0:
	case windows.ERROR_ACCESS_DENIED:
		return SessionStats{}, ErrNoAdmin
	default:
		return SessionStats{}, &ReasonError{Word: "start-session", Err: windows.Errno(r)}
	}
	stopped := false
	var stats SessionStats
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		b := newProperties()
		b.P.LogFileNameOffset = uint32(unsafe.Offsetof(b.LogFile))
		if r, _, _ := procControlTrace.Call(session, 0, uintptr(unsafe.Pointer(b)), eventTraceControlStop); r == 0 { //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
			stats.LostEvents = uint64(b.P.EventsLost)
			stats.LostBuffers = uint64(b.P.RealTimeBuffersLost) + uint64(b.P.LogBuffersLost)
		}
	}
	defer stop()

	r, _, _ = procEnableTraceEx2.Call(session, uintptr(unsafe.Pointer(&providerGUID)), eventControlCodeEnable, traceLevelVerbose, //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
		KernelNetworkKeywords, 0, 0, 0)
	if r != 0 {
		return SessionStats{}, &ReasonError{Word: "enable-provider", Err: windows.Errno(r)}
	}

	st := &runState{event: event, skip: skip, layout: map[uint16]layoutState{}}
	current.Store(st)
	defer current.Store(nil)
	callbackOnce.Do(func() { callbackPtr = windows.NewCallback(onEvent) })
	logfile := &eventTraceLogfile{LoggerName: sessionNamePtr, ProcessTraceMode: processTraceModeRealTime | processTraceModeEventRec, EventRecordCallback: callbackPtr}
	reader, _, lerr := procOpenTrace.Call(uintptr(unsafe.Pointer(logfile))) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
	if reader == invalidProcessTraceHandle {
		return SessionStats{}, &ReasonError{Word: "open-session", Err: lerr}
	}
	closed := false
	closeReader := func() {
		if !closed {
			closed = true
			_, _, _ = procCloseTrace.Call(reader)
		}
	}
	defer closeReader()

	done := make(chan uintptr, 1)
	go func() {
		h := reader
		r, _, _ := procProcessTrace.Call(uintptr(unsafe.Pointer(&h)), 1, 0, 0) //nolint:gosec // fixed Windows structures, sizes checked by structSizesOK
		done <- r
	}()
	early := false
	select {
	case <-ctx.Done():
	case <-done:
		early = true // somebody else stopped the session
	}
	// The stop does not wait for the reader: it happens at the deadline whatever the reader does.
	stop()
	if !early {
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			closeReader()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				return SessionStats{}, &ReasonError{Word: "reader-stuck", Err: errors.New("the event reader did not end")}
			}
		}
	}
	if early {
		return SessionStats{}, &ReasonError{Word: "session-ended", Err: errors.New("the session was stopped from outside before its time")}
	}
	stats.OrphanStopped = orphan
	stats.LayoutVerified = len(st.layout) > 0
	for _, l := range st.layout {
		if l == layoutDocumented {
			stats.LayoutVerified = false
		}
	}
	return stats, nil
}

type winIdentity struct{}

// NewIdentity names processes through OpenProcess with the least right that reads a name.
func NewIdentity() Identity { return winIdentity{} }

func (winIdentity) Lookup(pid uint32) (string, int64, bool) {
	switch pid {
	case 0:
		return "(Windows kernel)", 0, true
	case 4:
		return "System", 0, true
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", 0, false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return "", 0, false
	}
	buf := make([]uint16, 1024)
	n := uint32(len(buf)) //nolint:gosec // 1024
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil || int(n) > len(buf) {
		return "", 0, false
	}
	return windows.UTF16ToString(buf[:n]), created.Nanoseconds(), true
}
