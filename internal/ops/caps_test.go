package ops

import (
	"context"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/clicore"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func TestCapValues(t *testing.T) {
	if MaxRows != 5000 || MaxGroups != 4 || MaxBytesRead != 256<<20 || MaxBytesOut != 2<<20 || MaxWall != 60*time.Second {
		t.Error("a fixed cap changed: the spec fixes them (section 4)")
	}
}

func TestLoweredValidate(t *testing.T) {
	ok := []Lowered{{}, {Rows: 1}, {Rows: MaxRows}, {Groups: MaxGroups}, {BytesRead: MaxBytesRead}, {BytesOut: MaxBytesOut}, {Wall: MaxWall}, {Wall: time.Second}}
	for _, l := range ok {
		if err := l.Validate(); err != nil {
			t.Errorf("%+v refused: %v", l, err)
		}
	}
	bad := []Lowered{{Rows: -1}, {Rows: MaxRows + 1}, {Groups: -1}, {Groups: MaxGroups + 1}, {BytesRead: -1}, {BytesRead: MaxBytesRead + 1},
		{BytesOut: -1}, {BytesOut: MaxBytesOut + 1}, {Wall: -time.Second}, {Wall: MaxWall + time.Nanosecond}}
	for _, l := range bad {
		err := l.Validate()
		if err == nil || err.Code != clicore.CodeInvalidArgument {
			t.Errorf("%+v accepted: %v", l, err)
		}
	}
}

func TestBudgetRowsCap(t *testing.T) {
	b := NewBudget(nil, Lowered{})
	if !b.AddRows(MaxRows) {
		t.Fatal("exactly the cap must be allowed")
	}
	if b.Partial() || len(b.Hit()) != 0 || b.Hit() == nil {
		t.Fatalf("nothing hit yet: %v", b.Hit())
	}
	if b.AddRows(1) {
		t.Fatal("one row past the cap was allowed")
	}
	if b.AddRows(0) {
		t.Error("a spent cap stays spent")
	}
	if !b.Partial() || !reflect.DeepEqual(b.Hit(), []string{"rows"}) || b.First() != "rows" || b.Rows() != MaxRows {
		t.Errorf("hit %v first %q rows %d", b.Hit(), b.First(), b.Rows())
	}
}

func TestBudgetOnlyLowers(t *testing.T) {
	b := NewBudget(nil, Lowered{Rows: 10})
	for i := 0; i < 10; i++ {
		if !b.AddRows(1) {
			t.Fatalf("row %d refused", i)
		}
	}
	if b.AddRows(1) {
		t.Error("11th row allowed with a limit of 10")
	}
	// A value above the cap that slipped past Validate must never raise it.
	up := NewBudget(nil, Lowered{Rows: MaxRows * 10, BytesOut: MaxBytesOut * 10, BytesRead: MaxBytesRead * 2, Wall: time.Hour, Groups: 9})
	if !up.AddRows(MaxRows) || up.AddRows(1) {
		t.Error("rows cap raised")
	}
	if !up.AddOut(MaxBytesOut) || up.AddOut(1) {
		t.Error("bytes out cap raised")
	}
	if !up.AddRead(MaxBytesRead) || up.AddRead(1) {
		t.Error("bytes read cap raised")
	}
	if up.Wall() != MaxWall || up.MaxGroupsAllowed() != MaxGroups {
		t.Errorf("wall %v groups %d", up.Wall(), up.MaxGroupsAllowed())
	}
	if low := NewBudget(nil, Lowered{Groups: 2}); low.MaxGroupsAllowed() != 2 {
		t.Error("groups not lowered")
	}
}

func TestBudgetBytes(t *testing.T) {
	b := NewBudget(nil, Lowered{BytesRead: 100, BytesOut: 50})
	if !b.AddRead(100) || b.AddRead(1) {
		t.Error("read cap")
	}
	if !b.AddOut(50) || b.AddOut(1) {
		t.Error("out cap")
	}
	if got := b.Hit(); !reflect.DeepEqual(got, []string{"bytesRead", "bytesOut"}) {
		t.Errorf("hit %v", got)
	}
	if b.First() != "bytesRead" {
		t.Errorf("first %q", b.First())
	}
	// A huge n must not overflow the check.
	o := NewBudget(nil, Lowered{})
	if o.AddRead(1<<62) || o.AddRead(-5) {
		t.Error("a huge n passed, or a spent cap reopened")
	}
}

func TestBudgetWallIsNotEarlierThan60Seconds(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	b := NewBudget(clock.now, Lowered{})
	clock.t = clock.t.Add(59*time.Second + 999*time.Millisecond)
	if b.Expired() || b.Partial() {
		t.Fatal("expired before 60 s: a slow disk must not be cut early")
	}
	clock.t = clock.t.Add(time.Millisecond)
	if !b.Expired() {
		t.Fatal("not expired at 60 s")
	}
	if !reflect.DeepEqual(b.Hit(), []string{"wall"}) || !b.Partial() {
		t.Errorf("hit %v", b.Hit())
	}
}

func TestBudgetLoweredWallAndHitOrder(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	b := NewBudget(clock.now, Lowered{Wall: 5 * time.Second, Rows: 1})
	clock.t = clock.t.Add(5 * time.Second)
	if !b.Expired() {
		t.Fatal("lowered wall not honoured")
	}
	b.AddRows(1)
	b.AddRows(1)
	if got := b.Hit(); !reflect.DeepEqual(got, []string{"rows", "wall"}) {
		t.Errorf("hit %v: the list order is fixed", got)
	}
	if b.First() != "wall" {
		t.Errorf("first %q", b.First())
	}
}

func TestBudgetConcurrent(t *testing.T) {
	b := NewBudget(nil, Lowered{Rows: 50})
	var wg sync.WaitGroup
	var granted atomic.Int32
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if b.AddRows(1) {
				granted.Add(1)
			}
		}()
	}
	wg.Wait()
	if granted.Load() != 50 || b.Rows() != 50 {
		t.Errorf("granted %d rows %d, want 50", granted.Load(), b.Rows())
	}
}

func TestBudgetContextMarksWall(t *testing.T) {
	b := NewBudget(nil, Lowered{Wall: 20 * time.Millisecond})
	ctx, cancel := b.Context(context.Background())
	defer cancel()
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the context never ended")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !b.Partial() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !reflect.DeepEqual(b.Hit(), []string{"wall"}) {
		t.Errorf("hit %v", b.Hit())
	}
}

func TestBudgetRowsLeftAndInUse(t *testing.T) {
	b := NewBudget(nil, Lowered{Rows: 10})
	if b.RowsLeft() != 10 {
		t.Fatalf("RowsLeft = %d, want 10", b.RowsLeft())
	}
	b.AddRows(4)
	if b.RowsLeft() != 6 {
		t.Fatalf("RowsLeft = %d, want 6", b.RowsLeft())
	}
	if b.Partial() {
		t.Fatal("partial before anything was hit")
	}
	b.MarkInUse()
	if !b.Partial() || len(b.Hit()) != 1 || b.Hit()[0] != CapInUse || b.First() != CapInUse {
		t.Fatalf("after MarkInUse: hit %v first %q", b.Hit(), b.First())
	}
	b.AddRows(100) // over the cap: rows is hit too, listed before case-in-use
	if h := b.Hit(); len(h) != 2 || h[0] != CapRows || h[1] != CapInUse {
		t.Fatalf("hit order = %v, want [rows case-in-use]", h)
	}
}
