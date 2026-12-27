package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ReasonUpdateFailed: the recorder program could not be updated. The message
// says whether the previous program was put back and whether the recorder runs.
const ReasonUpdateFailed Reason = "update-failed"

// OldProgramSuffix is added to the installed program's name for the copy an
// update keeps of the previous program, so a failed start can be rolled back.
const OldProgramSuffix = ".old"

// updateSettle is how long the updated recorder must stay up before an update
// counts as good, when the status page cannot be asked.
const updateSettle = 2 * time.Second

// The service reports Running before it opens its status port: it opens the
// recordings first, which can take many seconds on a busy server. One probe
// lasts only about 4 seconds where a refused connection answers at once, so the
// probe is repeated: up to answerRounds times, and no longer than answerWindow.
//
// BL-1190: a recorder with a lot of recordings on a slow disk can need more than
// that minute. A person waits at most that long, but nobody waits for the
// recorder's own updater, whose rollback also puts the version on the list that
// is never offered again: that update waits selfAnswerMinutes windows. A program
// that stops still ends the wait at once.
const (
	answerRounds      = 15
	answerWindow      = time.Minute
	selfAnswerMinutes = 10
)

// selfUpdateConfirm is how long the new program stays up before its own updater
// drops the pending marker. It must be longer than the helper can wait and roll
// back: a rollback that finds no marker records nothing, and the same version
// would be offered and rolled back again and again.
const selfUpdateConfirm = selfAnswerMinutes*answerWindow + 2*time.Minute

// waitAnswer repeats probe until it succeeds, the service is no longer running,
// or the given number of answer windows is over. It returns the last probe error.
func (m *Manager) waitAnswer(windows int, probe func() error) error {
	start := time.Now()
	for round := 1; ; round++ {
		err := probe()
		if err == nil || round >= windows*answerRounds || time.Since(start) >= time.Duration(windows)*answerWindow {
			return err
		}
		if st, serr := m.Svc.State(ServiceName); serr != nil || st != SvcRunning {
			return err
		}
	}
}

const (
	updateStopTimeout  = 30 * time.Second
	updateStartTimeout = 15 * time.Second
)

// updateServiceWaiter polls asynchronous transitions with one service handle.
type updateServiceWaiter interface {
	waitForUpdateService(string, SvcState, time.Duration, func(time.Duration)) error
}

// AliveProber is an optional part of Env: a check that the recorder answers on
// its status port WITHOUT a read key (an answer of 401 means it is up and is
// refusing a caller with no key). The elevated helper has no read key, only its
// hash is stored, so it cannot use ProbeStatus. An Env without it falls back to
// watching the service state for a moment.
type AliveProber interface {
	ProbeAlive(host string, port int) error
}

// UpdateError is an update that did not happen. Message is the plain sentence
// shown to the person; Reason is ReasonUpdateFailed.
type UpdateError struct {
	Reason  Reason
	Message string
	Cause   error
	// RolledBack is set when the previous program is in place again.
	RolledBack bool
	// Running says whether the recorder runs after the failure.
	Running bool
}

func (e *UpdateError) Error() string { return e.Message }
func (e *UpdateError) Unwrap() error { return e.Cause }

// Detail is the cause as plain text for the --json answer and the diagnostics
// log: the Go error string with every path cut down to its file name. Empty when
// there is no cause.
func (e *UpdateError) Detail() string {
	if e == nil || e.Cause == nil {
		return ""
	}
	return plainCause(e.Cause)
}

// pathInText matches a path without spaces inside an error text (the fallback
// for causes that are not file errors).
var pathInText = regexp.MustCompile(`(?:[A-Za-z]:)?[\\/][^\s:*?"<>|]*`)

// lastElem is the last element of a Windows or Unix path.
func lastElem(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 && i < len(p)-1 {
		return p[i+1:]
	}
	return p
}

// plainCause is err's text with each path cut down to its last element, so the
// text names the exe and the failure but not the folders it lives in. File errors
// are rebuilt from their parts, because a folder name may hold spaces.
func plainCause(err error) string {
	var le *os.LinkError
	var pe *fs.PathError
	switch {
	case errors.As(err, &le):
		return le.Op + " " + lastElem(le.Old) + " " + lastElem(le.New) + ": " + le.Err.Error()
	case errors.As(err, &pe):
		return pe.Op + " " + lastElem(pe.Path) + ": " + pe.Err.Error()
	}
	return pathInText.ReplaceAllStringFunc(err.Error(), lastElem)
}

// Swap retry: a rename onto the program can be refused for a moment while
// antivirus or an indexer holds a file that was just written. 11 attempts with
// waits of 250 ms doubling to a 2 s cap sleep 15.75 s in all, once, in an update.
const (
	swapAttempts  = 11
	swapFirstWait = 250 * time.Millisecond
	swapMaxWait   = 2 * time.Second
)

// retrySwap runs op until it works or the attempts are used up. A missing file is
// not transient: it is returned at once. Waits go through Env.Sleep.
func (m *Manager) retrySwap(op func() error) error {
	wait := swapFirstWait
	for attempt := 1; ; attempt++ {
		err := op()
		if err == nil || errors.Is(err, fs.ErrNotExist) || attempt >= swapAttempts {
			return err
		}
		m.Env.Sleep(wait)
		if wait *= 2; wait > swapMaxWait {
			wait = swapMaxWait
		}
	}
}

// hashWithRetry reads the SHA-256 of path, retrying a read that antivirus
// refused for a moment, with the same attempts and waits as the swap. A missing
// file is returned at once.
func (m *Manager) hashWithRetry(path string) (string, error) {
	var sum string
	err := m.retrySwap(func() error {
		var e error
		sum, e = m.Env.FileSHA256(path)
		return e
	})
	return sum, err
}

// swapIn renames the staged file onto dst, retrying a refused rename. The
// rename hook is only for tests.
func (m *Manager) swapIn(staged, dst string) error {
	return m.retrySwap(func() error {
		if m.rename != nil {
			return m.rename(staged, dst)
		}
		return os.Rename(staged, dst) //nolint:gosec // the paths are the recorder program and its staged copy
	})
}

// swapProgram is swapIn, or swapInLive when a service may run the program at dst.
func (m *Manager) swapProgram(staged, dst string, live bool) error {
	if live {
		return m.swapInLive(staged, dst)
	}
	return m.swapIn(staged, dst)
}

// writeProgram writes data to dst through a staged file and a retried rename.
// prepare gets the staged file just before the rename. live: see swapInLive.
func (m *Manager) writeProgram(dst string, data []byte, prepare func(staged string), live bool) error {
	tmp, err := stageProgram(dst, data)
	if err != nil {
		return err
	}
	prepare(tmp)
	if err := m.swapProgram(tmp, dst, live); err != nil {
		_ = os.Remove(tmp) //nolint:gosec // the staged copy this function made
		return err
	}
	return nil
}

// UpdateResult is a finished update.
type UpdateResult struct {
	// Updated is false when the installed program already is the one Unravis
	// ships: nothing was stopped, copied or restarted.
	Updated bool
	// WasRunning says the recorder ran before the update; Restarted that it was
	// started again with the new program (a stopped recorder stays stopped).
	WasRunning   bool
	Restarted    bool
	SQLRestarted bool
	SQLNote      string
	// StatusSilent says the status page answered neither before nor after the update (BL-1541): the update was judged by the
	// service staying up, because the silence is not the new program's doing.
	StatusSilent bool
	// OldHash and NewHash are the full SHA-256 of the program before and after.
	// OldHash is empty when the installed program was missing.
	OldHash string
	NewHash string
}

// ShortHash is the first 12 characters of a hash, for words and logs.
func ShortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func updateFailed(msg string, cause error, rolledBack, running bool) *UpdateError {
	return &UpdateError{Reason: ReasonUpdateFailed, Message: msg, Cause: cause, RolledBack: rolledBack, Running: running}
}

// stageProgram writes data to a new temporary file next to dst and returns its
// path. Nothing at dst changes. The file is made inside the program folder, so
// it takes that folder's locked permissions.
func stageProgram(dst string, data []byte) (string, error) {
	tmp, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".new-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(name, 0o755); err != nil {
		return "", err
	}
	ok = true
	return name, nil
}

// stagedLeftoverAge is how old a staged program must be before an update takes it for the leftover of a killed helper (BL-1563). An
// update is done within minutes, so a younger one may belong to another helper that is still running.
const stagedLeftoverAge = time.Hour

// removeStagedPrograms removes the staged programs (stageProgram: the program name, ".new-" and digits) in progDir that are at least
// olderThan old. Best effort: a file that is in use stays for the next time.
func removeStagedPrograms(progDir string, olderThan time.Duration) {
	ents, err := os.ReadDir(progDir)
	if err != nil {
		return
	}
	for _, e := range ents {
		digits, ok := strings.CutPrefix(e.Name(), InstalledExeName+".new-")
		if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" || !e.Type().IsRegular() {
			continue
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) >= olderThan {
			_ = os.Remove(filepath.Join(progDir, e.Name())) //nolint:gosec // a staged copy an update made, by its exact name
		}
	}
}

// RemoveProgramCopies removes the copies of the program that updates left in progDir: the previous program and any staged one. It is
// for removing the Blackbox (BL-1563): with a copy left there its program folder never goes.
func RemoveProgramCopies(progDir string) {
	_ = os.Remove(filepath.Join(progDir, InstalledExeName+OldProgramSuffix)) //nolint:gosec // the previous program an update kept
	removeStagedPrograms(progDir, 0)
}

// Update replaces the installed recorder program with the one this process is
// (the Unravis-shipped program the helper was started from: the guard checked
// it before the prompt, exactly as for install). Only the program file changes:
// the settings, the read key hash and the recordings are never touched, and the
// program folder keeps the permissions Install gave it.
//
// A recorder that was running is stopped, the program is replaced atomically
// (a new file is written and checked beside it, then renamed over the old one;
// the previous program is kept as unravis-blackbox.exe.old), and the recorder is
// started again and checked. If anything fails after the program changed, the
// previous program is put back and started again. A recorder that was stopped
// stays stopped.
func (m *Manager) Update() (UpdateResult, error) {
	res, err := m.update()
	var ue *UpdateError
	if errors.As(err, &ue) || res.SQLNote != "" || res.StatusSilent {
		m.logUpdateIssue(ue, res.SQLNote, res.StatusSilent)
	}
	return res, err
}

// logUpdateIssue records an update failure or SQL warning in the recordings folder.
func (m *Manager) logUpdateIssue(ue *UpdateError, sqlNote string, statusSilent bool) {
	progDir, err := m.Env.ProgramDir()
	if err != nil {
		return
	}
	cfg, err := LoadConfig(installedPaths(progDir).ConfigPath)
	if err != nil || cfg.Folder == "" {
		return
	}
	if st, e := os.Stat(cfg.Folder); e != nil || !st.IsDir() {
		return
	}
	dl := OpenDiagLog(cfg.Folder, nil)
	defer dl.Close()
	fields := []any{"result", "updated"}
	if statusSilent {
		fields = append(fields, "statusPage", "silent-before-and-after")
	}
	if ue != nil {
		fields = []any{"result", "failed", "rolledBack", ue.RolledBack, "running", ue.Running, "detail", ue.Detail()}
	}
	if sqlNote != "" {
		fields = append(fields, "sqlNote", sqlNote)
	}
	dl.Line("update", fields...)
}

func (m *Manager) update() (res UpdateResult, err error) {
	// BL-710: say what became of this attempt before anything is stopped or copied, so a helper that is killed before the swap
	// leaves "never-started" behind and the next start does not have to guess from the age of the marker.
	m.noteOutcome(UpdateNeverStarted)
	if !m.Env.IsAdmin() {
		return res, ErrNotAdmin
	}
	st, serr := m.Svc.State(ServiceName)
	if serr != nil {
		return res, updateFailed("Could not ask Windows about the service, so nothing was changed: "+serr.Error(), serr, false, false)
	}
	if st == SvcNotInstalled {
		return res, ErrNotInstalled
	}
	progDir, perr := m.Env.ProgramDir()
	if perr != nil {
		return res, updateFailed("Windows did not say where the recorder is installed, so nothing was changed.", perr, false, st == SvcRunning)
	}
	exe := filepath.Join(progDir, InstalledExeName)
	old := exe + OldProgramSuffix
	src, xerr := m.Env.ExePath()
	if xerr != nil {
		return res, updateFailed("Unravis could not find the new recorder program, so nothing was changed.", xerr, false, st == SvcRunning)
	}
	data, rerr := os.ReadFile(src)
	if rerr != nil {
		return res, updateFailed("Unravis could not read the new recorder program, so nothing was changed. Antivirus may block it: allow it, then retry.", rerr, false, st == SvcRunning)
	}
	newSum := sha256Hex(data)
	res.NewHash = newSum
	if m.ExpectSHA256 != "" && !strings.EqualFold(m.ExpectSHA256, newSum) {
		return res, updateFailed("The new recorder program is not the one that was checked, so nothing was changed.", errors.New("hash differs from the expected one"), false, st == SvcRunning)
	}
	oldSum := ""
	if _, statErr := os.Stat(exe); statErr == nil {
		var herr error
		if oldSum, herr = m.Env.FileSHA256(exe); herr != nil {
			return res, updateFailed("Unravis could not read the installed recorder, so nothing was changed.", herr, false, st == SvcRunning)
		}
	}
	res.OldHash = oldSum
	if samePath(src, exe) || (oldSum != "" && strings.EqualFold(oldSum, newSum)) {
		m.noteOutcome(UpdateDone) // already current: nothing is stopped or copied
		m.tellServicesProgramReplaced()
		return res, nil
	}

	// Where to ask once it runs again. Unreadable settings leave the status
	// check out; the recorder still has to stay running.
	host, port := "", 0
	if cfg, cerr := LoadConfig(installedPaths(progDir).ConfigPath); cerr == nil {
		host, port = ProbeHost(cfg.Bind), cfg.Port
	}

	wasRunning := st == SvcRunning || st == SvcStartPending || st == SvcStopPending
	res.WasRunning = wasRunning
	// BL-1541: look at the status page once BEFORE anything is stopped. A recorder whose port is taken by another program
	// goes on recording without a status page, so when the page was silent with the previous program, silence with the new
	// one is not the new program's doing and must not roll the update back (a rollback also means this version is never
	// offered again). Only a running recorder is asked; one that is still starting keeps the strict check.
	ap, canAsk := m.Env.(AliveProber)
	canAsk = canAsk && port != 0
	silentBefore := canAsk && st == SvcRunning && ap.ProbeAlive(host, port) != nil
	sqlState, e := m.Svc.State(SQLServiceName)
	if e != nil {
		return res, updateFailed("Could not check the SQL service, so nothing was changed.", e, false, st == SvcRunning)
	}
	sqlInstalled := sqlState != SvcNotInstalled
	sqlWasRunning := sqlInstalled && sqlState != SvcStopped
	// BL-1550: when it can, the update asks no service to stop: the program is replaced while they run and each one is then
	// told to end itself, so that Windows starts it again even when this helper is gone. See service_selfrestart.go.
	live := m.canUpdateLive(st, sqlState)
	if !live && sqlWasRunning && sqlState != SvcStopPending {
		if e := m.Svc.Stop(SQLServiceName); e != nil {
			return res, updateFailed("The SQL service could not be stopped, so nothing was changed.", e, false, st == SvcRunning)
		}
	}

	programReplaced, programRestored := false, false
	if sqlInstalled {
		defer func() {
			res.SQLRestarted, res.SQLNote = m.finishSQLUpdate(progDir, sqlWasRunning, programReplaced, res.Updated || programRestored, live, res.Updated)
			var ue *UpdateError
			if res.SQLNote != "" && errors.As(err, &ue) {
				ue.Message += " " + res.SQLNote
			}
		}()
	}
	// BL-1562: a rename keeps the access list of the file moved in, so the SQL service gets its launch entry on the staged program
	// BEFORE the swap: a helper killed at any later point leaves a program the service can start at the next boot. Best effort: a
	// grant that fails here is tried again, and reported, by finishSQLUpdate.
	grantStaged := func(staged string) {
		if sqlInstalled {
			_, _ = m.grantSQLLaunch(progDir, staged)
		}
	}
	if !live && sqlWasRunning {
		if e := m.waitForSQLUpdateStop(); e != nil {
			return res, updateFailed("The SQL service could not be stopped, so nothing was changed.", e, false, st == SvcRunning)
		}
	}

	if !live && st != SvcStopped {
		if st != SvcStopPending {
			if e := m.Svc.Stop(ServiceName); e != nil {
				return res, updateFailed("The recorder did not stop, so nothing was changed. It keeps running the previous program. Try again.", e, false, m.recoverService())
			}
		}
		if e := m.waitFor(SvcStopped, updateStopTimeout); e != nil {
			return res, updateFailed("The recorder did not stop, so nothing was changed. It keeps running the previous program. Try again.", e, false, m.recoverService())
		}
	}

	// back puts the previous program in place again and starts it when it ran.
	// It runs only after the program file may have changed. swapped says whether
	// the new program was ever put in place: when it was not, nothing was rolled
	// back and the attempt stays "never-started".
	back := func(cause error, msg string, haveOld, swapped bool) error {
		// BL-710: say it before anything is stopped, put back or started again. The previous program reads this result the moment
		// it runs, and a "never-started" still lying here would have it offer a version that has just been rolled back.
		if swapped {
			m.noteOutcome(UpdateRolledBack)
		}
		// The failed program may still run and hold its file: stop it first. A live update swaps under it instead (BL-1550).
		if cur, _ := m.Svc.State(ServiceName); !live && cur != SvcStopped && cur != SvcNotInstalled {
			_ = m.Svc.Stop(ServiceName)
			_ = m.waitFor(SvcStopped, 15*time.Second)
		}
		rolled, inPlace := false, false
		// The rename may never have replaced the program: when the installed one
		// still is the previous one, nothing needs writing back.
		if oldSum != "" {
			if got, e := m.hashWithRetry(exe); e == nil && strings.EqualFold(got, oldSum) {
				rolled, inPlace = true, true
			}
		}
		if !rolled && haveOld {
			if prev, e := os.ReadFile(old); e == nil {
				if e := m.writeProgram(exe, prev, grantStaged, live); e == nil {
					programReplaced = true
					if got, e := m.hashWithRetry(exe); e == nil && strings.EqualFold(got, oldSum) {
						rolled = true
					}
				}
			}
		}
		programRestored = rolled
		running := false
		switch {
		case wasRunning && rolled && live && !inPlace:
			// The recorder may still run the failed program: have it end itself, or start it when it already has.
			running = m.cycleService(ServiceName) == nil || m.recoverService()
		case wasRunning && rolled:
			running = m.recoverService()
		}
		switch {
		case !haveOld && !rolled:
			msg += " The previous program could not be put back because there was no copy of it. Reinstall the Blackbox from Unravis."
		case !rolled:
			msg += " The previous program could not be put back. Remove the Blackbox and place it again."
		case inPlace && wasRunning && running:
			msg += " The recorder is running with the previous program."
		case inPlace && wasRunning:
			msg += " The previous program is still in place, but the recorder is stopped. Press Start on the Blackbox, or check Services in Windows."
		case inPlace:
			msg += " The previous program is still in place. The recorder was stopped and stays stopped."
		case wasRunning && running:
			msg += " The previous program was put back and the recorder is running with it again."
		case wasRunning:
			msg += " The previous program was put back, but the recorder is stopped. Press Start on the Blackbox, or check Services in Windows."
		default:
			msg += " The previous program was put back. The recorder was stopped and stays stopped."
		}
		// BL-710: the update did not take, whatever became of the previous program: this version must not be offered again. That
		// word was written at the top of this function, before the previous program was started again.
		return updateFailed(msg, cause, rolled, running)
	}

	// Stage and check the new program beside the old one, then keep a copy of the
	// old one and swap.
	removeStagedPrograms(progDir, stagedLeftoverAge)
	staged, e := stageProgram(exe, data)
	if e != nil {
		return res, m.afterNoChange(wasRunning, updateFailed("The new recorder program could not be written, so nothing was changed. Antivirus may block it: allow unravis-blackbox.exe, then retry.", e, false, false))
	}
	defer func() { _ = os.Remove(staged) }() //nolint:gosec // the staged copy this update made
	if got, e := m.Env.FileSHA256(staged); e != nil || !strings.EqualFold(got, newSum) {
		cause := e
		if cause == nil {
			cause = errors.New("the copy does not match the program")
		}
		return res, m.afterNoChange(wasRunning, updateFailed("The new recorder copy did not match, so nothing was changed. Antivirus may have changed it: allow unravis-blackbox.exe, then retry.", cause, false, false))
	}
	haveOld := false
	if oldSum != "" {
		prev, e := os.ReadFile(exe)
		if e == nil {
			e = writeFileAtomic(old, prev, 0o755)
		}
		if e != nil {
			return res, m.afterNoChange(wasRunning, updateFailed("Unravis could not keep a copy of the previous program, so nothing was changed.", e, false, false))
		}
		haveOld = true
	}
	grantStaged(staged)
	if e := m.swapProgram(staged, exe, live); e != nil {
		return res, back(e, "The new recorder program could not be put in place.", haveOld, false)
	}
	programReplaced = true
	if got, e := m.Env.FileSHA256(exe); e != nil || !strings.EqualFold(got, newSum) {
		cause := e
		if cause == nil {
			cause = errors.New("the installed program does not match the new program")
		}
		return res, back(cause, "The installed program did not match the new one after the copy.", haveOld, true)
	}

	if !wasRunning {
		res.Updated = true
		m.noteOutcome(UpdateDone)
		return res, nil
	}
	if live {
		if e := m.cycleService(ServiceName); e != nil {
			return res, back(e, "The updated recorder did not start.", haveOld, true)
		}
	} else if e := m.Svc.Start(ServiceName); e != nil {
		return res, back(e, "The updated recorder did not start.", haveOld, true)
	}
	if e := m.waitFor(SvcRunning, updateStartTimeout); e != nil {
		return res, back(e, "The updated recorder did not start.", haveOld, true)
	}
	if canAsk {
		windows := 1
		if m.ForMarker != "" && !silentBefore { // the recorder's own updater; a page that was silent before is not worth the longer wait
			windows = selfAnswerMinutes
		}
		if e := m.waitAnswer(windows, func() error { return ap.ProbeAlive(host, port) }); e != nil {
			if !silentBefore {
				return res, back(e, "The updated recorder started but its status page did not answer.", haveOld, true)
			}
			// The whole window passed in silence, as before the update: the state check below decides.
			res.StatusSilent = true
		}
	} else {
		m.Env.Sleep(updateSettle)
	}
	if cur, e := m.Svc.State(ServiceName); e != nil || cur != SvcRunning {
		cause := e
		if cause == nil {
			cause = fmt.Errorf("the service is %s", cur)
		}
		return res, back(cause, "The updated recorder started but stopped again.", haveOld, true)
	}
	res.Updated, res.Restarted = true, true
	m.noteOutcome(UpdateDone)
	return res, nil
}

func (m *Manager) waitForSQLUpdateStop() error {
	if w, ok := m.Svc.(updateServiceWaiter); ok {
		return w.waitForUpdateService(SQLServiceName, SvcStopped, updateStopTimeout, m.Env.Sleep)
	}
	// Synchronous service controls need only one state check.
	st, err := m.Svc.State(SQLServiceName)
	if err == nil && st != SvcStopped {
		return fmt.Errorf("the SQL service is %s, expected stopped", st)
	}
	return err
}

// live (BL-1550): the SQL service was not stopped for this update. It goes on running the previous program unless the update
// took (updated); only then is it moved to the new program.
func (m *Manager) finishSQLUpdate(progDir string, wasRunning, replaced, programReady, live, updated bool) (bool, string) {
	launchGrantSkipped := false
	if replaced {
		if !programReady {
			if wasRunning && !live {
				return false, "The SQL service remains stopped because the recorder program could not be restored."
			}
			return false, ""
		}
		granted, err := m.restoreSQLLaunchAccess(progDir)
		if err != nil && live && wasRunning {
			return false, "The SQL service goes on with the previous program because its launch permissions could not be restored."
		}
		if err != nil {
			return false, "The SQL service is stopped because its launch permissions could not be restored."
		}
		launchGrantSkipped = !granted
	}
	if !wasRunning || (live && !updated) {
		return false, ""
	}
	var err error
	if live {
		err = m.cycleService(SQLServiceName)
	} else {
		err = m.Svc.Start(SQLServiceName)
		if w, ok := m.Svc.(updateServiceWaiter); ok && err == nil {
			err = w.waitForUpdateService(SQLServiceName, SvcRunning, updateStartTimeout, m.Env.Sleep)
		}
	}
	if err != nil {
		if launchGrantSkipped {
			return false, "The SQL service could not be restarted because its launch permission was not restored (custom or missing install record). Run install-sql again."
		}
		return false, "The SQL service could not be restarted and may still be stopped."
	}
	return true, ""
}

func (m *Manager) restoreSQLLaunchAccess(progDir string) (granted bool, err error) {
	return m.grantSQLLaunch(progDir, filepath.Join(progDir, InstalledExeName))
}

// grantSQLLaunch gives the SQL service its launch entries for the program file
// exe: the installed program, or the staged one that is about to replace it.
func (m *Manager) grantSQLLaunch(progDir, exe string) (granted bool, err error) {
	rec, err := readSQLInstallRecord(sqlInstallMarkerPath(progDir))
	if err != nil {
		return false, nil //nolint:nilerr // a missing record means install-sql never finished; nothing to restore
	}
	if !isInstalledConfigPath(progDir, rec.Config) {
		return false, nil
	}
	granter, ok := m.Env.(sqlLaunchGranter)
	if !ok {
		return false, errors.New("blackbox: cannot grant the SQL service read access on this system")
	}
	sid, err := sqlServiceSID(SQLServiceName)
	if err != nil {
		return false, err
	}
	err = granter.GrantSQLLaunchAccess(exe, installedPaths(progDir).ConfigPath, sid)
	return err == nil, err
}

// afterNoChange starts the recorder again when it ran before and the program was
// never replaced, and says in the error whether it runs.
func (m *Manager) afterNoChange(wasRunning bool, ue *UpdateError) error {
	if wasRunning {
		ue.Running = m.recoverService()
		if ue.Running {
			ue.Message += " The recorder is running with the previous program."
		} else {
			ue.Message += " The recorder is stopped. Press Start on the Blackbox, or check Services in Windows."
		}
	} else {
		ue.Message += " The recorder was stopped and stays stopped."
	}
	return ue
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
