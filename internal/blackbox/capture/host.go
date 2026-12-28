package capture

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Host is what a capture needs from the program that runs it.
type Host struct {
	// Private makes, locks and returns a folder that only administrators and the system can open. It holds the lock file and, while a
	// Defender capture runs, its recording (which names files). It is called only with administrator rights.
	Private func() (string, error)
	// Watchdog starts the helper process that runs RunWatchdog. Only a test leaves it nil.
	Watchdog func(seconds int) error
}

const (
	lockFileName = "capture.lock"
	runPrefix    = "run-"
	// recorderInstance is the instance name New-MpPerformanceRecording gives Windows Performance Recorder.
	recorderInstance = "MSFT_MpPerformanceRecording"
	// recorderNothing is the exit code of "wpr -cancel" when that instance records nothing.
	recorderNothing = 0xC5583000
)

// watchdogActs decides whether the watchdog stops what it finds. lockErr is the answer to its own try for the capture lock and holder
// is the process that has the lock. With the lock in hand nothing else is capturing, so what is still there was left behind. Without
// it, only a capture process that is alive past its time and still has the lock is stopped: any other holder is a capture of its own.
func watchdogActs(parentGone bool, lockErr error, holder, pid uint32) bool {
	if lockErr == nil {
		return true
	}
	return errors.Is(lockErr, ErrBusy) && !parentGone && holder == pid
}

// settleStop stops the event session and says what is known about lost events. A stop that fails by handle is tried by name; a session
// that is still there after both is an error, and one that had already gone took its count of lost events with it.
func settleStop(byHandle func() (SessionStats, error), byName func() (bool, SessionStats, error)) (SessionStats, error) {
	if st, err := byHandle(); err == nil {
		return st, nil
	}
	found, st, err := byName()
	switch {
	case err != nil:
		return SessionStats{}, &ReasonError{Word: "stop-session", Err: err, MayRemain: true}
	case !found:
		return SessionStats{Why: []string{WhyLossUnknown}}, nil
	}
	return st, nil
}

// systemFolders are read from Windows itself, never from environment variables.
type systemFolders struct{ System, Windows, ProgramData, ProgramFiles string }

// recorderEnv is the whole environment of the elevated PowerShell and wpr.exe. Nothing of this process's environment is passed on: a
// PATH, a PSModulePath or a profiler variable set by a program without administrator rights would otherwise choose code that runs with
// them, and the module path of PowerShell 7 breaks Windows PowerShell. TEMP is the run's own locked folder.
func recorderEnv(f systemFolders, runDir string, seconds int) []string {
	join := func(parts ...string) string { return strings.Join(parts, `\`) }
	return []string{
		"SystemRoot=" + f.Windows,
		"windir=" + f.Windows,
		"SystemDrive=" + f.Windows[:min(2, len(f.Windows))],
		"ProgramData=" + f.ProgramData,
		"ProgramFiles=" + f.ProgramFiles,
		"PATH=" + f.System + ";" + f.Windows,
		"PATHEXT=.COM;.EXE",
		"PSModulePath=" + join(f.System, "WindowsPowerShell", "v1.0", "Modules"),
		"PSModuleAnalysisCachePath=" + join(runDir, "modules.cache"),
		"TEMP=" + runDir,
		"TMP=" + runDir,
		"UNRAVIS_CAPTURE_SECONDS=" + strconv.Itoa(seconds),
		"UNRAVIS_CAPTURE_DIR=" + runDir,
	}
}

// StartOutsideJob starts the watchdog outside the job object this process may be in, so the end of that job does not take the
// watchdog with it. A job that does not allow that refuses the start; the watchdog is then started inside the job.
func StartOutsideJob(start func(breakaway bool) error) error {
	if start(true) == nil {
		return nil
	}
	return start(false)
}

// leftover is what is known about Defender's recorder after an attempt to cancel it.
type leftover uint8

const (
	leftUnknown   leftover = iota // the cancel could not run or failed: the recorder may still be running
	leftNothing                   // it was not recording
	leftCancelled                 // it was recording and is stopped now
)

// cancelMeaning reads the exit code of "wpr -cancel".
func cancelMeaning(ran bool, code uint32) leftover {
	switch {
	case ran && code == 0:
		return leftCancelled
	case ran && code == recorderNothing:
		return leftNothing
	}
	return leftUnknown
}

// recordingFile is the file in a run folder that says our own recording began there.
const recordingFile = "recording"

// markRecording writes that file. It has no content.
func markRecording(runDir string) {
	_ = os.WriteFile(filepath.Join(runDir, recordingFile), nil, 0o600)
}

// clearRuns removes the folders of runs that did not end properly, and cancels their recording first. A marked run folder is the sign
// that a recording of ours was cut off: without one nothing is cancelled, because another person may be recording Defender too.
func clearRuns(base string, cancel func(base string) leftover) leftover {
	runs, _ := filepath.Glob(filepath.Join(base, runPrefix+"*"))
	out := leftNothing
	for _, r := range runs {
		if _, err := os.Lstat(filepath.Join(r, recordingFile)); err == nil {
			out = cancel(base)
			break
		}
	}
	for _, r := range runs {
		_ = os.RemoveAll(r)
	}
	return out
}

// recordingMark is the line the script prints when the recording is about to start.
const recordingMark = "unravis: recording"

// scriptOutput keeps at most limit bytes of the script's output, drops the rest, and calls started once when the mark is seen.
type scriptOutput struct {
	mu      sync.Mutex
	b       bytes.Buffer
	limit   int
	started func()
}

func (o *scriptOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if room := o.limit - o.b.Len(); room > 0 {
		o.b.Write(p[:min(room, len(p))])
	}
	if o.started != nil && bytes.Contains(o.b.Bytes(), []byte(recordingMark)) {
		f := o.started
		o.started = nil
		f()
	}
	return len(p), nil
}

func (o *scriptOutput) bytes() []byte {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]byte(nil), o.b.Bytes()...)
}

const cleanupHint = "Run: unravis-blackbox capture cleanup"

// reasonSay are the failures that have a plain sentence of their own.
var reasonSay = map[string]string{
	"recorder-missing": "Windows Performance Recorder (wpr.exe) is not in the Windows system folder, and Defender's recording needs it.",
	"defender-too-old": "This version of Microsoft Defender cannot make a timed recording.",
	"stopped-early":    "It was stopped before its time, and a Defender recording that is cut off cannot be read.",
	"timeout":          "The Defender recording did not end in time and was stopped.",
}

// failedSay is the sentence of a capture that failed. mayRemain says something may still be running, so it is never denied.
func failedSay(word string, mayRemain bool) string {
	say := fmt.Sprintf("The capture could not finish (%s).", word)
	if s := reasonSay[word]; s != "" {
		say += " " + s
	}
	if mayRemain {
		return say + " A recording may still be running. " + cleanupHint
	}
	return say + " Nothing was left running."
}
