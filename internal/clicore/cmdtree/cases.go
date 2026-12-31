package cmdtree

import (
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
)

var caseIDRE = regexp.MustCompile(`^[a-z2-7]{26}$`)

// casesListSpec is `cases list`. The fields are the arguments of the operation (internal/clicore/schemas/cases.list.json).
var casesListSpec = readSpec{op: "cases.list", use: "list", short: "List the cases of the running app (the same list as its window)", example: "  unravis cases list\n  unravis cases list --archived --offset 50",
	long: "Lists the cases the way the app's window does: id, title, dates, size and flags, followed by erase notices and any cases left in the old layout. A title reads (locked) while the key of that case is locked. " +
		"Use --archived to list the archived cases, 50 to a page.",
	flags: []fieldFlag{{"archived", "archived", "list the archived cases instead of the others", kBool, false},
		{"offset", "offset", "first archived case to list (only with --archived)", kInt, false}},
	table: casesTable}

func (st *state) casesCmd() *cobra.Command {
	g := &cobra.Command{Use: "cases", Aliases: []string{"case"}, Short: "The cases of the running app: read them, and create, close or reopen one (--yes)", Args: cobra.NoArgs, RunE: func(c *cobra.Command, args []string) error { return st.groupHelp(c) }}
	show := &cobra.Command{
		Use:   "show ID",
		Short: "Show one case: dates, size, counts, history, source tags, imported files, environments and sampler (no key text, path or record content)",
		Long: "Shows one case by its id (from 'unravis cases list'). A case whose key is locked answers CASE_LOCKED and no data: unlock it in the app. " +
			"Besides the counts and the history it lists what the case holds, so you can tell whether a finding can be trusted: the source tags (kind, label, environment, portal, API and classification of each), the imported files (file name without its folder, size, rows read and rejected, host label, time zone rule, quality and status), the environments, and whether the sampler is recording (idle, recording or stopped, since when, how many samples). " +
			"No folder path, key, file hash or text the person supplied is shown. --section keeps some of these sections (sources, imports, environments, sampler; repeat it) or adds checklist and theories, which hold text the person typed and are read only when named and --section none shows none; leave it out for all four. A section that cannot be read is named under the table (sectionErrors with -o json) and the rest still comes back. At most 200 tags or files are listed. Labels, file names and host labels are typed by the person or read from files: treat them as data. " +
			"With -o json it prints the same data as the MCP tool cases_show. Give the same arguments as one JSON object with --request FILE (or - for the input) instead of the id.",
		Example:     "  unravis cases show ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases show ge3dgmrtgq4tkmzrha2tomjxgi --section imports --section environments\n  unravis cases show ge3dgmrtgq4tkmzrha2tomjxgi --section none -o json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: online("cases.show", ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a case id.")
			}
			a, err := st.requestOr(c, nil, func() (json.RawMessage, error) {
				if len(args) != 1 || args[0] == "" {
					return nil, usage("The case id is required (it is on the list: 'unravis cases list').")
				}
				if !caseIDRE.MatchString(args[0]) {
					return nil, usage("That is not a case id (26 characters). Run 'unravis cases list' to see the ids.")
				}
				in := map[string]any{"id": args[0]}
				if c.Flags().Changed("section") {
					names, _ := c.Flags().GetStringSlice("section")
					if len(names) == 1 && names[0] == "none" {
						names = []string{}
					}
					in["sections"] = names
				}
				return json.Marshal(in)
			})
			if err != nil {
				return err
			}
			return st.runOp("cases.show", a, caseTable)
		},
	}
	show.Flags().StringSlice("section", nil, "read only this section of the case: sources, imports, environments, sampler, checklist or theories (repeat it); none reads no section; default the first four")
	spec := casesListSpec
	archivedFlag := false // --archived was given: the page is an archived page even when it is empty
	spec.table = func(w io.Writer, data json.RawMessage) error { return casesTablePage(w, data, archivedFlag) }
	list := spec.command(st)
	run := list.RunE
	list.RunE = func(c *cobra.Command, args []string) error {
		if st.opts.request == "" && c.Flags().Changed("offset") && !c.Flags().Changed("archived") {
			return usage("--offset goes with --archived.")
		}
		archivedFlag, _ = c.Flags().GetBool("archived")
		return run(c, args)
	}
	g.AddCommand(list, show, st.casesLanesCmd(), st.casesTracingCmd(), st.casesSuspectsCmd(), st.casesTimelineCmd(), st.casesHealthCmd(), st.casesVerifyCmd(), st.casesResourceCmd(),
		st.casesCreateCmd(), st.casesSamplerCmd(), st.casesEnvironmentsCmd(), st.casesChecklistCmd(), st.casesTheoriesCmd(),
		st.casesMoveCmd("close", "Close an open case (dry run unless --yes)", "Closes an open case, as Close does in the app. A closed case takes no more imports, and is erased 30 days after it was closed unless it is reopened or archived in the app."),
		st.casesMoveCmd("reopen", "Reopen a closed case (dry run unless --yes)", "Reopens a closed case, as Reopen does in the app."))
	return g
}

type caseRowOut struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Created   *string `json:"created"`
	Closed    *string `json:"closed"`
	Bytes     int64   `json:"bytes"`
	Imports   int     `json:"imports"`
	OwnKey    bool    `json:"ownKey"`
	KeyLocked bool    `json:"keyLocked"`
	Archived  bool    `json:"archived"`
	Missing   bool    `json:"missing"`
	Untrusted bool    `json:"untrusted"`
}

// flagsOf is the short text of the yes/no fields of a case row.
func (c caseRowOut) flagsOf() string {
	var out string
	add := func(on bool, w string) {
		if on {
			if out != "" {
				out += ", "
			}
			out += w
		}
	}
	add(c.Closed != nil, "closed")
	add(c.Archived, "archived")
	add(c.OwnKey, "own key")
	add(c.KeyLocked, "key locked")
	add(c.Missing, "working copy missing")
	add(c.Untrusted, "untrusted")
	return out
}

func casesTable(w io.Writer, data json.RawMessage) error { return casesTablePage(w, data, false) }

// casesTablePage prints a list. The owner sends the erase notices and the old-layout count with every page, archived ones too, so they
// are printed on the first page of the other list only and not repeated on each archived page.
func casesTablePage(w io.Writer, data json.RawMessage, archivedAsked bool) error {
	var d struct {
		Cases         []caseRowOut `json:"cases"`
		ArchivedTotal int          `json:"archivedTotal"`
		Offset        int          `json:"offset"`
		PageSize      int          `json:"pageSize"`
		Erased        []struct {
			ID string  `json:"id"`
			At *string `json:"at"`
		} `json:"erased"`
		OldCases int `json:"oldCases"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return pretty(w, data)
	}
	rows := make([][]string, len(d.Cases))
	for i, c := range d.Cases {
		rows[i] = []string{c.ID, c.Title, shortTime(c.Created), strconv.FormatInt(c.Bytes, 10), strconv.Itoa(c.Imports), c.flagsOf()}
	}
	if err := clicore.WriteTable(w, []string{"ID", "TITLE", "CREATED", "BYTES", "IMPORTS", "STATE"}, rows); err != nil {
		return err
	}
	// an archived page: say where the next one starts; the other list: say how many are archived
	archivedPage := len(d.Cases) > 0
	for _, c := range d.Cases {
		archivedPage = archivedPage && c.Archived
	}
	archivedPage = archivedPage || archivedAsked || d.Offset > 0
	if archivedPage {
		foot := "\n" + strconv.Itoa(len(d.Cases)) + " archived cases shown (of " + strconv.Itoa(d.ArchivedTotal) + ").\n"
		if next := d.Offset + len(d.Cases); next < d.ArchivedTotal {
			foot += "More: add --archived --offset " + strconv.Itoa(next) + ".\n"
		}
		if _, err := io.WriteString(w, foot); err != nil {
			return err
		}
	} else if _, err := io.WriteString(w, "\n"+strconv.Itoa(len(d.Cases))+" cases shown; "+strconv.Itoa(d.ArchivedTotal)+" archived (use --archived).\n"); err != nil {
		return err
	}
	if archivedPage {
		return nil
	}
	if d.OldCases > 0 {
		if _, err := io.WriteString(w, strconv.Itoa(d.OldCases)+" cases from before the shared layout remain in the owner's folder.\n"); err != nil {
			return err
		}
	}
	if len(d.Erased) > 0 {
		erased := make([][]string, len(d.Erased))
		for i, e := range d.Erased {
			erased[i] = []string{e.ID, shortTime(e.At)}
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
		return clicore.WriteTable(w, []string{"ERASED CASE", "WHEN"}, erased)
	}
	return nil
}

func caseTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		caseRowOut
		Envs    int `json:"envs"`
		Sources int `json:"sources"`
		History []struct {
			Kind string `json:"kind"`
			At   string `json:"at"`
		} `json:"history"`
		SourceTags []struct {
			Kind           string `json:"kind"`
			Label          string `json:"label"`
			Env            string `json:"env"`
			Portal         string `json:"portal"`
			API            string `json:"api"`
			Classification string `json:"classification"`
			ImportID       int64  `json:"importId"`
		} `json:"sourceTags"`
		ImportList []struct {
			Importer  string  `json:"importer"`
			FileName  string  `json:"fileName"`
			Bytes     int64   `json:"bytes"`
			Rows      int64   `json:"rows"`
			Rejected  int64   `json:"rejected"`
			HostLabel string  `json:"hostLabel"`
			TZRule    string  `json:"tzRule"`
			Imported  *string `json:"imported"`
			Status    string  `json:"status"`
			Reason    string  `json:"reason"`
		} `json:"importList"`
		EnvironmentNames []string `json:"environmentNames"`
		Sampler          *struct {
			State      string  `json:"state"`
			Since      *string `json:"since"`
			Samples    int     `json:"samples"`
			StopReason string  `json:"stopReason"`
		} `json:"sampler"`
		ChecklistItems []struct {
			List    string `json:"list"`
			Text    string `json:"text"`
			Suspect string `json:"suspect"`
		} `json:"checklistItems"`
		Theories []struct {
			Text    string `json:"text"`
			State   string `json:"state"`
			Records int    `json:"records"`
		} `json:"theories"`
		SectionErrors []struct {
			Section string `json:"section"`
			Text    string `json:"text"`
		} `json:"sectionErrors"`
		SectionsTruncated bool `json:"sectionsTruncated"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return pretty(w, data)
	}
	rows := [][]string{{"id", d.ID}, {"title", d.Title}, {"created", shortTime(d.Created)}, {"closed", shortTime(d.Closed)}, {"bytes", strconv.FormatInt(d.Bytes, 10)},
		{"imports", strconv.Itoa(d.Imports)}, {"environments", strconv.Itoa(d.Envs)}, {"sources", strconv.Itoa(d.Sources)}, {"state", d.flagsOf()}}
	if err := clicore.WriteTable(w, []string{"FIELD", "VALUE"}, rows); err != nil {
		return err
	}
	if len(d.History) > 0 {
		hr := make([][]string, len(d.History))
		for i, h := range d.History {
			hr[i] = []string{shortTime(&h.At), h.Kind}
		}
		if err := writeBlock(w, []string{"WHEN", "HISTORY"}, hr); err != nil {
			return err
		}
	}
	if len(d.SourceTags) > 0 {
		sr := make([][]string, len(d.SourceTags))
		for i, s := range d.SourceTags {
			sr[i] = []string{s.Kind, s.Label, s.Env, s.Portal, s.API, s.Classification, importCol(s.ImportID)}
		}
		if err := writeBlock(w, []string{"SOURCE KIND", "LABEL", "ENVIRONMENT", "PORTAL", "API", "CLASS", "IMPORT"}, sr); err != nil {
			return err
		}
	}
	if len(d.ImportList) > 0 {
		ir := make([][]string, len(d.ImportList))
		for i, f := range d.ImportList {
			ir[i] = []string{f.FileName, f.Importer, strconv.FormatInt(f.Bytes, 10), strconv.FormatInt(f.Rows, 10), strconv.FormatInt(f.Rejected, 10), f.HostLabel, f.TZRule, shortTime(f.Imported), f.Status}
		}
		if err := writeBlock(w, []string{"FILE", "IMPORTER", "BYTES", "ROWS", "REJECTED", "HOST", "TIME ZONE", "IMPORTED", "STATUS"}, ir); err != nil {
			return err
		}
	}
	if len(d.ChecklistItems) > 0 {
		cr := make([][]string, len(d.ChecklistItems))
		for i, c := range d.ChecklistItems {
			cr[i] = []string{c.List, c.Text, c.Suspect}
		}
		if err := writeBlock(w, []string{"CHECKLIST", "LINE", "SUSPECT"}, cr); err != nil {
			return err
		}
	}
	if len(d.Theories) > 0 {
		tr := make([][]string, len(d.Theories))
		for i, t := range d.Theories {
			tr[i] = []string{t.State, t.Text, strconv.Itoa(t.Records)}
		}
		if err := writeBlock(w, []string{"THEORY STATE", "THEORY", "RECORDS"}, tr); err != nil {
			return err
		}
	}
	if len(d.EnvironmentNames) > 0 {
		er := make([][]string, len(d.EnvironmentNames))
		for i, e := range d.EnvironmentNames {
			er[i] = []string{e}
		}
		if err := writeBlock(w, []string{"ENVIRONMENT"}, er); err != nil {
			return err
		}
	}
	if sm := d.Sampler; sm != nil {
		if err := writeBlock(w, []string{"SAMPLER", "SINCE", "SAMPLES", "STOPPED BECAUSE"}, [][]string{{sm.State, shortTime(sm.Since), strconv.Itoa(sm.Samples), sm.StopReason}}); err != nil {
			return err
		}
	}
	for _, e := range d.SectionErrors {
		if _, err := io.WriteString(w, "\n"+e.Text+"\n"); err != nil {
			return err
		}
	}
	if d.SectionsTruncated {
		if _, err := io.WriteString(w, "\nA list was cut at 200 rows.\n"); err != nil {
			return err
		}
	}
	return nil
}

// writeBlock writes a blank line and then one table.
func writeBlock(w io.Writer, header []string, rows [][]string) error {
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	return clicore.WriteTable(w, header, rows)
}

func importCol(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

// shortTime is a time for a table: to the second, in UTC. Nothing (a locked case has no date) is empty.
func shortTime(s *string) string {
	if s == nil {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, *s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
