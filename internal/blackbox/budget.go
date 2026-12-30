package blackbox

import "time"

// CPU is a window mean in percent of one core. The memory limits measure the
// recorder's own Go heap and private bytes.
const (
	budgetMaxCPUPct   = 1.0
	budgetCalmCPUPct  = 0.6
	budgetMaxHeap     = 32 << 20
	budgetCalmHeap    = 24 << 20
	budgetMaxPrivate  = 128 << 20
	budgetCalmPrivate = 96 << 20

	budgetWindowTicks   = 4
	budgetWindowSeconds = 60.0
	budgetWarmupCycles  = 2
	budgetOverWindows   = 2
	budgetCalmWindows   = 5
)

// The configured base is the floor for the optional cadence.
var budgetLadder = [3]int{15, 30, 60}

// Budget adjusts the optional cadence from recorder-owned measurements.
// It reads no clock and is owned by the recorder goroutine.
type Budget struct {
	base     int
	optional int
	reason   throttleReason
	lastNow  time.Time
	cycles   int

	wTicks     int
	wSecs      float64
	wCoreSecs  float64
	wCPUWall   float64
	wHeapSum   float64
	wHeapN     int
	wPrivSum   float64
	wPrivN     int
	overWins   int
	calmWins   int
	lastWindow WindowResult
	windowSeq  int
}

// WindowKind is how one finished window was judged.
type WindowKind int

const (
	WindowNone WindowKind = iota
	WindowCalm
	WindowBand
	WindowOver
)

// WindowResult is the verdict of the latest finished window.
type WindowResult struct {
	Kind     WindowKind
	CPUPct   float64
	HeapMB   float64
	Private  float64
	Reason   string
	Action   string
	From, To int
}

func NewBudget(baseInterval int) *Budget {
	return &Budget{base: baseInterval, optional: baseInterval}
}

// BudgetState persists the optional cadence and its measured reason. Old
// manifests can also contain wall-time probation, which is ignored on restore.
type BudgetState struct {
	Base      int              `json:"base"`
	Effective int              `json:"effective"`
	Reason    throttleReason   `json:"reason,omitempty"`
	Probation []GroupProbation `json:"probation,omitempty"`
}

// GroupProbation is the historical wall-time probation shape.
type GroupProbation struct {
	Group string    `json:"group"`
	Until time.Time `json:"until"`
}

func (b *Budget) Persisted() BudgetState {
	return BudgetState{Base: b.base, Effective: b.optional, Reason: b.reason}
}

func (b *Budget) Restore(st BudgetState) {
	if st.Base != b.base || !st.Reason.ownUsage() {
		return
	}
	for _, rung := range budgetLadder {
		if st.Effective == rung && rung > b.base {
			b.optional, b.reason = rung, st.Reason
			return
		}
	}
}

// Cycle processes one tick's self reading. Missing readings count as calm.
// The warmup excludes first-tick counter setup from the steady-state budget.
func (b *Budget) Cycle(now time.Time, r SelfReading, haveReading bool) {
	if b.cycles >= budgetWarmupCycles {
		b.wSecs += max(0, now.Sub(b.lastNow).Seconds())
	}
	b.lastNow = now
	b.cycles++
	if b.cycles <= budgetWarmupCycles {
		return
	}
	b.wTicks++
	if haveReading {
		if r.WallSeconds > 0 {
			b.wCoreSecs += r.CPUPct / 100 * r.WallSeconds
			b.wCPUWall += r.WallSeconds
		}
		if r.HeapInUse > 0 {
			b.wHeapSum += float64(r.HeapInUse)
			b.wHeapN++
		}
		if r.Private > 0 {
			b.wPrivSum += float64(r.Private)
			b.wPrivN++
		}
	}
	if b.wTicks >= budgetWindowTicks && b.wSecs >= budgetWindowSeconds {
		b.closeWindow()
	}
}

func (b *Budget) closeWindow() {
	var cpu, heap, priv float64
	if b.wCPUWall > 0 {
		cpu = b.wCoreSecs / b.wCPUWall * 100
	}
	if b.wHeapN > 0 {
		heap = b.wHeapSum / float64(b.wHeapN)
	}
	if b.wPrivN > 0 {
		priv = b.wPrivSum / float64(b.wPrivN)
	}
	var reason throttleReason
	switch {
	case cpu > budgetMaxCPUPct:
		reason = throttleOwnCPU
	case heap > budgetMaxHeap:
		reason = throttleOwnHeap
	case priv > budgetMaxPrivate:
		reason = throttleOwnPrivate
	}
	calm := reason == "" && cpu < budgetCalmCPUPct && heap < budgetCalmHeap && priv < budgetCalmPrivate
	kind, action := WindowBand, ""
	from := b.optional
	switch {
	case reason != "":
		kind = WindowOver
		b.calmWins = 0
		b.overWins++
		if b.overWins >= budgetOverWindows {
			b.widen()
			b.overWins = 0
			if b.optional != from {
				b.reason = reason
				action = "widen"
			}
		}
	case calm:
		kind = WindowCalm
		b.overWins = 0
		b.calmWins++
		if b.calmWins >= budgetCalmWindows {
			b.stepBack()
			b.calmWins = 0
			if b.optional != from {
				action = "stepback"
			}
			if b.optional == b.base {
				b.reason = ""
			}
		}
	default:
		b.overWins, b.calmWins = 0, 0
	}
	b.windowSeq++
	b.lastWindow = WindowResult{Kind: kind, CPUPct: cpu, HeapMB: heap / mib, Private: priv / mib,
		Reason: string(reason), Action: action, From: from, To: b.optional}
	b.wTicks, b.wSecs = 0, 0
	b.wCoreSecs, b.wCPUWall = 0, 0
	b.wHeapSum, b.wHeapN, b.wPrivSum, b.wPrivN = 0, 0, 0, 0
}

func (b *Budget) WindowSeq() int { return b.windowSeq }

func (b *Budget) LastWindow() WindowResult { return b.lastWindow }

func (b *Budget) widen() {
	for _, rung := range budgetLadder {
		if rung > b.optional {
			b.optional = rung
			return
		}
	}
}

func (b *Budget) stepBack() {
	for i := len(budgetLadder) - 1; i >= 0; i-- {
		if rung := budgetLadder[i]; rung < b.optional && rung >= b.base {
			b.optional = rung
			return
		}
	}
	b.optional = b.base
}

func (b *Budget) OptionalInterval() int { return b.optional }

// Slowed says the budget has widened the optional cadence because the recorder itself costs too much. Work that can wait
// (the per-minute summaries) waits while it is true.
func (b *Budget) Slowed() bool { return b.optional > b.base }

// NoRoom says work that can wait should wait now: the last finished window was over the limit, or the one in hand is already
// past the calm mark, so more work would tip it over (BL-1676).
func (b *Budget) NoRoom() bool {
	if b.lastWindow.Kind == WindowOver {
		return true
	}
	return b.wCPUWall >= budgetWindowSeconds/4 && b.wCoreSecs/b.wCPUWall*100 >= budgetCalmCPUPct
}
