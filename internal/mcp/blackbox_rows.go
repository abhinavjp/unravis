package mcp

import (
	"slices"
	"time"
)

// bbRowsOut turns the rows block of the series answer into the lists of blackbox_get_events. The server already reduced every word to a
// closed set; each text is cleaned here again, the lists are capped again, and every row gets a recordId (the Blackbox id, its kind, its
// UTC time and a short hash of its words) so it can be cited and found again.
func bbRowsOut(id string, in *bbRowsIn) ([]BlackboxSlowCommand, []BlackboxLatencySpike, []BlackboxMongoOperation, BlackboxRowCounts, bool) {
	if in == nil {
		return []BlackboxSlowCommand{}, []BlackboxLatencySpike{}, []BlackboxMongoOperation{}, BlackboxRowCounts{}, false
	}
	slow := slices.Clone(capSlice(in.SlowCommands, bbMaxRows))
	for i := range slow {
		slow[i].Command, slow[i].T = cleanText(slow[i].Command), slow[i].T.UTC()
		slow[i].RecordID = bbRecID(id, "slowcmd", slow[i].T, slow[i].Command+"/"+time.Duration(slow[i].DurationMs*float64(time.Millisecond)).String())
	}
	spikes := slices.Clone(capSlice(in.LatencySpikes, bbMaxRows))
	for i := range spikes {
		spikes[i].Event, spikes[i].T = cleanText(spikes[i].Event), spikes[i].T.UTC()
		spikes[i].RecordID = bbRecID(id, "latency", spikes[i].T, spikes[i].Event)
	}
	ops := slices.Clone(capSlice(in.MongoOperations, bbMaxRows))
	for i := range ops {
		ops[i].Op, ops[i].Plan = cleanText(ops[i].Op), cleanText(ops[i].Plan)
		ops[i].FirstSeen, ops[i].LastSeen = ops[i].FirstSeen.UTC(), ops[i].LastSeen.UTC()
		ops[i].RecordID = bbRecID(id, "mongoop", ops[i].FirstSeen, ops[i].Op+"/"+ops[i].Plan+"/"+time.Duration(ops[i].Secs).String())
	}
	cut := in.Truncated || len(in.SlowCommands) > bbMaxRows || len(in.LatencySpikes) > bbMaxRows || len(in.MongoOperations) > bbMaxRows
	return slow, spikes, ops, in.Counts, cut
}
