package localci

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestExclusiveTakesTurns(t *testing.T) {
	var inside, worst int32
	var waited int32
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := acquireExclusive(context.Background(), "test-turns", "", func() { atomic.AddInt32(&waited, 1) })
			if err != nil {
				t.Error(err)
				return
			}
			n := atomic.AddInt32(&inside, 1)
			for {
				w := atomic.LoadInt32(&worst)
				if n <= w || atomic.CompareAndSwapInt32(&worst, w, n) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			atomic.AddInt32(&inside, -1)
			release()
		}()
	}
	wg.Wait()
	if worst != 1 {
		t.Fatalf("%d holders at once, want 1", worst)
	}
	if waited == 0 {
		t.Fatal("nobody waited, so the test did not overlap")
	}
}

func TestExclusiveNamesAreIndependent(t *testing.T) {
	a, err := acquireExclusive(context.Background(), "test-a", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a()
	b, err := acquireExclusive(context.Background(), "test-b", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	b()
}

func TestExclusiveWaitEndsWithTheRun(t *testing.T) {
	held, err := acquireExclusive(context.Background(), "test-cancel", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer held()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := acquireExclusive(ctx, "test-cancel", "", nil); err == nil {
		t.Fatal("a cancelled wait must give up")
	}
}

func TestExclusiveLockFileHoldsAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/res.lock"
	first, err := lockFile(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := lockFile(ctx, path, nil); err == nil {
		t.Fatal("a second holder got the lock while the first still had it")
	}
	first()
	second, err := lockFile(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	second()
}

func TestExclusiveLockFileOfADeadProcessIsTaken(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/res.lock"
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", 0x7FFFFFF0, time.Now().Unix())), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	unlock, err := lockFile(ctx, path, nil)
	if err != nil {
		t.Fatalf("a lock left by a dead process was not taken: %v", err)
	}
	unlock()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unlock left the file")
	}
}

func TestExclusiveLockFileOfALiveButOldHolderIsTaken(t *testing.T) {
	old := time.Now().Add(-exclusiveMaxHold - time.Minute).Unix()
	if !lockIsStale(fmt.Sprintf("%d %d", os.Getpid(), old), time.Now()) {
		t.Fatal("a hold older than the cap should be stale")
	}
	if lockIsStale(fmt.Sprintf("%d %d", os.Getpid(), time.Now().Unix()), time.Now()) {
		t.Fatal("a fresh hold by a live process is not stale")
	}
	if lockIsStale("", time.Now()) || lockIsStale("garbage", time.Now()) {
		t.Fatal("unreadable content is not stale yet")
	}
}

func TestExclusiveAcrossTwoAcquiresWithLockDir(t *testing.T) {
	dir := t.TempDir()
	a, err := acquireExclusive(context.Background(), "res x", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := acquireExclusive(ctx, "res x", dir, nil); err == nil {
		t.Fatal("second acquire succeeded while held")
	}
	a()
	b, err := acquireExclusive(context.Background(), "res x", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	b()
}

// A step named in step-exclusive waits for the resource and the other steps of the job do not.
func TestStepExclusiveWaitsOnlyThatStep(t *testing.T) {
	needBash(t)
	h := newHarness(t, `
name: m
on: push
jobs:
  j:
    runs-on: ubuntu-24.04
    steps:
      - name: free
        run: echo free-ran
      - name: guarded
        run: echo guarded-ran
`)
	h.opts.LockDir = t.TempDir()
	cfg, err := ParseLocalConfig([]byte("jobs:\n  wf.yml:\n    j:\n      step-exclusive:\n        guarded: a-name\n"))
	if err != nil {
		t.Fatal(err)
	}
	h.opts.Config = cfg
	held, err := acquireExclusive(context.Background(), "a-name", h.opts.LockDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan *RunResult, 1)
	go func() { done <- h.run() }()
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(h.logText(), "waiting for the exclusive resource") {
		if time.Now().After(deadline) {
			t.Fatalf("the guarded step never waited:\n%s", h.logText())
		}
		time.Sleep(50 * time.Millisecond) // winok: polls a log condition under a 20 s deadline
	}
	if !strings.Contains(h.logText(), "step 1/2 free ... ok") {
		t.Fatalf("the free step should not wait:\n%s", h.logText())
	}
	select {
	case <-done:
		t.Fatal("the run finished while the resource was held")
	default:
	}
	held()
	res := <-done
	if got := job(t, res, "j").Status; got != "success" {
		t.Fatalf("job %s:\n%s", got, h.logText())
	}
}

// A run that is cancelled while a step stands in line for the resource is cancelled, not failed: it says nothing
// about the code, so the comparison with GitHub must not count it as a failure.
func TestCancelWhileWaitingForTheResourceIsCancelledNotFailed(t *testing.T) {
	needBash(t)
	h := newHarness(t, `
name: m
on: push
jobs:
  j:
    runs-on: ubuntu-24.04
    steps:
      - name: guarded
        run: echo guarded-ran
`)
	h.opts.LockDir = t.TempDir()
	cfg, err := ParseLocalConfig([]byte("jobs:\n  wf.yml:\n    j:\n      step-exclusive:\n        guarded: a-name\n"))
	if err != nil {
		t.Fatal(err)
	}
	h.opts.Config = cfg
	held, err := acquireExclusive(context.Background(), "a-name", h.opts.LockDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer held()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *RunResult, 1)
	go func() {
		res, _ := Run(ctx, h.opts)
		done <- res
	}()
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(h.logText(), "waiting for the exclusive resource") {
		if time.Now().After(deadline) {
			t.Fatalf("the guarded step never waited:\n%s", h.logText())
		}
		time.Sleep(50 * time.Millisecond) // winok: polls a log condition under a 20 s deadline
	}
	cancel()
	res := <-done
	if res.Conclusion != "cancelled" {
		t.Fatalf("run %s, want cancelled:\n%s", res.Conclusion, h.logText())
	}
	if got := job(t, res, "j").Status; got != "cancelled" {
		t.Fatalf("job %s, want cancelled", got)
	}
}

// Time spent standing in line for the resource does not use up the job's timeout-minutes.
func TestWaitingForTheResourceDoesNotUseTheJobTimeout(t *testing.T) {
	needBash(t)
	h := newHarness(t, `
name: m
on: push
jobs:
  j:
    runs-on: ubuntu-24.04
    steps:
      - name: guarded
        run: echo guarded-ran
`)
	h.opts.LockDir = t.TempDir()
	h.opts.jobTimeoutOverride = 3 * time.Second
	cfg, err := ParseLocalConfig([]byte("jobs:\n  wf.yml:\n    j:\n      step-exclusive:\n        guarded: a-name\n"))
	if err != nil {
		t.Fatal(err)
	}
	h.opts.Config = cfg
	held, err := acquireExclusive(context.Background(), "a-name", h.opts.LockDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan *RunResult, 1)
	go func() { done <- h.run() }()
	time.Sleep(4 * time.Second) // winok: stands in line for longer than the whole job limit
	held()
	res := <-done
	if got := job(t, res, "j").Status; got != "success" {
		t.Fatalf("job %s after the wait, want success:\n%s", got, h.logText())
	}
}

// A wait with a limit says so every ProgressEvery, names the holder from the lock file, and ends with a LockWaitError
// when the limit runs out. The lock file stays.
func TestExclusiveWaitLimitReportsTheHolderAndGivesUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "res.lock")
	now := time.Now()
	var waits int
	oldNow, oldAfter := exclusiveNow, exclusiveAfter
	exclusiveNow = func() time.Time { return now }
	exclusiveAfter = func(d time.Duration) <-chan time.Time {
		waits++
		now = now.Add(d)
		ch := make(chan time.Time, 1)
		ch <- now
		return ch
	}
	t.Cleanup(func() { exclusiveNow, exclusiveAfter = oldNow, oldAfter })

	setHolderStarted(t, now.Add(-2*time.Minute))
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", os.Getpid(), now.Add(-90*time.Second).Unix())), 0o600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var seen []WaitInfo
	waitsAtFirst := -1
	_, err := acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{
		MaxWait: 400 * time.Millisecond, ProgressEvery: 100 * time.Millisecond, Poll: 20 * time.Millisecond,
		OnWait: func(w WaitInfo) {
			mu.Lock()
			if len(seen) == 0 {
				waitsAtFirst = waits
			}
			seen = append(seen, w)
			mu.Unlock()
		},
	})
	var busy *LockWaitError
	if !errors.As(err, &busy) {
		t.Fatalf("got %v, want a LockWaitError", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) < 3 {
		t.Fatalf("%d progress calls in 400 ms at 100 ms, want at least 3", len(seen))
	}
	if waitsAtFirst != 0 || seen[0].Waited != 0 {
		t.Fatalf("the first call waited %s (%d wait calls), want at once without waiting", seen[0].Waited, waitsAtFirst)
	}
	h := busy.Holder
	if !h.Known || h.PID != os.Getpid() || !h.Alive {
		t.Fatalf("holder %+v, want this live process", h)
	}
	if age := busy.Now.Sub(h.Since); age < 89*time.Second {
		t.Fatalf("holder age %s, want about 90 s", age)
	}
	if !strings.Contains(busy.Describe(), fmt.Sprintf("pid %d", os.Getpid())) || !strings.Contains(busy.Describe(), "still running") {
		t.Fatalf("describe: %s", busy.Describe())
	}
	if busy.Limit != 400*time.Millisecond || busy.Waited < 400*time.Millisecond {
		t.Fatalf("limit %s waited %s", busy.Limit, busy.Waited)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the lock file must stay: %v", err)
	}
}

// With KeepStale a lock file whose process is gone ends the wait at once and is not removed; without it the file is taken.
// A holder that was killed leaves its lock file. KeepStale never takes a lock that may be in use, but releases one whose holder and
// everything it started are gone, and keeps waiting while a program it started still runs.
func TestExclusiveKeepStaleReleasesAKilledHoldersLock(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/res.lock"
	write := func() {
		if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", 0x7FFFFFF0, time.Now().Unix())), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := holderTreeAlive
	t.Cleanup(func() { holderTreeAlive = old })

	// nothing of the dead holder runs: released, and the caller is told
	write()
	holderTreeAlive = func(int, time.Time) bool { return false }
	var released []Holder
	release, err := acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{KeepStale: true, MaxWait: time.Minute, OnRelease: func(h Holder) { released = append(released, h) }})
	if err != nil {
		t.Fatalf("a dead holder with nothing left running must be released: %v", err)
	}
	release()
	if len(released) != 1 || released[0].PID != 0x7FFFFFF0 {
		t.Fatalf("the release was not reported: %+v", released)
	}

	// a program the holder started is still running: the lock stays and the wait ends at its limit
	write()
	holderTreeAlive = func(int, time.Time) bool { return true }
	_, err = acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{KeepStale: true, MaxWait: 300 * time.Millisecond, Poll: 50 * time.Millisecond})
	var busy *LockWaitError
	if !errors.As(err, &busy) {
		t.Fatalf("got %v, want the wait limit while the holder's program runs", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the lock of a holder whose program still runs was removed: %v", err)
	}

	// without KeepStale a dead holder's lock is still simply taken
	release, err = acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{})
	if err != nil {
		t.Fatalf("the default takes a dead holder's lock: %v", err)
	}
	release()
}

// A live holder older than the hold limit is not released by KeepStale: its process may still use the resource.
func TestExclusiveKeepStaleKeepsAnOldButLiveHoldersLock(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/res.lock"
	old := time.Now().Add(-exclusiveMaxHold - time.Hour).Unix()
	setHolderStarted(t, time.Unix(old, 0))
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", os.Getpid(), old)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{KeepStale: true, MaxWait: time.Minute})
	var stale *StaleLockError
	if !errors.As(err, &stale) || !stale.Holder.Alive {
		t.Fatalf("got %v, want a StaleLockError naming a live holder", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("KeepStale removed the file of a live holder: %v", err)
	}
}

// The limit also covers a wait on another run inside this same process.
func TestExclusiveWaitLimitInProcess(t *testing.T) {
	held, err := acquireExclusive(context.Background(), "test-limit-inproc", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer held()
	calls := 0
	_, err = acquireExclusiveOpts(context.Background(), "test-limit-inproc", "", ExclusiveOptions{
		MaxWait: 250 * time.Millisecond, ProgressEvery: 50 * time.Millisecond,
		OnWait: func(w WaitInfo) {
			calls++
			if !w.InProcess {
				t.Errorf("want InProcess: %+v", w)
			}
		},
	})
	var busy *LockWaitError
	if !errors.As(err, &busy) || !strings.Contains(busy.Describe(), "inside this same process") {
		t.Fatalf("got %v", err)
	}
	if calls < 3 {
		t.Fatalf("%d progress calls, want at least 3", calls)
	}
}

// Without ProgressEvery the callback is called once, as the agent has always done.
func TestExclusiveOnWaitOnceByDefault(t *testing.T) {
	dir := t.TempDir()
	first, err := acquireExclusive(context.Background(), "res once", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	calls := 0
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := acquireExclusiveOpts(ctx, "res once", dir, ExclusiveOptions{Poll: 20 * time.Millisecond, OnWait: func(WaitInfo) { calls++ }}); err == nil {
		t.Fatal("got the lock while held")
	}
	if calls != 1 {
		t.Fatalf("%d calls, want 1", calls)
	}
}

func setHolderStarted(t *testing.T, at time.Time) {
	t.Helper()
	t.Cleanup(SetHolderStartForTest(at))
}

// Windows gives the id of an ended holder to a new program. That program began after the lock was taken, so it is not the holder and
// must not keep the resource blocked for ever.
func TestExclusiveReusedHolderIDDoesNotBlock(t *testing.T) {
	for _, age := range []time.Duration{time.Minute, exclusiveMaxHold + time.Hour} {
		dir := t.TempDir()
		taken := time.Now().Add(-age)
		if err := os.WriteFile(dir+"/res.lock", []byte(fmt.Sprintf("%d %d", os.Getpid(), taken.Unix())), 0o600); err != nil {
			t.Fatal(err)
		}
		setHolderStarted(t, taken.Add(30*time.Second))
		oldTree := holderTreeAlive
		holderTreeAlive = func(int, time.Time) bool { return false }
		release, err := acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{KeepStale: true, MaxWait: time.Second})
		holderTreeAlive = oldTree
		if err != nil {
			t.Fatalf("age %s: a reused id blocked the resource: %v", age, err)
		}
		release()
	}
}

// The process that took the lock began before it did: it is the holder, whatever the rounding to whole seconds says.
func TestHolderAliveKeepsTheRealHolder(t *testing.T) {
	if !holderAlive(os.Getpid(), time.Now()) {
		t.Fatal("this process holds the lock and runs")
	}
	setHolderStarted(t, time.Now())
	if !holderAlive(os.Getpid(), time.Unix(time.Now().Unix(), 0)) {
		t.Fatal("a holder that took the lock in the second it began was called gone")
	}
}
