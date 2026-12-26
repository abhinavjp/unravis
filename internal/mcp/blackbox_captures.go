package mcp

import (
	"context"
	"encoding/json"

	"api-audit-explorer/internal/blackbox/capture"
)

// BL-823, BL-824: blackbox_get_captures reads the saved results of the on-demand captures on this PC (network bytes per program, Defender
// scan cost). It is a read: GET /api/blackbox/this-pc/captures. No tool starts a capture. A capture needs administrator rights and a
// person at the server's console (unravis-blackbox capture network|defender); the tool says so in howToStart.

// BlackboxCaptures is the answer of blackbox_get_captures.
type BlackboxCaptures struct {
	Captures   []capture.SavedSummary `json:"captures"`
	Network    *capture.SavedCapture  `json:"network"`
	Defender   *capture.SavedCapture  `json:"defender"`
	HowToStart string                 `json:"howToStart"`
}

const bbCapMaxList = 2 * capture.KeepPerKind

var bbCapStates = map[string]bool{capture.StateOK: true, capture.StateIncomplete: true, capture.StateFailed: true, capture.StateAbsent: true, capture.StateOff: true}

// bbCapClean keeps a result only when it is of the kind asked for and in a known state, and cleans every text in it again.
func bbCapClean(r *capture.SavedCapture, kind string) *capture.SavedCapture {
	if r == nil || r.Kind != kind || !capture.ValidID(r.ID) || !bbCapStates[r.State] {
		return nil
	}
	out := *r
	out.StartedUTC, out.Say, out.Reason = cleanText(r.StartedUTC), cleanText(r.Say), cleanText(r.Reason)
	out.Incomplete = nil
	for _, w := range capSlice(r.Incomplete, 16) {
		out.Incomplete = append(out.Incomplete, cleanText(w))
	}
	out.Network, out.Defender = nil, nil
	if n := r.Network; n != nil && kind == capture.KindNetwork {
		cp := *n
		cp.Layout = cleanText(n.Layout)
		cp.Programs = []capture.ProgramBytes{}
		for _, p := range capSlice(n.Programs, 64) {
			p.Name = capture.ProgramName(cleanText(p.Name))
			cp.Programs = append(cp.Programs, p)
		}
		out.Network = &cp
	}
	if d := r.Defender; d != nil && kind == capture.KindDefender {
		rows := func(in []capture.ScanCost) []capture.ScanCost {
			list := []capture.ScanCost{}
			for _, c := range capSlice(in, 64) {
				c.Name = capture.ProgramName(cleanText(c.Name))
				list = append(list, c)
			}
			return list
		}
		out.Defender = &capture.DefenderCost{RunningMode: cleanText(d.RunningMode), Processes: rows(d.Processes), Extensions: rows(d.Extensions), ScanTypes: rows(d.ScanTypes), Scans: d.Scans}
	}
	return &out
}

func (b *Bridge) blackboxGetCaptures(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	var in capture.Overview
	if err := b.bbRequest(ctx, opCaptures, "", nil, &in); err != nil {
		return nil, err
	}
	out := BlackboxCaptures{Captures: []capture.SavedSummary{}, HowToStart: capture.HowToStart}
	for _, s := range capSlice(in.Captures, bbCapMaxList) {
		if !capture.ValidID(s.ID) || !bbCapStates[s.State] || (s.Kind != capture.KindNetwork && s.Kind != capture.KindDefender) {
			continue
		}
		s.StartedUTC, s.Say = cleanText(s.StartedUTC), cleanText(s.Say)
		out.Captures = append(out.Captures, s)
	}
	out.Network = bbCapClean(in.Network, capture.KindNetwork)
	out.Defender = bbCapClean(in.Defender, capture.KindDefender)
	return out, nil
}

func blackboxCaptureTools() []map[string]any {
	return []map[string]any{{
		"name": "blackbox_get_captures",
		"description": "Live query. The saved results of the on-demand captures on the machine the app runs on. network: bytes sent and received per program (TCP and UDP, IPv4 and IPv6) over a short capture, largest first, with lostEvents (absent means Windows did not say how many it dropped, above 0 means the totals are a lower bound). " +
			"defender: Microsoft Defender scan cost per program, per file extension and per scan type (count and totalMs), or a state that says Defender is absent, off or in passive mode because another antivirus product is the active one. " +
			"captures lists every saved result (id, kind, startedUtc, seconds, state, say); network and defender hold the newest result of each kind in full, or null when none was saved. state is ok, incomplete (read the incomplete list), failed, absent or off. " +
			"A result never holds an address, a port, a file path or a command line: only program file names, extensions and scan type words. " +
			"READ ONLY: this tool cannot start a capture and no tool can. A capture needs administrator rights and is started by a person on the server (howToStart gives the command); results are kept 30 days, the newest 20 of each kind. " +
			"Works only for an AI tool run by the person on this PC, never for an AI host with a limited grant. It counts against the Blackbox tools' limit of 6 calls a minute, one at a time.",
		"inputSchema": object(map[string]any{}),
		"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
	}}
}
