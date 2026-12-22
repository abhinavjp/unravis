//go:build windows

package winsandbox

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// commitCap is the most memory the worker (and its job) may commit (spec D1).
const commitCap = 128 << 20

const uiLimits = windows.JOB_OBJECT_UILIMIT_HANDLES | windows.JOB_OBJECT_UILIMIT_READCLIPBOARD | windows.JOB_OBJECT_UILIMIT_WRITECLIPBOARD |
	windows.JOB_OBJECT_UILIMIT_SYSTEMPARAMETERS | windows.JOB_OBJECT_UILIMIT_DISPLAYSETTINGS | windows.JOB_OBJECT_UILIMIT_GLOBALATOMS |
	windows.JOB_OBJECT_UILIMIT_DESKTOP | windows.JOB_OBJECT_UILIMIT_EXITWINDOWS

// cpuRate is JOBOBJECT_CPU_RATE_CONTROL_INFORMATION with the CpuRate member of its union.
type cpuRate struct {
	ControlFlags uint32
	CPURate      uint32
}

const (
	cpuRateEnable  = 0x1
	cpuRateHardCap = 0x4
	cpuHalf        = 5000 // hundredths of a percent of all processors
)

// newJob makes the job object of one worker. The handle is not inheritable and has no name; when this process ends, however it ends,
// Windows closes it and that kills the worker.
func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("job object: %w", err)
	}
	fail := func(what string, err error) (windows.Handle, error) {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("%s: %w", what, err)
	}
	var lim windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	lim.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS |
		windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY | windows.JOB_OBJECT_LIMIT_JOB_MEMORY | windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION
	lim.BasicLimitInformation.ActiveProcessLimit = 1
	lim.ProcessMemoryLimit = commitCap
	lim.JobMemoryLimit = commitCap
	if err := setJob(job, windows.JobObjectExtendedLimitInformation, unsafe.Pointer(&lim), unsafe.Sizeof(lim)); err != nil { //nolint:gosec // the documented call shape
		return fail("job limits", err)
	}
	ui := windows.JOBOBJECT_BASIC_UI_RESTRICTIONS{UIRestrictionsClass: uiLimits}
	if err := setJob(job, windows.JobObjectBasicUIRestrictions, unsafe.Pointer(&ui), unsafe.Sizeof(ui)); err != nil { //nolint:gosec // the documented call shape
		return fail("job ui limits", err)
	}
	// A hard processor cap is refused by Windows when Remote Desktop fair share is on. It guards the PC's speed, not the data, and the
	// broker's wall timer ends a busy script anyway, so a refusal is not an error (spec 3.7).
	rate := cpuRate{ControlFlags: cpuRateEnable | cpuRateHardCap, CPURate: cpuHalf}
	_ = setJob(job, windows.JobObjectCpuRateControlInformation, unsafe.Pointer(&rate), unsafe.Sizeof(rate)) //nolint:gosec // the documented call shape
	return job, nil
}

func setJob(job windows.Handle, class uint32, info unsafe.Pointer, size uintptr) error {
	_, err := windows.SetInformationJobObject(job, class, uintptr(info), uint32(size)) //nolint:gosec // size of a small struct
	return err
}
