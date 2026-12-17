package cmdtree

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// BBCK-7: what the Blackbox recorder can record and what it records. 'blackbox items' lists the catalog, 'blackbox record get' reads what
// the Blackbox on this PC records for one area, and 'blackbox record set' says what a change would do. They run the tool code of the MCP
// bridge (blackbox_list_items, blackbox_get_record, blackbox_set_record), so the call limit (6 a minute, one at a time, shared with the
// other Blackbox verbs), the check of ids and the allow-list of fields are the ones of that code and are checked there, not here.
//
// 'record set' WRITES NOTHING. BBM-1 keeps every change to the recorder's settings in the app window, so the verb runs the plan operation
// (blackbox.record.plan) and prints what would change. It still asks for --yes: without it the plan is printed and the exit code is 6, so
// a script cannot take a plan for a confirmed change. The change itself is made in the Blackbox page of the app.
// bbrScopeWords is the plain cost of the "all" process scope, the same words every door shows.
var bbrScopeWords = blackbox.ProcessScopeCostWords("all")

const bbrAreaUsage = "the area: sql (SQL Server), redis, mongo (MongoDB) or recorder (the recorder's own switches)"

const bbrExits = "\n\nExit codes: 0 done; 2 a flag or value is wrong (a missing flag, an area that does not exist, an id the catalog does not list for that area, an item ticked without the item it needs, nothing named to change); " +
	"3 the Unravis app is not running or not reachable, no Blackbox is installed on this PC, its settings cannot be read, the recorder is too old for custom ticks (a recorder that is stopped or reads a folder cannot take them either: use a starting point), " +
	"or the call limit was hit (OWNER_BUSY: wait a minute and run it again); 4 not allowed (for example the case is locked); 5 the thing asked for is gone or not found; " +
	"6 stopped or timed out (for 'record set': --yes was not given, so the plan was printed and nothing else happened); 1 an internal error. " +
	"With -o json a failure prints an envelope whose error.code is the name (INVALID_ARGUMENT, UPSTREAM_UNAVAILABLE, OWNER_BUSY, CANCELED and so on), and the exit code is the number above."

var blackboxItemsSpec = readSpec{op: "blackbox.items", use: "items [--area AREA]", short: "Everything the Blackbox recorder can record, with what each costs and needs (a live read)",
	long: "Lists what the recorder can record, area by area, in plain words: the starting points (Standard, Everything, Deep and so on) and every item with what it costs the monitored server, how often it runs and what it needs. " +
		"It is the one list the Unravis app, the command line, the AI tools and Code Mode read. Read only. At most 6 Blackbox calls a minute are allowed, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: for each area its name, then its starting points (STARTING POINT is the id 'record set --starting-point' takes, MEANING says what it is for and ITEMS how many items it turns on), then its items: " +
		"ID is what --tick and --untick take; WHAT is the name in plain words; KIND is always on (recorded on its own, not a choice), counter (one Windows counter), check (one query or read) or switch; " +
		"COST is how much it asks of the server (Light, Medium or Heavier); EVERY is how often it runs; NEEDS are the items that must be ticked too; RIGHT is the right the sign-in must have. " +
		"A column with nothing to show is left out. With -o json it prints the same data as the MCP tool blackbox_list_items (areas[] with startingPoints, groups and items)." +
		bbrExits + "\n\nExamples:\n  unravis blackbox items\n  unravis blackbox items --area sql\n  unravis blackbox items --area redis -o json",
	flags: []fieldFlag{{"area", "area", bbrAreaUsage + "; leave it out for all four", kString, false}},
	table: blackboxItemsTable}

var blackboxRecordGetSpec = readSpec{op: "blackbox.record.get", use: "get --area AREA", short: "What the Blackbox on this PC records now for one area (a live read)",
	long: "Reads what the Blackbox on this PC records for one area, from its saved settings: the starting point the ticks add up to (or custom), how many ticks differ from it and the ticked items. " +
		"Read only. It reads the Blackbox installed on this PC only. At most 6 Blackbox calls a minute are allowed, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: AREA is the area read; RECORDS is the starting point the ticks match, or custom when they match none, with how many ticks differ from the starting point they are measured against; " +
		"TICKED lists the ids that are on (always-on items are not listed: they are not a choice); COUNTERS is the parent tick of the Windows counters, like 3 of 13 (SQL Server only); " +
		"QUERY TEXT is how many characters of a heavy query's text are kept (SQL Server only). " +
		"PROCESS SCOPE is how much of the process list the Recorder area records: top (the default) or all (Recorder only). " + bbrScopeWords + " " +
		"Look the ids up with 'unravis blackbox items'. With -o json it prints the same data as the MCP tool blackbox_get_record." +
		bbrExits + "\n\nExamples:\n  unravis blackbox record get --area sql\n  unravis blackbox record get --area recorder -o json",
	flags: []fieldFlag{{"area", "area", bbrAreaUsage, kString, true}},
	table: blackboxRecordGetTable}

// blackboxRecordSetSpec is the plan: the operation is blackbox.record.plan, the command is 'record set'.
// completeness: api-only the command is "blackbox record set" (docs/ui/entrypoints.json names it); blackbox.record.plan is the read-only operation it runs
var blackboxRecordSetSpec = readSpec{op: "blackbox.record.plan", use: "set --area AREA [--starting-point P] [--tick ID] [--untick ID] [--query-text-size N] [--confirm-query-text] [--process-scope top|all] [--yes]", short: "Say what a change to what the Blackbox records would do (a plan: nothing is written)",
	long: "Works out what a change to what the Blackbox on this PC records would do, against the settings saved now: give a starting point (a name 'unravis blackbox items' lists, for example standard, everything or deep), " +
		"and/or items to tick or untick (repeat --tick and --untick), on top of that starting point or on top of what is saved. " +
		"NOTHING IS WRITTEN, with or without --yes: changes to what the recorder records are made in the Blackbox page of the Unravis app, never by the command line (the owner's rule BBM-1). " +
		"The command is gated like a write, so a plan cannot be taken for a done change: without --yes it prints the plan and exits 6; with --yes it prints the plan and exits 0. " +
		"Ticking qtext (keep the text of the heaviest queries) also needs --confirm-query-text, and --query-text-size N picks how long the kept text may be (500, 1000, 2000 or 4000). Query text can show what people searched for or typed; Unravis removes values, comments and anything that looks like a password, but table and column names still show. It needs the Heaviest queries check (qhash). An AI tool or Code Mode cannot switch it on. Unticking it is always allowed. An item that needs another (see NEEDS in 'blackbox items') must have that one ticked too, or the plan is refused with exit 2. A custom set of SQL checks needs a recorder that can read it; a recorder that is too old, stopped or reading a folder is refused with exit 3 and a plain message: pick a starting point instead. " +
		"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input); --yes is not part of the request. A recorder that is too old to keep query text on this base is refused with exit 3: pick the Deep base or update the Blackbox. " +
		"For the Recorder area, --process-scope top5, top10, top20, top50, top100 or all records every program instead of the busiest ones, and --process-scope top10 goes back to the default. " + bbrScopeWords + " A recorder that is too old to read it is refused with exit 3: update the Blackbox. " +
		"\n\n" +
		"Output: AREA, then CHANGES (what would turn on and what would turn off, as ids, or that nothing would change), BEFORE (what the area records now) and AFTER (what it would record), and a line that nothing was written. " +
		"With -o json it prints the same data as the MCP tool blackbox_set_record (applied is always false; added, removed, before, after and settings). Without --yes and with -o json the answer is the error CANCELED, whose message holds what would change." +
		bbrExits + "\n\nExamples:\n  unravis blackbox record set --area sql --starting-point standard\n  unravis blackbox record set --area sql --starting-point standard --tick tempdb --untick locks --yes\n  unravis blackbox record set --area redis --starting-point everything --yes -o json",
	flags: []fieldFlag{{"area", "area", bbrAreaUsage, kString, true},
		{"starting-point", "startingPoint", "a starting point id from 'unravis blackbox items' for the same area, for example standard, everything or deep; --tick and --untick apply on top of it", kString, false},
		{"tick", "tick", "an item id to turn on (repeat for more, at most 60)", kStrings, false},
		{"untick", "untick", "an item id to turn off (repeat for more, at most 60)", kStrings, false},
		{"query-text-size", "queryTextSize", "the longest query text kept for one statement: 500, 1000, 2000 or 4000 (needs --tick qtext, or query text already kept)", kInt, false},
		{"confirm-query-text", "confirmQueryText", "your yes to keeping query text, which can show what people searched for or typed (needed to tick qtext)", kBool, false},
		{"process-scope", "processScope", "Recorder area only: top5, top10 (default), top20, top50, top100 or all, which records every program (up to 600 a reading) and uses far more disk: about 85 KB a reading instead of 2 KB, about 4 days of history at the 2 GB limit instead of 7", kString, false}},
	table: blackboxRecordSetTable}

func blackboxRecordSpecs() []readSpec {
	return []readSpec{blackboxItemsSpec, blackboxRecordGetSpec, blackboxRecordSetSpec}
}

// The column names of the tables. The --help of each verb explains every one of them, and a test checks that it does.
var (
	bbPointHeader = []string{"STARTING POINT", "MEANING", "ITEMS"}
	bbItemHeader  = []string{"ID", "WHAT", "KIND", "COST", "EVERY", "NEEDS", "RIGHT"}
)

// bbrKindWords says a kind of the catalog in plain words.
func bbrKindWords(kind string) string {
	switch kind {
	case "always":
		return "always on"
	case "flag":
		return "switch"
	}
	return kind
}

func blackboxItemsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Areas []struct {
			Area           string `json:"area"`
			StartingPoints []struct {
				ID      string   `json:"id"`
				Plain   string   `json:"plain"`
				ItemIDs []string `json:"itemIds"`
			} `json:"startingPoints"`
			Items []struct {
				ID         string   `json:"id"`
				Kind       string   `json:"kind"`
				Label      string   `json:"label"`
				Cost       string   `json:"cost"`
				Cadence    string   `json:"cadence"`
				Needs      []string `json:"needs"`
				NeedsRight string   `json:"needsRight"`
			} `json:"items"`
		} `json:"areas"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Areas == nil {
		return pretty(w, data)
	}
	for i, a := range d.Areas {
		if i > 0 {
			if err := writeLine(w, ""); err != nil {
				return err
			}
		}
		if err := writeLine(w, "Area: "+a.Area); err != nil {
			return err
		}
		points := make([][]string, len(a.StartingPoints))
		for j, p := range a.StartingPoints {
			points[j] = []string{p.ID, p.Plain, itoa(len(p.ItemIDs))}
		}
		items := make([][]string, len(a.Items))
		for j, it := range a.Items {
			items[j] = []string{it.ID, it.Label, bbrKindWords(it.Kind), it.Cost, it.Cadence, strings.Join(it.Needs, ", "), it.NeedsRight}
		}
		for _, s := range []struct {
			header []string
			rows   [][]string
		}{{bbPointHeader, points}, {bbItemHeader, items}} {
			if len(s.rows) == 0 {
				continue
			}
			h, rows := dropEmpty(s.header, s.rows)
			if err := clicore.WriteTable(w, h, rows); err != nil {
				return err
			}
		}
	}
	return nil
}

// bbrSelection is the part of the answers that says what an area records.
type bbrSelection struct {
	StartingPoint string   `json:"startingPoint"`
	BasedOn       string   `json:"basedOn"`
	Custom        bool     `json:"custom"`
	Changes       int      `json:"changes"`
	Selected      []string `json:"selected"`
	ProcessScope  string   `json:"processScope"`
	LoadWarning   string   `json:"loadWarning"`
}

// words says a selection in one line: "standard", or "custom (3 ticks differ from standard)".
func (s bbrSelection) words() string {
	name := s.StartingPoint
	if s.Custom || name == "" {
		name = "custom"
	}
	if s.Changes > 0 || s.Custom {
		return name + " (" + itoa(s.Changes) + " ticks differ from " + s.BasedOn + ")"
	}
	return name
}

func idsOrNone(ids []string) string {
	if len(ids) == 0 {
		return "none"
	}
	return strings.Join(ids, ", ")
}

func blackboxRecordGetTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		bbrSelection
		Area     string `json:"area"`
		TextSize *int   `json:"textSize"`
		Counters *struct {
			Label string `json:"label"`
		} `json:"counters"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Area == "" {
		return pretty(w, data)
	}
	lines := []string{"Area: " + d.Area, "Records: " + d.words(), "Ticked: " + idsOrNone(d.Selected)}
	if d.Counters != nil {
		lines = append(lines, "Counters: "+d.Counters.Label)
	}
	if d.TextSize != nil {
		lines = append(lines, "Query text: "+itoa(*d.TextSize)+" characters")
	}
	if d.ProcessScope != "" {
		lines = append(lines, "Process scope: "+d.ProcessScope)
	}
	if d.LoadWarning != "" {
		lines = append(lines, d.LoadWarning)
	}
	for _, l := range lines {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	return nil
}

// bbrPlan is the part of the plan answer the table and the gate read.
type bbrPlan struct {
	Area    string       `json:"area"`
	Changed bool         `json:"changed"`
	Before  bbrSelection `json:"before"`
	After   bbrSelection `json:"after"`
	Added   []string     `json:"added"`
	Removed []string     `json:"removed"`
}

// changes says what the plan would turn on and off, in one line.
func (p bbrPlan) changes() string {
	if !p.Changed {
		return "nothing would change"
	}
	var parts []string
	if p.Before.ProcessScope != p.After.ProcessScope && p.After.ProcessScope != "" {
		parts = append(parts, "set the process scope to "+p.After.ProcessScope)
	}
	if len(p.Added) > 0 {
		parts = append(parts, "turn on "+strings.Join(p.Added, ", "))
	}
	if len(p.Removed) > 0 {
		parts = append(parts, "turn off "+strings.Join(p.Removed, ", "))
	}
	if len(parts) == 0 {
		parts = append(parts, "save the settings of this starting point")
	}
	return strings.Join(parts, "; ")
}

func blackboxRecordSetTable(w io.Writer, data json.RawMessage) error {
	var p bbrPlan
	if err := json.Unmarshal(data, &p); err != nil || p.Area == "" {
		return pretty(w, data)
	}
	lines := []string{"Area: " + p.Area, "Changes: " + p.changes(), "Before: " + p.Before.words(), "After: " + p.After.words()}
	if p.Before.ProcessScope != "" || p.After.ProcessScope != "" {
		lines = append(lines, "Process scope: "+p.Before.ProcessScope+" -> "+p.After.ProcessScope)
	}
	if p.After.LoadWarning != "" {
		lines = append(lines, p.After.LoadWarning)
	}
	lines = append(lines, "Nothing was written. Make the change in the Blackbox page of the Unravis app.")
	for _, l := range lines {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	return nil
}

// recordSetCmd is 'blackbox record set': the plan, gated by --yes.
func (st *state) recordSetCmd() *cobra.Command {
	sp := blackboxRecordSetSpec
	var v values
	var yes bool
	ann := online(sp.op, "")
	withRequired(ann, "area")
	cmd := &cobra.Command{
		Use: sp.use, Short: sp.short, Long: sp.long, Args: cobra.NoArgs, Annotations: ann,
		RunE: func(c *cobra.Command, _ []string) error {
			fields := make([]string, len(sp.flags))
			for i, fl := range sp.flags {
				fields[i] = fl.name
			}
			a, err := st.requestOr(c, fields, func() (json.RawMessage, error) { return sp.build(c, v) })
			if err != nil {
				return err
			}
			sess, e := st.attach(st.ctx)
			if e != nil {
				return e
			}
			res, err := st.callOp(sess, sp.op, a)
			if err != nil {
				return err
			}
			if yes {
				return st.emit(sp.op, res.Data, res.Meta, func(w io.Writer) error { return sp.table(w, res.Data) })
			}
			// Not confirmed: say what the plan is, then stop with exit 6. A table is printed first; a JSON answer is the error alone, so a
			// reader of the envelope never takes a plan for a result.
			var p bbrPlan
			summary := "Not confirmed: the plan could not be read."
			if json.Unmarshal(res.Data, &p) == nil && p.Area != "" {
				summary = "Not confirmed: this would " + p.changes() + " in the " + p.Area + " area."
				if st.mode == clicore.ModeTable {
					if err := sp.table(st.io.Out, res.Data); err != nil {
						return err
					}
				}
			}
			if p.After.LoadWarning != "" {
				summary += " " + p.After.LoadWarning
			}
			return clicore.NewError(clicore.CodeCanceled, clicore.Printable(summary)+" Nothing was written.", "Add --yes to confirm the plan. The change itself is made in the Blackbox page of the Unravis app.")
		},
	}
	v = sp.register(cmd.Flags())
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the plan; without it the plan is printed and the exit code is 6 (nothing is written either way)")
	return cmd
}

// addBlackboxRecord adds 'blackbox items' and the 'blackbox record' group to the blackbox group.
func (st *state) addBlackboxRecord(group *cobra.Command) {
	group.AddCommand(blackboxItemsSpec.command(st))
	record := &cobra.Command{Use: "record", Short: "What the Blackbox on this PC records", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return st.groupHelp(c) }}
	record.AddCommand(blackboxRecordGetSpec.command(st), st.recordSetCmd())
	group.AddCommand(record)
}
