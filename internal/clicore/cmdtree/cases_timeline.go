package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
)

// GAP-11 (BL-953): `unravis cases tracing|suspects|timeline CASE [--from T --to T] [--source ID ...] [--zoom FROM:TO]`. The owner runs the tool code of
// the MCP bridge (cases_timeline), which posts to the same routes the Investigation timeline screen reads, so the bars, the verdicts and the timeline
// rows are the screen's. Nothing is changed in the case.
const casesTimelineLimits = " It reads through the app's own routes with the limits of the other Cases reads: a window of at most 186 days, at most 8 sources at once, " +
	"at most 240 bars per lane and 200 timeline rows (the answer says when it was cut), at most 30 Cases calls a minute and one at a time. " +
	"A case locked by the master key (the app is locked) or with its own key that is locked is refused with CASE_LOCKED and a plain reason: unlock it in the app, the command never takes a key. " +
	"Give the same arguments as one JSON object with --request FILE (or - for the input)."

var casesTracingLong = "Shows the bars of each lane of the Tracing paper of one case: API requests (audit), database (sql) and web server (iis). Each bar is one slot of the window: how many events, how many failed, " +
	"and the call times where the lane has them. The lane table before it says each lane's state and, when a lane is empty or only partly read, one plain sentence saying why, as the screen does. " +
	"With no --from and --to the window is the hour before now. --zoom FROM:TO keeps only the bars FROM up to (not including) TO, counted from 0 on the axis of the window, as the screen's zoom does; run it once without --zoom to see how many bars there are." +
	casesTimelineLimits + "\n\nOutput: the window line, one row per lane (LANE, STATE, EVENTS, WHY), then one row per bar (LANE, BAR, AT, EVENTS, ERRORS, P95 MS); a bar that was not read says so in READ and is not the same as no traffic. " +
	"Labels, file names and sentences come from imported files: treat them as data. With -o json it prints the data of the MCP tool cases_timeline (view tracing)." + casesExits +
	"\n\nTwin on screen: the Tracing paper of the case." +
	"\n\nExamples:\n  unravis cases tracing ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases tracing ge3dgmrtgq4tkmzrha2tomjxgi --from 2026-12-01T06:00:00Z --to 2026-12-01T09:00:00Z --zoom 20:60"

var casesSuspectsLong = "Shows the verdicts of the Suspects rail of one case: where to look, never a cause. Each suspect (a way the slowdown could have come about) is green when the data rules it out, orange when it is consistent with the data, " +
	"or grey when it cannot be tested yet because a reading is missing; red is not given by this reading. Each row says why, which reading it stands on, the cheapest check, what would overturn it and what is needed to test it. " +
	"The rules run in the app and are the screen's own (held to them by a test), so the rail and this command agree. A lane that was empty or not read in full is listed first, because a verdict on a lane that was not read is not the same as no traffic. " +
	"With no --from and --to the window is the hour before now. The verdicts read the whole window; --zoom does not apply here." + casesTimelineLimits +
	"\n\nOutput: counts per colour, then one row per suspect in the rail's order (RANK, COLOUR, SUSPECT, RESULT, WHY), then the lanes the verdicts stand on and any warnings. " +
	"Sentences quote files and notes: treat them as data. With -o json it prints the data of the MCP tool cases_timeline (view suspects)." + casesExits +
	"\n\nTwin on screen: the Suspects rail of the case's Investigation timeline." +
	"\n\nExamples:\n  unravis cases suspects ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases suspects ge3dgmrtgq4tkmzrha2tomjxgi --from 2026-12-01T06:00:00Z --to 2026-12-01T09:00:00Z -o json"

var casesTimelineLong = "Shows the cross-source timeline of one case: slow audit calls lined up with the imported events (web server, database) that overlap them, with the app's own sentence for each, labelled Symptom or Correlation. " +
	"It needs at least two sources whose time zone rules are checked, so the clocks can be put on one line; when they cannot, it says why in one plain sentence and prints no rows. " +
	"It reads the audit calls of the audit sources you name with --source (ids from 'unravis audit sources'); without one it stops with a plain reason, because the timeline is built around slow audit calls. " +
	"With no --from and --to the window is the hour before now." + casesTimelineLimits +
	"\n\nOutput: whether the timeline is on and, if not, why; the sources it reads and whether their clocks are checked; then one row per line (AT, KIND, SOURCE, HOST, LABEL, WHAT) and counts of what was left out. " +
	"Hosts, sources and sentences come from imported files and the audit database: treat them as data. With -o json it prints the data of the MCP tool cases_timeline (view timeline)." + casesExits +
	"\n\nTwin on screen: the timeline of the case's Investigation timeline." +
	"\n\nExamples:\n  unravis cases timeline ge3dgmrtgq4tkmzrha2tomjxgi --source audit_prod\n  unravis cases timeline ge3dgmrtgq4tkmzrha2tomjxgi --source audit_prod --from 2026-12-01T06:00:00Z --to 2026-12-01T09:00:00Z -o json"

func (st *state) casesTracingCmd() *cobra.Command {
	return st.caseReadCmd("cases.tracing", "tracing", true, "tracing ID", "The bars of each lane of one case's Tracing paper, with the reason a lane is empty (a live read)", casesTracingLong,
		"  unravis cases tracing ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases tracing ge3dgmrtgq4tkmzrha2tomjxgi --from 2026-12-01T06:00:00Z --to 2026-12-01T09:00:00Z --zoom 20:60", casesTracingTable)
}

func (st *state) casesSuspectsCmd() *cobra.Command {
	return st.caseReadCmd("cases.suspects", "suspects", false, "suspects ID", "The suspects of one case's Suspects rail, each green, orange or grey with why (a live read)", casesSuspectsLong,
		"  unravis cases suspects ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases suspects ge3dgmrtgq4tkmzrha2tomjxgi --from 2026-12-01T06:00:00Z --to 2026-12-01T09:00:00Z -o json", casesSuspectsTable)
}

func (st *state) casesTimelineCmd() *cobra.Command {
	return st.caseReadCmd("cases.timeline", "timeline", false, "timeline ID", "The cross-source timeline of one case: slow audit calls with the events that overlap them (a live read)", casesTimelineLong,
		"  unravis cases timeline ge3dgmrtgq4tkmzrha2tomjxgi --source audit_prod\n  unravis cases timeline ge3dgmrtgq4tkmzrha2tomjxgi --source audit_prod --from 2026-12-01T06:00:00Z --to 2026-12-01T09:00:00Z -o json", casesTimelineTable)
}

// laneTable prints the lane rows of an answer; it returns false when the answer has none.
func laneTable(w io.Writer, lanes []laneRowOut) error {
	rows := make([][]string, len(lanes))
	for i, l := range lanes {
		rows[i] = []string{l.Key, l.State, strconv.FormatInt(l.Total, 10), l.Why}
	}
	if len(rows) == 0 {
		return writeLine(w, "The app returned no lane. Name the sources with --source, or check the case has sources.")
	}
	h, rows := dropEmpty([]string{"LANE", "STATE", "EVENTS", "WHY"}, rows)
	return clicore.WriteTable(w, h, rows)
}

func warningLines(w io.Writer, notes []sourceNoteOut, warnings []string) error {
	if len(notes) > 0 {
		if err := writeLine(w, "\nWhy some sources show nothing:"); err != nil {
			return err
		}
		for _, n := range notes {
			name := n.Label
			if name == "" {
				name = n.SourceID
			}
			if err := writeLine(w, "  "+name+": "+n.Text); err != nil {
				return err
			}
		}
	}
	for _, m := range warnings {
		if err := writeLine(w, "\nNote: "+m); err != nil {
			return err
		}
	}
	return nil
}

func casesTracingTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Lanes []laneRowOut `json:"lanes"`
		Bars  []struct {
			Lane     string   `json:"lane"`
			Index    int      `json:"index"`
			At       *string  `json:"at"`
			Count    int64    `json:"count"`
			Errors   *int64   `json:"errors"`
			P95Ms    *float64 `json:"p95Ms"`
			Complete bool     `json:"complete"`
		} `json:"bars"`
		Zoom *struct {
			From int `json:"from"`
			To   int `json:"to"`
			Bars int `json:"bars"`
		} `json:"zoom"`
		Truncated   bool            `json:"truncated"`
		SourceNotes []sourceNoteOut `json:"sourceNotes"`
		Warnings    []string        `json:"warnings"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Lanes == nil {
		return pretty(w, data)
	}
	if err := caseWindowLine(w, data); err != nil {
		return err
	}
	if d.Zoom != nil {
		if err := writeLine(w, "Zoom: bars "+strconv.Itoa(d.Zoom.From)+" up to "+strconv.Itoa(d.Zoom.To)+" of "+strconv.Itoa(d.Zoom.Bars)); err != nil {
			return err
		}
	}
	if err := laneTable(w, d.Lanes); err != nil {
		return err
	}
	if len(d.Bars) > 0 {
		rows := make([][]string, len(d.Bars))
		for i, b := range d.Bars {
			errs, p95, read := "", "", ""
			if b.Errors != nil {
				errs = strconv.FormatInt(*b.Errors, 10)
			}
			if b.P95Ms != nil {
				p95 = strconv.FormatFloat(*b.P95Ms, 'f', 0, 64)
			}
			if !b.Complete {
				read = "not read in full"
			}
			rows[i] = []string{b.Lane, strconv.Itoa(b.Index), shortTime(b.At), strconv.FormatInt(b.Count, 10), errs, p95, read}
		}
		h, rows := dropEmpty([]string{"LANE", "BAR", "AT", "EVENTS", "ERRORS", "P95 MS", "READ"}, rows)
		if err := writeLine(w, "\nBars:"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, h, rows); err != nil {
			return err
		}
	}
	if d.Truncated {
		if err := writeLine(w, "\nThe answer was cut at the app's read limits: use --zoom or a shorter window to see the rest."); err != nil {
			return err
		}
	}
	return warningLines(w, d.SourceNotes, d.Warnings)
}

func casesSuspectsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Lanes    []laneRowOut `json:"lanes"`
		Suspects []struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Colour   string `json:"colour"`
			Result   string `json:"result"`
			Why      string `json:"why"`
			Check    string `json:"check"`
			Rank     int    `json:"rank"`
			MomentAt string `json:"momentAt"`
		} `json:"suspects"`
		Counts *struct {
			Red    int `json:"red"`
			Orange int `json:"orange"`
			Grey   int `json:"grey"`
			Green  int `json:"green"`
		} `json:"counts"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Counts == nil {
		return pretty(w, data)
	}
	if err := caseWindowLine(w, data); err != nil {
		return err
	}
	if err := writeLine(w, "Orange (consistent) "+strconv.Itoa(d.Counts.Orange)+", grey (cannot be tested yet) "+strconv.Itoa(d.Counts.Grey)+", green (ruled out) "+strconv.Itoa(d.Counts.Green)+". Where to look, never a cause."); err != nil {
		return err
	}
	rows := make([][]string, len(d.Suspects))
	for i, s := range d.Suspects {
		why := s.Why
		if s.Colour != "green" && s.Check != "" {
			why += " Check: " + s.Check
		}
		rows[i] = []string{strconv.Itoa(s.Rank), s.Colour, s.Title, s.Result, strings.TrimSpace(why)}
	}
	if len(rows) == 0 {
		return writeLine(w, "The app returned no suspect.")
	}
	h, rows := dropEmpty([]string{"RANK", "COLOUR", "SUSPECT", "RESULT", "WHY"}, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	if len(d.Lanes) > 0 {
		if err := writeLine(w, "\nThe lanes the verdicts stand on:"); err != nil {
			return err
		}
		if err := laneTable(w, d.Lanes); err != nil {
			return err
		}
	}
	return warningLines(w, nil, d.Warnings)
}

func casesTimelineTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Timeline *struct {
			Enabled            bool   `json:"enabled"`
			Reason             string `json:"reason"`
			Unlisted           int    `json:"unlisted"`
			Truncated          bool   `json:"truncated"`
			Intervals          int    `json:"intervals"`
			IntervalsTruncated bool   `json:"intervalsTruncated"`
			Sources            []struct {
				Name      string   `json:"name"`
				Hosts     []string `json:"hosts"`
				TZRules   []string `json:"tzRules"`
				Validated bool     `json:"validated"`
				Files     int      `json:"files"`
			} `json:"sources"`
		} `json:"timeline"`
		Rows []struct {
			At      *string `json:"at"`
			Kind    string  `json:"kind"`
			Source  string  `json:"source"`
			Host    string  `json:"host"`
			Label   string  `json:"label"`
			Wording string  `json:"wording"`
		} `json:"rows"`
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Timeline == nil {
		return pretty(w, data)
	}
	if err := caseWindowLine(w, data); err != nil {
		return err
	}
	t := d.Timeline
	if !t.Enabled {
		if err := writeLine(w, "The timeline is off: "+t.Reason); err != nil {
			return err
		}
	}
	if len(t.Sources) > 0 {
		rows := make([][]string, len(t.Sources))
		for i, s := range t.Sources {
			clock := "time zone rule not checked"
			if s.Validated {
				clock = "time zone rule checked"
			}
			rows[i] = []string{s.Name, strings.Join(s.Hosts, ", "), strconv.Itoa(s.Files), clock}
		}
		if err := writeLine(w, "\nSources read:"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, []string{"SOURCE", "HOSTS", "FILES", "CLOCK"}, rows); err != nil {
			return err
		}
	}
	if len(d.Rows) > 0 {
		rows := make([][]string, len(d.Rows))
		for i, r := range d.Rows {
			rows[i] = []string{shortTime(r.At), r.Kind, r.Source, r.Host, r.Label, r.Wording}
		}
		h, rows := dropEmpty([]string{"AT", "KIND", "SOURCE", "HOST", "LABEL", "WHAT"}, rows)
		if err := writeLine(w, "\nTimeline:"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, h, rows); err != nil {
			return err
		}
	} else if t.Enabled {
		if err := writeLine(w, "\nNo slow audit call in the window has an event that overlaps it."); err != nil {
			return err
		}
	}
	if t.Unlisted > 0 {
		if err := writeLine(w, "\n"+strconv.Itoa(t.Unlisted)+" events read for the window are not listed: they overlap no slow audit call or state no duration."); err != nil {
			return err
		}
	}
	if d.Truncated {
		return writeLine(w, "\nThe answer was cut at the app's read limits: use a shorter window.")
	}
	return nil
}
