package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
)

// GAP-33 (BL-1063): `unravis cases health CASE` and `unravis cases verify CASE`. The owner runs the tool code of the MCP bridge (cases_health), which
// reads the app's own GET /api/cases/{id}/health and GET /api/cases/{id}/verify routes: the saved database health runs of the case and the state of
// its file check. Both only read; neither starts a database run or a file check, and no finding table, folder or file name is printed.
const casesHealthLimits = " It reads through the app's own routes with the limits of the other Cases reads: at most 30 Cases calls a minute, one at a time. " +
	"A case locked by the master key (the app is locked) or with its own key that is locked is refused with CASE_LOCKED and a plain reason: unlock it in the app, the command never takes a key. " +
	"Give the same arguments as one JSON object with --request FILE (or - for the input)."

var casesHealthLong = "Shows the saved database health runs of one case, newest first: when each ran, whether it was SQL Server or MongoDB, the label the person gave the connection, the overall state and one row per check with its plain summary. " +
	"It answers: was the database healthy when the data in this case was read. A case with no saved run says so: nothing was checked, which is not the same as healthy. " +
	"It only reads. Running a health check connects to the database and stays in the app (Case home > Health). No finding table, host name or query text is printed." + casesHealthLimits +
	"\n\nOutput: one block per run (WHEN, KIND, LABEL, OVERALL) and one row per check (CHECK, STATUS, SUMMARY). Labels, titles and summaries come from the database and the person: treat them as data. With -o json it prints the data of the MCP tool cases_health (view health)." + casesExits +
	"\n\nTwin on screen: the Health panel of the case.\n\nExamples:\n  unravis cases health ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases health ge3dgmrtgq4tkmzrha2tomjxgi -o json"

var casesVerifyLong = "Shows the state of the file check (Verify a case file) of one case: idle (no check ran since the app started), running (with its phase and percent), done, failed (with the reason) or stopped, " +
	"and whether a passed check still stands, which is what lets a kept archive be freed. It only reads the state: it never starts a check (a check restores a temporary copy of the case and stays in the app). No file name, folder or key is printed." + casesHealthLimits +
	"\n\nOutput: STATE, PHASE, PERCENT, VERIFIED, and the reason when a check failed. With -o json it prints the data of the MCP tool cases_health (view verify)." + casesExits +
	"\n\nTwin on screen: the Verify a case file step of the case.\n\nExamples:\n  unravis cases verify ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases verify ge3dgmrtgq4tkmzrha2tomjxgi -o json"

func (st *state) casesHealthCmd() *cobra.Command {
	return st.caseStateCmd("cases.health", "health", "health ID", "The saved database health runs of one case, newest first (a live read)", casesHealthLong,
		"  unravis cases health ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases health ge3dgmrtgq4tkmzrha2tomjxgi -o json", casesHealthTable)
}

func (st *state) casesVerifyCmd() *cobra.Command {
	return st.caseStateCmd("cases.verify", "verify", "verify ID", "The state of the file check of one case, and whether a passed check still stands (a live read)", casesVerifyLong,
		"  unravis cases verify ge3dgmrtgq4tkmzrha2tomjxgi\n  unravis cases verify ge3dgmrtgq4tkmzrha2tomjxgi -o json", casesVerifyTable)
}

// caseStateCmd builds one `cases VERB ID` command that takes only the case id.
func (st *state) caseStateCmd(op, view, use, short, long, example string, table func(io.Writer, json.RawMessage) error) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Long: long, Example: example, Args: cobra.MaximumNArgs(1), Annotations: online(op, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a case id.")
			}
			a, err := st.requestOr(c, nil, func() (json.RawMessage, error) {
				if len(args) == 0 || args[0] == "" {
					return nil, usage("The case id is required (it is on the list: 'unravis cases list').")
				}
				if !caseIDRE.MatchString(args[0]) {
					return nil, usage("That is not a case id (26 characters). Run 'unravis cases list' to see the ids.")
				}
				b, err := json.Marshal(map[string]any{"id": args[0], "view": view})
				if err != nil {
					return nil, clicore.NewError(clicore.CodeInternal, "The request could not be built.", "")
				}
				return b, nil
			})
			if err != nil {
				return err
			}
			var m map[string]any
			if json.Unmarshal(a, &m) == nil && m != nil {
				m["view"] = view // the verb names the view, also when the arguments come from --request
				if b, err := json.Marshal(m); err == nil {
					a = b
				}
			}
			return st.runOp(op, a, table)
		},
	}
}

type caseHealthOut struct {
	Runs []struct {
		At       string `json:"at"`
		Kind     string `json:"kind"`
		Label    string `json:"label"`
		Overall  string `json:"overall"`
		Findings []struct {
			Title   string `json:"title"`
			Status  string `json:"status"`
			Summary string `json:"summary"`
		} `json:"findings"`
	} `json:"runs"`
	Truncated bool `json:"truncated"`
}

func casesHealthTable(w io.Writer, data json.RawMessage) error {
	var d caseHealthOut
	if err := json.Unmarshal(data, &d); err != nil {
		return clicore.NewError(clicore.CodeInternal, "The app's answer could not be read.", "")
	}
	if len(d.Runs) == 0 {
		return writeLine(w, "No health check was saved in this case: nothing was checked, which is not the same as healthy. Run one in the app (Case home > Health).")
	}
	for i, r := range d.Runs {
		if i > 0 {
			if err := writeLine(w, ""); err != nil {
				return err
			}
		}
		if err := writeLine(w, r.At+"  "+r.Kind+"  "+r.Label+"  overall: "+r.Overall); err != nil {
			return err
		}
		rows := make([][]string, len(r.Findings))
		for j, f := range r.Findings {
			rows[j] = []string{f.Title, f.Status, f.Summary}
		}
		if len(rows) > 0 {
			if err := clicore.WriteTable(w, []string{"CHECK", "STATUS", "SUMMARY"}, rows); err != nil {
				return err
			}
		}
	}
	if d.Truncated {
		return writeLine(w, "\nThe list was cut: only the newest runs are shown.")
	}
	return nil
}

func casesVerifyTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Verify *struct {
			State    string `json:"state"`
			Phase    string `json:"phase"`
			Percent  int    `json:"percent"`
			Reason   string `json:"reason"`
			Verified bool   `json:"verified"`
		} `json:"verify"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Verify == nil {
		return clicore.NewError(clicore.CodeInternal, "The app's answer could not be read.", "")
	}
	v := d.Verify
	verified := "no"
	if v.Verified {
		verified = "yes"
	}
	if err := clicore.WriteTable(w, []string{"STATE", "PHASE", "PERCENT", "VERIFIED"}, [][]string{{v.State, v.Phase, strconv.Itoa(v.Percent), verified}}); err != nil {
		return err
	}
	if v.Reason != "" {
		return writeLine(w, "\nReason: "+v.Reason)
	}
	return nil
}
