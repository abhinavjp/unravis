package blackbox

import (
	"fmt"
	"slices"
	"strings"
)

// processscope.go: how much of the process list a sample keeps (record.processScope).
//
// The levels are top5, top10, top20, top50, top100 and all. Each level topN keeps the N busiest by processor change and (N+1)/2
// largest by memory, plus any selected target. "all" is every process of the PC, with its PID and start time as the top rows
// carry them, up to MaxAllProcRows a sample (rows beyond that are counted in Sample.ProcsMore). Absent or empty means "top10",
// and the legacy "top" also means "top10". Measured cost: docs/blackbox/PROC-CAP-MEASUREMENT.md.

// ProcessScopeLevel is one level of the process scope.
type ProcessScopeLevel struct {
	Value    string // the value written to the settings file
	Label    string // the label shown in the UI
	CPU      int    // how many rows by processor change
	Mem      int    // how many rows by memory
	MBPerDay int    // measured MB a day (9 Dec 2026, 608 programs, 15 s interval)
	Days     int    // days kept at 2 GB limit
}

// ProcessScopeLevels is the source of truth for the six levels, in order.
var ProcessScopeLevels = []ProcessScopeLevel{
	{Value: "top5", Label: "Top 5", CPU: 5, Mem: 3, MBPerDay: 7, Days: 7},
	{Value: "top10", Label: "Top 10 (default)", CPU: 10, Mem: 5, MBPerDay: 14, Days: 7},
	{Value: "top20", Label: "Top 20", CPU: 20, Mem: 10, MBPerDay: 26, Days: 7},
	{Value: "top50", Label: "Top 50", CPU: 50, Mem: 25, MBPerDay: 61, Days: 7},
	{Value: "top100", Label: "Top 100", CPU: 100, Mem: 50, MBPerDay: 117, Days: 7},
	{Value: "all", Label: "Every program (safety limit 600)", CPU: 0, Mem: 0, MBPerDay: 490, Days: 4},
}

// ParseProcessScope parses a scope string into a level. Empty or "top" means top10. An unknown value returns an error.
func ParseProcessScope(s string) (ProcessScopeLevel, error) {
	if s == "" || s == "top" {
		return ProcessScopeLevels[1], nil // top10
	}
	for _, lvl := range ProcessScopeLevels {
		if lvl.Value == s {
			return lvl, nil
		}
	}
	var values []string
	for _, lvl := range ProcessScopeLevels {
		values = append(values, lvl.Value)
	}
	values = append(values, "top")
	return ProcessScopeLevel{}, invalidf(`"record.processScope" must be one of %s`, strings.Join(values, ", "))
}

// ProcessScopeName is the canonical scope name: "top" and empty become "top10", every other level is its value.
func (r Record) ProcessScopeName() string {
	lvl, _ := ParseProcessScope(r.ProcessScope)
	return lvl.Value
}

func (r Record) validate() error {
	if r.ProcessScope == "" {
		return nil
	}
	_, err := ParseProcessScope(r.ProcessScope)
	return err
}

// ProcessScopeCostWords returns one plain sentence for any level, naming programs listed, MB a day and days kept.
func ProcessScopeCostWords(value string) string {
	lvl, err := ParseProcessScope(value)
	if err != nil {
		return "Invalid process scope."
	}
	if lvl.Value == "all" {
		return "Every process records every program on the server (up to 600 a reading) with its id and start time, instead of the busiest 10 by processor and the 5 largest by memory. " +
			"It costs disk space, not processor: about 85 KB a reading instead of 2 KB, which is about 490 MB a day instead of 14 MB for the process list " +
			"(measured on a PC with about 650 programs, one reading every 15 seconds). With the default 2 GB history limit that keeps about 4 days of history instead of 7. " +
			"The default, top10, is light."
	}
	cpu := lvl.CPU
	mem := lvl.Mem
	return fmt.Sprintf("The busiest %d programs by processor and the %d largest by memory are recorded, instead of every program. It costs about %d MB a day and keeps about %d days of history at the 2 GB limit.", cpu, mem, lvl.MBPerDay, lvl.Days)
}

// CapProcessScope is the capability a recorder reports when it reads "record.processScope". LoadConfig refuses unknown keys, so
// a recorder without this capability would reject a settings file that holds the key: the caller must offer an update instead
// of writing it (SupportsProcessScope). Writing "top10" (or "top") is never written (the key stays absent), so any other level
// needs the gate.
const CapProcessScope = "record.processScope"

// SupportsProcessScope says whether a recorder that reported these capabilities reads "record.processScope".
func SupportsProcessScope(capabilities []string) bool {
	return slices.Contains(capabilities, CapProcessScope)
}
