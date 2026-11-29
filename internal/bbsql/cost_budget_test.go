package bbsql

import (
	"sort"
	"strings"
	"testing"
)

// cost_budget_test.go is the footprint gate for the allowlist. Blackbox is a
// performance tool and must not make a busy host slower, so every statement that
// may be sent states WHERE its load on the server comes from. The row cap itself
// is enforced elsewhere (TestEveryStatementHasItsOwnRowCap and the per-batch cap
// tests in allowlist_test.go); this file does not check it.
//
// LOAD, NOT DURATION (owner rule, 2026-11-29; docs/blackbox/LOAD-NOT-DURATION.md):
// how long a server takes to answer is not under our control, so this gate never
// asks for a reply time and never compares anything with a timeout. It asks what
// the statement costs the server in CPU, memory and network: a bounded row count,
// no big in-memory build (such as casting a large buffer to xml), one statement in
// flight at a time. bb:health was taken off the recording path for that reason:
// the cast of the system_health ring buffer to xml plus an XQuery over every event
// is heavy work on the SQL engine on every run, whatever the wait.

// costBudget is one statement's stated server-side load.
type costBudget struct {
	// Load says where the load comes from and why it is light. Never empty.
	Load string
}

const (
	loadDMV       = "one row-capped DMV read; no xml or text build, no sort over a large set"
	loadPlanCache = "reads plan-cache statistics, row-capped; heavier than a plain DMV, so opt-in only (Everything tier)"
	loadControl   = "one-row control read, run only to check the account's own rights or availability"
)

// statementCostBudget has one row for every allowlisted statement (the private
// `statements` map after every init ran). ANY NEW STATEMENT MUST ADD A ROW HERE
// STATING ITS LOAD, and the statement must carry a row cap. A statement whose
// server work is not bounded (a large buffer cast, an unbounded scan) stays
// unregistered, however fast it looks on one host.
var statementCostBudget = map[string]costBudget{
	"bb:ag":            {Load: loadDMV},
	"bb:agdetail":      {Load: loadDMV},
	"bb:ceiling_perms": {Load: loadControl},
	"bb:ceiling_role":  {Load: loadControl},
	"bb:conns":         {Load: loadDMV},
	"bb:facts":         {Load: loadDMV},
	"bb:factscfg":      {Load: loadDMV},
	"bb:factsdb":       {Load: loadDMV},
	"bb:filestats":     {Load: loadDMV},
	"bb:grants":        {Load: loadDMV},
	"bb:hadr":          {Load: loadControl},
	"bb:latches":       {Load: loadDMV},
	"bb:locks":         {Load: loadDMV},
	"bb:mem":           {Load: loadDMV},
	"bb:memclerks":     {Load: loadDMV},
	"bb:pendingio":     {Load: loadDMV},
	"bb:perfctr":       {Load: loadDMV},
	"bb:qhash":         {Load: loadPlanCache},
	"bb:qtext":         {Load: loadPlanCache},
	"bb:requests":      {Load: loadDMV},
	"bb:rg":            {Load: loadDMV},
	"bb:schedulers":    {Load: loadDMV},
	"bb:semaphores":    {Load: loadDMV},
	"bb:tempdb":        {Load: loadDMV},
	"bb:trans":         {Load: loadDMV},
	"bb:waiting":       {Load: loadDMV},
	"bb:waits":         {Load: loadDMV},
	"bb:workers":       {Load: loadDMV},
}

func TestEveryAllowlistedStatementStatesItsLoad(t *testing.T) {
	ids := make([]string, 0, len(statements))
	for id := range statements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		b, ok := statementCostBudget[id]
		if !ok {
			t.Errorf("%s is allowlisted but has no row in statementCostBudget: add one stating its server load", id)
			continue
		}
		if b.Load == "" {
			t.Errorf("%s: Load must say where the server-side load comes from", id)
		}
		if b.Load == loadDMV && strings.Contains(strings.ToLower(statements[id]), "xml") {
			t.Errorf("%s builds xml but claims the plain DMV-read load: give it its own Load text", id)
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
