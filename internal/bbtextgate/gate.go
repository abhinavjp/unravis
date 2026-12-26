// Package bbtextgate is the switch of protected SQL statement text in historical retrieval (BL-1211 H10, docs/blackbox/DECISION-D3-statement-text.md).
//
// The owner allowed statement text on five interfaces, but one is switched on only after its protection tests, an independent security
// review and the audit line are recorded. So every door here is OFF, in code. There is no setting, environment variable, flag or request
// field that switches a door on: switching one on is a reviewed source change to the table below (and to
// docs/blackbox/STATEMENT-TEXT-PROTECTION.md, which records the review). A door this package does not know is off.
package bbtextgate

import (
	"sync"
	"testing"
)

// Door is one interface that could return statement text.
type Door string

const (
	// App is the dashboard route POST /api/blackbox/history, and so the UI. Every door that reads through the route needs it too.
	App Door = "app"
	// CLI is `unravis blackbox history` on the machine that holds the dashboard.
	CLI Door = "cli"
	// MCP is the tool blackbox_get_history of the MCP server.
	MCP Door = "mcp"
	// CodeMode is the same tool called by a Code Mode script.
	CodeMode Door = "codemode"
	// Ops is `unravis ops history`, the one-shot reader on a monitored server (the RC Agent and Salt use it).
	Ops Door = "ops"
)

// Doors is every door there is.
var Doors = []Door{App, CLI, MCP, CodeMode, Ops}

var (
	mu sync.RWMutex
	// enabled is the recorded state: every door off until its review is recorded.
	enabled = map[Door]bool{App: false, CLI: false, MCP: false, CodeMode: false, Ops: false}
)

// Enabled says whether a door may return statement text.
func Enabled(d Door) bool {
	mu.RLock()
	defer mu.RUnlock()
	return enabled[d]
}

// EnableForTest opens doors for one test and closes them again when it ends. It panics outside a test binary, so no program can call it.
// Tests that use it must not run in parallel: the table is process wide.
func EnableForTest(t testing.TB, doors ...Door) {
	if !testing.Testing() {
		panic("bbtextgate: EnableForTest outside a test")
	}
	mu.Lock()
	before := map[Door]bool{}
	for _, d := range doors {
		if _, ok := before[d]; !ok {
			before[d] = enabled[d]
		}
		enabled[d] = true
	}
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for d, was := range before {
			enabled[d] = was
		}
	})
}
