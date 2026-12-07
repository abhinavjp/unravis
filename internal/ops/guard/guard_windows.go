//go:build windows

package guard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// Mutex rights: modify-state is bit 0x1 (a semaphore's is 0x2, do not mix
	// them up); synchronize is 0x100000. SYSTEM and Administrators get all and
	// so does the account that runs the tool for waiting and releasing (see
	// slotSDDL); no other account has any right.
	mutexAccess = windows.SYNCHRONIZE | 0x0001

	slotPoll = 25 * time.Millisecond

	processIoPriority = 33 // PROCESSINFOCLASS.ProcessIoPriority, returns IO_PRIORITY_HINT
	ioVeryLow         = 0
	ioLow             = 1

	exitParentGone = 6
)

// ErrCannotJoinJob is returned when the host job forbids joining another job.
var ErrCannotJoinJob = errors.New("guard: cannot join a job object")

var (
	jobMu     sync.Mutex
	jobHandle windows.Handle // never closed: closing it would fire KILL_ON_JOB_CLOSE
)

// Enter applies the guard to the CURRENT process and takes a slot. leave
// releases the slot (idempotent). onParentExit is called once if the process
// that started this one ends; nil means os.Exit(6).
func Enter(ctx context.Context, lim Limits, onParentExit func()) (rep Report, leave func(), err error) {
	lim = lim.WithDefaults()
	if err := lim.validate(); err != nil {
		return Report{Slot: -1}, nil, err
	}
	if onParentExit == nil {
		onParentExit = func() { os.Exit(exitParentGone) }
	}

	// 1. Slot first: a busy host refuses before anything else changes.
	lease, err := acquireSlot(ctx, lim.SlotPrefix, lim.MaxReaders, lim.BusyWait)
	if err != nil {
		return Report{Slot: -1}, nil, err
	}
	var once sync.Once
	leave = func() { once.Do(lease.release) }
	rep = Report{Slot: lease.index, Abandoned: lease.abandoned}

	// 2. Job with the commit limit: fatal on failure, it is the load promise.
	if err := joinJob(lim.MemoryBytes); err != nil {
		leave()
		return Report{Slot: -1}, nil, err
	}
	rep.Job = true

	// 3. GC works below the job wall.
	debug.SetMemoryLimit(lim.GCSoftBytes)
	// A reader that hits the job wall dies with a short "out of memory" line, not a goroutine and register dump on the caller's stderr
	// (the dump is large and, at background I/O priority, slow enough to keep the slot held for seconds).
	debug.SetTraceback("none")

	// 4. Priorities, 5. parent watch: both may fail and are reported.
	applyPriorities(&rep)
	watchParent(&rep, onParentExit)
	return rep, leave, nil
}

func degrade(rep *Report, word string) {
	for _, w := range rep.Degraded {
		if w == word {
			return
		}
	}
	rep.Degraded = append(rep.Degraded, word)
}

// ---- slots ----

// slotLease is one held mutex. A Windows mutex belongs to the OS thread that
// waited on it, so the wait and the release happen on one goroutine pinned to
// its thread for the life of the slot; release only signals that goroutine.
type slotLease struct {
	index     int
	abandoned bool
	stop      chan struct{}
	done      chan struct{}
	once      sync.Once
}

func (s *slotLease) release() {
	s.once.Do(func() { close(s.stop) })
	<-s.done
}

type slotResult struct {
	index     int
	abandoned bool
	err       error
}

func acquireSlot(ctx context.Context, prefix string, n int, wait time.Duration) (*slotLease, error) {
	lease := &slotLease{stop: make(chan struct{}), done: make(chan struct{})}
	res := make(chan slotResult, 1)
	go func() {
		defer close(lease.done)
		// Never unlocked: when this goroutine ends its thread ends too, so no
		// thread that once owned a mutex is handed back to the scheduler.
		runtime.LockOSThread()
		handles, err := openSlotMutexes(prefix, n)
		if err != nil {
			res <- slotResult{err: err}
			return
		}
		defer func() {
			for _, h := range handles {
				_ = windows.CloseHandle(h)
			}
		}()
		idx, abandoned, err := waitAny(ctx, handles, wait)
		res <- slotResult{index: idx, abandoned: abandoned, err: err}
		if err != nil {
			return
		}
		<-lease.stop
		_ = windows.ReleaseMutex(handles[idx])
	}()
	r := <-res
	if r.err != nil {
		return nil, r.err
	}
	lease.index, lease.abandoned = r.index, r.abandoned
	return lease, nil
}

func waitAny(ctx context.Context, handles []windows.Handle, wait time.Duration) (int, bool, error) {
	deadline := time.Now().Add(wait)
	for {
		for i, h := range handles {
			st, err := windows.WaitForSingleObject(h, uint32(slotPoll/time.Millisecond))
			switch {
			case err != nil:
				return 0, false, fmt.Errorf("guard: wait for slot %d: %w", i, err)
			case st == windows.WAIT_OBJECT_0:
				return i, false, nil
			case st == windows.WAIT_ABANDONED:
				return i, true, nil
			}
		}
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		if !time.Now().Before(deadline) {
			return 0, false, ErrBusy
		}
	}
}

// currentUserSID is the SID of the user of this process token.
func currentUserSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || u == nil || u.User.Sid == nil {
		return "", fmt.Errorf("guard: current user: %w", err)
	}
	return u.User.Sid.String(), nil
}

func openSlotMutexes(prefix string, n int) ([]windows.Handle, error) {
	me, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString(slotSDDL(me))
	if err != nil {
		return nil, fmt.Errorf("guard: slot security descriptor: %w", err)
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	var handles []windows.Handle
	for i := 0; i < n; i++ {
		name, err := windows.UTF16PtrFromString(fmt.Sprintf("%s-%d", prefix, i))
		var h windows.Handle
		if err == nil {
			h, err = windows.OpenMutex(mutexAccess, false, name)
			if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
				h, err = windows.CreateMutexEx(sa, name, 0, mutexAccess)
			}
		}
		if h == 0 && errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			// The object is there and this account has no right on it: fail closed, never treat it as a free slot.
			for _, o := range handles {
				_ = windows.CloseHandle(o)
			}
			return nil, ErrSlotsDenied
		}
		if h != 0 { // a valid handle can also come with ERROR_ALREADY_EXISTS (lost a create race)
			handles = append(handles, h)
			continue
		}
		for _, o := range handles {
			_ = windows.CloseHandle(o)
		}
		return nil, fmt.Errorf("guard: open or create slot mutex %d: %w", i, err)
	}
	return handles, nil
}

// ---- job ----

func joinJob(memory uint64) error {
	jobMu.Lock()
	defer jobMu.Unlock()
	if jobHandle != 0 { // a second Enter in one process keeps the first job
		return nil
	}
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("guard: create job object: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	// KILL_ON_JOB_CLOSE is harmless but does nothing when the parent dies (the
	// job is ours); the parent watch is what ends an orphan.
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	info.ProcessMemoryLimit = uintptr(memory)
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil { //nolint:gosec // G103: Win32 API call needs a pointer to a local struct
		_ = windows.CloseHandle(h)
		return fmt.Errorf("guard: set job limit: %w", err)
	}
	if err := windows.AssignProcessToJobObject(h, windows.CurrentProcess()); err != nil {
		_ = windows.CloseHandle(h)
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return ErrCannotJoinJob
		}
		return fmt.Errorf("guard: assign job: %w", err)
	}
	jobHandle = h
	return nil
}

// ---- priorities ----

func applyPriorities(rep *Report) {
	proc := windows.CurrentProcess()
	bgErr := windows.SetPriorityClass(proc, windows.PROCESS_MODE_BACKGROUND_BEGIN)
	// Measured: setting below normal again after background mode keeps the I/O
	// priority at very low and leaves the CPU class at below normal.
	cpuErr := windows.SetPriorityClass(proc, windows.BELOW_NORMAL_PRIORITY_CLASS)
	if cls, err := windows.GetPriorityClass(proc); cpuErr == nil && err == nil && cls == windows.BELOW_NORMAL_PRIORITY_CLASS {
		rep.BelowNormalCPU = true
	} else {
		degrade(rep, "below-normal-cpu")
	}
	var level uint32
	ioErr := windows.NtQueryInformationProcess(proc, processIoPriority, unsafe.Pointer(&level), uint32(unsafe.Sizeof(level)), nil) //nolint:gosec // G103: Win32 API call needs a pointer to a local struct
	if bgErr == nil && ioErr == nil && level <= ioLow {
		rep.BackgroundIO = true
	} else {
		degrade(rep, "background-io")
	}
}

// ---- parent watch ----

func watchParent(rep *Report, onExit func()) {
	h, err := openParent()
	if err != nil {
		degrade(rep, "parent-watch")
		return
	}
	rep.ParentWatched = true
	go func() {
		st, err := windows.WaitForSingleObject(h, windows.INFINITE)
		_ = windows.CloseHandle(h)
		if err == nil && st == windows.WAIT_OBJECT_0 {
			onExit()
		}
	}()
}

// openParent opens the parent process for waiting. The parent's creation time
// must be earlier than ours, otherwise its PID was reused by a newer process
// and the real parent is gone.
func openParent() (windows.Handle, error) {
	self := uint32(os.Getpid()) //nolint:gosec // G115: process ids are positive and fit in 32 bits
	ppid, err := parentPID(self)
	if err != nil {
		return 0, err
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		return 0, err
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, ppid)
	if err != nil {
		return 0, err
	}
	var pcreated windows.Filetime
	if err := windows.GetProcessTimes(h, &pcreated, &exited, &kernel, &user); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	if pcreated.Nanoseconds() >= created.Nanoseconds() {
		_ = windows.CloseHandle(h)
		return 0, errors.New("guard: parent pid was reused")
	}
	return h, nil
}

func parentPID(pid uint32) (uint32, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID == pid {
			if e.ParentProcessID == 0 {
				return 0, errors.New("guard: no parent process")
			}
			return e.ParentProcessID, nil
		}
	}
	return 0, errors.New("guard: process not in snapshot")
}
