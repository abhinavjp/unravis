package bbsql

import (
	"sort"
	"testing"
	"time"
)

// cost_budget_test.go is the footprint gate for the allowlist. It forces a conscious edit: a row with a stated ceiling is required, but the ceiling is a declared number, not a measurement. Blackbox is a
// performance tool and must cost a busy host next to nothing, so every statement
// that may be sent needs a stated cost budget, and that budget must sit strictly
// under the per-query timeout the runner gives it. The bb:health read of the
// system_health ring buffer is why this exists: a live check on a production host
// (SQL Server 2022, 24 CPUs) saw it run past 30 s, so it was taken off the
// recording path (healthEnabled in extras_health.go). A statement that is
// allowlisted but has no row here fails this test; so does a row for a statement
// that is not allowlisted.

// costBudget is one statement's cost ceiling on a busy host.
type costBudget struct {
	// MaxMs is the most the statement may cost on a busy host, in ms, round trip
	// included. It must be under the timeout the runner gives the statement.
	MaxMs int
	// Why is a one-line reason, required when MaxMs is above ordinaryBudgetMs.
	Why string
}

// ordinaryBudgetMs is the ceiling for an ordinary DMV read. Measured live (the
// production host above, about 140 ms network round trip included): all the
// allowlisted statements ran in 576 ms or less, the slowest being bb:qtext. No
// per-query timeout in the runner is under 3 s, so 1000 is the budget for every
// row. If a timeout were ever lower than this, the row's MaxMs must be the
// timeout minus a margin, not this constant.
const ordinaryBudgetMs = 1000

// statementCostBudget has one row for every allowlisted statement (the private
// `statements` map after every init ran). ANY NEW STATEMENT MUST ADD A ROW HERE
// WITH ITS CEILING (measure it on a live server first); a statement that cannot be measured on a live
// server stays unregistered. Rows above ordinaryBudgetMs need a Why.
var statementCostBudget = map[string]costBudget{
	"bb:ag":            {MaxMs: ordinaryBudgetMs},
	"bb:agdetail":      {MaxMs: ordinaryBudgetMs},
	"bb:ceiling_perms": {MaxMs: ordinaryBudgetMs},
	"bb:ceiling_role":  {MaxMs: ordinaryBudgetMs},
	"bb:conns":         {MaxMs: ordinaryBudgetMs},
	"bb:facts":         {MaxMs: ordinaryBudgetMs},
	"bb:factscfg":      {MaxMs: ordinaryBudgetMs},
	"bb:factsdb":       {MaxMs: ordinaryBudgetMs},
	"bb:filestats":     {MaxMs: ordinaryBudgetMs},
	"bb:grants":        {MaxMs: ordinaryBudgetMs},
	"bb:hadr":          {MaxMs: ordinaryBudgetMs},
	"bb:latches":       {MaxMs: ordinaryBudgetMs},
	"bb:locks":         {MaxMs: ordinaryBudgetMs},
	"bb:mem":           {MaxMs: ordinaryBudgetMs},
	"bb:memclerks":     {MaxMs: ordinaryBudgetMs},
	"bb:pendingio":     {MaxMs: ordinaryBudgetMs},
	"bb:perfctr":       {MaxMs: ordinaryBudgetMs},
	"bb:qhash":         {MaxMs: ordinaryBudgetMs},
	"bb:qtext":         {MaxMs: ordinaryBudgetMs}, // slowest measured live: 576 ms
	"bb:requests":      {MaxMs: ordinaryBudgetMs},
	"bb:rg":            {MaxMs: ordinaryBudgetMs},
	"bb:schedulers":    {MaxMs: ordinaryBudgetMs},
	"bb:semaphores":    {MaxMs: ordinaryBudgetMs},
	"bb:tempdb":        {MaxMs: ordinaryBudgetMs},
	"bb:trans":         {MaxMs: ordinaryBudgetMs},
	"bb:waiting":       {MaxMs: ordinaryBudgetMs},
	"bb:waits":         {MaxMs: ordinaryBudgetMs},
	"bb:workers":       {MaxMs: ordinaryBudgetMs},
}

// queryTimeouts derives, from the real registries and the runner's own rule, the
// per-query timeout each allowlisted statement is sent with. A sampler's own
// statement gets itemLimit(its cadence) clamped to the whole-tick budget (see
// Runner.Tick: timeout := remaining(ctx, itemLimit(s.Interval())), where ctx
// carries tickBudget); a Gate statement (bb:hadr) is sent with the timeout of the
// sampler it gates; the two ceiling controls use ceilingTimeout. Where several
// samplers share a statement, the tightest timeout wins.
func queryTimeouts() map[string]time.Duration {
	out := map[string]time.Duration{
		"bb:ceiling_role":  ceilingTimeout,
		"bb:ceiling_perms": ceilingTimeout,
	}
	note := func(id string, d time.Duration) {
		if cur, ok := out[id]; !ok || d < cur {
			out[id] = d
		}
	}
	all := Samplers()
	// ExtrasWithText with a size above zero also builds the query-text sampler.
	all = append(all, ExtrasWithText(append(ExtraKinds(), qtextKind), 1)...)
	for _, s := range all {
		if _, fake := s.(*fakeSampler); fake {
			continue // a test double, never a production sampler
		}
		d := min(itemLimit(s.Interval()), tickBudget)
		note(s.ID(), d)
		if g, ok := s.(Gate); ok {
			note(g.GateID(), d)
		}
	}
	return out
}

func TestEveryAllowlistedStatementHasACostBudgetUnderItsTimeout(t *testing.T) {
	timeouts := queryTimeouts()
	ids := make([]string, 0, len(statements))
	for id := range statements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		b, ok := statementCostBudget[id]
		if !ok {
			t.Errorf("%s is allowlisted but has no row in statementCostBudget: add one with a stated cost ceiling and, above 1000 ms, a reason", id)
			continue
		}
		if b.MaxMs <= 0 {
			t.Errorf("%s: MaxMs = %d, want a positive budget", id, b.MaxMs)
		}
		if b.MaxMs > ordinaryBudgetMs && b.Why == "" {
			t.Errorf("%s: MaxMs %d is above %d and needs a one-line Why", id, b.MaxMs, ordinaryBudgetMs)
		}
		to, ok := timeouts[id]
		if !ok {
			t.Errorf("%s is allowlisted but no sampler, gate or control query sends it", id)
			continue
		}
		if time.Duration(b.MaxMs)*time.Millisecond >= to {
			t.Errorf("%s: budget %d ms is not strictly under its %v per-query timeout", id, b.MaxMs, to)
		}
	}
}

func TestCostBudgetTableHasNoStaleRows(t *testing.T) {
	for id := range statementCostBudget {
		if _, ok := statements[id]; !ok {
			t.Errorf("statementCostBudget names %s, which is not allowlisted (stale row)", id)
		}
	}
}
