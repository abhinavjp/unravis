package blackbox

import "slices"

// processscope.go: how much of the process list a sample keeps (record.processScope).
//
// "top" is what the Blackbox has always done: the busiest TopCPU processes by processor change and the largest TopMem by
// memory, plus any selected target. "all" is an opt-in: every process of the PC, with its PID and start time as the top rows
// carry them, up to MaxAllProcRows a sample (rows beyond that are counted in Sample.ProcsMore). Absent means "top", so every
// settings file written before this key behaves exactly as before. Measured cost: docs/blackbox/PROC-CAP-MEASUREMENT.md.

// The two process scopes.
const (
	ProcessScopeTop = "top"
	ProcessScopeAll = "all"
)

// CapProcessScope is the capability a recorder reports when it reads "record.processScope". LoadConfig refuses unknown keys, so
// a recorder without this capability would reject a settings file that holds the key: the caller must offer an update instead
// of writing it (SupportsProcessScope). Writing "top" is never written (the key stays absent), so only "all" needs the gate.
const CapProcessScope = "record.processScope"

// SupportsProcessScope says whether a recorder that reported these capabilities reads "record.processScope".
func SupportsProcessScope(capabilities []string) bool {
	return slices.Contains(capabilities, CapProcessScope)
}

// ProcessScopeName is the scope in force: "all" or "top" (an absent or empty value is "top").
func (r Record) ProcessScopeName() string {
	if r.ProcessScope == ProcessScopeAll {
		return ProcessScopeAll
	}
	return ProcessScopeTop
}

func (r Record) validate() error {
	switch r.ProcessScope {
	case "", ProcessScopeTop, ProcessScopeAll:
		return nil
	}
	return invalidf(`"record.processScope" must be "top" or "all"`)
}

// ProcessScopeCostWords is the one plain sentence set every door shows for the "all" process scope (the command line, the MCP tool,
// Code Mode, the settings screen later). The numbers are measured: docs/blackbox/PROC-CAP-MEASUREMENT.md and BL-1018-footprint.md.
const ProcessScopeCostWords = "Every process records every program on the server (up to 600 a reading) with its id and start time, instead of the busiest 10 by processor and the 5 largest by memory. " +
	"It costs disk space, not processor: about 85 KB a reading instead of 2 KB, which is about 490 MB a day instead of 12 MB for the process list " +
	"(measured on a PC with about 650 programs, one reading every 15 seconds). With the default 2 GB history limit that keeps about 4 days of history instead of 7. " +
	"The default, top, is light."
