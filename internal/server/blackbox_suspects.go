package server

import (
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/correlate"
	"api-audit-explorer/internal/investigate"
)

// bbSuspectsMaxWindow bounds the incident window and the comparison window of one suspects read.
const bbSuspectsMaxWindow = 24 * time.Hour

// bbSuspectsBody is the incident window and, optionally, the window to compare it with (by default the same length just before).
type bbSuspectsBody struct {
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	CompareStart time.Time `json:"compareStart"`
	CompareEnd   time.Time `json:"compareEnd"`
}

// bbSuspectsAnswer is what POST /api/blackbox/{id}/suspects says (BL-1178): the recording lined up by time and key, with each suspect
// named, ruled out or marked as not tellable. Nothing is collected for it and nothing is written.
type bbSuspectsAnswer struct {
	Start        time.Time          `json:"start"`
	End          time.Time          `json:"end"`
	CompareStart time.Time          `json:"compareStart"`
	CompareEnd   time.Time          `json:"compareEnd"`
	State        blackbox.StateInfo `json:"state"`
	Read         bbReadSummary      `json:"read"`
	correlate.Result
}

func (b bbSuspectsBody) windows() (incident, reference investigate.Window, ok bool) {
	incident = investigate.Window{Start: b.Start.UTC(), End: b.End.UTC()}
	reference = investigate.Window{Start: b.CompareStart.UTC(), End: b.CompareEnd.UTC()}
	if b.CompareStart.IsZero() && b.CompareEnd.IsZero() {
		reference = investigate.Window{Start: incident.Start.Add(-incident.End.Sub(incident.Start)), End: incident.Start}
	}
	for _, w := range []investigate.Window{incident, reference} {
		if w.Start.IsZero() || !w.End.After(w.Start) || w.End.Sub(w.Start) > bbSuspectsMaxWindow {
			return incident, reference, false
		}
	}
	return incident, reference, !incident.Overlaps(reference)
}

// bbSuspectRows is the slow Redis commands, Redis latency spikes and MongoDB operations of the window, in the safe words the chart
// rows use.
func bbSuspectRows(samples []blackbox.Sample, w investigate.Window) []correlate.RowEvent {
	rows := buildBBRows(samples, bbWindow{Start: w.Start, End: w.End})
	var out []correlate.RowEvent
	for _, r := range rows.SlowCommands {
		out = append(out, correlate.RowEvent{T: r.T, Kind: "redisSlow", Key: r.Command, Ms: int64(r.DurationMs)})
	}
	for _, r := range rows.LatencySpikes {
		out = append(out, correlate.RowEvent{T: r.T, Kind: "redisLatency", Key: r.Event, Ms: r.MaxMs})
	}
	for _, r := range rows.MongoOperations {
		key := r.Op
		if r.Plan != "" {
			key += " " + r.Plan
		}
		out = append(out, correlate.RowEvent{T: r.FirstSeen, Kind: "mongoOp", Key: key, Ms: r.Secs * 1000})
	}
	return out
}

func (h *handler) bbSuspects(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	var body bbSuspectsBody
	if !decodeJSON(w, r, &body) {
		return
	}
	incident, reference, ok := body.windows()
	if !ok {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	// The server facts are read once an hour, so the incident is read with room on both sides.
	wide := investigate.Window{Start: incident.Start.Add(-correlate.FactsLead), End: incident.End.Add(correlate.FactsTail)}
	rd, samples, rep, err := b.readSamples(r.Context(), e, reference, wide)
	if err != nil {
		st := blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})
		failFromLook(w, bbLook{Err: err, State: st})
		return
	}
	in := correlate.Input{Incident: incident, Reference: reference, Samples: samples, Partial: rep.CoverageIncomplete(), Rows: bbSuspectRows(samples, incident)}
	in.Host = investigate.HostInput{Name: rd.Manifest.Name, IntervalSeconds: rd.Manifest.CadenceSeconds(), Samples: hostSamples(samples)}
	if rd.Manifest.FirstSample != nil {
		in.Host.First = rd.Manifest.FirstSample.UTC()
	}
	if rd.Manifest.LastSample != nil {
		in.Host.Last = rd.Manifest.LastSample.UTC()
	}
	// The SQL samples after the incident are read for the deadlock reports only, which the collector reads once an hour.
	tail := investigate.Window{Start: incident.End, End: incident.End.Add(correlate.FactsTail)}
	for _, part := range []struct {
		win  investigate.Window
		into *[]blackbox.SQLSample
	}{{reference, &in.SQL}, {incident, &in.SQL}, {tail, &in.SQLAfter}} {
		sql := b.readSQLSamples(r.Context(), e, bbWindow{Start: part.win.Start, End: part.win.End}, nil)
		if sql == nil || sql.Failed || sql.Report.Dropped > 0 || sql.Report.Corrupt > 0 || sql.Report.Torn > 0 || sql.Report.Newer || sql.Report.Locked || sql.Report.Limited {
			in.PartialSQL = true
		}
		if sql != nil {
			*part.into = append(*part.into, sql.Samples...)
		}
	}
	rp := rep
	state := blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: &rp})
	writeJSON(w, http.StatusOK, bbSuspectsAnswer{Start: incident.Start, End: incident.End, CompareStart: reference.Start, CompareEnd: reference.End,
		State: state, Read: summarize(rep), Result: correlate.Run(in)}, maxResponseBytes)
}
