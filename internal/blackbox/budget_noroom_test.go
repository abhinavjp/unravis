package blackbox

import (
	"testing"
	"time"
)

// Deferrable work waits while the window in hand is already busy, and after an over window (BL-1676).
func TestBudgetNoRoom(t *testing.T) {
	b := NewBudget(15)
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	feed := func(n int, cpu float64) {
		for range n {
			at = at.Add(15 * time.Second)
			b.Cycle(at, SelfReading{CPUPct: cpu, WallSeconds: 15}, true)
		}
	}
	feed(budgetWarmupCycles+1, 0.3)
	if b.NoRoom() {
		t.Fatal("a calm window in hand has room")
	}
	feed(1, 1.2)
	if !b.NoRoom() {
		t.Fatal("a window already past the calm mark has no room")
	}
	feed(2, 2)
	if b.LastWindow().Kind != WindowOver || !b.NoRoom() {
		t.Fatalf("after an over window: %+v", b.LastWindow())
	}
	feed(4, 0.1)
	if b.NoRoom() {
		t.Fatal("a calm window gives the room back")
	}
}
