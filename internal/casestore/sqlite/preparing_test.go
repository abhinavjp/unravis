package sqlite

// W-34 (RV-DAT-3): an old case builds its helper indexes in the background after
// it is opened, and says so while it does ("Preparing this case"), so the first
// charts of a large case do not look stuck.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
)

var _ casestore.Preparer = (*Case)(nil)

func attrIndexCount(t *testing.T, c *Case) int {
	t.Helper()
	var n int
	if err := c.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='index' AND name IN ('ev_kind_counter','ev_kind_metric')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func dropAttrIndexes(t *testing.T, c *Case) {
	t.Helper()
	for _, n := range []string{"ev_kind_counter", "ev_kind_metric"} {
		if _, err := c.db.Exec("DROP INDEX IF EXISTS " + n); err != nil {
			t.Fatal(err)
		}
	}
}

func waitNotPreparing(t *testing.T, c *Case) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if !c.Preparing() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("still preparing after 15 seconds")
}

// A case that has its indexes, new or already built, is never "preparing".
func TestNewCaseIsNotPreparing(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "new")
	c := mustOpen(t, s, info.ID)
	if c.Preparing() {
		t.Fatal("an empty new case says it is preparing")
	}
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 20))); err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
	c = mustOpen(t, s, info.ID)
	if c.Preparing() {
		t.Fatal("a case with all its indexes says it is preparing")
	}
	if n := attrIndexCount(t, c); n != 2 {
		t.Fatalf("series-key indexes = %d, want 2", n)
	}
}

// The failing-before test: an older case without the series-key indexes is
// preparing from the moment it opens until the build ends, and then it is not.
func TestOlderCaseSaysPreparingUntilItsSeriesIndexesAreBuilt(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "old")
	c := mustOpen(t, s, info.ID)
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 40))); err != nil {
		t.Fatal(err)
	}
	dropAttrIndexes(t, c)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	attrBuildHook = func() {
		close(entered)
		<-release
	}
	t.Cleanup(func() { attrBuildHook = nil })
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	c = mustOpen(t, s, info.ID)
	if !c.Preparing() {
		t.Fatal("the case does not say it is preparing right after the open")
	}
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the background build never started")
	}
	if !c.Preparing() {
		t.Fatal("the case stopped saying it is preparing while the build runs")
	}
	releaseOnce()
	waitNotPreparing(t, c)
	if n := attrIndexCount(t, c); n != 2 {
		t.Fatalf("series-key indexes after the build = %d, want 2", n)
	}
	if got := c.attrIdx.Load(); got != 1 {
		t.Fatalf("attrIdx = %d, want 1", got)
	}
}

// A query that finds an import running goes on without the indexes; it must not
// end the "preparing" note, because the background build has not run yet.
func TestQueryBehindAnImportDoesNotEndPreparing(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "busy")
	c := mustOpen(t, s, info.ID)
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 10))); err != nil {
		t.Fatal(err)
	}
	dropAttrIndexes(t, c)
	c.attrIdx.Store(0)
	c.preparing.Store(true)
	c.importMu.Lock() // an import is running
	busy := c.ensureAttrIndexes()
	c.importMu.Unlock()
	if !busy {
		t.Fatal("a build behind a running import did not say it was busy")
	}
	if !c.Preparing() {
		t.Fatal("a query that found the import lock held ended the preparing note")
	}
}

// The background build behind a running import waits and tries again: the note
// stays up while the import runs and ends once the indexes are built.
func TestBackgroundBuildWaitsForAnImportThenEndsPreparing(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "wait")
	c := mustOpen(t, s, info.ID)
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 10))); err != nil {
		t.Fatal(err)
	}
	dropAttrIndexes(t, c)
	c.attrIdx.Store(0)
	c.importMu.Lock() // an import is running
	c.startAttrBuild()
	time.Sleep(3 * attrBuildRetry) // several turns of the retry
	if !c.Preparing() {
		t.Fatal("the note ended while an import kept the build waiting")
	}
	if n := attrIndexCount(t, c); n != 0 {
		t.Fatalf("indexes built behind a running import: %d", n)
	}
	c.importMu.Unlock()
	waitNotPreparing(t, c)
	if n := attrIndexCount(t, c); n != 2 {
		t.Fatalf("series-key indexes after the import ended = %d, want 2", n)
	}
}

// The failing-before test for the review finding: the case page opens and closes
// the case on every request. Closing every handle of the case while its series-key
// build runs must not shut the case down and cut the build off: the build holds a
// reference of its own, so it finishes, the note ends, and the next open finds the
// indexes (it would have restarted the build every time before).
func TestCloseDuringTheBuildDoesNotCutItOff(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "cut")
	c := mustOpen(t, s, info.ID)
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 40))); err != nil {
		t.Fatal(err)
	}
	dropAttrIndexes(t, c)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	attrBuildHook = func() {
		close(entered)
		<-release
	}
	t.Cleanup(func() { attrBuildHook = nil })
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	c = mustOpen(t, s, info.ID)
	st := c.caseState
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the background build never started")
	}
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }() // the only handle a request held
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("closing the request handle blocked: it shut the case down under its running build")
	}
	st.mu.Lock()
	alive := st.db != nil
	st.mu.Unlock()
	if !alive {
		t.Fatal("closing the last request handle shut the case down under its running build")
	}
	releaseOnce()
	deadline := time.Now().Add(15 * time.Second)
	for st.preparing.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if st.preparing.Load() {
		t.Fatal("still preparing after the build was released")
	}
	// The build was the last handle: it has shut the case down by now. A new open
	// finds the indexes built, so it is not preparing and starts no build.
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		_, open := s.open[info.ID]
		s.mu.Unlock()
		if !open {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	c = mustOpen(t, s, info.ID)
	defer func() { _ = c.Close() }()
	if c.Preparing() {
		t.Fatal("the next open still says preparing: the build was cut off")
	}
	if n := attrIndexCount(t, c); n != 2 {
		t.Fatalf("series-key indexes after the close during the build = %d, want 2", n)
	}
}

// Begin/Finish Free and BeginArchive need the case idle and call stopTimelineBuild
// first. Now that the series-key build holds a reference of its own, that call must
// cancel it too, or those moves would answer "in use" for as long as it runs.
func TestStopBuildCancelsTheSeriesKeyBuildAndWaits(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "stop")
	c := mustOpen(t, s, info.ID)
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 40))); err != nil {
		t.Fatal(err)
	}
	dropAttrIndexes(t, c)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	attrBuildHook = func() {
		close(entered)
		<-release
	}
	t.Cleanup(func() { attrBuildHook = nil })
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	c = mustOpen(t, s, info.ID)
	st := c.caseState
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the background build never started")
	}
	_ = c.Close() // the build's own reference is the only one left
	done := make(chan struct{})
	go func() {
		s.stopTimelineBuild(context.Background(), info.ID)
		close(done)
	}()
	st.mu.Lock()
	stop := st.attrBg.stop
	st.mu.Unlock()
	select { // the stop has reached the build
	case <-stop:
	case <-time.After(10 * time.Second):
		t.Fatal("stopTimelineBuild did not cancel the series-key build")
	}
	releaseOnce() // the build gets going, finds itself cancelled, and lets go
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("stopTimelineBuild did not return")
	}
	st.mu.Lock()
	b, refs := st.attrBg, st.refs
	st.mu.Unlock()
	if b != nil || refs != 0 {
		t.Fatalf("after the stop: series-key build %v, refs %d", b, refs)
	}
	if st.preparing.Load() {
		t.Fatal("still preparing after the build was cancelled")
	}
	// BL-667: the build was cancelled while it waited in the hook, so it must not run at all: no index is built and the case is not marked as done
	if got := st.attrIdx.Load(); got != 0 {
		t.Fatalf("the cancelled build went on and ran: attrIdx = %d, want 0", got)
	}
}

// The last request handle of a case can close while its series-key build still
// holds the case (see TestCloseDuringTheBuildDoesNotCutItOff), so Store.Close is
// what lets go of the files at shutdown: it must cancel that build and close the
// database before it returns, leaving no case.db-wal or case.db-shm behind (on
// Windows an open database would also keep the case folder locked).
func TestStoreCloseLetsGoOfTheFilesUnderARunningBuild(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "shutdown")
	c := mustOpen(t, s, info.ID)
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 40))); err != nil {
		t.Fatal(err)
	}
	dropAttrIndexes(t, c)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	attrBuildHook = func() {
		close(entered)
		<-release
	}
	t.Cleanup(func() { attrBuildHook = nil })
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	c = mustOpen(t, s, info.ID)
	st := c.caseState
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the background build never started")
	}
	if err := c.Close(); err != nil { // the build's own reference is the only one left
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() { closed <- s.Close() }()
	select { // shutdown has asked the build to stop
	case <-st.quit:
	case <-time.After(10 * time.Second):
		t.Fatal("Store.Close did not cancel the series-key build")
	}
	releaseOnce() // the build finds itself cancelled and lets go
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Store.Close did not return after the build was cancelled")
	}
	st.mu.Lock()
	open := st.db != nil
	st.mu.Unlock()
	if open {
		t.Fatal("Store.Close returned with the case database still open")
	}
	for _, name := range []string{dbName + "-wal", dbName + "-shm"} {
		if _, err := os.Stat(filepath.Join(st.dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s is still there after Store.Close (stat: %v)", name, err)
		}
	}
	if got := st.attrIdx.Load(); got != 0 {
		t.Fatalf("the cancelled build went on and ran: attrIdx = %d, want 0", got)
	}
}

// The timeline index build is background work too, and counts as preparing.
func TestTimelineBuildCountsAsPreparing(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "timeline")
	c := mustOpen(t, s, info.ID)
	importStatuses(t, c, "imp-a", 30)
	dropTimelineIndexes(t, c)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	timelineBuildHook = func() {
		close(entered)
		<-release
	}
	t.Cleanup(func() { timelineBuildHook = nil })
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)
	c = mustOpen(t, s, info.ID)
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the timeline build never started")
	}
	if !c.Preparing() {
		t.Fatal("not preparing while the timeline indexes are built")
	}
	releaseOnce()
	waitIndexes(t, c, 2)
	waitNotPreparing(t, c)
}

// BL-667: a series-key index build that failed is remembered for the case file, so reopening the case (every request does) does not read
// every event and hold the import lock again. The memory is cleared with the other build memories (verifyCache.drop) and is bounded.
func TestFailedSeriesKeyBuildIsNotRetriedOnReopen(t *testing.T) {
	s, _ := newTestStore(t)
	info := mustCreate(t, s, "failing build")
	c := mustOpen(t, s, info.ID)
	if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 10))); err != nil {
		t.Fatal(err)
	}
	dropAttrIndexes(t, c)
	// A table with the name of an index makes CREATE INDEX fail, as a full disk would.
	if _, err := c.db.Exec(`CREATE TABLE ev_kind_counter(x)`); err != nil {
		t.Fatal(err)
	}
	var tries atomic.Int32
	attrBuildHook = func() { tries.Add(1) }
	t.Cleanup(func() { attrBuildHook = nil })
	t.Cleanup(func() { attrFailed.delete(cacheKey(c.dir)) })
	clock := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	attrFailed.setClock(func() time.Time { return clock })
	t.Cleanup(func() { attrFailed.setClock(nil) })

	c.attrIdx.Store(0)
	c.ensureAttrIndexes()
	if got := c.attrIdx.Load(); got != 2 || tries.Load() != 1 {
		t.Fatalf("first build: attrIdx=%d tries=%d, want 2 and 1", got, tries.Load())
	}
	if !attrFailed.has(cacheKey(c.dir)) {
		t.Fatal("the failure was not remembered for the case file")
	}
	// the same handle, and a reopened one (a fresh handle starts at 0), do not read the case again
	c.ensureAttrIndexes()
	_ = c.Close()
	c2 := mustOpen(t, s, info.ID)
	waitNotPreparing(t, c2)
	c2.attrIdx.Store(0)
	before := tries.Load()
	if busy := c2.ensureAttrIndexes(); busy {
		t.Fatal("reported busy")
	}
	if got := c2.attrIdx.Load(); got != 2 || tries.Load() != before {
		t.Fatalf("reopened: attrIdx=%d, tries %d -> %d: the failed build was tried again", got, before, tries.Load())
	}
	// the memory expires: a transient failure (busy database, a full disk that was freed) does not last until a restart
	clock = clock.Add(attrFailedTTL - time.Second)
	c2.attrIdx.Store(0)
	c2.ensureAttrIndexes()
	if tries.Load() != before {
		t.Fatalf("tried again before the memory expired: %d", tries.Load())
	}
	clock = clock.Add(2 * time.Second)
	c2.attrIdx.Store(0)
	c2.ensureAttrIndexes()
	if tries.Load() != before+1 || c2.attrIdx.Load() != 2 {
		t.Fatalf("after expiry: tries=%d attrIdx=%d, want %d and a fresh failure remembered", tries.Load(), c2.attrIdx.Load(), before+1)
	}
	before = tries.Load()
	c2.attrIdx.Store(0)
	c2.ensureAttrIndexes()
	if tries.Load() != before {
		t.Fatal("the renewed failure was not remembered")
	}
	// clearing the memory (the case was erased or freed) lets a later case file of that name try again
	attrFailed.delete(cacheKey(c2.dir))
	c2.attrIdx.Store(0)
	c2.ensureAttrIndexes()
	if tries.Load() != before+1 {
		t.Fatalf("after the memory was cleared: tries=%d, want %d", tries.Load(), before+1)
	}
}

func TestAttrFailedMemoryIsBounded(t *testing.T) {
	f := &failedSet{m: map[string]time.Time{}}
	for i := 0; i < 3*attrFailedMax; i++ {
		f.add(fmt.Sprintf("case-%d", i))
	}
	if len(f.m) > attrFailedMax {
		t.Fatalf("%d entries, cap %d", len(f.m), attrFailedMax)
	}
	f.add("case-last")
	if !f.has("case-last") {
		t.Fatal("the newest failure was not kept")
	}
}

func TestAttrFailedMemoryExpires(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	f := &failedSet{m: map[string]time.Time{}, now: func() time.Time { return now }}
	f.add("a")
	now = now.Add(attrFailedTTL - time.Second)
	if !f.has("a") {
		t.Fatal("forgotten before the time ran out")
	}
	now = now.Add(time.Second)
	if f.has("a") || len(f.m) != 0 {
		t.Fatal("still remembered after the time ran out")
	}
	// a full set makes room by dropping the expired entries, not a live one
	for i := 0; i < attrFailedMax; i++ {
		f.add(fmt.Sprintf("old-%d", i))
	}
	now = now.Add(attrFailedTTL)
	f.add("live")
	f.add("newer")
	if !f.has("live") || !f.has("newer") || len(f.m) != 2 {
		t.Fatalf("expired entries were not the ones dropped: %d entries", len(f.m))
	}
}

// BL-667: a build that is cancelled while it waits in the hook (the case is closing) must stop there, not start reading every event first.
func TestSeriesKeyBuildCancelledDuringTheHookDoesNotRun(t *testing.T) {
	for run := 0; run < 20; run++ {
		s, _ := newTestStore(t)
		info := mustCreate(t, s, fmt.Sprintf("hook-%d", run))
		c := mustOpen(t, s, info.ID)
		if _, err := c.Import(context.Background(), tMeta("a.csv"), tBody("a"), tRun(tEvents(c, "a", 20))); err != nil {
			t.Fatal(err)
		}
		waitNotPreparing(t, c)
		dropAttrIndexes(t, c)
		c.attrIdx.Store(0)
		hooked := false
		attrBuildHook = func() { hooked = true; c.quitOnce.Do(func() { close(c.quit) }) } // the shutdown arrives while the build waits
		busy := c.ensureAttrIndexes()
		attrBuildHook = nil
		if !hooked {
			t.Fatal("the build never reached the hook")
		}
		if busy {
			t.Fatal("a cancelled build said it was busy, so the caller would try again")
		}
		if n := attrIndexCount(t, c); n != 0 {
			t.Fatalf("run %d: the cancelled build created %d indexes", run, n)
		}
		if got := c.attrIdx.Load(); got != 0 {
			t.Fatalf("run %d: attrIdx = %d after a cancelled build, want 0", run, got)
		}
		_ = c.Close()
	}
}
