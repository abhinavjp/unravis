package bbsource

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/wincsv"
)

// The per-program groups (proc10, procIO and clr) give figures for each program the recorder watches, and the recorder names
// each program by its app pool or service ("pool:<name>", "svc:<name>"). Those names are client names and never reach an
// event (BL-700). Series identity without names: a program is the instance "pool-<8 hex>" or "service-<8 hex>", where the
// hex is the case's keyed pseudonym of the recorder's whole key. The same program keeps its label in every file of the case,
// two programs never share one, and the label says nothing about the name. A program the case cannot label (no case key, or
// a pseudonymizer that fails closed or answers anything but hex) is left out, never filed under its name or under one shared
// "other" series that would mix two programs.
//
// The recorder joins each figure to a program itself, so the figures are filed under objects that start with "Blackbox"
// (the naming rule in groups.go): no lane join or resource rule can take them for the Windows Process counters, whose
// instances are process instances ("w3wp#1"), not programs. The counter names are the Windows ones the recorder reads.

const (
	// ObjectPrograms holds the processor, memory and I/O figures of the watched programs (groups proc10 and procIO).
	ObjectPrograms = "Blackbox Programs"
	// ObjectProgramsNET holds the .NET Framework memory, lock and exception figures of the watched programs (group clr).
	ObjectProgramsNET = "Blackbox Programs .NET"

	// pseudoKindProgram is the kind the case's pseudonymizer keys a program by.
	pseudoKindProgram = "program"

	idxPrograms  = 1 << 24 // its own base: 1<<23 is the service-state base (servicestate.go), and both can be on one line
	maxPrograms  = 32      // per group and sample
	programSlots = 16      // event index slots per program (at most 9 are used)
)

// GapPrograms says what the per-program figures do not give.
const GapPrograms = "A program the Blackbox watches (an app pool or a service) is shown by a label of this case, such as pool-1a2b3c4d, and never by its name; " +
	"the same program keeps its label in this case, and a figure the recorder did not read for it is missing, not 0."

// GapProgramsUnlabelled says why programs were left out.
const GapProgramsUnlabelled = "The figures of the watched programs are left out: this case could not give them a label without their name."

// programHex is the only pseudonym tail used: what the case's keyed pseudonymizer gives (8 hex), allowing a shorter test key.
var programHex = regexp.MustCompile(`^[0-9a-f]{4,16}$`)

// programLabel is the name-free series identity of one recorder key, or "" when it cannot be made.
func programLabel(key string, pseudonymize func(kind, value string) string) string {
	var word string
	switch {
	case strings.HasPrefix(key, "pool:") && len(key) > len("pool:"):
		word = "pool"
	case strings.HasPrefix(key, "svc:") && len(key) > len("svc:"):
		word = "service"
	default:
		return ""
	}
	if pseudonymize == nil {
		return ""
	}
	// Only exactly "program-<hex>" is taken: any other shape (a prefix that carries the name, another kind) is no label.
	hex, ok := strings.CutPrefix(pseudonymize(pseudoKindProgram, key), pseudoKindProgram+"-")
	if !ok || !programHex.MatchString(hex) {
		return ""
	}
	return word + "-" + hex
}

// programFigure is one number of a per-program group and how the timeline names it.
type programFigure struct {
	object, counter, unit string
	scale                 float64 // multiplied into the value (0: as it is)
	get                   func(map[string]json.RawMessage) *float64
}

// num reads one member of a target: nil when it is absent or not a number.
func num(name string) func(map[string]json.RawMessage) *float64 {
	return func(m map[string]json.RawMessage) *float64 {
		if len(m[name]) == 0 {
			return nil
		}
		var v float64
		if json.Unmarshal(m[name], &v) != nil {
			return nil
		}
		return &v
	}
}

// programGroups are the three groups in a fixed order (the order fixes the event index ranges; never reorder).
var programGroups = []struct {
	name    string
	get     func(*line) json.RawMessage
	figures []programFigure
}{
	{"proc10", func(l *line) json.RawMessage { return l.Proc10 }, []programFigure{
		{ObjectPrograms, "% Processor Time", "percent-one-core", 0, num("cpuPct")},
		{ObjectPrograms, "Working Set", "bytes", 0, num("workingSet")},
		{ObjectPrograms, "Private Bytes", "bytes", 0, num("privateBytes")},
	}},
	{"procIO", func(l *line) json.RawMessage { return l.ProcIO }, []programFigure{
		{ObjectPrograms, "IO Read Bytes/sec", "per-sec", 0, num("ioReadBytesPerSec")},
		{ObjectPrograms, "IO Write Bytes/sec", "per-sec", 0, num("ioWriteBytesPerSec")},
		{ObjectPrograms, "Page File Bytes", "bytes", 0, num("pageFileBytes")},
		{ObjectPrograms, "Virtual Bytes", "bytes", 0, num("virtualBytes")},
		{ObjectPrograms, "Elapsed Time", "ms", 1000, num("elapsedSec")},
	}},
	{"clr", func(l *line) json.RawMessage { return l.CLR }, []programFigure{
		{ObjectProgramsNET, "Gen 0 heap size", "bytes", 0, num("gen0Bytes")},
		{ObjectProgramsNET, "Gen 1 heap size", "bytes", 0, num("gen1Bytes")},
		{ObjectProgramsNET, "Gen 2 heap size", "bytes", 0, num("gen2Bytes")},
		{ObjectProgramsNET, "Large Object Heap size", "bytes", 0, num("lohBytes")},
		{ObjectProgramsNET, "% Time in GC", "percent", 0, num("pctTimeInGC")},
		{ObjectProgramsNET, "Allocated Bytes/sec", "per-sec", 0, num("allocBytesPerSec")},
		{ObjectProgramsNET, "Contention Rate / sec", "per-sec", 0, num("contentionPerSec")},
		{ObjectProgramsNET, "# of current logical Threads", "count", 0, num("threads")},
		{ObjectProgramsNET, "# of Exceps Thrown / sec", "per-sec", 0, num("exceptionsPerSec")},
	}},
}

// programEvents makes the counter events of the per-program groups of one sample. bad is set when a figure is not a valid
// number. Nothing of a target but its numbers and its keyed label is read: the key itself is used only to ask for the label.
func programEvents(l *line, t time.Time, no int64, opts importer.Options, host string, nt *notes) (evs []evidence.Event, bad bool) {
	for gi, g := range programGroups {
		raw := g.get(l)
		if len(raw) == 0 {
			continue
		}
		var grp struct {
			Targets []json.RawMessage `json:"targets"`
		}
		if json.Unmarshal(raw, &grp) != nil {
			nt.damaged = true
			continue
		}
		type row struct {
			label string
			m     map[string]json.RawMessage
		}
		var rows []row
		count := map[string]int{}
		for _, tr := range grp.Targets {
			var m map[string]json.RawMessage
			var key string
			if json.Unmarshal(tr, &m) != nil || json.Unmarshal(m["target"], &key) != nil {
				nt.damaged = true
				continue
			}
			label := programLabel(key, opts.Pseudonymize)
			if label == "" {
				if strings.HasPrefix(key, "pool:") || strings.HasPrefix(key, "svc:") {
					nt.programsUnlabelled = true
				} else {
					nt.damaged = true // not a key the recorder writes
				}
				continue
			}
			count[label]++
			rows = append(rows, row{label, m})
		}
		// The same program twice in one sample, or two keys under one label: neither is guessed, so every target under that
		// label is dropped, not only the second.
		kept := rows[:0]
		for _, r := range rows {
			if count[r.label] > 1 {
				nt.damaged = true
				continue
			}
			kept = append(kept, r)
		}
		rows = kept
		// The slots follow the labels, never the names, so not even the order of the events tells the names apart.
		sort.Slice(rows, func(a, b int) bool { return rows[a].label < rows[b].label })
		if len(rows) > maxPrograms {
			rows, nt.cut = rows[:maxPrograms], true
		}
		for ri, r := range rows {
			for fi, f := range g.figures {
				p := f.get(r.m)
				if p == nil {
					continue // not read this time: no event, never 0
				}
				v := *p
				if !validNumber(v) {
					bad = true
					continue
				}
				if f.scale > 0 {
					v *= f.scale
				}
				nt.programsSeen = true
				e := wincsv.NewEvent(opts, Name, no, idxPrograms+(gi*maxPrograms+ri)*programSlots+fi)
				e.Kind, e.Host, e.Start, e.End = KindCounter, host, t, t
				e.Value, e.Unit, e.TZRule = &v, f.unit, clock.RuleUTCField
				e.Attrs = map[string]string{"object": f.object, "counter": f.counter, "instance": r.label}
				evs = append(evs, e)
			}
		}
	}
	return evs, bad
}
