package ops

import "testing"

// A verb whose answer is bounded below the call cap lowers the row cap. It can never raise it, and it never undoes a lower --max-rows.
func TestLowerRowsOnlyLowers(t *testing.T) {
	b := NewBudget(nil, Lowered{})
	b.LowerRows(MaxRows * 2)
	b.LowerRows(0)
	b.LowerRows(-5)
	if !b.AddRows(MaxRows) {
		t.Fatal("a LowerRows above the cap must change nothing")
	}
	b = NewBudget(nil, Lowered{})
	b.LowerRows(3)
	for i := 0; i < 3; i++ {
		if !b.AddRows(1) {
			t.Fatalf("row %d refused below the lowered cap", i)
		}
	}
	if b.Partial() {
		t.Fatal("no cap was hit yet")
	}
	if b.AddRows(1) || !b.Partial() || b.First() != CapRows {
		t.Fatalf("the 4th row must hit the rows cap: partial=%v first=%q", b.Partial(), b.First())
	}
	b = NewBudget(nil, Lowered{Rows: 2})
	b.LowerRows(3) // a lower flag value stays lower
	if !b.AddRows(2) || b.AddRows(1) {
		t.Fatal("--max-rows 2 must stay at 2 after LowerRows(3)")
	}
}
