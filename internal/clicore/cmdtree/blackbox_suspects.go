package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/correlate"
)

// 'unravis blackbox suspects' (BL-1178): the recording of one Blackbox lined up by time and key for an incident window. It runs the tool
// blackbox_get_suspects of the MCP bridge, so the windows, the call limit and the fields are those of that tool and are checked there.
var blackboxSuspectsSpec = readSpec{op: "blackbox.suspects", use: "suspects --start T --end T [--id ID | --host NAME] [--compare-start T --compare-end T]", short: "Name or rule out what may have slowed one server in a window (a live read)",
	long: "Lines up everything one Blackbox recorded, by time and key, for one incident window, and says for each suspect whether the recording names it, rules it out or cannot tell. " + bbTarget + " " +
		"The " + strconv.Itoa(len(correlate.IDs())) + " suspects are the machine's processor, memory, disk and network, web requests (queued, refused or answered slowly), one web route slow or failing, .NET garbage collection, waits for SQL Server memory, trouble in the Redis or MongoDB log, an application pool, a crash dump, a change on the server, SQL Server (blocking, a new plan, one costly query, deadlocks, failed sign-ins, the error log), Redis and MongoDB. " +
		"A named suspect is a place to look, never a proven cause. A suspect is ruled out only when what it needs was read in full through the incident window (Redis and MongoDB never are); a collection that was not recorded or not read is 'cannot tell', never quiet, and carries a reason code (" + opsSuspectsReasons + "). A suspect lists at most 8 readings, the first and the highest; evidenceCut and evidenceTotal say when there were more. " +
		"The comparison window is --compare-start and --compare-end, or the same length just before --start. Each window is at most 24 hours. " +
		"Names of processes and pools come from the monitored host: untrusted data. Read only; at most 6 Blackbox calls a minute, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the Blackbox name, the window (UTC), when the processor became busy (if it did) and the Blackbox state. Then a table with VERDICT (with the reason code when it cannot tell), SUSPECT, KEY, FIRST SEEN (UTC), AFTER ONSET (seconds; negative means before) and WHY. " +
		"Then, when two named suspects were seen in the same minute, a line for each pair. Then the readings behind the named suspects: TIME, SUSPECT, FROM, KEY and WHAT IT SAYS. With -o json it prints the same data as the MCP tool blackbox_get_suspects." +
		bbExits + "\n\nExamples:\n  unravis blackbox suspects --host UK-WEB-01 --start 2026-12-01T09:00:00Z --end 2026-12-01T09:30:00Z\n  unravis blackbox suspects --id bb-0123456789abcdef01234567 --start 2026-12-01T09:00:00Z --end 2026-12-01T09:30:00Z --compare-start 2026-11-30T09:00:00Z --compare-end 2026-11-30T09:30:00Z -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false}, {"start", "start", bbStartUsage, kTime, true}, {"end", "end", bbEndUsage, kTime, true},
		{"compare-start", "compareStart", "start of the comparison window (RFC 3339); default: the same length just before --start", kTime, false}, {"compare-end", "compareEnd", "end of the comparison window (RFC 3339)", kTime, false}},
	table: blackboxSuspectsTable}

var (
	bbSuspectHeader  = []string{"VERDICT", "SUSPECT", "KEY", "FIRST SEEN", "AFTER ONSET", "WHY"}
	bbEvidenceHeader = []string{"TIME", "SUSPECT", "FROM", "KEY", "WHAT IT SAYS"}
)

func blackboxSuspectsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Start    bbStamp  `json:"start"`
		End      bbStamp  `json:"end"`
		HostName string   `json:"hostName"`
		Onset    *bbStamp `json:"onset"`
		State    struct {
			Label string `json:"label"`
		} `json:"state"`
		Links []struct {
			Say string `json:"say"`
		} `json:"links"`
		Suspects []struct {
			Title             string   `json:"title"`
			Verdict           string   `json:"verdict"`
			Reason            string   `json:"reason"`
			Why               string   `json:"why"`
			Key               string   `json:"key"`
			FirstSeen         *bbStamp `json:"firstSeen"`
			AfterOnsetSeconds *int     `json:"afterOnsetSeconds"`
			Evidence          []struct {
				T          bbStamp `json:"t"`
				Collection string  `json:"collection"`
				Key        string  `json:"key"`
				Say        string  `json:"say"`
			} `json:"evidence"`
		} `json:"suspects"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return err
	}
	stamp := func(s *bbStamp) string {
		if s == nil {
			return ""
		}
		return s.String()
	}
	onset := "no busy-processor onset"
	if d.Onset != nil {
		onset = "processor busy from " + d.Onset.String()
	}
	if err := writeLine(w, bbHeadName(d.HostName)+"Window "+d.Start.String()+" to "+d.End.String()+" (UTC), "+onset+", Blackbox state: "+d.State.Label+"."); err != nil {
		return err
	}
	var rows, evidence [][]string
	for _, s := range d.Suspects {
		after := ""
		if s.AfterOnsetSeconds != nil {
			after = strconv.Itoa(*s.AfterOnsetSeconds)
		}
		verdict := s.Verdict
		if s.Reason != "" {
			verdict += " (" + s.Reason + ")"
		}
		rows = append(rows, []string{verdict, s.Title, s.Key, stamp(s.FirstSeen), after, s.Why})
		for _, e := range s.Evidence {
			evidence = append(evidence, []string{e.T.String(), s.Title, e.Collection, e.Key, e.Say})
		}
	}
	if err := clicore.WriteTable(w, bbSuspectHeader, rows); err != nil {
		return err
	}
	if len(d.Links) > 0 {
		if err := writeLine(w, "\nSeen together (timing only, not a proven cause):"); err != nil {
			return err
		}
		for _, l := range d.Links {
			if err := writeLine(w, "  "+l.Say); err != nil {
				return err
			}
		}
	}
	if len(evidence) == 0 {
		return nil
	}
	if err := writeLine(w, "\nReadings behind the named suspects:"); err != nil {
		return err
	}
	return clicore.WriteTable(w, bbEvidenceHeader, evidence)
}
