package correlate

import (
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/bbrows"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/investigate"
)

// What the two readers of a recording (the app route and the one-shot server reader) do alike before Run.

// Windows is the incident window and the window it is compared with (by default the same length just before). ok is false when a
// window is empty or longer than longest, or the two overlap.
func Windows(start, end, compareStart, compareEnd time.Time, longest time.Duration) (incident, reference investigate.Window, ok bool) {
	incident = investigate.Window{Start: start.UTC(), End: end.UTC()}
	reference = investigate.Window{Start: compareStart.UTC(), End: compareEnd.UTC()}
	if compareStart.IsZero() && compareEnd.IsZero() {
		reference = investigate.Window{Start: incident.Start.Add(-incident.End.Sub(incident.Start)), End: incident.Start}
	}
	for _, w := range []investigate.Window{incident, reference} {
		if w.Start.IsZero() || !w.End.After(w.Start) || w.End.Sub(w.Start) > longest {
			return incident, reference, false
		}
	}
	return incident, reference, !incident.Overlaps(reference)
}

// Wide is the incident with room on both sides: the server facts are read once an hour.
func Wide(incident investigate.Window) investigate.Window {
	return investigate.Window{Start: incident.Start.Add(-FactsLead), End: incident.End.Add(FactsTail)}
}

// Tail is the time after the incident whose SQL samples hold the incident's deadlock reports.
func Tail(incident investigate.Window) investigate.Window {
	return investigate.Window{Start: incident.End, End: incident.End.Add(FactsTail)}
}

// SortUnique puts samples of several windows in time order and drops the repeats.
func SortUnique(all []blackbox.Sample) []blackbox.Sample {
	sort.SliceStable(all, func(i, j int) bool { return all[i].T.Before(all[j].T) })
	kept := all[:0]
	for i, s := range all {
		if i > 0 && s.T.Equal(all[i-1].T) && s.Run == all[i-1].Run {
			continue
		}
		kept = append(kept, s)
	}
	return kept
}

// HostInput is the recording as the host lane reads it.
func HostInput(m blackbox.Manifest, samples []blackbox.Sample) investigate.HostInput {
	in := investigate.HostInput{Name: m.Name, IntervalSeconds: m.CadenceSeconds(), Samples: HostSamples(samples)}
	if m.FirstSample != nil {
		in.First = m.FirstSample.UTC()
	}
	if m.LastSample != nil {
		in.Last = m.LastSample.UTC()
	}
	return in
}

// RowEvents is the slow Redis commands, Redis latency spikes and MongoDB operations of the window, in the safe words the chart rows use.
func RowEvents(samples []blackbox.Sample, w investigate.Window) []RowEvent {
	rows := bbrows.Build(samples, w.Start, w.End)
	var out []RowEvent
	for _, r := range rows.SlowCommands {
		out = append(out, RowEvent{T: r.T, Kind: "redisSlow", Key: r.Command, Ms: int64(r.DurationMs)})
	}
	for _, r := range rows.LatencySpikes {
		out = append(out, RowEvent{T: r.T, Kind: "redisLatency", Key: r.Event, Ms: r.MaxMs})
	}
	for _, r := range rows.MongoOperations {
		key := r.Op
		if r.Plan != "" {
			key += " " + r.Plan
		}
		out = append(out, RowEvent{T: r.FirstSeen, Kind: "mongoOp", Key: key, Ms: r.Secs * 1000})
	}
	return out
}

// HostSamples turns recorded samples into the host lane's readings.
func HostSamples(in []blackbox.Sample) []investigate.HostSample {
	out := make([]investigate.HostSample, 0, len(in))
	var carried []investigate.HostEvent // events of a skipped round, handed to the next kept sample (each keeps its own time)
	for _, s := range in {
		// A round whose host read was slow holds no host reading. Leaving it out lets the host lane see the hole (and call it a gap),
		// instead of a recording that looks whole and says "the host was quiet" about minutes nobody read.
		if s.HostSkipped() {
			carried = append(carried, hostEvents(s)...)
			continue
		}
		hs := investigate.HostSample{T: s.T.UTC()}
		hs.Events = append(carried, hostEvents(s)...)
		carried = nil
		if s.DiskCPU != nil && s.DiskCPU.CPU != nil && s.DiskCPU.CPU.MaxCorePct != nil {
			v := *s.DiskCPU.CPU.MaxCorePct
			hs.MaxCorePct = &v
		}
		if s.HTTP != nil {
			for _, p := range s.HTTP.Pools {
				if p.Recycles == nil || p.Pool == "" {
					continue // missing stays missing, never 0
				}
				if hs.PoolRecycles == nil {
					hs.PoolRecycles = map[string]float64{}
				}
				hs.PoolRecycles[strings.ToLower(p.Pool)] = *p.Recycles
			}
		}
		if s.CPU != nil {
			v := *s.CPU
			hs.CPU = &v
		}
		if s.DiskMs != nil {
			v := *s.DiskMs
			hs.DiskMs = &v
		}
		for _, p := range s.Procs {
			hp := investigate.HostProc{Name: p.Name}
			if p.CPUPct != nil {
				v := *p.CPUPct
				hp.CPUPct = &v
			}
			hs.Procs = append(hs.Procs, hp)
		}
		out = append(out, hs)
	}
	if len(carried) > 0 && len(out) > 0 {
		last := &out[len(out)-1]
		last.Events = append(last.Events, carried...)
	} else if len(carried) > 0 {
		// Every round was host-skipped: keep the events on a sample with no time and no readings, so they still count (each
		// event keeps its own time) while the gap check, which reads only sample times, still sees no host reading at all.
		out = append(out, investigate.HostSample{Events: carried})
	}
	return out
}

// hostEvents is the event-log counts of one sample for the host lane (review R-08): provider name and code from the
// recorder's fixed table, the id, the count and its time.
func hostEvents(s blackbox.Sample) []investigate.HostEvent {
	if s.Events == nil || len(s.Events.Events) == 0 {
		return nil
	}
	out := make([]investigate.HostEvent, 0, len(s.Events.Events))
	for _, e := range s.Events.Events {
		out = append(out, investigate.HostEvent{Provider: blackbox.EventProviderName(e.Provider), Code: e.Provider, ID: e.EventID,
			Count: float64(e.Count), T: e.T.UTC(), StorageDriver: e.Channel == 1 && blackbox.EventProviderIsStorageDriver(e.Provider)})
	}
	return out
}
