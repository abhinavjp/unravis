package cmdtree

import (
	"encoding/json"
	"io"

	"api-audit-explorer/internal/blackbox/capture"
)

// BL-823, BL-824: 'blackbox captures' reads the saved results of the on-demand captures on this PC (network bytes per program,
// Defender scan cost). It runs the tool code of the MCP bridge (blackbox_get_captures). It cannot start a capture: that needs
// administrator rights and a person at the server (unravis-blackbox capture network|defender), and the output says so.

var blackboxCapturesSpec = readSpec{op: "blackbox.captures", use: "captures", short: "The saved on-demand captures of this PC: network bytes per program and Defender scan cost (a live read)",
	long: "Reads the saved results of the on-demand captures on this PC. A network capture counts the bytes each program sent and received (TCP and UDP, IPv4 and IPv6) for a short time. " +
		"A Defender capture records Microsoft Defender's scan cost per program, per file extension and per scan type, or says that Defender is not installed, is off, or runs in passive mode because another antivirus product is the active one. " +
		"A result holds program file names, extensions and scan type words only: never an address, a port, a file path or a command line. " +
		"Read only. This command cannot start a capture. A capture is started by a person on the server itself, from PowerShell opened as administrator: " +
		"unravis-blackbox capture network --seconds 30, or unravis-blackbox capture defender --seconds 30. Results are kept 30 days, the newest 20 of each kind. " +
		"It reads this PC only. At most 6 Blackbox calls a minute are allowed, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input); there are none.\n\n" +
		"Output: one line per saved capture (id, state, seconds, start time in UTC), then the newest network capture and the newest Defender capture in full. " +
		"STATE is ok, incomplete (the totals are a lower bound; the sentence under it says why, for example lost events), failed, absent or off. " +
		"With -o json it prints the same data as the MCP tool blackbox_get_captures (captures, network, defender, howToStart)." +
		"\n\nExit codes: 0 done; 2 an unexpected argument; 3 the Unravis app is not running or not reachable, or the call limit was hit (OWNER_BUSY: wait a minute and run it again); " +
		"4 not allowed; 6 stopped or timed out; 1 an internal error. With -o json a failure prints an envelope whose error.code is the name and the exit code is the number above." +
		"\n\nExamples:\n  unravis blackbox captures\n  unravis blackbox captures -o json",
	example: "  unravis blackbox captures\n  unravis blackbox captures -o json",
	table:   blackboxCapturesTable}

func blackboxCapturesTable(w io.Writer, data json.RawMessage) error {
	var o capture.Overview
	if err := json.Unmarshal(data, &o); err != nil || o.Captures == nil {
		return pretty(w, data)
	}
	text := capture.FormatList(o.Captures)
	for _, r := range []*capture.SavedCapture{o.Network, o.Defender} {
		if r != nil {
			text += "\n" + capture.FormatText(*r)
		}
	}
	if len(o.Captures) > 0 {
		text += "\n" + capture.HowToStart + "\n"
	}
	_, err := io.WriteString(w, text)
	return err
}
