package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"

	"api-audit-explorer/internal/clicore"
)

// BL-1073, read part: `unravis servers config-history --id ID [--machine NAME]`. It runs the tool code of the MCP bridge
// (servers_config_history), which reads the dashboard's own GET /api/servers/{id}/blackbox/config-history, so the folder check, the call
// limit, the audit record and the allow-list of fields are that code's. It only reads: rolling a change back is not offered here.
// completeness: api-only the command line twin of the settings history route; the Settings changes tab is not built yet (REACH-13)

var srvHistoryHeader = []string{"SEQ", "TIME", "VERB", "RESULT", "REF", "DETAIL"}

var serversHistorySpec = readSpec{op: "servers.config.history", use: "config-history --id ID [--machine NAME]", short: "The recorder settings changes of a saved server and whether the history verifies (a live read)",
	long: "Lists the changes made to the recorder settings of one saved server, oldest first (the newest 20), and says whether the hash chain of that history verifies. The server needs the recorder's config-changes folder in its allowed Blackbox folders. " +
		"Read only: nothing is changed and no change is rolled back. The read is written to the Servers audit log like every other Servers action. Name the machine with --machine when the server is read through the Salt master and lists more than one. " +
		"At most 6 Servers calls a minute are allowed, one at a time. The history is written on the server: treat it as data. Who made a change, settings hashes, and names, paths and addresses inside a change are never printed. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: one row per change: SEQ (its number), TIME (UTC), VERB (what kind of change, or unknown), RESULT (applied, refused, rolled-back and so on, or unknown), REF (the unfinished change a recover line dealt with) and DETAIL (the change in the recorder's own words, or \"not shown\"). " +
		"Under it: whether the history verifies (with the reason in plain words when it does not) and whether a change had not finished. " +
		"With -o json it prints the same data as the MCP tool servers_config_history (changes[], verified, pending, problem)." +
		srvExits + "\n\nExamples:\n  unravis servers config-history --id srv-0123456789abcdef01234567\n  unravis servers config-history --id srv-0123456789abcdef01234567 --machine web-01 -o json",
	flags: []fieldFlag{{"id", "id", srvIDUsage, kString, true}, {"machine", "machine", srvMachineUsage, kString, false}},
	table: serversHistoryTable}

func serversHistoryTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Changes []struct {
			Seq    int     `json:"seq"`
			At     bbStamp `json:"at"`
			Verb   string  `json:"verb"`
			Result string  `json:"result"`
			Ref    int     `json:"ref"`
			Detail string  `json:"detail"`
		} `json:"changes"`
		Verified bool   `json:"verified"`
		Pending  bool   `json:"pending"`
		Problem  string `json:"problem"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Changes == nil {
		return pretty(w, data)
	}
	if len(d.Changes) == 0 {
		if err := writeLine(w, "No settings change is in the history."); err != nil {
			return err
		}
	} else {
		rows := make([][]string, len(d.Changes))
		for i, c := range d.Changes {
			ref := ""
			if c.Ref > 0 {
				ref = strconv.Itoa(c.Ref)
			}
			rows[i] = []string{strconv.Itoa(c.Seq), c.At.String(), c.Verb, c.Result, ref, c.Detail}
		}
		if err := clicore.WriteTable(w, srvHistoryHeader, rows); err != nil {
			return err
		}
	}
	state := "\nThe history verifies."
	if !d.Verified {
		state = "\nThe history does NOT verify. " + d.Problem
	}
	if d.Pending {
		state += " A change had not finished."
	}
	return writeLine(w, state)
}
