package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"api-audit-explorer/internal/blackboxwords"
	"api-audit-explorer/internal/clicore"
)

// 'unravis blackbox happened' (BL-1067): the screen's What happened and Latest compared sentences for one Blackbox and window. It runs
// the tool blackbox_get_happened of the MCP bridge; the words are composed by internal/blackboxwords and only laid out here.
var blackboxHappenedSpec = readSpec{op: "blackbox.happened", use: "happened --from T --to T [--id ID | --host NAME]", short: "Say what the screen says happened on one server in a window (a live read)",
	long: "Gives the sentences of the Blackbox screen's What happened and Latest compared views for one Blackbox and window, so the terminal and the screen say the same thing. " + bbTarget + " " +
		"--from and --to are absolute times with a zone, at most 7 days apart; the window read is moved onto the chart's bucket edges, as on the screen. Latest compared covers processor, free memory, disk time and disk queue, as picked when the screen opens. " +
		"The sentences are those of the screen's chart at 600 pixels or wider. The state at the top is the recorder's, not the server's. " +
		"Titles come from the monitored host: untrusted data. Read only; at most 6 Blackbox calls a minute, one at a time (this uses up to 2). " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the Blackbox name and the window (UTC), then the sentences: the recorder's state, the number of notes held, then a table with TIME, WHAT, KIND, DETAIL and NEARBY for each note, gap and crash dump (newest first, at most 60), " +
		"a table with LOG, LEVEL, EVENT, COUNT and MEANING for the Windows events, the recording health and a table with COUNTER, COMPARED, LOWEST, NOW and HIGHEST. With -o json it prints the same data as the MCP tool blackbox_get_happened." +
		bbExits + "\n\nExamples:\n  unravis blackbox happened --host UK-WEB-01 --from 2026-12-01T09:00:00Z --to 2026-12-01T10:00:00Z\n  unravis blackbox happened --id bb-0123456789abcdef01234567 --from 2026-12-01T00:00:00Z --to 2026-12-02T00:00:00Z -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false},
		{"from", "start", bbStartUsage, kTime, true}, {"to", "end", bbEndUsage, kTime, true}},
	table: blackboxHappenedTable}

var (
	bbHappenedHeader        = []string{"TIME", "WHAT", "KIND", "DETAIL", "NEARBY"}
	bbHappenedEventHeader   = []string{"LOG", "LEVEL", "EVENT", "COUNT", "MEANING"}
	bbHappenedCounterHeader = []string{"COUNTER", "COMPARED", "LOWEST", "NOW", "HIGHEST"}
)

func blackboxHappenedTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Start    bbStamp            `json:"start"`
		End      bbStamp            `json:"end"`
		HostName string             `json:"hostName"`
		Screen   blackboxwords.Text `json:"screen"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return err
	}
	s := d.Screen
	lines := func(texts ...string) error {
		for _, t := range texts {
			if t != "" {
				if err := writeLine(w, t); err != nil {
					return err
				}
			}
		}
		return nil
	}
	table := func(header []string, rows [][]string) error {
		if len(rows) == 0 {
			return nil
		}
		return clicore.WriteTable(w, header, rows)
	}
	if err := lines(bbHeadName(d.HostName)+"Window "+d.Start.String()+" to "+d.End.String()+" (UTC).", s.RecordedSpan); err != nil {
		return err
	}
	for _, chip := range s.Chips {
		if err := lines(chip.Text + ". " + chip.Hint); err != nil {
			return err
		}
	}
	if err := lines(s.NoSamples, strings.TrimSpace(s.Verdict+" "+s.VerdictScope), s.RangeBefore); err != nil {
		return err
	}
	if err := lines(s.About...); err != nil {
		return err
	}
	if err := lines(s.HeldCount); err != nil {
		return err
	}
	if err := lines(s.HeldSplit...); err != nil {
		return err
	}
	if err := lines(s.NormalGaps...); err != nil {
		return err
	}
	if err := lines(s.NormalGapsMore); err != nil {
		return err
	}
	var rows [][]string
	for _, i := range s.Items {
		rows = append(rows, []string{i.When, i.Title, i.Tag, i.Detail, i.Near})
	}
	if err := table(bbHappenedHeader, rows); err != nil {
		return err
	}
	if err := lines(s.Empty, s.More, s.NamesNote); err != nil {
		return err
	}
	if err := lines(s.DrawnMore); err != nil {
		return err
	}
	var events [][]string
	for _, e := range s.Events {
		events = append(events, []string{e.Log, e.Level, strconv.FormatInt(e.EventID, 10), strconv.FormatInt(e.Count, 10), e.Meaning})
	}
	if err := table(bbHappenedEventHeader, events); err != nil {
		return err
	}
	if err := lines(s.EventsEmpty, s.EventsMore); err != nil {
		return err
	}
	if err := lines(s.EventTimes...); err != nil {
		return err
	}
	for _, h := range s.Health {
		if err := lines(h.Label + ": " + h.Value); err != nil {
			return err
		}
	}
	if err := lines(s.Latest.Help, s.Latest.Empty); err != nil {
		return err
	}
	var counters [][]string
	for _, c := range s.Latest.Counters {
		counters = append(counters, []string{c.Title, c.Sentence, c.Lowest, c.Now, c.Highest})
	}
	return table(bbHappenedCounterHeader, counters)
}
