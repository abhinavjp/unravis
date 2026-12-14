package localci

import (
	"context"
	"encoding/json"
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

func TestExclusiveHistoryRecordsHold(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	restore := SetExclusiveClockForTest(func() time.Time { return now }, nil)
	defer restore()
	release, err := HoldExclusiveWith(context.Background(), "resource x", dir, ExclusiveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(42 * time.Second)
	release()
	data, err := os.ReadFile(filepath.Join(dir, "resource_x.history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d lines", len(lines))
	}
	var entry struct {
		Resource string `json:"resource"`
		HeldSecs int    `json:"heldSecs"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Resource != "resource x" || entry.HeldSecs != 42 {
		t.Fatalf("entry: %+v", entry)
	}
}

func TestExclusiveHistoryRecordsStolenLock(t *testing.T) {
	const pid = 2147483646
	if processAlive(pid) {
		t.Skip("test pid is alive")
	}
	dir := t.TempDir()
	since := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	if err := os.WriteFile(filepath.Join(dir, "stolen.lock"), []byte(fmt.Sprintf("%d %d", pid, since.Unix())), 0o600); err != nil {
		t.Fatal(err)
	}
	release, err := HoldExclusiveWith(context.Background(), "stolen", dir, ExclusiveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	history := filepath.Join(dir, "stolen.history.jsonl")
	read := func() []string {
		t.Helper()
		data, err := os.ReadFile(history)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	lines := read()
	if len(lines) != 1 {
		t.Fatalf("before release: got %d lines, want 1", len(lines))
	}
	var stolen struct {
		Event      string `json:"event"`
		Resource   string `json:"resource"`
		StalePID   int    `json:"stalePid"`
		StaleSince string `json:"staleSince"`
		Reason     string `json:"reason"`
		By         int    `json:"by"`
		At         string `json:"at"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &stolen); err != nil {
		t.Fatal(err)
	}
	if stolen.Event != "stolen" || stolen.Resource != "stolen" || stolen.StalePID != pid || stolen.StaleSince != since.Format(time.RFC3339) || stolen.Reason != "process gone" || stolen.By != os.Getpid() {
		t.Fatalf("stolen entry: %+v", stolen)
	}
	if _, err := time.Parse(time.RFC3339, stolen.At); err != nil {
		t.Fatalf("invalid at: %v", err)
	}
	release()
	lines = read()
	if len(lines) != 2 {
		t.Fatalf("after release: got %d lines, want 2", len(lines))
	}
	var released struct {
		Event string `json:"event"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &released); err != nil {
		t.Fatal(err)
	}
	if released.Event != "released" {
		t.Fatalf("release entry: %+v", released)
	}
}

func TestExclusiveHistoryRetainsNewest200(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	restore := SetExclusiveClockForTest(func() time.Time { return now }, nil)
	defer restore()
	for i := 0; i < 205; i++ {
		release, err := HoldExclusiveWith(context.Background(), "retention", dir, ExclusiveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
		release()
	}
	data, err := os.ReadFile(filepath.Join(dir, "retention.history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 200 {
		t.Fatalf("got %d lines, want 200", len(lines))
	}
	var entry struct {
		ReleasedAt string `json:"releasedAt"`
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.ReleasedAt != now.Format(time.RFC3339) {
		t.Fatalf("last release %q, want %q", entry.ReleasedAt, now.Format(time.RFC3339))
	}
}

func TestExclusiveHistoryFailureDoesNotPreventRelease(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "unwritable.history.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := HoldExclusiveWith(context.Background(), "unwritable", dir, ExclusiveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	release()
	release, err = HoldExclusiveWith(context.Background(), "unwritable", dir, ExclusiveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	release()
}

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
func TestExclusiveKeepStaleNeverRemovesTheFile(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/res.lock"
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", 0x7FFFFFF0, time.Now().Unix())), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{KeepStale: true, MaxWait: time.Minute})
	var stale *StaleLockError
	if !errors.As(err, &stale) {
		t.Fatalf("got %v, want a StaleLockError", err)
	}
	if stale.Holder.Alive || !strings.Contains(stale.Reason, "no longer running") || filepath.ToSlash(stale.LockFile) != filepath.ToSlash(path) {
		t.Fatalf("stale %+v", stale)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("KeepStale removed the file: %v", err)
	}
	release, err := acquireExclusiveOpts(context.Background(), "res", dir, ExclusiveOptions{})
	if err != nil {
		t.Fatalf("the default still takes a dead holder's lock: %v", err)
	}
	release()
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
