package cmdtree

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
)

// The case writes (BL-954): cases create|close|reopen and import check|run. Every write is a dry run unless --yes.

const caseWriteExit = "\n\nEXIT CODES: 0 done; 6 dry run, it would change something (add --yes); 2 usage; 3 the app is not running or the write is unavailable (also when its audit log cannot be written: then nothing is changed). A refusal (wrong state, a locked case, an unknown id) says why and changes nothing."

const caseWriteAudit = " Each change writes a start and a finish line, naming the command line, to cases-audit.jsonl beside Unravis's saved lists; a line holds the case id, never a title, file name or path. " +
	"AI tools and Code Mode cannot do this: they get a plan (cases_plan)."

type caseChangeOut struct {
	Action  string `json:"action"`
	Applied bool   `json:"applied"`
	ID      string `json:"id,omitempty"`
	Title   string `json:"title"`
	State   string `json:"state,omitempty"`
}

// runCaseWrite runs one operation and prints it with table. exit decides the exit code from the answer's data.
func (st *state) runCaseWrite(op string, in map[string]any, table func(io.Writer, json.RawMessage) error, exit func(json.RawMessage) int) error {
	body, err := json.Marshal(in)
	if err != nil {
		return clicore.NewError(clicore.CodeInternal, "The request could not be built.", "")
	}
	sess, e := st.attach(st.ctx)
	if e != nil {
		return e
	}
	res, cerr := st.callOp(sess, op, body)
	if cerr != nil {
		return cerr
	}
	code := exit(res.Data)
	meta := res.Meta
	if code == clicore.ExitIncomplete {
		meta.Coverage = "partial"
		meta.Warnings = append(meta.Warnings, "Not every file was imported. See the result of each file.")
	}
	if err := st.emit(op, res.Data, meta, func(w io.Writer) error { return table(w, res.Data) }); err != nil {
		return err
	}
	if code != 0 {
		return &exitStatus{code: code}
	}
	return nil
}

func caseChangeExit(data json.RawMessage) int {
	var d caseChangeOut
	if json.Unmarshal(data, &d) == nil && !d.Applied {
		return clicore.ExitStopped
	}
	return 0
}

func caseChangeTable(w io.Writer, data json.RawMessage) error {
	var d caseChangeOut
	if json.Unmarshal(data, &d) != nil {
		return pretty(w, data)
	}
	done := map[string]string{"create": "Created", "close": "Closed", "reopen": "Reopened"}[d.Action]
	switch {
	case !d.Applied && d.Action == "create":
		_, err := fmt.Fprintf(w, "Dry run: a case named %q would be made. Nothing was changed. Add --yes to make it.\n", d.Title)
		return err
	case !d.Applied:
		_, err := fmt.Fprintf(w, "Dry run: the case %s (%q, %s) would be %s. Nothing was changed. Add --yes to do it.\n", d.ID, d.Title, d.State, map[string]string{"close": "closed", "reopen": "reopened"}[d.Action])
		return err
	}
	_, err := fmt.Fprintf(w, "%s the case %s (%q). It is %s.\n", done, d.ID, d.Title, d.State)
	return err
}

func (st *state) casesCreateCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "create TITLE [--yes]",
		Short: "Make a new case (dry run unless --yes)",
		Long: "Makes a new case with the title given (2 to 80 characters; quote a title with spaces), as New case does in the app, without a key of its own: a case with its own key is made in the app, because the command line never takes a key." +
			caseWriteAudit + caseWriteExit,
		Example:     "  unravis cases create \"Slow payroll run\"          # dry run\n  unravis cases create \"Slow payroll run\" --yes",
		Args:        cobra.ExactArgs(1),
		Annotations: online("cases.create", ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" {
				return usage("--request is not used here.")
			}
			if strings.TrimSpace(args[0]) == "" {
				return usage("The title is required.")
			}
			return st.runCaseWrite("cases.create", map[string]any{"title": args[0], "apply": yes}, caseChangeTable, caseChangeExit)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "make the case (without it this is a dry run)")
	return cmd
}

func (st *state) casesMoveCmd(move, short, long string) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:         move + " ID [--yes]",
		Short:       short,
		Long:        long + " A case locked with its own key is refused: unlock it in the app." + caseWriteAudit + caseWriteExit,
		Example:     "  unravis cases " + move + " ge3dgmrtgq4tkmzrha2tomjxgi          # dry run\n  unravis cases " + move + " ge3dgmrtgq4tkmzrha2tomjxgi --yes",
		Args:        cobra.ExactArgs(1),
		Annotations: online("cases."+move, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" {
				return usage("--request is not used here.")
			}
			if !caseIDRE.MatchString(args[0]) {
				return usage("That is not a case id (26 characters). Run 'unravis cases list' to see the ids.")
			}
			return st.runCaseWrite("cases."+move, map[string]any{"id": args[0], "apply": yes}, caseChangeTable, caseChangeExit)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, move+" the case (without it this is a dry run)")
	return cmd
}

// ---- import ----

type importFileOut struct {
	Name       string   `json:"name"`
	Bytes      int64    `json:"bytes"`
	Result     string   `json:"result"`
	Verdict    string   `json:"verdict"`
	Importer   string   `json:"importer,omitempty"`
	Tied       []string `json:"tied,omitempty"`
	ServerName string   `json:"serverName,omitempty"`
	Why        string   `json:"why,omitempty"`
	Rows       int64    `json:"rows"`
	Rejected   int64    `json:"rejected"`
}

type importRunOut struct {
	Case     string          `json:"case"`
	Title    string          `json:"title"`
	Applied  bool            `json:"applied"`
	Files    []importFileOut `json:"files"`
	NotFiles int             `json:"notFiles"`
	Notice   string          `json:"notice"`
}

func importTable(w io.Writer, data json.RawMessage) error {
	var d importRunOut
	if json.Unmarshal(data, &d) != nil {
		return pretty(w, data)
	}
	rows := make([][]string, len(d.Files))
	n := map[string]int{}
	for i, f := range d.Files {
		n[f.Result]++
		detail := f.Why
		if f.ServerName != "" && f.Result == "skipped" {
			detail += " (the file names " + f.ServerName + ")"
		}
		if len(f.Tied) > 0 && f.Result == "skipped" {
			detail += " (" + strings.Join(f.Tied, ", ") + ")"
		}
		rows[i] = []string{f.Name, strconv.FormatInt(f.Bytes, 10), f.Result, f.Importer, strconv.FormatInt(f.Rows, 10), strconv.FormatInt(f.Rejected, 10), detail}
	}
	if err := clicore.WriteTable(w, []string{"FILE", "BYTES", "RESULT", "TYPE", "ROWS", "REJECTED", "DETAIL"}, rows); err != nil {
		return err
	}
	foot := "\n"
	if d.Applied {
		foot += fmt.Sprintf("%d imported, %d already there, %d skipped, %d failed (case %s).", n["imported"], n["duplicate"], n["skipped"], n["failed"], d.Case)
	} else {
		foot += fmt.Sprintf("Checked only, nothing was imported: %d ready, %d already there, %d would be skipped (case %s).", n["ready"], n["duplicate"], n["skipped"], d.Case)
	}
	if d.NotFiles > 0 {
		foot += fmt.Sprintf(" %d folders or links inside the folder were left out.", d.NotFiles)
	}
	if !d.Applied && d.Notice != "" {
		foot += "\n\nImporting with 'unravis import run CASE PATH --yes' confirms that each file meets the conditions of this notice:\n" + d.Notice
	}
	_, err := fmt.Fprintln(w, foot)
	return err
}

// importExit: a run that left a file out is incomplete (7); a dry run that would import something is "stopped" (6).
func importExit(dryRunCode int) func(json.RawMessage) int {
	return func(data json.RawMessage) int {
		var d importRunOut
		if json.Unmarshal(data, &d) != nil {
			return 0
		}
		n := map[string]int{}
		for _, f := range d.Files {
			n[f.Result]++
		}
		switch {
		case d.Applied && n["skipped"]+n["failed"] > 0:
			return clicore.ExitIncomplete
		case d.Applied:
			return 0
		case n["ready"] > 0 && dryRunCode != 0:
			return dryRunCode
		case n["skipped"] > 0:
			return clicore.ExitIncomplete
		}
		return 0
	}
}

const importLong = "PATH is one file, or a folder whose files are taken (at most 200; folders and links inside it are left out). The app reads the files itself and runs the same check and the same import as Add files. " +
	"A file that needs something is skipped and says what: --computer names the computer a file does not name (or names one the app does not know yet; --yes then adds it to the app's computer list), --year the year of a log without one, --type the file type when several fit. A file that needs a time zone is added in the app."

func (st *state) importCmd() *cobra.Command {
	g := &cobra.Command{Use: "import", Short: "Check files and import them into a case (run is a dry run unless --yes)", Args: cobra.NoArgs, RunE: func(c *cobra.Command, args []string) error { return st.groupHelp(c) }}
	sub := func(name, use, short, long, example string, write bool) *cobra.Command {
		var yes bool
		var computer, kind string
		var year int
		op := "import." + name
		cmd := &cobra.Command{
			Use: use, Short: short, Long: long, Example: example, Args: cobra.ExactArgs(2),
			Annotations: online(op, "30m"),
			RunE: func(c *cobra.Command, args []string) error {
				if st.opts.request != "" {
					return usage("--request is not used here.")
				}
				if !caseIDRE.MatchString(args[0]) {
					return usage("That is not a case id (26 characters). Run 'unravis cases list' to see the ids.")
				}
				if args[1] == "" {
					return usage("The file or folder is required.")
				}
				path, err := filepath.Abs(args[1])
				if err != nil {
					return usage("That is not a file or folder path.")
				}
				in := map[string]any{"case": args[0], "path": path, "apply": yes}
				if computer != "" {
					in["computer"] = computer
				}
				if kind != "" {
					in["type"] = kind
				}
				if c.Flags().Changed("year") {
					in["year"] = year
				}
				dry := 0
				if write {
					dry = clicore.ExitStopped
				}
				return st.runCaseWrite(op, in, importTable, importExit(dry))
			},
		}
		f := cmd.Flags()
		f.StringVar(&computer, "computer", "", "the computer a file comes from, for files that do not say")
		f.IntVar(&year, "year", 0, "the year of a log that does not write it")
		f.StringVar(&kind, "type", "", "the file type (importer id) to use when several fit")
		if write {
			f.BoolVar(&yes, "yes", false, "import the files, confirming the notice the check prints (without it this is a dry run)")
		}
		return cmd
	}
	g.AddCommand(
		sub("check", "check CASE PATH", "Check which files can be imported into a case (imports nothing)",
			"Checks files against a case and imports nothing.\n\n"+importLong+"\n\nEXIT CODES: 0 every file is ready; 7 at least one would be skipped; 2 usage; 3 the app is not running.",
			"  unravis import check ge3dgmrtgq4tkmzrha2tomjxgi C:\\logs\\u_ex261201.log", false),
		sub("run", "run CASE PATH [--yes]", "Import files into a case (dry run unless --yes)",
			"Imports files into an open case. Without --yes it only checks. With --yes it confirms the condition the check prints (the notice of the Add files popup) and imports every ready file, one by one.\n\n"+importLong+
				" A file already in the case is reported as a duplicate. If the command is stopped, the import goes on in the app."+caseWriteAudit+
				"\n\nEXIT CODES: 0 every file is in the case; 6 dry run, files would be imported (add --yes); 7 at least one file was skipped or failed; 2 usage; 3 the app is not running or the write is unavailable.",
			"  unravis import run ge3dgmrtgq4tkmzrha2tomjxgi C:\\logs\\web01            # dry run\n  unravis import run ge3dgmrtgq4tkmzrha2tomjxgi C:\\logs\\web01 --computer web01 --yes", true),
	)
	return g
}
