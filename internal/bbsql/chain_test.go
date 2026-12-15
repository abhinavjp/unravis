package bbsql

import (
	"reflect"
	"testing"
)

// chain_test.go is table-driven on purpose (BL-1172): each case is one shape ChainDepth must get right without ever looping forever.

func blockRow(spid, blocker uint32) Blocking {
	return Blocking{SPID: spid, Blocker: blocker, WaitType: "LCK_M_X", WaitMs: 1, Class: "KEY"}
}

type wantChain struct {
	spid  uint32
	depth uint32
	head  uint32
	cycle bool
}

func checkChain(t *testing.T, got []ChainRow, want []wantChain) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got), len(want))
	}
	byWant := make(map[uint32]wantChain, len(want))
	for _, w := range want {
		byWant[w.spid] = w
	}
	for _, g := range got {
		w, ok := byWant[g.SPID]
		if !ok {
			t.Fatalf("unexpected spid %d in output", g.SPID)
		}
		if g.Depth != w.depth || g.Head != w.head || g.Cycle != w.cycle {
			t.Errorf("spid %d: got {depth:%d head:%d cycle:%v}, want {depth:%d head:%d cycle:%v}",
				g.SPID, g.Depth, g.Head, g.Cycle, w.depth, w.head, w.cycle)
		}
	}
}

func TestChainDepthSingleHead(t *testing.T) {
	// 20 is blocked directly by 10, which has no row of its own: 10 is a head.
	rows := []Blocking{blockRow(20, 10)}
	checkChain(t, ChainDepth(rows), []wantChain{{spid: 20, depth: 1, head: 10}})
}

func TestChainDepthChainOfThree(t *testing.T) {
	// 10 <- 20 <- 30 <- 40: 10 is never itself blocked, so it is the head of the whole chain.
	rows := []Blocking{blockRow(40, 30), blockRow(30, 20), blockRow(20, 10)}
	checkChain(t, ChainDepth(rows), []wantChain{
		{spid: 20, depth: 1, head: 10},
		{spid: 30, depth: 2, head: 10},
		{spid: 40, depth: 3, head: 10},
	})
}

func TestChainDepthFanOut(t *testing.T) {
	// Two sessions blocked directly by the same head.
	rows := []Blocking{blockRow(21, 10), blockRow(22, 10)}
	checkChain(t, ChainDepth(rows), []wantChain{
		{spid: 21, depth: 1, head: 10},
		{spid: 22, depth: 1, head: 10},
	})
}

func TestChainDepthTwoSessionCycle(t *testing.T) {
	// 1 blocks 2, 2 blocks 1: a deadlock-like loop the engine has not resolved. Both rows must come back as a cycle, never loop forever.
	rows := []Blocking{blockRow(1, 2), blockRow(2, 1)}
	checkChain(t, ChainDepth(rows), []wantChain{
		{spid: 1, depth: 0, head: 0, cycle: true},
		{spid: 2, depth: 0, head: 0, cycle: true},
	})
}

func TestChainDepthSelfBlock(t *testing.T) {
	// A row whose blocker is its own session: SQL filters this out, but ChainDepth must not loop forever if it ever sees one.
	rows := []Blocking{blockRow(5, 5)}
	checkChain(t, ChainDepth(rows), []wantChain{{spid: 5, depth: 0, head: 0, cycle: true}})
}

func TestChainDepthMissingBlockerRowIsTheHead(t *testing.T) {
	// The blocker (10) is not itself a blocked task in this sample (no row names it as spid), so it is the head, whether it really
	// has nothing blocking it or its own row was simply cut by the sample's cap.
	rows := []Blocking{blockRow(99, 10)}
	checkChain(t, ChainDepth(rows), []wantChain{{spid: 99, depth: 1, head: 10}})
}

func TestChainDepthOverCapSample(t *testing.T) {
	// More rows than the recorder ever keeps (CapBlocking): ChainDepth must still terminate and resolve every row, one long chain.
	n := CapBlocking + 10
	rows := make([]Blocking, n)
	rows[0] = blockRow(1, 0) // session 0 never appears as a blocked row: it is the head
	for i := 1; i < n; i++ {
		rows[i] = blockRow(uint32(i+1), uint32(i)) //nolint:gosec // tiny test ids
	}
	got := ChainDepth(rows)
	if len(got) != n {
		t.Fatalf("got %d rows, want %d", len(got), n)
	}
	bySPID := make(map[uint32]ChainRow, len(got))
	for _, r := range got {
		bySPID[r.SPID] = r
	}
	for i := 0; i < n; i++ {
		spid := uint32(i + 1) //nolint:gosec // tiny test ids
		r, ok := bySPID[spid]
		if !ok {
			t.Fatalf("spid %d missing from output", spid)
		}
		if r.Cycle {
			t.Fatalf("spid %d: unexpected cycle", spid)
		}
		if r.Head != 0 {
			t.Errorf("spid %d: head = %d, want 0 (session 0, the true head)", spid, r.Head)
		}
		if r.Depth != uint32(i+1) { //nolint:gosec // tiny test ids
			t.Errorf("spid %d: depth = %d, want %d", spid, r.Depth, i+1)
		}
	}
}

// TestChainDepthIsPure: the same rows, in a different order, give the same chain for each spid.
func TestChainDepthIsPure(t *testing.T) {
	a := []Blocking{blockRow(40, 30), blockRow(30, 20), blockRow(20, 10)}
	b := []Blocking{blockRow(20, 10), blockRow(40, 30), blockRow(30, 20)}
	byA := map[uint32]ChainRow{}
	for _, r := range ChainDepth(a) {
		byA[r.SPID] = r
	}
	byB := map[uint32]ChainRow{}
	for _, r := range ChainDepth(b) {
		byB[r.SPID] = r
	}
	if !reflect.DeepEqual(byA, byB) {
		t.Errorf("order changed the chain: %#v vs %#v", byA, byB)
	}
}

// One session can appear twice (its parallel tasks wait on different blockers). The edge that stands for it is its longest wait,
// ties to the lower blocker, whatever the order of the rows: the same rows give the same chain.
func TestChainDepthADuplicatedSessionUsesItsLongestWaitWhateverTheOrder(t *testing.T) {
	long := Blocking{SPID: 60, Blocker: 91, WaitType: "LCK_M_X", WaitMs: 900, Class: "KEY"}
	short := Blocking{SPID: 60, Blocker: 90, WaitType: "LCK_M_X", WaitMs: 100, Class: "KEY"}
	tie := Blocking{SPID: 60, Blocker: 89, WaitType: "LCK_M_X", WaitMs: 900, Class: "KEY"}
	for name, rows := range map[string][]Blocking{
		"long first": {long, short, tie}, "short first": {short, long, tie}, "tie first": {tie, short, long},
	} {
		for _, r := range ChainDepth(rows) {
			if r.Depth != 1 || r.Head != 89 || r.Cycle {
				t.Errorf("%s: spid %d blocker %d: depth %d head %d cycle %v, want depth 1 head 89 (the tie goes to the lower blocker)", name, r.SPID, r.Blocker, r.Depth, r.Head, r.Cycle)
			}
		}
	}
}
