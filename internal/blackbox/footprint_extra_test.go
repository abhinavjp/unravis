package blackbox

import (
	"fmt"
	"runtime"
	"testing"
	"time"
)

// Footprint tests for the collectors the composition gate (budget_composition_test.go)
// does not drive: volumes (BL-802), native facts and the TCP owners worst case (BL-817).
//
// Each test drives the real production code over a worst-case fixture through the
// collector's own seam (volumeCache.lister, factsGroup.read, tcpTableSnapshot's
// sizeOf/readInto), for many ticks, and asserts the same three things the gate does:
// allocated BYTES per tick, retained (post-GC) heap growth, and goroutine growth.
// No live OS call, no network, no disk probe. The byte and heap bounds are skipped
// under the race detector (it inflates both); goroutine and time bounds still run.
//
// Bounds are about 2x (volumes: ~6x) the measured figure on the reference run, so only a real
// regression (an unbounded loop, a cache that stops caching, a per-tick leak) trips
// them, not GC pacing noise. The measured numbers are logged on every run.
const (
	fpTicks = 300 // ticks per collector (about 75 simulated minutes at 15 s)

	// fpMaxGoroutineGrowth reuses the composition gate's goroutine allowance.
	fpMaxGoroutineGrowth = compMaxGoroutineGrowth
	// fpMaxRetainedGrowth reuses the composition gate's retained-heap allowance.
	fpMaxRetainedGrowth = compMaxRetainedGrowth

	// fpVolumesMaxBytesPerTick: with the one-minute cache, 15 s ticks read the
	// lister once per 4 ticks; a read builds <=16 VolumeFree rows. Mostly cache
	// hits. Measured ~350 bytes/tick; the bound is a generous 2 KB (a cache that
	// stopped caching would read and rebuild the rows every tick and exceed it).
	fpVolumesMaxBytesPerTick = 2 << 10
	// fpFactsMaxBytesPerTick: boundFacts over the capped set (64 services, 200
	// certs, 16 SQL, 8 links) plus clipped strings and sort scratch. Cheap
	// versus the composition gate's per-tick allowance; a missing cap on any list
	// would multiply this.
	// Measured ~255 KB with the extreme fixture (1000 certs, 500-char strings);
	// the bound is about 2x.
	fpFactsMaxBytesPerTick = 512 << 10
	// fpTCPMaxBytesPerTick: tcpTableSnapshot allocates the native-size buffer
	// (4+5000*28 = 140 KB) plus the owner map/slice for 5000 distinct owners. The
	// bound is the buffer plus generous map/slice room; a scan that copied rows
	// or kept per-connection state would exceed it.
	// Measured ~700 KB (buffer 140 KB plus map/slice growth for 5000 owners); the
	// bound is about 2x.
	fpTCPMaxBytesPerTick = 1536 << 10

	// fpVolumesHungWaitMax: volumesWait is 2 s; the held tick may exceed it only by
	// scheduler slack.
	fpVolumesHungSlack = time.Second
)

// fpMeasure runs warm untimed ticks, then n measured ticks, and returns allocated
// bytes per tick, retained heap growth and goroutine counts before and after.
type fpResult struct {
	bytesPerTick  uint64
	retained      int64
	gBefore, gEnd int
}

func fpMeasure(warm, n int, tick func(i int)) fpResult {
	for i := 0; i < warm; i++ {
		tick(i)
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	g0 := runtime.NumGoroutine()
	for i := 0; i < n; i++ {
		tick(warm + i)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	return fpResult{
		bytesPerTick: (after.TotalAlloc - before.TotalAlloc) / uint64(n), //nolint:gosec // n is a small positive tick count
		retained:     int64(after.HeapAlloc) - int64(before.HeapAlloc),   //nolint:gosec // heap sizes are far below 2^63
		gBefore:      g0,
		gEnd:         runtime.NumGoroutine(),
	}
}

func fpAssert(t *testing.T, name string, r fpResult, maxBytes uint64) {
	t.Helper()
	t.Logf("%s: %d bytes/tick, retained growth %d bytes, goroutines %d -> %d",
		name, r.bytesPerTick, r.retained, r.gBefore, r.gEnd)
	if !raceEnabled && r.bytesPerTick > maxBytes {
		t.Errorf("%s: %d bytes/tick exceeds bound %d", name, r.bytesPerTick, maxBytes)
	}
	if !raceEnabled && r.retained > fpMaxRetainedGrowth {
		t.Errorf("%s: retained heap grew %d bytes; bound %d", name, r.retained, fpMaxRetainedGrowth)
	}
	if r.gEnd > r.gBefore+fpMaxGoroutineGrowth {
		t.Errorf("%s: goroutines grew %d -> %d over %d ticks", name, r.gBefore, r.gEnd, fpTicks)
	}
}

// --- volumes ---------------------------------------------------------------

// fpVolumeList is 64 drives: 40 fixed and readable, 8 fixed with an error, 8
// removable and 8 fixed with no size. Only the first MaxVolumes readable fixed
// drives may be kept.
func fpVolumeList() []VolumeRead {
	var l []VolumeRead
	for i := 0; i < 40; i++ {
		l = append(l, VolumeRead{Letter: fmt.Sprintf("V%02d", i), Fixed: true, Info: DiskInfo{Free: uint64(i + 1), Total: 100}})
	}
	for i := 0; i < 8; i++ {
		l = append(l, VolumeRead{Letter: fmt.Sprintf("E%02d", i), Fixed: true, Err: errFootprint})
		l = append(l, VolumeRead{Letter: fmt.Sprintf("R%02d", i)})
		l = append(l, VolumeRead{Letter: fmt.Sprintf("Z%02d", i), Fixed: true})
	}
	return l
}

var errFootprint = fmt.Errorf("footprint fixture: not ready")

func TestFootprintVolumesWorstCase(t *testing.T) {
	f := &fakeVolumes{list: fpVolumeList()}
	c := volumeCache{lister: f}
	t0 := time.Unix(100000, 0)
	var last []VolumeFree
	res := fpMeasure(8, fpTicks, func(i int) {
		last = c.get(t0.Add(time.Duration(i) * 15 * time.Second))
	})
	fpAssert(t, "volumes", res, fpVolumesMaxBytesPerTick)
	if len(last) != MaxVolumes {
		t.Fatalf("kept %d volumes, want the cap %d", len(last), MaxVolumes)
	}
	// 15 s ticks over a one-minute cache: one read per 4 ticks (plus the first).
	total := 8 + fpTicks
	if want := (total + 3) / 4; f.calls > want+1 {
		t.Errorf("lister read %d times over %d ticks, want about %d (one per volumesEvery)", f.calls, total, want)
	}
}

func TestFootprintVolumesHungReaderKeepsWaitBound(t *testing.T) {
	b := &blockingVolumes{release: make(chan struct{}), list: fpVolumeList()}
	c := volumeCache{lister: b}
	t0 := time.Unix(100000, 0)
	g0 := runtime.NumGoroutine()

	begin := time.Now()
	if got := c.get(t0); got != nil {
		t.Fatalf("got %d volumes while the first read hangs, want none", len(got))
	}
	held := time.Since(begin)
	if held > volumesWait+fpVolumesHungSlack {
		t.Fatalf("first get held the tick %v, want at most about %v", held, volumesWait)
	}
	t.Logf("hung first get held %v (bound %v)", held, volumesWait+fpVolumesHungSlack)

	// Many later ticks with the reader still hung: none may wait or start a second
	// read, and no goroutine may be added beyond the one in flight.
	begin = time.Now()
	for i := 1; i <= fpTicks; i++ {
		c.get(t0.Add(time.Duration(i) * 15 * time.Second))
	}
	if d := time.Since(begin); d > time.Second {
		t.Errorf("%d gets behind a hung read took %v, want near zero", fpTicks, d)
	}
	if n := b.calls.Load(); n != 1 {
		t.Errorf("%d reads started, want exactly 1 in flight", n)
	}
	if g := runtime.NumGoroutine(); g > g0+1+fpMaxGoroutineGrowth {
		t.Errorf("goroutines %d -> %d with one hung read", g0, g)
	}

	// Releasing lets the late read be taken and the goroutine exit.
	close(b.release)
	deadline := time.Now().Add(2 * time.Second)
	var got []VolumeFree
	for got == nil && time.Now().Before(deadline) {
		got = c.get(t0.Add(time.Hour))
		runtime.Gosched()
	}
	if len(got) != MaxVolumes {
		t.Fatalf("late read gave %d volumes, want %d", len(got), MaxVolumes)
	}
	for i := 0; i < 100 && runtime.NumGoroutine() > g0+fpMaxGoroutineGrowth; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if g := runtime.NumGoroutine(); g > g0+fpMaxGoroutineGrowth {
		t.Errorf("goroutines %d -> %d after the hung read finished", g0, g)
	}
}

// --- facts -----------------------------------------------------------------

// fpFacts builds a fact set several times over every cap, with long strings,
// duplicates and control characters, so each bound in boundFacts is exercised.
func fpFacts() *FactsGroup {
	long := make([]byte, 500)
	for i := range long {
		long[i] = 'a' + byte(i%26)
	}
	f := &FactsGroup{
		OS: string(long), IIS: "10.0", TimeZone: "GMT Standard Time", BootTime: "2026-12-01T00:00:00Z",
		DotNetRelease: 533320, PendingReboot: true,
		SQL: map[string]string{},
	}
	for i := 0; i < 100; i++ {
		f.SQL[fmt.Sprintf("INST%03d", i)] = string(long)
	}
	for i := 0; i < 40; i++ {
		f.LinkMbps = append(f.LinkMbps, LinkFact{Name: fmt.Sprintf("Ethernet %02d", i), Mbps: 10000})
	}
	for i := 0; i < 400; i++ {
		f.Services = append(f.Services, ServiceFact{Name: fmt.Sprintf("Svc%03d", i%300), State: "running\x01", Start: "auto"})
	}
	for i := 0; i < 1000; i++ {
		f.Certs = append(f.Certs, CertFact{
			Subject: string(long), Thumbprint: fmt.Sprintf("%040X", i%900),
			NotAfter: time.Unix(1800000000+int64(i)*3600, 0).UTC().Format(time.RFC3339),
		})
	}
	for i := 0; i < 50; i++ {
		f.Unread = append(f.Unread, fmt.Sprintf("question %d", i))
	}
	return f
}

func TestFootprintFactsWorstCase(t *testing.T) {
	fixture := fpFacts() // the platform read result is built once: the platform read is not under test
	g := &factsGroup{read: func() *FactsGroup { return fixture }}
	var out *FactsGroup
	res := fpMeasure(8, fpTicks, func(int) {
		v, err := g.Collect(time.Time{}, 0)
		if err != nil {
			t.Fatalf("Collect: %v", err)
		}
		out = v.(*FactsGroup)
	})
	fpAssert(t, "facts", res, fpFactsMaxBytesPerTick)

	// Every cap held on the real path.
	if len(out.Services) != maxFactServices {
		t.Errorf("services = %d, want cap %d", len(out.Services), maxFactServices)
	}
	if len(out.Certs) != maxFactCerts {
		t.Errorf("certs = %d, want cap %d", len(out.Certs), maxFactCerts)
	}
	if len(out.LinkMbps) != maxFactLinks {
		t.Errorf("links = %d, want cap %d", len(out.LinkMbps), maxFactLinks)
	}
	if len(out.SQL) != 16 {
		t.Errorf("sql instances = %d, want cap 16", len(out.SQL))
	}
	if len(out.Unread) != 16 {
		t.Errorf("unread = %d, want cap 16", len(out.Unread))
	}
	if len(out.OS) > maxFactText {
		t.Errorf("OS text %d bytes, want at most %d", len(out.OS), maxFactText)
	}
	// The cut comes after the sort: the soonest end date survives.
	if out.Certs[0].NotAfter != fixture.Certs[0].NotAfter {
		t.Errorf("soonest cert dropped: first = %s", out.Certs[0].NotAfter)
	}
}

// --- TCP owners ------------------------------------------------------------

// fpTCPTable is a native-format table of n connections spread over distinct
// owners (every row its own pid when owners >= n), half TIME_WAIT, half ESTABLISHED.
func fpTCPTable(n, owners int) []byte {
	rows := make([]pidRow, 0, n)
	for i := 0; i < n; i++ {
		state := uint32(tcpStateEstablished)
		if i%2 == 0 {
			state = tcpStateTimeWait
		}
		rows = append(rows, pidRow{state, uint32(1 + i%owners)}) //nolint:gosec // value is below 5000
	}
	return tcpTableOf(rows)
}

func TestFootprintTCPOwnersWorstCase(t *testing.T) {
	const conns = 5000
	table := fpTCPTable(conns, conns)                                                     // 5000 connections, 5000 distinct owners: the map worst case
	sizeOf := func() (uint32, error) { return uint32(len(table)), nil }                   //nolint:gosec // table is 140 KB
	readInto := func(buf []byte) (uint32, error) { return uint32(copy(buf, table)), nil } //nolint:gosec // table is 140 KB

	var st tcpStates
	res := fpMeasure(8, fpTicks, func(int) {
		var err error
		if st, err = tcpTableSnapshot(sizeOf, readInto); err != nil {
			t.Fatalf("tcpTableSnapshot: %v", err)
		}
	})
	fpAssert(t, "tcp owners", res, fpTCPMaxBytesPerTick)

	if len(st.owners) != tcpTopOwners {
		t.Fatalf("owners = %d, want %d", len(st.owners), tcpTopOwners)
	}
	if st.truncated {
		t.Error("a 5000-row table reported truncated")
	}
	var total uint32
	for _, c := range st.counts {
		total += c.Count
	}
	if total != conns {
		t.Errorf("state counts sum %d, want %d", total, conns)
	}
	// Every owner has one row, so ties break on the lowest pid, deterministically.
	for i, o := range st.owners {
		if o.PID != uint32(i+1) || o.Count != 1 {
			t.Errorf("owner %d = %+v, want pid %d with 1 row", i, o, i+1)
		}
	}
	// The result retained per tick is the top slice only, never per-connection state.
	if got := cap(st.owners); got > 2*tcpTopOwners {
		t.Errorf("owners slice capacity %d, want at most %d", got, 2*tcpTopOwners)
	}
}
