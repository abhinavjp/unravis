package localci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// exclusiveLocks has one one-slot channel per name in local-ci.yml "exclusive". A job instance that names a resource
// holds it for its whole run, so two of them (the legs of a matrix, or jobs of two runs the agent has going) never use
// the same per-PC object at the same time. The holder already owns a run slot, so waiting cannot deadlock the slots.
// The channel covers one process; every queue item runs in a process of its own, so a lock file (see lockFile) covers
// the processes of one PC.
var exclusiveLocks sync.Map // name -> chan struct{}

const (
	exclusivePoll    = 2 * time.Second // how often a waiter looks at the lock file again
	exclusiveMaxHold = 6 * time.Hour   // a lock file older than this is taken as left behind, even if its pid is alive
)

// ExclusiveOptions tunes one wait for a resource. The zero value is the agent's behaviour: wait for ever, say so once, and
// take a lock file whose process is gone.
type ExclusiveOptions struct {
	// MaxWait ends the wait with a *LockWaitError once the resource has been busy this long. 0 = wait for ever.
	MaxWait time.Duration
	// ProgressEvery repeats OnWait while the resource stays busy. 0 = OnWait is called once, when the wait starts.
	ProgressEvery time.Duration
	// Poll is how often the lock file is looked at again. 0 = exclusivePoll.
	Poll time.Duration
	// KeepStale leaves a lock file whose process is gone (or that is older than exclusiveMaxHold) where it is and ends
	// the wait with a *StaleLockError that names it. Nothing is ever deleted on the caller's behalf.
	KeepStale bool
	// OnWait is called when the resource is found busy and then every ProgressEvery. now is read at the call.
	OnWait func(WaitInfo)
}

// Holder is what the lock file says about the process that holds a resource.
type Holder struct {
	Known bool      // the file named a process and a time
	PID   int       // the holder's process id
	Name  string    // its program name, when the system tells it
	Since time.Time // when it took the lock
	Alive bool      // the process is still running
	Raw   string    // the file's text, for a file that could not be understood
}

// WaitInfo describes a wait in progress.
type WaitInfo struct {
	Resource  string
	Waited    time.Duration
	Limit     time.Duration // MaxWait, 0 = none
	LockFile  string        // "" when the lock is held inside this process only
	InProcess bool          // another run inside this same process holds it
	Holder    Holder
	Now       time.Time
}

// LockWaitError is returned when MaxWait ran out.
type LockWaitError struct{ WaitInfo }

func (e *LockWaitError) Error() string {
	return fmt.Sprintf("gave up waiting for %q after %s: %s", e.Resource, roundSecs(e.Waited), e.Describe())
}

// StaleLockError is returned with KeepStale when the lock file looks left behind.
type StaleLockError struct {
	WaitInfo
	Reason string
}

func (e *StaleLockError) Error() string {
	return fmt.Sprintf("the lock on %q looks stale (%s): %s", e.Resource, e.Reason, e.Describe())
}

// Describe says who holds the resource, as far as that is known.
func (w WaitInfo) Describe() string {
	if w.InProcess {
		return "held by another run inside this same process"
	}
	h := w.Holder
	if !h.Known {
		if strings.TrimSpace(h.Raw) == "" {
			return "held by someone, but the lock file does not say who"
		}
		return fmt.Sprintf("held by someone, the lock file says %q", h.Raw)
	}
	who := fmt.Sprintf("pid %d", h.PID)
	if h.Name != "" {
		who = fmt.Sprintf("%s (pid %d)", h.Name, h.PID)
	}
	state := "still running"
	if !h.Alive {
		state = "no longer running"
	}
	return fmt.Sprintf("held by %s, %s, since %s ago", who, state, roundSecs(w.Now.Sub(h.Since)))
}

func roundSecs(d time.Duration) time.Duration {
	if d < 0 {
		d = 0
	}
	return d.Round(time.Second)
}

// readHolder reads the lock file and the process it names.
func readHolder(path string) Holder {
	b, err := readLock(path)
	if err != nil {
		return Holder{}
	}
	h := Holder{Raw: strings.TrimSpace(string(b))}
	f := strings.Fields(h.Raw)
	if len(f) != 2 {
		return h
	}
	pid, err1 := strconv.Atoi(f[0])
	at, err2 := strconv.ParseInt(f[1], 10, 64)
	if err1 != nil || err2 != nil {
		return h
	}
	h.Known, h.PID, h.Since = true, pid, time.Unix(at, 0)
	h.Alive = processAlive(pid)
	if h.Alive {
		h.Name = processName(pid)
	}
	return h
}

// exclusiveNow and exclusiveAfter are test seams for deterministic clock/wait testing.
var (
	exclusiveNow   = time.Now
	exclusiveAfter = time.After
)

// SetExclusiveClockForTest replaces the clock and wait functions used by the
// exclusive lock loop and returns a restore function. Test-only.
func SetExclusiveClockForTest(now func() time.Time, after func(time.Duration) <-chan time.Time) (restore func()) {
	oldNow, oldAfter := exclusiveNow, exclusiveAfter
	if now != nil {
		exclusiveNow = now
	}
	if after != nil {
		exclusiveAfter = after
	}
	return func() {
		exclusiveNow, exclusiveAfter = oldNow, oldAfter
	}
}

// waitReporter calls OnWait at the first busy look and then every ProgressEvery.
type waitReporter struct {
	o     ExclusiveOptions
	start time.Time
	last  time.Time
	said  bool
}

func (r *waitReporter) report(info func() WaitInfo) {
	if r.o.OnWait == nil {
		return
	}
	now := exclusiveNow()
	if r.said && (r.o.ProgressEvery <= 0 || now.Sub(r.last) < r.o.ProgressEvery) {
		return
	}
	r.said, r.last = true, now
	w := info()
	w.Waited, w.Limit, w.Now = now.Sub(r.start), r.o.MaxWait, now
	r.o.OnWait(w)
}

// acquireExclusive waits for the resource, calling onWait once when it is busy. When lockDir is set the resource is also
// held across processes through <lockDir>/<name>.lock. release must be called exactly once.
func acquireExclusive(ctx context.Context, name, lockDir string, onWait func()) (release func(), err error) {
	o := ExclusiveOptions{}
	if onWait != nil {
		o.OnWait = func(WaitInfo) { onWait() }
	}
	return acquireExclusiveOpts(ctx, name, lockDir, o)
}

func acquireExclusiveOpts(ctx context.Context, name, lockDir string, o ExclusiveOptions) (release func(), err error) {
	v, _ := exclusiveLocks.LoadOrStore(name, make(chan struct{}, 1))
	ch := v.(chan struct{})
	rep := &waitReporter{o: o, start: exclusiveNow()}
	inProcess := func() WaitInfo { return WaitInfo{Resource: name, InProcess: true} }
	select {
	case ch <- struct{}{}:
	default:
		rep.report(inProcess)
		var limit <-chan time.Time
		if o.MaxWait > 0 {
			t := time.NewTimer(o.MaxWait)
			defer t.Stop()
			limit = t.C
		}
	inLine:
		for {
			var tick <-chan time.Time
			var tk *time.Timer
			if o.ProgressEvery > 0 {
				tk = time.NewTimer(o.ProgressEvery)
				tick = tk.C
			}
			select {
			case ch <- struct{}{}:
				if tk != nil {
					tk.Stop()
				}
				break inLine
			case <-ctx.Done():
				if tk != nil {
					tk.Stop()
				}
				return nil, ctx.Err()
			case <-limit:
				if tk != nil {
					tk.Stop()
				}
				w := inProcess()
				now := exclusiveNow()
				w.Waited, w.Limit, w.Now = now.Sub(rep.start), o.MaxWait, now
				return nil, &LockWaitError{w}
			case <-tick:
				rep.report(inProcess)
			}
		}
	}
	if lockDir == "" {
		return func() { <-ch }, nil
	}
	unlock, err := lockFileOpts(ctx, name, filepath.Join(lockDir, safeLockName(name)+".lock"), o, rep)
	if err != nil {
		<-ch
		return nil, err
	}
	return func() { unlock(); <-ch }, nil
}

func safeLockName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' && c != '.' {
			b[i] = '_'
		}
	}
	return string(b)
}

// lockFile takes path with O_EXCL. The file holds "<pid> <unix seconds>". A file whose pid is gone, or older than
// exclusiveMaxHold, was left by a process that died holding it: it is removed and the waiter tries again.
func lockFile(ctx context.Context, path string, onWait func()) (unlock func(), err error) {
	o := ExclusiveOptions{}
	if onWait != nil {
		o.OnWait = func(WaitInfo) { onWait() }
	}
	return lockFileOpts(ctx, "", path, o, &waitReporter{o: o, start: exclusiveNow()})
}

// lockFileOpts is lockFile with the options of ExclusiveOptions. With KeepStale a left-behind file is reported, not removed.
func lockFileOpts(ctx context.Context, name, path string, o ExclusiveOptions, rep *waitReporter) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	poll := o.Poll
	if poll <= 0 {
		poll = exclusivePoll
	}
	if err := yieldToForeignWaiter(ctx, path, poll); err != nil {
		return nil, err
	}
	removeWaiter := func() {}
	defer func() { removeWaiter() }()
	mine := fmt.Sprintf("%d %d", os.Getpid(), exclusiveNow().Unix())
	info := func() WaitInfo { return WaitInfo{Resource: name, LockFile: path, Holder: readHolder(path)} }
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640) //nolint:gosec // path is under the store
		if err == nil {
			_, werr := f.WriteString(mine)
			_ = f.Close()
			if werr != nil {
				_ = os.Remove(path)
				return nil, werr
			}
			tookAt := exclusiveNow()
			waited := tookAt.Sub(rep.start)
			return func() {
				appendExclusiveHistory(name, path, tookAt, waited)
				// Only remove our own file: if it was judged stale and replaced, the new holder's stays.
				if b, err := readLock(path); err == nil && string(b) == mine {
					_ = os.Remove(path)
				}
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if b, rerr := readLock(path); rerr == nil && lockIsStale(string(b), exclusiveNow()) {
			if again, e := readLock(path); e == nil && string(again) == string(b) {
				if !o.KeepStale {
					appendStolenHistory(name, path, string(b))
					_ = os.Remove(path)
					continue
				}
				w := info()
				now := exclusiveNow()
				w.Waited, w.Limit, w.Now = now.Sub(rep.start), o.MaxWait, now
				reason := "its process is no longer running"
				if w.Holder.Known && w.Holder.Alive {
					reason = fmt.Sprintf("it was taken more than %s ago", exclusiveMaxHold)
				}
				return nil, &StaleLockError{WaitInfo: w, Reason: reason}
			}
		}
		removeWaiter = registerWaiter(path) // stands in line; the file is refreshed on every look
		rep.report(info)
		now := exclusiveNow()
		if o.MaxWait > 0 && now.Sub(rep.start) >= o.MaxWait {
			w := info()
			w.Waited, w.Limit, w.Now = now.Sub(rep.start), o.MaxWait, now
			return nil, &LockWaitError{w}
		}
		pause := poll
		if o.MaxWait > 0 {
			if left := o.MaxWait - now.Sub(rep.start); left < pause {
				pause = left
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-exclusiveAfter(pause):
		}
	}
}

// appendExclusiveHistory records a completed file lock on a best-effort basis.
func appendExclusiveHistory(name, lockPath string, tookAt time.Time, waited time.Duration) {
	args := make([]string, len(os.Args))
	for i, arg := range os.Args {
		lower := strings.ToLower(arg)
		if strings.Contains(lower, "token") || strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "key=") {
			args[i] = "<redacted>"
		} else {
			args[i] = arg
		}
	}
	command := strings.Join(args, " ")
	if len(command) > 300 {
		command = command[:300]
	}
	releasedAt := exclusiveNow()
	record := struct {
		Event      string `json:"event"`
		Resource   string `json:"resource"`
		PID        int    `json:"pid"`
		Program    string `json:"program"`
		Args       string `json:"args"`
		TookAt     string `json:"tookAt"`
		ReleasedAt string `json:"releasedAt"`
		HeldSecs   int64  `json:"heldSecs"`
		WaitedSecs int64  `json:"waitedSecs"`
	}{"released", name, os.Getpid(), processName(os.Getpid()), command, tookAt.UTC().Format(time.RFC3339), releasedAt.UTC().Format(time.RFC3339), int64(releasedAt.Sub(tookAt) / time.Second), int64(waited / time.Second)}
	writeExclusiveHistory(name, lockPath, record)
}

func appendStolenHistory(name, lockPath, content string) {
	f := strings.Fields(content)
	if len(f) != 2 {
		return
	}
	pid, err1 := strconv.Atoi(f[0])
	since, err2 := strconv.ParseInt(f[1], 10, 64)
	if err1 != nil || err2 != nil {
		return
	}
	reason := "process gone"
	if processAlive(pid) {
		reason = "held too long"
	}
	record := struct {
		Event      string `json:"event"`
		Resource   string `json:"resource"`
		StalePID   int    `json:"stalePid"`
		StaleSince string `json:"staleSince"`
		Reason     string `json:"reason"`
		By         int    `json:"by"`
		At         string `json:"at"`
	}{"stolen", name, pid, time.Unix(since, 0).UTC().Format(time.RFC3339), reason, os.Getpid(), exclusiveNow().UTC().Format(time.RFC3339)}
	writeExclusiveHistory(name, lockPath, record)
}

func writeExclusiveHistory(name, lockPath string, record any) {
	line, err := json.Marshal(record)
	if err != nil {
		return
	}
	path := filepath.Join(filepath.Dir(lockPath), safeLockName(name)+".history.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return
	}
	_, err = f.Write(append(line, '\n'))
	_ = f.Close()
	if err != nil {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.SplitAfter(string(data), "\n")
	if len(lines) <= 201 {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".history-*")
	if err != nil {
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	_, err = tmp.WriteString(strings.Join(lines[len(lines)-201:], ""))
	if closeErr := tmp.Close(); err != nil || closeErr != nil {
		return
	}
	_ = os.Rename(tmpPath, path)
}

// lockIsStale reports whether the lock file content names a process that is gone or a hold older than exclusiveMaxHold.
// Content that cannot be read (a writer that has not finished) is not stale yet.
func lockIsStale(content string, now time.Time) bool {
	f := strings.Fields(content)
	if len(f) != 2 {
		return false
	}
	pid, err1 := strconv.Atoi(f[0])
	at, err2 := strconv.ParseInt(f[1], 10, 64)
	if err1 != nil || err2 != nil {
		return false
	}
	if now.Sub(time.Unix(at, 0)) > exclusiveMaxHold {
		return true
	}
	return !processAlive(pid)
}

// readLock reads a lock file (a path under the store).
func readLock(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:gosec // path is under the store
}

// HoldExclusive takes the named resource for a caller outside a run (the pre-push gate of a developer who shares the PC with the
// agent): it waits like a job does, with the same cross-process lock under lockDir. release must be called exactly once.
func HoldExclusive(ctx context.Context, name, lockDir string, onWait func()) (release func(), err error) {
	return acquireExclusive(ctx, name, lockDir, onWait)
}

// HoldExclusiveWith is HoldExclusive with a wait limit, repeated progress reports and the choice not to remove a left-behind lock file.
func HoldExclusiveWith(ctx context.Context, name, lockDir string, o ExclusiveOptions) (release func(), err error) {
	return acquireExclusiveOpts(ctx, name, lockDir, o)
}
