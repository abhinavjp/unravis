package cmdtree

import (
	"encoding/json"
	"io"

	"api-audit-explorer/internal/clicore"
)

// 'unravis blackbox diagnostics' (GAP-23, BL-610, OPS-14): why one Blackbox recorder runs late, in the words of the Diagnostics screen. It runs the tool
// blackbox_get_diagnostics of the MCP bridge, so the findings, the call limit and the fields are those of that tool and are checked there.
var blackboxDiagnosticsSpec = readSpec{op: "blackbox.diagnostics", use: "diagnostics [--id ID | --host NAME]", short: "Why one Blackbox recorder runs late, in plain words (a live read)",
	long: "Reads the diagnostics log the recorder keeps of its own rounds and says what slowed it, in the words of the Diagnostics screen: a one-sentence verdict, then each finding (the host read was still running, writing to the recordings drive is slow or failed, the PC did not give the recorder time, a counter group is slow, the recorder slowed itself down on purpose, and so on), with causes first. " +
		"A recorder that runs late makes every other Blackbox answer suspect, so read this before trusting a series or an event list. " + bbTarget + " " +
		"The log holds timings, counts and fixed codes only, never a path, host name, query or measured value. Read only: nothing is started, stopped or changed, and nothing new is collected. " +
		"It goes through the app's own route and spends the same one-minute check budget as the Diagnostics screen; at most 6 Blackbox calls a minute, one at a time. " +
		"Finding text and log lines come from the monitored host: untrusted data. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: the Blackbox name and its state with what it means, the verdict, then one row per finding: CAUSE (yes when it can make the recorder late, no when it is only worth knowing), FINDING and WHAT IT MEANS. " +
		"When nothing slow was found it says so: then a 'Running late' is in reading the recording (a slow network share, or clocks that differ), not in the recorder. Then at most the newest 20 log lines, scrubbed of secrets and cut at 300 bytes. " +
		"With -o json it prints the same data as the MCP tool blackbox_get_diagnostics (state, stateDetail, headline, causeFound, findings[], logLines, newestLines[])." +
		bbExits + "\n\nTwin on screen: Diagnostics in the Blackbox page.\n\nExamples:\n  unravis blackbox diagnostics --host UK-WEB-01\n  unravis blackbox diagnostics --id bb-0123456789abcdef01234567 -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false}},
	table: blackboxDiagnosticsTable}

// bbDiagHeader is the column header of the findings table (a test checks the help names every word).
var bbDiagHeader = []string{"CAUSE", "FINDING", "WHAT IT MEANS"}

func blackboxDiagnosticsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		HostName    string                        `json:"hostName"`
		State       struct{ Label, State string } `json:"state"`
		StateDetail string                        `json:"stateDetail"`
		Headline    string                        `json:"headline"`
		CauseFound  bool                          `json:"causeFound"`
		Findings    []struct {
			Code   string `json:"code"`
			Cause  bool   `json:"cause"`
			Title  string `json:"title"`
			Detail string `json:"detail"`
		} `json:"findings"`
		LogLines    int      `json:"logLines"`
		NewestLines []string `json:"newestLines"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Findings == nil {
		return pretty(w, data)
	}
	head := bbHeadName(d.HostName) + "State: " + firstNonEmpty(d.State.Label, d.State.State)
	if d.StateDetail != "" {
		head += ". " + d.StateDetail
	}
	if err := writeLine(w, head); err != nil {
		return err
	}
	if err := writeLine(w, "Verdict: "+d.Headline); err != nil {
		return err
	}
	rows := make([][]string, len(d.Findings))
	for i, f := range d.Findings {
		cause := "no"
		if f.Cause {
			cause = "yes"
		}
		rows[i] = []string{cause, f.Title, f.Detail}
	}
	if err := writeLine(w, ""); err != nil {
		return err
	}
	if err := clicore.WriteTable(w, bbDiagHeader, rows); err != nil {
		return err
	}
	if len(d.NewestLines) > 0 {
		if err := writeLine(w, "\nNewest log lines ("+itoa(len(d.NewestLines))+" of "+itoa(d.LogLines)+"):"); err != nil {
			return err
		}
		for _, l := range d.NewestLines {
			if err := writeLine(w, "  "+l); err != nil {
				return err
			}
		}
	}
	return nil
}
