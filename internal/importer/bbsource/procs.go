package bbsource

import (
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/procsnap"
	"api-audit-explorer/internal/importer/wincsv"
)

// The "procs" member of a sample lists the busiest processes of that moment. Each number becomes one metric event shaped
// like the process snapshot importer's (metric, process, pid), so the resource analysis joins a process by its id the same
// way. The name is the stored label of the snapshot importer: a server image keeps its name, any other image is a keyed
// pseudonym, never the raw name.

const (
	// KindProcMetric is the kind of a process figure, as the process snapshot importer writes it.
	KindProcMetric = "metric"

	idxProcs  = 1 << 21
	maxProcs  = 128
	procSlots = 8 // event index slots per process (5 are used)

	// KindProcStart is one image name the recorder saw start since its previous process read (research C20). Its value
	// is 1; the attribute "process" is the stored label (procsnap.ProcessLabel), never a path or command line.
	KindProcStart = "process-start"
	// idxProcChurn is after the last process slot: two counters (starts, exits), then one slot per started name.
	idxProcChurn  = idxProcs + maxProcs*procSlots
	maxStartNames = 16
)

// procChurnEvents makes the start and exit counts of a sample (object "Blackbox Processes", unit count) and one
// process-start event per started image name. A count the recorder did not write (no process read, or the first read of
// a run) gives no event, never 0.
func procChurnEvents(l *line, t time.Time, no int64, opts importer.Options, host string, nt *notes) (evs []evidence.Event, bad bool) {
	counter := func(slot int, name string, p *float64) {
		if p == nil {
			return
		}
		if !validNumber(*p) {
			bad = true
			return
		}
		vv := *p
		e := wincsv.NewEvent(opts, Name, no, idxProcChurn+slot)
		e.Kind, e.Host, e.Start, e.End = KindCounter, host, t, t
		e.Value, e.Unit, e.TZRule = &vv, "count", clock.RuleUTCField
		e.Attrs = map[string]string{"object": "Blackbox Processes", "counter": name}
		evs = append(evs, e)
	}
	counter(0, "Process Starts", l.ProcStarts)
	counter(1, "Process Exits", l.ProcExits)
	if len(l.ProcStartNames) == 0 {
		return evs, bad
	}
	var names []string
	if json.Unmarshal(l.ProcStartNames, &names) != nil {
		nt.damaged = true
		return evs, bad
	}
	if len(names) > maxStartNames {
		names, nt.cut = names[:maxStartNames], true
	}
	for i, n := range names {
		if n == "" {
			continue
		}
		one := 1.0
		e := wincsv.NewEvent(opts, Name, no, idxProcChurn+2+i)
		e.Kind, e.Host, e.Start, e.End = KindProcStart, host, t, t
		e.Value, e.Unit, e.TZRule = &one, "count", clock.RuleUTCField
		e.Attrs = map[string]string{"process": procsnap.ProcessLabel(n, opts.Pseudonymize)}
		evs = append(evs, e)
	}
	return evs, bad
}

// GapProcs says what the process list does not give.
const GapProcs = "A Blackbox sample lists only the busiest processes of that moment, so a process that is quiet is missing from it; " +
	"a process id that a new process takes over is not told apart from the one before it."

type procRowIn struct {
	PID     uint32   `json:"pid"`
	Name    string   `json:"name"`
	CPUPct  *float64 `json:"cpuPct"`
	WS      *uint64  `json:"ws"`
	Private *uint64  `json:"priv"`
	Handles *uint32  `json:"handles"`
	Threads uint32   `json:"threads"`
}

// procBusier ranks by processor change over the interval (a row with none ranks last), then the lower process id first.
func procBusier(a, b procRowIn) bool {
	switch {
	case a.CPUPct != nil && b.CPUPct != nil && *a.CPUPct != *b.CPUPct:
		return *a.CPUPct > *b.CPUPct
	case (a.CPUPct != nil) != (b.CPUPct != nil):
		return a.CPUPct != nil
	}
	return a.PID < b.PID
}

func procEvents(raw json.RawMessage, t time.Time, no int64, opts importer.Options, host string, nt *notes) (evs []evidence.Event, bad bool) {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		nt.damaged = true
		return nil, false
	}
	rows := decodeEach[procRowIn](list, nt)
	if len(rows) > maxProcs {
		// Only a sample in the "all" process scope can hold more than the cap. Keep the busiest, not the lowest process ids.
		sort.SliceStable(rows, func(a, b int) bool { return procBusier(rows[a], rows[b]) })
		rows, nt.cut = rows[:maxProcs], true
	}
	sort.SliceStable(rows, func(a, b int) bool { return rows[a].PID < rows[b].PID })
	nt.procsSeen = len(rows) > 0 || nt.procsSeen
	for i, r := range rows {
		if r.PID == 0 {
			nt.damaged = true // a row with no process id cannot be told from another
			continue
		}
		label := procsnap.ProcessLabel(r.Name, opts.Pseudonymize)
		pid := strconv.FormatUint(uint64(r.PID), 10)
		add := func(slot int, metric string, v float64, unit string) {
			if !validNumber(v) {
				bad = true
				return
			}
			e := wincsv.NewEvent(opts, Name, no, idxProcs+i*procSlots+slot)
			vv := v
			e.Kind, e.Host, e.Start, e.End = KindProcMetric, host, t, t
			e.Value, e.Unit, e.TZRule = &vv, unit, clock.RuleUTCField
			e.Attrs = map[string]string{"metric": metric, "process": label, "pid": pid}
			evs = append(evs, e)
		}
		if r.CPUPct != nil {
			add(0, "cpu", *r.CPUPct, "percent-host")
		}
		if r.WS != nil {
			add(1, "working-set", float64(*r.WS), "bytes")
		}
		if r.Private != nil {
			add(2, "private-bytes", float64(*r.Private), "bytes")
		}
		if r.Handles != nil {
			add(3, "handles", float64(*r.Handles), "count")
		}
		if r.Threads > 0 { // the recorder writes 0 when it did not read the count
			add(4, "threads", float64(r.Threads), "count")
		}
	}
	return evs, bad
}
