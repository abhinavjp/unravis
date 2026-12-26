package capture

import (
	"context"
	"io"
	"os"
	"sync/atomic"
	"time"
)

// defenderReportTime is how long the report may take after the recording.
const defenderReportTime = 3 * time.Minute

// defenderSteps are the Windows calls of a Defender capture. Tests replace them.
type defenderSteps struct {
	// lock takes the capture lock and returns the administrator-only folder.
	lock func() (base string, unlock func(), err error)
	// present says whether wpr.exe is in the system folder.
	present  func() bool
	watchdog func(seconds int) error
	// script runs the PowerShell script and returns when it and everything it started have ended or been killed.
	script func(ctx context.Context, runDir string, seconds int, out io.Writer) error
	// cancel cancels the recorder's Defender instance. base is where it may keep temporary files.
	cancel func(base string) leftover
}

// record runs one Defender recording: one at a time, in a folder only administrators can open, and with the recorder cancelled after
// any end but the script's own. Before our recording began nothing is cancelled: a recording that runs then is another person's.
func (s defenderSteps) record(stop context.Context, seconds int, started func()) ([]byte, error) {
	if err := ValidSeconds(seconds); err != nil {
		return nil, &ReasonError{Word: "seconds", Err: err}
	}
	base, unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if !s.present() {
		return nil, &ReasonError{Word: "recorder-missing", Err: os.ErrNotExist}
	}
	clearRuns(base, s.cancel)
	limit := time.Duration(seconds)*time.Second + defenderReportTime
	if s.watchdog != nil {
		if err := s.watchdog(int(limit/time.Second) + 60); err != nil {
			return nil, &ReasonError{Word: "watchdog", Err: err}
		}
	}
	dir, err := os.MkdirTemp(base, runPrefix)
	if err != nil {
		return nil, &ReasonError{Word: "temp-folder", Err: err}
	}
	ctx, cancel := context.WithTimeout(stop, limit)
	defer cancel()
	var begun atomic.Bool
	out := &scriptOutput{limit: maxDefenderOutput + 1, started: func() {
		begun.Store(true)
		markRecording(dir)
		started()
	}}
	runErr := s.script(ctx, dir, seconds, out)
	raw := out.bytes()
	if _, ok := lastObject(raw); ok && ctx.Err() == nil {
		// The script ended by itself: Defender's cmdlet has stopped its own recorder.
		_ = os.RemoveAll(dir)
		return raw, nil
	}
	left := leftNothing
	if begun.Load() {
		left = s.cancel(base)
	}
	_ = os.RemoveAll(dir)
	if left == leftUnknown {
		_ = os.Mkdir(dir, 0o700) // a marked run folder tells the next capture and the watchdog to cancel again
		markRecording(dir)
	}
	fail := &ReasonError{Word: "no-answer", Err: runErr, MayRemain: left == leftUnknown}
	switch {
	case stop.Err() != nil:
		fail.Word, fail.Err = "stopped-early", stop.Err()
	case ctx.Err() != nil:
		fail.Word, fail.Err = "timeout", ErrDefenderTimeout
	case runErr != nil && len(raw) == 0:
		fail.Word = "powershell"
	case runErr == nil:
		fail.Err = io.ErrUnexpectedEOF
	}
	return nil, fail
}
