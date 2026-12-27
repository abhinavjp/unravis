package blackbox

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// BL-1550: an update never asks a running service to stop. It replaces the program
// while the services run and then tells each one that its program was replaced.
// The service ends itself with an error, and the recovery actions Install set
// (restart, also after an exit with an error) start it again on the new program.
// A helper that is killed at any point therefore leaves the services running or
// about to be started again by Windows; nothing new is installed to watch it.

// ControlProgramReplaced is the user-defined service control (128..255) an update
// sends. Windows lets signed-in users send user-defined controls to a service, so
// the control alone proves nothing: a service obeys it only when the program file
// it was started from really was replaced (ProgramWatch), and only administrators
// can write there. A program from before BL-1550 ignores the control.
const ControlProgramReplaced = 200

// ProgramReplacedExitCode is the error a service ends with after the control.
// Any error makes Windows run the recovery actions; a requested stop ends with 0
// and stays stopped.
const ProgramReplacedExitCode = 3

// selfRestartGrace is how long an update waits for a service to act on the
// control before it takes the program for an older one and stops it.
const selfRestartGrace = 5 * time.Second

// selfRestarter is an optional part of ServiceControl.
type selfRestarter interface {
	// prepareSelfRestart reports an error unless Windows restarts the service
	// after it ends with an error. It changes nothing.
	prepareSelfRestart(name string) error
	// askSelfRestart sends ControlProgramReplaced.
	askSelfRestart(name string) error
}

// ProgramWatch remembers the program a service was started from.
type ProgramWatch struct{ path, sum string }

// WatchProgram reads the program at path. A program that cannot be read is never
// reported as replaced.
func WatchProgram(path string) *ProgramWatch {
	sum, _ := OSEnv{}.FileSHA256(path)
	return &ProgramWatch{path: path, sum: sum}
}

// Replaced says whether another program is now in place at the path. A program
// that is missing or unreadable is not: ending the service then would leave
// Windows nothing to start.
func (w *ProgramWatch) Replaced() bool {
	if w == nil || w.sum == "" {
		return false
	}
	now, err := OSEnv{}.FileSHA256(w.path)
	return err == nil && !strings.EqualFold(now, w.sum)
}

func steadyState(st SvcState, orAbsent bool) bool {
	return st == SvcRunning || st == SvcStopped || (orAbsent && st == SvcNotInstalled)
}

// canUpdateLive says whether this update can leave the services running while the
// program is replaced: both are plainly running or stopped, and Windows restarts
// each running one after a failure.
func (m *Manager) canUpdateLive(st, sqlState SvcState) bool {
	sr, ok := m.Svc.(selfRestarter)
	if !ok || !steadyState(st, false) || !steadyState(sqlState, true) {
		return false
	}
	if st == SvcRunning && sr.prepareSelfRestart(ServiceName) != nil {
		return false
	}
	return sqlState != SvcRunning || sr.prepareSelfRestart(SQLServiceName) == nil
}

func (m *Manager) waitSvc(name string, want SvcState, within time.Duration) error {
	if w, ok := m.Svc.(updateServiceWaiter); ok {
		return w.waitForUpdateService(name, want, within, m.Env.Sleep)
	}
	return waitForService(want, within, m.Env.Sleep, func() (SvcState, error) { return m.Svc.State(name) })
}

// leftRunning waits up to selfRestartGrace for the service to be anything but running.
func (m *Manager) leftRunning(name string) bool {
	const step = 250 * time.Millisecond
	for waited := time.Duration(0); ; waited += step {
		if st, err := m.Svc.State(name); err == nil && st != SvcRunning {
			return true
		}
		if waited >= selfRestartGrace {
			return false
		}
		m.Env.Sleep(step)
	}
}

// cycleService gets a service onto the program that is in place now. A running
// service is told its program was replaced and ends itself; the helper starts it
// again at once and does not wait for Windows' restart delay, which is only there
// for a helper that is gone. A program that does not act on the control (one from
// before BL-1550) is stopped and started as before.
func (m *Manager) cycleService(name string) error {
	st, err := m.Svc.State(name)
	if err != nil {
		return err
	}
	if st == SvcStartPending { // Windows is just starting it, maybe on the previous program: it can be told once it runs
		_ = m.waitSvc(name, SvcRunning, updateStartTimeout)
		if st, err = m.Svc.State(name); err != nil {
			return err
		}
	}
	if st == SvcRunning {
		sr, ok := m.Svc.(selfRestarter)
		if !ok || sr.askSelfRestart(name) != nil || !m.leftRunning(name) {
			if e := m.Svc.Stop(name); e != nil {
				// Windows refuses a stop when the service has just begun to end itself: that is what was asked for.
				if cur, serr := m.Svc.State(name); serr != nil || cur == SvcRunning {
					return e
				}
			}
		}
	}
	if st != SvcStopped {
		if e := m.waitSvc(name, SvcStopped, updateStopTimeout); e != nil {
			return e
		}
	}
	if e := m.Svc.Start(name); e != nil {
		// Windows' own restart may have come first.
		if cur, _ := m.Svc.State(name); cur != SvcRunning && cur != SvcStartPending {
			return e
		}
	}
	return m.waitSvc(name, SvcRunning, updateStartTimeout)
}

// tellServicesProgramReplaced is for an update that finds the program already
// current: a helper killed after the swap left services on the previous program.
// Each running service is told; one that already runs this program ignores it.
func (m *Manager) tellServicesProgramReplaced() {
	sr, ok := m.Svc.(selfRestarter)
	if !ok {
		return
	}
	for _, name := range []string{ServiceName, SQLServiceName} {
		if st, err := m.Svc.State(name); err == nil && st == SvcRunning && sr.prepareSelfRestart(name) == nil {
			_ = sr.askSelfRestart(name)
		}
	}
}

// swapInLive puts staged at dst while a service may run the program at dst.
// Windows refuses to replace the last name of a program that runs, but not one
// of two names, so dst first gets a second name and the rename is then atomic:
// there is no moment without a program. If the rename is still refused, the
// running program is moved aside (Windows allows renaming a running program) and
// staged is moved in; only between those two renames is there no program.
// The aside name is a staged-program name, so removeStagedPrograms and
// RemoveProgramCopies clear it once nothing runs it.
func (m *Manager) swapInLive(staged, dst string) error {
	if _, err := os.Stat(dst); err != nil {
		return m.swapIn(staged, dst)
	}
	aside := fmt.Sprintf("%s.new-%d", dst, time.Now().UnixNano())
	link := os.Link
	if m.link != nil {
		link = m.link
	}
	linked := link(dst, aside) == nil
	err := m.swapIn(staged, dst)
	if err != nil {
		away := aside
		if linked {
			away = fmt.Sprintf("%s.new-%d", dst, time.Now().UnixNano()+1)
		}
		if m.renameOnce(dst, away) == nil {
			if err = m.swapIn(staged, dst); err != nil {
				_ = m.renameOnce(away, dst) // put the running program back under its name
			}
			if away != aside {
				_ = os.Remove(away)
			}
		}
	}
	if linked {
		_ = os.Remove(aside)
	}
	return err
}

func (m *Manager) renameOnce(from, to string) error {
	if m.rename != nil {
		return m.rename(from, to)
	}
	return os.Rename(from, to)
}
