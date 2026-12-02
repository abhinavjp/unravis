package mcpsrv

import (
	"context"
	"time"

	"api-audit-explorer/internal/mcpaudit"
)

// F5 of the MCP hardening review: the 24 hours of PendingTTL are counted from the CreatedAt of a row, which is the wall clock of the day it
// was written. A clock that is set back must not keep such a row for ever (its age would stay negative until the clock caught up), and a
// clock that is set forward must not drop rows that are minutes old. The expiry pass runs about every minute, so the time between two
// passes is small; a step outside that range is a jump of the clock and not time that went by. The ages of the rows are then moved by the
// jump (they keep the age they had), so a jump makes a row neither younger nor older, and the rows expire when a day has really passed.
// A row dated in the future (the clock was set back while the app was closed) starts its day again. A computer that sleeps for longer than
// pendingStepMax is treated like a forward jump: the rows keep the age they had when it went to sleep, so they are kept at most one more
// day, never dropped early.
const (
	pendingStepMax   = 30 * time.Minute // the most the time between two passes may be before it is called a jump
	pendingBackSlack = 2 * time.Minute  // a clock correction this small is not a jump (a time service that adjusts the clock)
)

// passClock remembers the time of the last expiry pass.
type passClock struct {
	last    time.Time
	shifted map[string]time.Time // id -> the CreatedAt written for a jump that was not finished (so a retry does not move a row twice)
}

// jump returns how far the clock moved since the last pass beyond what the time between passes explains: 0 when it behaved or when there
// was no earlier pass (a restart cannot tell a long stop from a jump, and keeps the plain rule).
func (c *passClock) jump(now time.Time) time.Duration {
	if c.last.IsZero() {
		return 0
	}
	if d := now.Sub(c.last); d < -pendingBackSlack || d > pendingStepMax {
		return d
	}
	return 0
}

// seen records the time of a pass that went through. A small step back is not recorded, so a clock that creeps back never hides a real jump.
func (c *passClock) seen(now time.Time) {
	if now.After(c.last) || now.Sub(c.last) < -pendingBackSlack {
		c.last = now
	}
	c.shifted = nil
}

// settleClock compares the clock with the last pass and, after a jump, moves the dates of the rows that can expire by it; it reports false
// when a row could not be moved. It must run (with g.mu held) before a pass judges an age and before a date is written for a host that can
// expire, so no date is moved by a jump that came before it was written.
func (g *Grants) settleClock(ctx context.Context, all []Profile, now time.Time) bool {
	if j := g.pclock.jump(now); j != 0 && !g.rebasePending(ctx, all, j) {
		return false
	}
	g.pclock.seen(now)
	return true
}

// expirable reports whether the row is one that can expire: a host that announced itself, was never approved and is still pending.
func expirable(p Profile) bool {
	return p.State == mcpaudit.StatePending && len(p.ClaimDigest) != 0 && p.ApprovedAt.IsZero() && !p.CreatedAt.IsZero()
}

// rebasePending moves CreatedAt of every expirable row by the jump of the clock and reports whether all rows were moved. The rows in all
// are updated in place. A row that cannot be written stops the pass; the rows already moved are remembered so a retry moves each only once.
func (g *Grants) rebasePending(ctx context.Context, all []Profile, jump time.Duration) bool {
	for i, p := range all {
		if !expirable(p) {
			continue
		}
		if at, done := g.pclock.shifted[p.ID]; done && at.Equal(p.CreatedAt) {
			continue
		}
		moved, err := g.db.Update(ctx, p.ID, func(q *Profile) error {
			if expirable(*q) {
				q.CreatedAt = q.CreatedAt.Add(jump)
			}
			return nil
		})
		if err != nil {
			return false
		}
		if g.pclock.shifted == nil {
			g.pclock.shifted = map[string]time.Time{}
		}
		g.pclock.shifted[p.ID] = moved.CreatedAt
		all[i].CreatedAt = moved.CreatedAt
	}
	return true
}

// redatePending starts the day of a row that is dated in the future again from now. A row that cannot be written stays as it is.
func (g *Grants) redatePending(ctx context.Context, p Profile, now time.Time) {
	_, _ = g.db.Update(ctx, p.ID, func(q *Profile) error {
		if expirable(*q) && now.Sub(q.CreatedAt) < -pendingBackSlack {
			q.CreatedAt = now
		}
		return nil
	})
}
