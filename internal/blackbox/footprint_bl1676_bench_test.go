package blackbox

import (
	"os"
	"reflect"
	"runtime"
	"testing"
	"time"
)

// Synthetic BL-1676 workloads: 650 processes and 2000 TCP rows, no live OS call.
func BenchmarkBL1676ResolveTick650(b *testing.B) {
	f := newCostFixture()
	for i := len(f.procs); i < 650; i++ {
		f.procs = append(f.procs, ProcInfo{PID: uint32(20_000 + i), ParentPID: 4, Start: int64(20_000 + i), Name: "svchost.exe"})
	}
	f.round()
	b.ReportAllocs()
	for b.Loop() {
		f.now = f.now.Add(15 * time.Second)
		if v := f.r.resolveTick(costTargets, f.now); len(v.targets) != 2 {
			b.Fatal("lost a target: ", v.missing)
		}
	}
}

func BenchmarkBL1676TCPTable2000(b *testing.B) {
	rows := make([]pidRow, 2000)
	for i := range rows {
		rows[i] = pidRow{uint32(5 + 6*(i%2)), uint32(1000 + i%200)}
	}
	tbl := tcpTableOf(rows)
	size := func() (uint32, error) { return uint32(len(tbl)), nil }                 //nolint:gosec // test data
	read := func(buf []byte) (uint32, error) { return uint32(copy(buf, tbl)), nil } //nolint:gosec // test data
	b.ReportAllocs()
	for b.Loop() {
		if res, err := tcpTableSnapshot(size, read); err != nil || len(res.owners) != tcpTopOwners {
			b.Fatal("bad read: ", err)
		}
	}
}

// The recorder caps Go at hostMaxProcs, never raises it, leaves an owner's
// GOMAXPROCS alone and puts the old number back.
func TestBL1676LimitMaxProcs(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(32))
	t.Setenv("GOMAXPROCS", "")
	undo := limitMaxProcs()
	if got := runtime.GOMAXPROCS(0); got != hostMaxProcs {
		t.Fatalf("GOMAXPROCS = %d, want %d", got, hostMaxProcs)
	}
	undo()
	if got := runtime.GOMAXPROCS(0); got != 32 {
		t.Fatalf("after undo = %d, want 32", got)
	}
	runtime.GOMAXPROCS(2)
	limitMaxProcs()()
	if got := runtime.GOMAXPROCS(0); got != 2 {
		t.Fatalf("2 was changed to %d", got)
	}
	runtime.GOMAXPROCS(32)
	t.Setenv("GOMAXPROCS", "32")
	defer limitMaxProcs()()
	if got := runtime.GOMAXPROCS(0); got != 32 {
		t.Fatalf("the environment's GOMAXPROCS was changed to %d", got)
	}
}

// A day of quiet 15 s samples writes the manifest once per manifestWriteEvery
// (hour rolls fall on the same grid), not every five minutes.
func TestBL1676QuietDayManifestWrites(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s, err := OpenStore(t.TempDir(), StoreOptions{Name: "x", IntervalSeconds: 15, RunID: "r", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close("stopped") }()
	writes := 0
	prev := manifestWriteFn
	t.Cleanup(func() { manifestWriteFn = prev })
	manifestWriteFn = func(path string, data []byte, perm os.FileMode, sync bool) error {
		writes++
		return prev(path, data, perm, sync)
	}
	for range 24 * 60 * 4 {
		now = now.Add(15 * time.Second)
		if err := s.Append(Sample{T: now}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if writes > 24*6+24 {
		t.Fatalf("manifest writes in a quiet day = %d", writes)
	}
	t.Logf("manifest writes in a quiet day = %d", writes)
}

// Reusing the table buffer and owner index changes no result, and no address or
// port stays in the buffer after a read.
func TestBL1676TCPScratchReuse(t *testing.T) {
	for _, n := range []int{2000, 3, 0, 500} {
		rows := make([]pidRow, n)
		for i := range rows {
			rows[i] = pidRow{5, uint32(1 + i%7)}
		}
		tbl := tcpTableOf(rows)
		res, err := tcpTableSnapshot(func() (uint32, error) { return uint32(len(tbl)), nil }, //nolint:gosec // test data
			func(buf []byte) (uint32, error) { return uint32(copy(buf, tbl)), nil }) //nolint:gosec // test data
		if err != nil || !reflect.DeepEqual(res.owners, tcpOwnersFromTable(tbl)) {
			t.Fatalf("%d rows: owners %v, err %v", n, res.owners, err)
		}
		for _, c := range tcpScratch.buf[:cap(tcpScratch.buf)] {
			if c != 0 {
				t.Fatalf("%d rows: table bytes kept after the read", n)
			}
		}
	}
}
