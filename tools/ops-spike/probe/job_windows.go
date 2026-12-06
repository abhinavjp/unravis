package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/tools/ops-spike/winprobe"
)

const mib = 1 << 20

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")
var resumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")
var getConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")

func newJob(flags uint32, bytes uintptr) (windows.Handle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{ProcessMemoryLimit: bytes}
	info.BasicLimitInformation.LimitFlags = flags
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil { //nolint:gosec // G103: Windows job-object and console APIs take a pointer to a local struct, which needs unsafe
		_ = windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

func memory(mode string) error {
	job, err := newJob(windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY, 256*mib)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(job) }()
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		return fmt.Errorf("assign memory job: %w", err)
	}
	fmt.Println("job process commit limit=256 MiB")
	if mode == "allocate" {
		touch(make([]byte, 400*mib))
		return errors.New("400 MiB allocated and touched despite job limit")
	}

	// Disable the normal GOGC target so observed cycles come from the Go
	// memory limit. Keep eight live chunks while churning a larger stream.
	debug.SetGCPercent(-1)
	debug.SetMemoryLimit(64 * mib)
	var chunks [8][]byte
	const total = 768
	start := time.Now()
	for i := range total {
		chunks[i%len(chunks)] = make([]byte, mib)
		touch(chunks[i%len(chunks)])
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	runtime.KeepAlive(chunks)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	if err := windows.QueryInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil { //nolint:gosec // G103: Windows job-object and console APIs take a pointer to a local struct, which needs unsafe
		return err
	}
	fmt.Printf("streamed=%d MiB goLimit=64 MiB gc=%d forcedGC=%d peakCommit=%d bytes elapsed=%s\n",
		total, stats.NumGC, stats.NumForcedGC, info.PeakProcessMemoryUsed, time.Since(start))
	if stats.NumGC <= stats.NumForcedGC || info.PeakProcessMemoryUsed == 0 || info.PeakProcessMemoryUsed >= 256*mib {
		return errors.New("stream did not show automatic collection below the job commit cap")
	}
	return nil
}

func touch(buf []byte) {
	for i := 0; i < len(buf); i += os.Getpagesize() {
		buf[i] = 1
	}
	runtime.KeepAlive(buf)
}

func startChild(mode string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(exe, "hold-child", mode, strconv.Itoa(os.Getpid())) //nolint:gosec // G204: spike re-executes its own binary with fixed arguments
	child.Stderr = os.Stderr
	ready, err := child.StdoutPipe()
	if err != nil {
		return err
	}
	if mode == "parent-job" {
		job, err := newJob(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE, 0)
		if err != nil {
			return err
		}
		defer func() { _ = windows.CloseHandle(job) }()
		child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
		if err := child.Start(); err != nil {
			return err
		}
		defer reap(child)
		if err := assignSuspended(job, uint32(child.Process.Pid)); err != nil { //nolint:gosec // G115: process ids and handle counts are small non-negative values that fit in 32 bits
			return err
		}
	} else {
		if err := child.Start(); err != nil {
			return err
		}
		defer reap(child)
	}
	fmt.Println(child.Process.Pid)
	line, err := bufio.NewReader(ready).ReadString('\n')
	if err != nil {
		return fmt.Errorf("child readiness: %w", err)
	}
	fmt.Print(line)
	return child.Wait()
}

func reap(child *exec.Cmd) {
	if child.ProcessState == nil {
		_ = child.Process.Kill()
		_ = child.Wait()
	}
}

func assignSuspended(job windows.Handle, pid uint32) error {
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, pid)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		return err
	}
	if status, _, _ := resumeProcess.Call(uintptr(proc)); status != 0 {
		return fmt.Errorf("NtResumeProcess NTSTATUS 0x%x", status)
	}
	return nil
}

func holdChild(mode, parent string) error {
	switch mode {
	case "self-job":
		job, err := newJob(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE, 0)
		if err != nil {
			return err
		}
		defer func() { _ = windows.CloseHandle(job) }()
		if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
			return err
		}
	case "watch":
		pid, err := strconv.ParseUint(parent, 10, 32)
		if err != nil {
			return err
		}
		parentProc, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if err != nil {
			return err
		}
		go func() {
			status, err := windows.WaitForSingleObject(parentProc, windows.INFINITE)
			_ = windows.CloseHandle(parentProc)
			if err != nil || status != windows.WAIT_OBJECT_0 {
				os.Exit(92)
			}
			os.Exit(91)
		}()
	case "parent-job": // Job assignment happened before the process was resumed.
	default:
		return fmt.Errorf("unexpected lifetime mode %q", mode)
	}
	fmt.Println("ready")
	// Bound the orphan's lifetime even if the test process itself is killed.
	time.Sleep(15 * time.Second)
	os.Exit(93)
	return nil
}

func priority() error {
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "probe" {
		return fmt.Errorf("redirected stdin: %q %v", line, err)
	}
	job, err := newJob(windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY, 256*mib)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(job) }()
	proc := windows.CurrentProcess()
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		return err
	}
	before, err := ioPriority(proc)
	if err != nil {
		return err
	}
	if err := windows.SetPriorityClass(proc, windows.BELOW_NORMAL_PRIORITY_CLASS); err != nil {
		return err
	}
	if err := windows.SetPriorityClass(proc, windows.PROCESS_MODE_BACKGROUND_BEGIN); err != nil {
		return err
	}
	defer func() { _ = windows.SetPriorityClass(proc, windows.PROCESS_MODE_BACKGROUND_END) }()
	backgroundCPU, err := windows.GetPriorityClass(proc)
	if err != nil {
		return err
	}
	// Background mode may select a different CPU class. Set the explicit
	// class again and check whether the I/O setting survives.
	if err := windows.SetPriorityClass(proc, windows.BELOW_NORMAL_PRIORITY_CLASS); err != nil {
		return err
	}
	cpu, err := windows.GetPriorityClass(proc)
	if err != nil {
		return err
	}
	ioLevel, err := ioPriority(proc)
	if err != nil {
		return err
	}
	var session, consolePID uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		return err
	}
	console, _, consoleErr := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&consolePID)), 1) //nolint:gosec // G103: Windows job-object and console APIs take a pointer to a local struct, which needs unsafe
	fmt.Printf("backgroundCPU=0x%x cpu=0x%x ioBefore=%d io=%d session=%d consoleProcesses=%d consoleStatus=%v elevated=%t job=assigned stdin=redirected\n",
		backgroundCPU, cpu, before, ioLevel, session, console, consoleErr, windows.GetCurrentProcessToken().IsElevated())
	if cpu != windows.BELOW_NORMAL_PRIORITY_CLASS || ioLevel > 1 {
		return errors.New("CPU or I/O priority did not stay below normal")
	}
	return nil
}

func ioPriority(proc windows.Handle) (uint32, error) {
	const processIoPriority = 33 // PROCESSINFOCLASS.ProcessIoPriority, returns IO_PRIORITY_HINT.
	var level uint32
	err := windows.NtQueryInformationProcess(proc, processIoPriority, unsafe.Pointer(&level), uint32(unsafe.Sizeof(level)), nil) //nolint:gosec // G103: Win32 API call needs a pointer to a local struct
	return level, err
}

func holdSlot(mode, name string, wait uint32, handles []windows.Handle) error {
	if len(handles) == 0 {
		if mode == "semaphore" {
			h, err := winprobe.OpenSemaphore(name)
			if err != nil {
				return err
			}
			handles = []windows.Handle{h}
		} else {
			var err error
			handles, err = winprobe.OpenSlots(name)
			if err != nil {
				return err
			}
		}
	}
	for _, h := range handles {
		defer func() { _ = windows.CloseHandle(h) }()
	}
	var status uint32
	var released func() error
	start := time.Now()
	if mode == "semaphore" {
		h := handles[0]
		var err error
		status, err = windows.WaitForSingleObject(h, wait)
		if err != nil {
			return err
		}
		released = func() error { return winprobe.ReleaseSemaphore(h) }
	} else {
		runtime.LockOSThread() // A Windows mutex belongs to the acquiring thread.
		defer runtime.UnlockOSThread()
		var err error
		status, err = windows.WaitForMultipleObjects(handles, false, wait)
		if err != nil {
			return err
		}
		if status != uint32(windows.WAIT_TIMEOUT) {
			slot := status
			if slot >= windows.WAIT_ABANDONED {
				slot -= windows.WAIT_ABANDONED
			}
			if slot >= uint32(len(handles)) { //nolint:gosec // G115: process ids and handle counts are small non-negative values that fit in 32 bits
				return fmt.Errorf("unexpected mutex wait status 0x%x", status)
			}
			released = func() error { return windows.ReleaseMutex(handles[slot]) }
		}
	}
	if status == uint32(windows.WAIT_TIMEOUT) {
		fmt.Printf("busy elapsed=%s\n", time.Since(start))
		return nil
	}
	fmt.Printf("acquired status=0x%x elapsed=%s\n", status, time.Since(start))
	// Normal EOF (or test input) releases the slot. TerminateProcess does not
	// run this path, which is the difference between semaphore and mutex.
	_, _ = io.Copy(io.Discard, os.Stdin)
	return released()
}
