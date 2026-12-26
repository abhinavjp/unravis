package blackbox

import "testing"

func TestNetTotalsCountOnlyGrowth(t *testing.T) {
	const gb = 1 << 30
	var n netTotals
	step := func(want uint64, rows ...netRow) {
		t.Helper()
		if in, _ := n.add(rows); in != want {
			t.Fatalf("total %d, want %d", in, want)
		}
	}
	eth := func(v uint64) netRow { return netRow{id: 1, in: v, out: v, hardware: true} }
	virtual := netRow{id: 2, in: 500, out: 500}
	step(0, eth(169*gb), virtual) // the first reading is the start, not traffic
	step(100, eth(169*gb+100), virtual)
	step(100, virtual) // the adapter is gone: the virtual one's history is not traffic
	step(150, eth(169*gb+150), virtual)
	step(150, eth(0), virtual)          // a false zero
	step(350, eth(200), virtual)        // small steps after a real reset still count
	step(350, eth(169*gb+150), virtual) // back to the old value: nothing new
	step(360, eth(169*gb+160), virtual)
}
