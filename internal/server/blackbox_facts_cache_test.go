package server

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// SWP-1213-3: the answer of POST /api/blackbox/{id}/facts is kept for 60 seconds per Blackbox and exact window, so a loop of MCP or
// Code mode calls does not read the recording again each time.

// fakeClock is a clock a test moves by hand.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// waitForWaiters blocks until n callers wait for key's answer, so a test releases the maker only once they are registered.
func (c *bbFactsCache) waitForWaiters(t *testing.T, key bbFactsKey, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for c.waiters(key) < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d callers are waiting", c.waiters(key), n)
		}
		time.Sleep(time.Millisecond)
	}
}

func factsKey(id string, startHour int) bbFactsKey {
	return bbFactsKey{id: id, start: invT0.Add(time.Duration(startHour) * time.Hour).UnixNano(), end: invT0.Add(24 * time.Hour).UnixNano()}
}

// countingCompute answers a distinct answer per call (Read.Files is the call number) and counts its calls.
func countingCompute(n *atomic.Int32) func(context.Context) (bbFactsAnswer, bool, error) {
	return func(context.Context) (bbFactsAnswer, bool, error) {
		c := n.Add(1)
		return bbFactsAnswer{Read: bbReadSummary{Files: int(c)}}, true, nil
	}
}

func TestSWP12133FactsCacheHitWithin60sAndMissAfter(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	var n atomic.Int32
	k := factsKey("bb-1", 0)
	for i := 0; i < 3; i++ {
		if _, err := c.get(context.Background(), k, countingCompute(&n)); err != nil {
			t.Fatal(err)
		}
		clk.add(29 * time.Second) // 0, 29 and 58 seconds after the first answer
	}
	if n.Load() != 1 {
		t.Fatalf("computed %d times within 60 s, want once", n.Load())
	}
	clk.add(3 * time.Second) // 61 seconds after the first answer
	ans, err := c.get(context.Background(), k, countingCompute(&n))
	if err != nil {
		t.Fatal(err)
	}
	if n.Load() != 2 || ans.Read.Files != 2 {
		t.Fatalf("after 60 s the answer must be computed again: calls %d, answer %d", n.Load(), ans.Read.Files)
	}
}

func TestSWP12133FactsCacheKeysByBlackboxAndWindow(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	var n atomic.Int32
	base := factsKey("bb-1", 0)
	with := func(f func(*bbFactsKey)) bbFactsKey { k := base; f(&k); return k }
	keys := []bbFactsKey{
		base,
		factsKey("bb-1", 1),
		factsKey("bb-2", 0),
		with(func(k *bbFactsKey) { k.end++ }),
		with(func(k *bbFactsKey) { k.kind = "folder" }),            // the same Blackbox reached another way
		with(func(k *bbFactsKey) { k.canon = `\\\\host\\share2` }), // saved again with another place
		with(func(k *bbFactsKey) { k.hasKey = true }),              // a read key added
	}
	for _, k := range keys {
		if _, err := c.get(context.Background(), k, countingCompute(&n)); err != nil {
			t.Fatal(err)
		}
	}
	if int(n.Load()) != len(keys) {
		t.Fatalf("computed %d times for %d different keys", n.Load(), len(keys))
	}
	if _, err := c.get(context.Background(), factsKey("bb-1", 1), countingCompute(&n)); err != nil || int(n.Load()) != len(keys) {
		t.Fatalf("a repeated window must be a hit: calls %d err %v", n.Load(), err)
	}
}

func TestSWP12133FactsCacheKeepsNoErrorAndNoPartialAnswer(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	k := factsKey("bb-1", 0)
	calls := 0
	boom := errors.New("read failed")
	if _, err := c.get(context.Background(), k, func(context.Context) (bbFactsAnswer, bool, error) { calls++; return bbFactsAnswer{}, false, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	// A partial answer (keep false) is given to its caller but not kept either.
	ans, err := c.get(context.Background(), k, func(context.Context) (bbFactsAnswer, bool, error) {
		calls++
		return bbFactsAnswer{Read: bbReadSummary{Files: 7}}, false, nil
	})
	if err != nil || ans.Read.Files != 7 {
		t.Fatalf("partial answer = %+v, %v", ans, err)
	}
	var n atomic.Int32
	if _, err := c.get(context.Background(), k, countingCompute(&n)); err != nil || n.Load() != 1 || calls != 2 {
		t.Fatalf("an error or a partial answer was kept: calls %d %d, err %v", calls, n.Load(), err)
	}
}

func TestSWP12133FactsCacheConcurrentCallsComputeOnce(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	k := factsKey("bb-1", 0)
	var n atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{})
	compute := func(context.Context) (bbFactsAnswer, bool, error) {
		if n.Add(1) == 1 {
			close(started)
		}
		<-release
		return bbFactsAnswer{Read: bbReadSummary{Files: 1}}, true, nil
	}
	const callers = 16
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := c.get(context.Background(), k, compute)
		errs <- err
	}()
	<-started // the first call is computing; the others arrive while it runs
	for i := 1; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ans, err := c.get(context.Background(), k, compute)
			if err == nil && ans.Read.Files != 1 {
				err = errors.New("a waiter got another answer")
			}
			errs <- err
		}()
	}
	c.waitForWaiters(t, k, callers-1) // every other caller waits on the first one before it is released
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n.Load() != 1 {
		t.Fatalf("%d concurrent calls computed %d times, want once", callers, n.Load())
	}
}

// A caller that waits for another's computation stops waiting when its own request ends, and a computation that fails (its caller
// went away) is taken over by a waiter instead of being shared.
func TestSWP12133FactsCacheWaiterHonoursItsContextAndTakesOverAFailure(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	k := factsKey("bb-1", 0)
	release := make(chan struct{})
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := c.get(context.Background(), k, func(context.Context) (bbFactsAnswer, bool, error) {
			close(started)
			<-release
			return bbFactsAnswer{}, false, context.Canceled
		})
		done <- err
	}()
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.get(ctx, k, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("a waiter whose request ended must stop: %v", err)
	}
	waiter := make(chan bbFactsAnswer, 1)
	go func() {
		ans, _ := c.get(context.Background(), k, func(context.Context) (bbFactsAnswer, bool, error) {
			return bbFactsAnswer{Read: bbReadSummary{Files: 9}}, true, nil
		})
		waiter <- ans
	}()
	close(release)
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("leader err = %v", err)
	}
	if ans := <-waiter; ans.Read.Files != 9 {
		t.Fatalf("the waiter must compute its own answer after the first failed: %+v", ans)
	}
}

func TestSWP12133FactsCacheIsBounded(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	var n atomic.Int32
	for i := 0; i < 3*bbFactsCacheMax; i++ {
		if _, err := c.get(context.Background(), factsKey("bb-1", i), countingCompute(&n)); err != nil {
			t.Fatal(err)
		}
		clk.add(time.Millisecond)
	}
	if got := c.size(); got > bbFactsCacheMax {
		t.Fatalf("the cache holds %d answers, more than %d", got, bbFactsCacheMax)
	}
	// The newest windows are kept; the least recently used went first.
	before := n.Load()
	if _, err := c.get(context.Background(), factsKey("bb-1", 3*bbFactsCacheMax-1), countingCompute(&n)); err != nil || n.Load() != before {
		t.Fatalf("the newest window must still be kept: %v", err)
	}
	if _, err := c.get(context.Background(), factsKey("bb-1", 0), countingCompute(&n)); err != nil || n.Load() != before+1 {
		t.Fatalf("the oldest window must have been dropped: %v", err)
	}
}

// Only an answer read in full is kept: a read cut by a budget or the file cap, or with a file dropped or missing, is computed again.
func TestSWP12133FactsCacheKeepsOnlyAFullRead(t *testing.T) {
	cases := []struct {
		name string
		rep  blackbox.ReadReport
		keep bool
	}{
		{"full", blackbox.ReadReport{Files: 3}, true},
		{"torn tail of the file being written", blackbox.ReadReport{Files: 3, Torn: []string{"a"}}, true},
		{"limited", blackbox.ReadReport{Limited: true}, false},
		{"capped", blackbox.ReadReport{Capped: true}, false},
		{"dropped", blackbox.ReadReport{Dropped: []string{"a"}}, false},
		{"missing", blackbox.ReadReport{Missing: []string{"a"}}, false},
	}
	for _, tc := range cases {
		if got := bbFactsKeepable(tc.rep); got != tc.keep {
			t.Errorf("%s: keep = %v, want %v", tc.name, got, tc.keep)
		}
	}
}

// The route: a second call for the same Blackbox and window within 60 s does not read the recording again; after 60 s, or for another
// window, it does; a failed read is not kept.
func TestSWP12133FactsRouteReadsOncePerWindowFor60s(t *testing.T) {
	var opens atomic.Int32
	var fail atomic.Bool
	b := newBBEnv(t, func(d *BlackboxDeps) {
		open := d.Open
		d.Open = func(loc blackbox.Location, key string) blackbox.Source {
			opens.Add(1)
			if fail.Load() {
				return failSource{&blackbox.ReadError{Kind: blackbox.ReadUnreachable, Message: "Nothing answered."}}
			}
			return open(loc, key)
		}
	})
	b.world.put(share, bbRec("web-f", func(r *simRec) { factsRec(r) }))
	it := b.mustAdd(share, "")
	win := func(start time.Time) string {
		return `{"start":"` + start.Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"}`
	}
	post := func(body string, want int) {
		t.Helper()
		if res := b.post("/api/blackbox/"+it.ID+"/facts", body); res.Code != want {
			t.Fatalf("facts = %d %s", res.Code, res.Body)
		}
	}
	// A failed read is not kept: the next call reads again and answers.
	fail.Store(true)
	post(win(invT0.Add(-30*time.Minute)), http.StatusUnprocessableEntity)
	fail.Store(false)
	post(win(invT0.Add(-30*time.Minute)), http.StatusOK)
	first := opens.Load()
	post(win(invT0.Add(-30*time.Minute)), http.StatusOK)
	if opens.Load() != first {
		t.Fatalf("the same window within 60 s read the recording again (%d opens, then %d)", first, opens.Load())
	}
	post(win(invT0.Add(-20*time.Minute)), http.StatusOK)
	if opens.Load() == first {
		t.Fatal("another window must be read")
	}
	second := opens.Load()
	b.setNow(b.now().Add(61 * time.Second))
	post(win(invT0.Add(-30*time.Minute)), http.StatusOK)
	if opens.Load() == second {
		t.Fatal("after 60 s the window must be read again")
	}
}

// A compute that panics must not leave its key stuck: the panic reaches its own caller, the entry is gone, and the next caller (and a
// caller that was waiting) makes its own answer instead of waiting forever.
func TestSWP12133FactsCachePanickingComputeDoesNotStickTheKey(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	k := factsKey("bb-1", 0)
	release := make(chan struct{})
	started := make(chan struct{})
	leader := make(chan any, 1)
	go func() {
		defer func() { leader <- recover() }()
		_, _ = c.get(context.Background(), k, func(context.Context) (bbFactsAnswer, bool, error) {
			close(started)
			<-release
			panic("compute broke")
		})
	}()
	<-started
	waiter := make(chan bbFactsAnswer, 1)
	go func() {
		ans, _ := c.get(context.Background(), k, func(context.Context) (bbFactsAnswer, bool, error) {
			return bbFactsAnswer{Read: bbReadSummary{Files: 5}}, true, nil
		})
		waiter <- ans
	}()
	c.waitForWaiters(t, k, 1)
	close(release)
	if p := <-leader; p != "compute broke" {
		t.Fatalf("the panic must reach the leader's caller, got %v", p)
	}
	select {
	case ans := <-waiter:
		if ans.Read.Files != 5 {
			t.Fatalf("the waiter must make its own answer: %+v", ans)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the waiter is stuck on a key whose compute panicked")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var n atomic.Int32
	if _, err := c.get(ctx, factsKey("bb-1", 1), countingCompute(&n)); err != nil {
		t.Fatal(err)
	}
}

// A new read key keeps HasKey true, so the key alone does not see it: setting a key, or removing the Blackbox, drops that Blackbox's
// kept answers, and the next facts call reads again with the new key.
func TestSWP12133FactsRouteReadsAgainAfterANewReadKey(t *testing.T) {
	var opens atomic.Int32
	b := newBBEnv(t, func(d *BlackboxDeps) {
		open := d.Open
		d.Open = func(loc blackbox.Location, key string) blackbox.Source {
			opens.Add(1)
			return open(loc, key)
		}
	})
	b.world.put("http://web-k:7788", bbRec("web-k", func(r *simRec) { r.Key = bbKeyA; factsRec(r) }))
	it := b.mustAdd("web-k:7788", bbKeyA)
	b.world.put(share, bbRec("web-f", func(r *simRec) { factsRec(r) }))
	other := b.mustAdd(share, "")
	body := `{"start":"` + invT0.Add(-30*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"}`
	post := func(id string) {
		t.Helper()
		if res := b.post("/api/blackbox/"+id+"/facts", body); res.Code != http.StatusOK {
			t.Fatalf("facts = %d %s", res.Code, res.Body)
		}
	}
	post(it.ID)
	post(other.ID)
	before := opens.Load()
	post(it.ID)
	if opens.Load() != before {
		t.Fatal("the same window within 60 s must be kept")
	}
	b.world.get("http://web-k:7788").key = bbKeyB
	if res := b.e.json(http.MethodPut, "/api/blackbox/"+it.ID+"/key", jb(map[string]string{"key": bbKeyB})); res.Code != http.StatusOK {
		t.Fatalf("put key = %d %s", res.Code, res.Body)
	}
	before = opens.Load()
	post(it.ID)
	if opens.Load() == before {
		t.Fatal("after a new read key the facts must be read again, not answered from the answer read with the old key")
	}
	before = opens.Load()
	post(other.ID)
	if opens.Load() != before {
		t.Fatal("a new key of one Blackbox must not drop another Blackbox's kept answer")
	}
}

func TestSWP12133FactsCacheForgetDropsOneBlackbox(t *testing.T) {
	clk := &fakeClock{t: invT0}
	c := newBBFactsCache(clk.now)
	var n atomic.Int32
	for _, k := range []bbFactsKey{factsKey("bb-1", 0), factsKey("bb-1", 1), factsKey("bb-2", 0)} {
		if _, err := c.get(context.Background(), k, countingCompute(&n)); err != nil {
			t.Fatal(err)
		}
	}
	c.forget("bb-1")
	if got := c.size(); got != 1 {
		t.Fatalf("after forgetting bb-1, %d answers are held, want 1", got)
	}
	var m atomic.Int32
	if _, err := c.get(context.Background(), factsKey("bb-2", 0), countingCompute(&m)); err != nil || m.Load() != 0 {
		t.Fatalf("bb-2's answer must still be kept: %v", err)
	}
}

// The facts read stops before the read timeout and answers with the newest hours (Limited) instead of failing the whole answer on a
// slow share (SWP-1213-3 review); the margin leaves the reader the 32 s its check byte budget is sized for.
func TestSWP12133FactsReadStopsBeforeTheReadTimeout(t *testing.T) {
	o := bbFactsReadOptions()
	if len(o.Groups) == 0 {
		t.Fatal("the facts read decodes only the facts and paths lines")
	}
	if o.StopBefore <= 0 || bbReadTimeout-o.StopBefore < 32*time.Second {
		t.Fatalf("StopBefore = %s with a %s read timeout: want a margin that leaves the read 32 s", o.StopBefore, bbReadTimeout)
	}
}
