package cmdtree

import (
	"encoding/json"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
)

// The three read-only Blackbox verbs (parity gap rows 33 to 35). Each one is a field-flag command like the audit reads: the owner runs the
// tool code of the MCP bridge (blackbox_get_status, blackbox_get_series, blackbox_get_events), so the window (24 hours at most), the
// points (1 to 120, 60 unless set), the groups (1 to 4), the call limit (6 a minute, one at a time) and the allow-list of fields are the
// ones of that code and are checked there, not here. Every flag-to-field name is data in these specs.
const (
	bbIDUsage    = "the id of a saved Blackbox, as 'unravis blackbox status' lists it (bb- and 24 hexadecimal characters)"
	bbStartUsage = "start of the window (RFC 3339)"
	bbEndUsage   = "end of the window (RFC 3339); the window is at most 24 hours"
	// bbStatusAreaUsage is the usage line of --area of the status verb (the words are statuscards.Areas).
	bbStatusAreaUsage = "keep the card of one area only: recorder, sql, redis, mongo, disk, gaps, time or files; leave it out for every card"
)

// bbExits says what the exit code is, for the --help of every one of the three verbs, so the help is enough on its own.
const bbExits = "\n\nExit codes: 0 done; 2 a flag or value is wrong (a missing flag, a bad time, a window over 24 hours, an unknown group); 3 the Unravis app is not running or not reachable, " +
	"or the call limit was hit (OWNER_BUSY: wait a minute and run it again); 4 not allowed (for example the case is locked); 5 the thing asked for is gone or not found (NOT_FOUND: no Blackbox has that id; also an answer too large or a version that does not fit); " +
	"6 stopped or timed out; 1 an internal error. With -o json a failure prints an envelope whose error.code is the name (INVALID_ARGUMENT, NOT_FOUND, OWNER_BUSY and so on), and the exit code is the number above."

var blackboxStatusSpec = readSpec{op: "blackbox.status", use: "status [--id ID] [--area AREA]", short: "Status of the saved Blackboxes: recorder facts and the eight Open status cards (a live read)",
	long: "Lists every saved Blackbox with its state, how many samples it holds and when it last recorded, or with --id one Blackbox, which is checked once. " +
		"Each Blackbox also gets its Open status, the same cards as the Unravis app window, in plain words: a headline, then eight cards (Recorder, SQL Server, Redis, MongoDB, Disk space, Gaps, Time zone, Files), each with its state, what it means and, when a script fixes it, the steps and the command that prints it ('unravis blackbox fix-script'). --area keeps the card of one area (the headline still counts all of them). " +
		"Read only. At most 6 Blackbox calls a minute are allowed, one at a time, and the list is cached for 30 seconds. These are the limits of the AI tool of the same name, but they are counted separately from an AI tool's own server. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: one row per Blackbox. ID is what the other two verbs take as --id; NAME is the name of the Blackbox (from its recorder, or typed when it was added); KIND is how the recording is reached (folder, share or url); STATE says if it is recording, and why not if it is not; " +
		"SAMPLES is how many measurements it holds; LAST SAMPLE is the time of the newest one (UTC); GAPS is how many breaks the recording has; FREE % is the free space left for the recording. " +
		"A column with nothing to show is left out. With no Blackbox saved it says so and exits 0. " +
		"Under the rows, for each Blackbox: its headline (the one line over the cards), then one row per card: CARD is its name, STATE the word the window shows on it, NEEDS YOU says yes when it waits for you, and WHAT IT MEANS says what is wrong and what to do. " +
		"Then, for a card that a script fixes, its steps and the command to run. A card the recorder cannot tell says so. " +
		"With -o json it prints the same data as the MCP tool blackbox_get_status (items[] with id, name, kind, state, stateReason, facts, headline and cards)." +
		bbExits + "\n\nExamples:\n  unravis blackbox status\n  unravis blackbox status --area sql\n  unravis blackbox status --id bb-0123456789abcdef01234567 -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"area", "area", bbStatusAreaUsage, kString, false}},
	table: blackboxStatusTable}

var blackboxSeriesSpec = readSpec{op: "blackbox.series", use: "series --id ID --start T --end T --group NAME", short: "Host measurements of one Blackbox over a window, downsampled (a live read)",
	long: "Reads the measurements of one Blackbox for a window of at most 24 hours, cut to --points values (1 to 120, 60 unless set) and to the 1 to 4 groups you name with --group (repeat it). " +
		"Groups: host, http, iis, diskCpu, sqlHost, sqlDmv, clr, proc10, procIO, events, tcp, aspnet, memPressure, vm, dumps and processes (the per-process lists). " +
		"A bucket with no reading is left out, never counted as 0. At most 40 lines are returned; ask for fewer groups to see the rest. Names and labels come from the monitored host. " +
		"Read only; at most 6 Blackbox calls a minute, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the window, the seconds each point covers and how many samples were read, then one row per line: LINE (its key), GROUP, LABEL, UNIT, POINTS (how many values), " +
		"and the MIN, AVG, MAX and LAST value over the window. Then the coverage per group: READ samples read, MISSING with no reading, SLOW and BUSY (the host was slow or busy while reading) and PARTIAL (read in part). " +
		"Then one row per PROCESS with its PEAK CPU %. A line that says the answer was cut means the 40-line limit was reached. With -o json it prints the same data as the MCP tool blackbox_get_series " +
		"(lines[].points are [time in ms, average, lowest, highest])." +
		bbExits + "\n\nExamples:\n  unravis blackbox series --id bb-0123456789abcdef01234567 --start 2026-12-01T08:00:00Z --end 2026-12-01T10:00:00Z --group host --group http\n  unravis blackbox series --id bb-0123456789abcdef01234567 --start 2026-12-01T08:00:00Z --end 2026-12-01T09:00:00Z --group host --points 12 -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, true}, {"start", "start", bbStartUsage, kTime, true}, {"end", "end", bbEndUsage, kTime, true},
		{"points", "points", "values per line, 1 to 120 (60 unless set)", kInt, false},
		{"group", "groups", "a group to read (repeat for up to 4): host, http, iis, diskCpu, sqlHost, sqlDmv, clr, proc10, procIO, events, tcp, aspnet, memPressure, vm, dumps or processes", kStrings, true}},
	table: blackboxSeriesTable}

var blackboxEventsSpec = readSpec{op: "blackbox.events", use: "events --id ID --start T --end T", short: "Event counts, crash dumps, gaps and markers of one Blackbox over a window (a live read)",
	long: "Reads what happened on the monitored host in a window of at most 24 hours: how often each event id was logged (counts only, with no message text), crash dump names, gaps in the recording and markers. " +
		"Dump names, gap causes and marker kinds come from the monitored host. Read only; at most 6 Blackbox calls a minute, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the window and the Blackbox state, then a section for each kind that has rows. Event ids: CHANNEL, EVENT ID, LEVEL and COUNT (how often it was logged). " +
		"Crash dumps: NAME of the dump file, its size in BYTES, the TIME it was written and the TARGET process. Gaps: FROM, TO, SECONDS and the CAUSE of a break in the recording. Markers: the TIME and KIND of a marker. " +
		"Host breaks: FROM, TO and SECONDS of a break on the monitored host. When nothing was recorded it says so and exits 0. With -o json it prints the same data as the MCP tool blackbox_get_events." +
		bbExits + "\n\nExamples:\n  unravis blackbox events --id bb-0123456789abcdef01234567 --start 2026-12-01T08:00:00Z --end 2026-12-01T10:00:00Z\n  unravis blackbox events --id bb-0123456789abcdef01234567 --start 2026-12-01T08:00:00Z --end 2026-12-01T10:00:00Z -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, true}, {"start", "start", bbStartUsage, kTime, true}, {"end", "end", bbEndUsage, kTime, true}},
	table: blackboxEventsTable}

// The column names of the tables. The --help of each verb explains every one of them, and a test checks that it does.
var (
	bbStatusHeader   = []string{"ID", "NAME", "KIND", "STATE", "SAMPLES", "LAST SAMPLE", "GAPS", "FREE %"}
	bbCardHeader     = []string{"CARD", "STATE", "NEEDS YOU", "WHAT IT MEANS"}
	bbLineHeader     = []string{"LINE", "GROUP", "LABEL", "UNIT", "POINTS", "MIN", "AVG", "MAX", "LAST"}
	bbCoverageHeader = []string{"GROUP", "READ", "MISSING", "SLOW", "BUSY", "PARTIAL"}
	bbProcessHeader  = []string{"PROCESS", "PEAK CPU %"}
	bbEventIDHeader  = []string{"CHANNEL", "EVENT ID", "LEVEL", "COUNT"}
	bbDumpHeader     = []string{"NAME", "BYTES", "TIME", "TARGET"}
	bbGapHeader      = []string{"FROM", "TO", "SECONDS", "CAUSE"}
	bbMarkerHeader   = []string{"TIME", "KIND"}
	bbBreakHeader    = []string{"FROM", "TO", "SECONDS"}
)

func blackboxReadSpecs() []readSpec {
	return []readSpec{blackboxStatusSpec, blackboxSeriesSpec, blackboxEventsSpec}
}

// The tables read the data of the tool, which is the JSON of the MCP answer. Times print as UTC to the second.

type bbStamp struct{ t *time.Time }

func (s *bbStamp) UnmarshalJSON(b []byte) error {
	var v *time.Time
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	s.t = v
	return nil
}

func (s bbStamp) String() string {
	if s.t == nil || s.t.IsZero() {
		return ""
	}
	return s.t.UTC().Format(time.RFC3339)
}

func itoa(n int) string { return strconv.Itoa(n) }

// num2 prints at most two decimals, with no exponent.
func num2(f float64) string {
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(f, 'f', 2, 64), "0"), ".")
}

func blackboxStatusTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Items []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Kind  string `json:"kind"`
			State struct {
				Label string `json:"label"`
				State string `json:"state"`
			} `json:"state"`
			StateReason string `json:"stateReason"`
			Facts       *struct {
				Version         string   `json:"version"`
				IntervalSeconds int      `json:"intervalSeconds"`
				LastSample      bbStamp  `json:"lastSample"`
				Samples         int      `json:"samples"`
				Gaps            int      `json:"gaps"`
				FreePercent     *float64 `json:"freePercent"`
			} `json:"facts"`
			Headline *bbHeadline `json:"headline"`
			Cards    []bbCard    `json:"cards"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Items == nil {
		return pretty(w, data)
	}
	if len(d.Items) == 0 {
		_, err := io.WriteString(w, "No Blackbox is saved yet. Add one in the Unravis app (Blackbox page), then run this again.\n")
		return err
	}
	rows := make([][]string, len(d.Items))
	for i, it := range d.Items {
		state := it.State.Label
		if state == "" {
			state = it.State.State
		}
		if it.StateReason != "" {
			state += " (" + it.StateReason + ")"
		}
		row := []string{it.ID, it.Name, it.Kind, state, "", "", "", ""}
		if f := it.Facts; f != nil {
			row[4], row[5], row[6] = itoa(f.Samples), f.LastSample.String(), itoa(f.Gaps)
			if f.FreePercent != nil {
				row[7] = num2(*f.FreePercent)
			}
		}
		rows[i] = row
	}
	h, rows := dropEmpty(bbStatusHeader, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	for _, it := range d.Items {
		if it.Headline == nil && len(it.Cards) == 0 {
			continue
		}
		if err := bbOpenStatus(w, it.Name, it.Headline, it.Cards); err != nil {
			return err
		}
	}
	return nil
}

// bbHeadline and bbCard are the Open status of one Blackbox as the tool answers it (BBCK-8).
type bbHeadline struct {
	Text string `json:"text"`
	Sub  string `json:"sub"`
}

type bbCard struct {
	Title    string   `json:"title"`
	State    string   `json:"state"`
	Sub      string   `json:"sub"`
	Note     string   `json:"note"`
	NeedsYou bool     `json:"needsYou"`
	Steps    []string `json:"steps"`
	Command  string   `json:"command"`
}

// bbOpenStatus prints the headline of one Blackbox, a row per card, and the fix of each card that has one.
func bbOpenStatus(w io.Writer, name string, head *bbHeadline, cards []bbCard) error {
	if err := writeLine(w, ""); err != nil {
		return err
	}
	title := "Open status of " + name
	if head != nil && head.Text != "" {
		title += ": " + head.Text
	}
	if err := writeLine(w, title); err != nil {
		return err
	}
	if head != nil && head.Sub != "" {
		if err := writeLine(w, head.Sub); err != nil {
			return err
		}
	}
	if len(cards) == 0 {
		return nil
	}
	rows := make([][]string, len(cards))
	for i, c := range cards {
		needs := ""
		if c.NeedsYou {
			needs = "yes"
		}
		rows[i] = []string{c.Title, c.State, needs, strings.TrimSpace(c.Note + " " + c.Sub)}
	}
	h, rows := dropEmpty(bbCardHeader, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	for _, c := range cards {
		if len(c.Steps) == 0 && c.Command == "" {
			continue
		}
		if err := writeLine(w, ""); err != nil {
			return err
		}
		if err := writeLine(w, "To fix "+c.Title+":"); err != nil {
			return err
		}
		for i, step := range c.Steps {
			if err := writeLine(w, "  "+itoa(i+1)+". "+step); err != nil {
				return err
			}
		}
		if c.Command != "" {
			if err := writeLine(w, "  Run: "+c.Command); err != nil {
				return err
			}
		}
	}
	return nil
}

// pointStats reads the points of a line: each is [time in ms, average, lowest, highest]. A point with fewer numbers still counts for what it has.
func pointStats(points [][]float64) (n int, lo, hi, avg, last float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	var sum float64
	for _, p := range points {
		if len(p) < 2 {
			continue
		}
		n++
		sum += p[1]
		last = p[1]
		l, h := p[1], p[1]
		if len(p) >= 4 {
			l, h = p[2], p[3]
		}
		lo, hi = math.Min(lo, l), math.Max(hi, h)
	}
	if n == 0 {
		return 0, 0, 0, 0, 0
	}
	return n, lo, hi, sum / float64(n), last
}

func blackboxSeriesTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Start         bbStamp `json:"start"`
		End           bbStamp `json:"end"`
		BucketSeconds int     `json:"bucketSeconds"`
		Samples       int     `json:"samples"`
		Lines         []struct {
			Key    string      `json:"key"`
			Group  string      `json:"group"`
			Label  string      `json:"label"`
			Unit   string      `json:"unit"`
			Points [][]float64 `json:"points"`
		} `json:"lines"`
		Groups []struct {
			Group   string `json:"group"`
			Read    int    `json:"read"`
			Missing int    `json:"missing"`
			Slow    int    `json:"slow"`
			Busy    int    `json:"busy"`
			Partial int    `json:"partial"`
		} `json:"groups"`
		Processes []struct {
			Name       string  `json:"name"`
			PeakCPUPct float64 `json:"peakCpuPct"`
		} `json:"processes"`
		State     struct{ Label, State string } `json:"state"`
		Truncated bool                          `json:"truncated"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Lines == nil {
		return pretty(w, data)
	}
	head := "Window " + d.Start.String() + " to " + d.End.String() + ", " + itoa(d.BucketSeconds) + " s per point, " + itoa(d.Samples) + " samples read"
	if s := firstNonEmpty(d.State.Label, d.State.State); s != "" {
		head += ", Blackbox state: " + s
	}
	if err := writeLine(w, head+"."); err != nil {
		return err
	}
	if len(d.Lines) == 0 {
		if err := writeLine(w, "No line matched the groups asked for in this window. A group the Blackbox does not record has no lines."); err != nil {
			return err
		}
	} else {
		rows := make([][]string, len(d.Lines))
		for i, l := range d.Lines {
			n, lo, hi, avg, last := pointStats(l.Points)
			row := []string{l.Key, l.Group, l.Label, l.Unit, itoa(len(l.Points)), "", "", "", ""}
			if n > 0 {
				row[5], row[6], row[7], row[8] = num2(lo), num2(avg), num2(hi), num2(last)
			}
			rows[i] = row
		}
		h, rows := dropEmpty(bbLineHeader, rows)
		if err := clicore.WriteTable(w, h, rows); err != nil {
			return err
		}
	}
	if len(d.Groups) > 0 {
		if err := writeLine(w, "\nCoverage per group (samples read, missing, slow, busy, partial):"); err != nil {
			return err
		}
		rows := make([][]string, len(d.Groups))
		for i, g := range d.Groups {
			rows[i] = []string{g.Group, itoa(g.Read), itoa(g.Missing), itoa(g.Slow), itoa(g.Busy), itoa(g.Partial)}
		}
		if err := clicore.WriteTable(w, bbCoverageHeader, rows); err != nil {
			return err
		}
	}
	if len(d.Processes) > 0 {
		if err := writeLine(w, "\nProcesses (peak CPU; the full lines are in -o json):"); err != nil {
			return err
		}
		rows := make([][]string, len(d.Processes))
		for i, p := range d.Processes {
			rows[i] = []string{p.Name, num2(p.PeakCPUPct)}
		}
		if err := clicore.WriteTable(w, bbProcessHeader, rows); err != nil {
			return err
		}
	}
	if d.Truncated {
		return writeLine(w, "\nThe answer was cut at its limit (40 lines). Ask for fewer groups to see the rest.")
	}
	return nil
}

func blackboxEventsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Start    bbStamp `json:"start"`
		End      bbStamp `json:"end"`
		EventIDs []struct {
			Channel int `json:"channel"`
			EventID int `json:"eventId"`
			Level   int `json:"level"`
			Count   int `json:"count"`
		} `json:"eventIds"`
		Dumps []struct {
			Name   string  `json:"name"`
			Size   int64   `json:"size"`
			MTime  bbStamp `json:"mtime"`
			Target string  `json:"target"`
		} `json:"dumps"`
		Gaps []struct {
			From    bbStamp `json:"from"`
			To      bbStamp `json:"to"`
			Seconds int     `json:"seconds"`
			Cause   string  `json:"cause"`
		} `json:"gaps"`
		Markers []struct {
			T    bbStamp `json:"t"`
			Kind string  `json:"kind"`
		} `json:"markers"`
		HostBreaks []struct {
			From    bbStamp `json:"from"`
			To      bbStamp `json:"to"`
			Seconds int     `json:"seconds"`
		} `json:"hostBreaks"`
		State struct{ Label, State string } `json:"state"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.EventIDs == nil {
		return pretty(w, data)
	}
	head := "Window " + d.Start.String() + " to " + d.End.String()
	if s := firstNonEmpty(d.State.Label, d.State.State); s != "" {
		head += ", Blackbox state: " + s
	}
	if err := writeLine(w, head+"."); err != nil {
		return err
	}
	if len(d.EventIDs)+len(d.Dumps)+len(d.Gaps)+len(d.Markers)+len(d.HostBreaks) == 0 {
		return writeLine(w, "Nothing was recorded in this window: no event ids, dumps, gaps, markers or host breaks.")
	}
	section := func(title string, header []string, rows [][]string) error {
		if len(rows) == 0 {
			return nil
		}
		if err := writeLine(w, "\n"+title); err != nil {
			return err
		}
		return clicore.WriteTable(w, header, rows)
	}
	var ev, du, ga, ma, hb [][]string
	for _, e := range d.EventIDs {
		ev = append(ev, []string{itoa(e.Channel), itoa(e.EventID), itoa(e.Level), itoa(e.Count)})
	}
	for _, x := range d.Dumps {
		du = append(du, []string{x.Name, strconv.FormatInt(x.Size, 10), x.MTime.String(), x.Target})
	}
	for _, g := range d.Gaps {
		ga = append(ga, []string{g.From.String(), g.To.String(), itoa(g.Seconds), g.Cause})
	}
	for _, m := range d.Markers {
		ma = append(ma, []string{m.T.String(), m.Kind})
	}
	for _, b := range d.HostBreaks {
		hb = append(hb, []string{b.From.String(), b.To.String(), itoa(b.Seconds)})
	}
	for _, s := range []struct {
		title  string
		header []string
		rows   [][]string
	}{
		{"Event ids (counts only):", bbEventIDHeader, ev},
		{"Crash dumps:", bbDumpHeader, du},
		{"Gaps in the recording:", bbGapHeader, ga},
		{"Markers:", bbMarkerHeader, ma},
		{"Host breaks:", bbBreakHeader, hb},
	} {
		h, rows := dropEmpty(s.header, s.rows)
		if len(s.rows) > 0 {
			if err := section(s.title, h, rows); err != nil {
				return err
			}
		}
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func writeLine(w io.Writer, s string) error {
	_, err := io.WriteString(w, clicore.Printable(s)+"\n")
	return err
}

// addBlackboxReads adds the three verbs to the blackbox group.
func (st *state) addBlackboxReads(group *cobra.Command) {
	for _, sp := range blackboxReadSpecs() {
		group.AddCommand(sp.command(st))
	}
}
