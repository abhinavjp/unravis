package ops

import (
	"context"
	"errors"
	"sync"
	"time"

	"api-audit-explorer/internal/clicore"
)

// The fixed caps (spec section 4). A flag can only LOWER one of them; nothing raises one.
const (
	MaxRows      = 5000
	MaxGroups    = 4
	MaxBytesRead = 256 << 20
	MaxBytesOut  = 2 << 20
	MaxWall      = 60 * time.Second
)

// Names of the caps in Budget.Hit and in the audit log. They are part of the output contract.
const (
	CapRows      = "rows"
	CapBytesRead = "bytesRead"
	CapBytesOut  = "bytesOut"
	CapWall      = "wall"
	// CapInUse is not a number cap: it says a case was not at rest (an import, the app or a writer has it open), so it was not read. The
	// answer is partial (exit 7). It is listed after the number caps.
	CapInUse = "case-in-use"
)

// capOrder is the order Hit lists caps in, so the output is stable whatever order they were hit in.
var capOrder = []string{CapRows, CapBytesRead, CapBytesOut, CapWall, CapInUse}

// Lowered holds the optional lower limits a command line can give. Zero means "not given" (the cap stands). Anything below zero, or
// above its cap, is refused by Validate.
type Lowered struct {
	Rows      int
	Groups    int
	BytesRead int64
	BytesOut  int64
	Wall      time.Duration
}

// Validate refuses a limit that is negative or above its cap. It never says which value was given.
func (l Lowered) Validate() *clicore.Error {
	if l.Rows < 0 || l.Rows > MaxRows ||
		l.Groups < 0 || l.Groups > MaxGroups ||
		l.BytesRead < 0 || l.BytesRead > MaxBytesRead ||
		l.BytesOut < 0 || l.BytesOut > MaxBytesOut ||
		l.Wall < 0 || l.Wall > MaxWall {
		return clicore.NewError(clicore.CodeInvalidArgument, "A limit is below zero or above the fixed cap.",
			"Give a limit above zero and not above the cap, or leave it out.")
	}
	return nil
}

// Budget counts what one call has used and remembers which caps it hit. It is safe for concurrent use.
//
// The wall time is a LOAD guard: it exists to stop a runaway, not to time out a slow disk. It is 60 seconds from the start (or a lower
// value from a flag) and nothing makes it fire earlier.
type Budget struct {
	now      func() time.Time
	deadline time.Time
	wall     time.Duration

	maxRows, maxGroups int
	maxRead, maxOut    int64

	mu        sync.Mutex
	rows      int
	read, out int64
	hit       map[string]bool
	firstCap  string
}

// NewBudget starts a budget. now is the clock (time.Now when nil). A limit in lower that is out of range is ignored here (use
// Lowered.Validate first): a budget can never be raised above a cap.
func NewBudget(now func() time.Time, lower Lowered) *Budget {
	if now == nil {
		now = time.Now
	}
	b := &Budget{
		now:       now,
		wall:      MaxWall,
		maxRows:   MaxRows,
		maxGroups: MaxGroups,
		maxRead:   MaxBytesRead,
		maxOut:    MaxBytesOut,
		hit:       map[string]bool{},
	}
	if lower.Rows > 0 && lower.Rows < b.maxRows {
		b.maxRows = lower.Rows
	}
	if lower.Groups > 0 && lower.Groups < b.maxGroups {
		b.maxGroups = lower.Groups
	}
	if lower.BytesRead > 0 && lower.BytesRead < b.maxRead {
		b.maxRead = lower.BytesRead
	}
	if lower.BytesOut > 0 && lower.BytesOut < b.maxOut {
		b.maxOut = lower.BytesOut
	}
	if lower.Wall > 0 && lower.Wall < b.wall {
		b.wall = lower.Wall
	}
	b.deadline = now().Add(b.wall)
	return b
}

// MaxGroupsAllowed is the number of groups one call may read (the cap, or a lower flag value).
func (b *Budget) MaxGroupsAllowed() int { return b.maxGroups }

// LowerRows lowers the row cap to n for a verb whose own answer is bounded below the call cap (ops case list: 200). It only lowers: a
// value that is not above zero, or not below the cap in force, changes nothing, so it can never raise the cap or undo a lower --max-rows.
func (b *Budget) LowerRows(n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > 0 && n < b.maxRows {
		b.maxRows = n
	}
}

// Wall is the length of the wall-time guard.
func (b *Budget) Wall() time.Duration { return b.wall }

// AddRows asks to return n more rows. False means the row cap would be passed: nothing was added, the cap is recorded as hit, and
// every later call also answers false.
func (b *Budget) AddRows(n int) bool {
	if n < 0 {
		n = 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hit[CapRows] || n > b.maxRows-b.rows {
		b.markLocked(CapRows)
		return false
	}
	b.rows += n
	return true
}

// RowsLeft is how many more rows the row cap allows (never below zero).
func (b *Budget) RowsLeft() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if left := b.maxRows - b.rows; left > 0 {
		return left
	}
	return 0
}

// AddRead asks to read n more bytes from disk. False means the cap would be passed (see AddRows).
func (b *Budget) AddRead(n int64) bool {
	if n < 0 {
		n = 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hit[CapBytesRead] || n > b.maxRead-b.read {
		b.markLocked(CapBytesRead)
		return false
	}
	b.read += n
	return true
}

// AddOut asks to write n more bytes to stdout. False means the cap would be passed (see AddRows).
func (b *Budget) AddOut(n int64) bool {
	if n < 0 {
		n = 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hit[CapBytesOut] || n > b.maxOut-b.out {
		b.markLocked(CapBytesOut)
		return false
	}
	b.out += n
	return true
}

// Expired says the wall time is used up (at or after the deadline) and records the cap as hit.
func (b *Budget) Expired() bool {
	late := !b.now().Before(b.deadline)
	b.mu.Lock()
	defer b.mu.Unlock()
	if late {
		b.markLocked(CapWall)
	}
	return b.hit[CapWall] // the context may have marked it already
}

// MaxOut is the cap on bytes printed (as lowered by the caller).
func (b *Budget) MaxOut() int64 { return b.maxOut }

// Rows, Read and Out say what has been used so far.
func (b *Budget) Rows() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rows
}

func (b *Budget) Read() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.read
}

func (b *Budget) Out() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.out
}

// Hit lists the caps that were hit, in a fixed order ("rows", "bytesRead", "bytesOut", "wall"). It never returns nil.
func (b *Budget) Hit() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []string{}
	for _, name := range capOrder {
		if b.hit[name] {
			out = append(out, name)
		}
	}
	return out
}

// First is the first cap that was hit ("" when none).
func (b *Budget) First() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.firstCap
}

// MarkInUse records that a case was not read because it is in use (CapInUse). The answer is then partial.
func (b *Budget) MarkInUse() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.markLocked(CapInUse)
}

// Partial says a cap cut the answer: the command then ends with INCOMPLETE (exit 7) and still prints what it has.
func (b *Budget) Partial() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.hit) > 0
}

func (b *Budget) markLocked(name string) {
	if !b.hit[name] {
		b.hit[name] = true
		if b.firstCap == "" {
			b.firstCap = name
		}
	}
}

// Context returns a context that ends at the wall deadline (the real clock; the budget's clock only decides Expired). When the
// deadline passes, the wall cap is recorded as hit. cancel must be called.
func (b *Budget) Context(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(parent, b.wall)
	stop := context.AfterFunc(ctx, func() {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) && parent.Err() == nil {
			b.mu.Lock()
			b.markLocked(CapWall)
			b.mu.Unlock()
		}
	})
	return ctx, func() { stop(); cancel() }
}
