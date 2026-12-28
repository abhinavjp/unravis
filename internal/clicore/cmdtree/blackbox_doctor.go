package cmdtree

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
	"github.com/spf13/cobra"
)

var bbDoctorOp = "blackbox.doctor"

func parseBBDoctorOnlyFlag(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 12 {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "only accepts at most 12 doctor check ids", "")
	}
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		id := strings.TrimSpace(p)
		if !blackbox.IsValidDoctorCheckID(id) {
			return nil, clicore.NewError(clicore.CodeInvalidArgument, "invalid --only check id; expected one of: "+strings.Join(blackbox.DoctorCheckIDs(), ", "), "")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

func (st *state) blackboxDoctorCmd() *cobra.Command {
	var onlyRaw string
	cmd := &cobra.Command{
		Use:     "doctor",
		Short:   "Check every dependency of the Blackbox recorder on this PC and say what to do about each problem",
		Example: "  unravis blackbox doctor\n  unravis blackbox doctor --only sql-service,sql-port\n  unravis blackbox doctor -o json",
		Long: "Runs a read-only check of every dependency of the Blackbox recorder on this PC (elevation, host service, recording folder, settings, SQL Server, MongoDB, Redis, program folder permissions and leftovers). " +
			"Use --only a,b (up to 12 check ids, comma-separated) to re-check a subset; the output includes a Re-checked line and partial true in JSON. " +
			"When a plan item needs a SQL Server port, an uncounted read fetches sqlPort candidates (port, source, listening, dynamic; never instance names or server say text). " +
			"It never starts, stops, installs or changes anything. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time.\n\n" +
			"Output: optional Re-checked: line when --only is used, one line per check ([ok] id, or [WARN|FAIL|SKIP|?] id: reason - say followed by numbered fix steps), then when plan is non-empty a line naming the fixes the Unravis app (Check this PC) could run for you after you approve the Windows prompt (read-only here), then when sqlPort is present a SQL port candidates line, then, on a full run, one line per collection that is off or not arriving with the commands to copy that recover it (nothing is run for you), then, when an automatic snapshot trigger is on, whether the automatic snapshots work, then a final Verdict: line (healthy, degraded, failing or unknown). " +
			"When Blackbox doctor is not supported on this host, it prints the explanation line only. " +
			"With -o json it prints the same data as the MCP tool blackbox_doctor (supported, version, at, verdict, say when unsupported or partial, partial and only when re-checking a subset, checks[] with id, state, reason, say, fix and answer (the one shared internal/blackbox/state word and its evidence, when this check's state and reason map to one; left out for a healthy check), plan: the fixes the Unravis app could run for you after you approve the Windows prompt, read-only here, collections[] on a full run with class, group, state, reason, say, fix and optional action (the app's approval fix that does the same), autoSnapshots (state, reason, say, fix) when a trigger of them is on, and optional sqlPort: {found, candidates[] {port, source, listening, dynamic}}).\n\n" +
			"Exit codes: 0 when the check finishes (including for a degraded or failing verdict: read the Verdict line, or verdict in the JSON); " +
			"2 an unexpected argument or invalid request; 3 the Unravis app is not running or not reachable, or the call limit was hit (OWNER_BUSY: wait a minute and run it again); " +
			"4 not allowed; 6 stopped or timed out; 1 an internal error. With -o json a failure prints an envelope whose error.code is the name and the exit code is the number above.\n\n" +
			"Examples:\n  unravis blackbox doctor\n  unravis blackbox doctor --only sql-service,sql-port\n  unravis blackbox doctor -o json",
		Args:        cobra.NoArgs,
		Annotations: online(bbDoctorOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			a, err := st.requestOr(c, nil, func() (json.RawMessage, error) {
				only, err := parseBBDoctorOnlyFlag(onlyRaw)
				if err != nil {
					return nil, err
				}
				if len(only) == 0 {
					return json.RawMessage(`{}`), nil
				}
				return json.Marshal(struct {
					Only []string `json:"only"`
				}{Only: only})
			})
			if err != nil {
				return err
			}
			return st.runOp(bbDoctorOp, a, blackboxDoctorTable)
		},
	}
	cmd.Flags().StringVar(&onlyRaw, "only", "", "Comma-separated list of up to 12 doctor check ids to re-check")
	return cmd
}

type bbDoctorCheck struct {
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Reason string   `json:"reason,omitempty"`
	Say    string   `json:"say"`
	Fix    []string `json:"fix,omitempty"`
}

type bbDoctorPlanItem struct {
	Title string `json:"title"`
}

type bbDoctorSQLPortCandidate struct {
	Port      int    `json:"port"`
	Source    string `json:"source"`
	Listening bool   `json:"listening"`
	Dynamic   bool   `json:"dynamic"`
}

type bbDoctorSQLPort struct {
	Found      bool                       `json:"found"`
	Candidates []bbDoctorSQLPortCandidate `json:"candidates"`
}

func formatBBDoctorSQLPortLine(p *bbDoctorSQLPort) string {
	if !p.Found || len(p.Candidates) == 0 {
		return "SQL port candidates: none found on this PC."
	}
	parts := make([]string, len(p.Candidates))
	for i, c := range p.Candidates {
		status := "not listening"
		if c.Listening {
			status = "listening"
		}
		kind := c.Source
		if c.Dynamic {
			kind += ", dynamic"
		}
		parts[i] = fmt.Sprintf("port %d (%s, %s)", c.Port, kind, status)
	}
	return "SQL port candidates: " + strings.Join(parts, "; ") + "."
}

func blackboxDoctorTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Supported bool               `json:"supported"`
		Verdict   string             `json:"verdict"`
		Say       string             `json:"say"`
		Partial   bool               `json:"partial"`
		Only      []string           `json:"only"`
		Checks    []bbDoctorCheck    `json:"checks"`
		Plan      []bbDoctorPlanItem `json:"plan"`
		SQLPort   *bbDoctorSQLPort   `json:"sqlPort"`
		// Collections is the per-collection recovery list of a full run.
		Collections []blackbox.DoctorCollection `json:"collections"`
		// AutoSnapshots says whether the automatic snapshots that are switched on can and do work (BL-697); believed for its reason only.
		AutoSnapshots *blackbox.DoctorAutoSnapshots `json:"autoSnapshots"`
	}
	if err := json.Unmarshal(data, &d); err != nil || (!d.Supported && d.Say == "") || (d.Supported && d.Verdict == "") {
		return pretty(w, data)
	}
	if !d.Supported {
		return writeLine(w, d.Say)
	}
	if len(d.Only) > 0 {
		if err := writeLine(w, "Re-checked: "+strings.Join(d.Only, ", ")); err != nil {
			return err
		}
	}
	lines := strings.Split(formatBlackboxDoctorText(d.Checks, d.Collections, d.Plan, d.Verdict), "\n")
	if auto := blackbox.AutoDoctorLines(d.AutoSnapshots); len(auto) > 0 && len(lines) > 0 {
		lines = slices.Insert(lines, len(lines)-1, auto...) // before the verdict
	}
	if d.SQLPort != nil && len(lines) > 0 {
		portLine := formatBBDoctorSQLPortLine(d.SQLPort)
		lines = append(lines[:len(lines)-1], portLine, lines[len(lines)-1])
	}
	for _, line := range lines {
		if err := writeLine(w, line); err != nil {
			return err
		}
	}
	return nil
}

// formatBlackboxDoctorText formats checks and verdict identically to formatDoctorText in cmd/unravis-blackbox/doctorcmd.go when plan is empty;
// when plan is non-empty, it differs by inserting the Unravis app plan sentence before the Verdict line.
func formatBlackboxDoctorText(checks []bbDoctorCheck, collections []blackbox.DoctorCollection, plan []bbDoctorPlanItem, verdict string) string {
	var b strings.Builder
	for _, c := range checks {
		if c.State == "ok" {
			fmt.Fprintf(&b, "[ok] %s\n", c.ID)
			continue
		}
		tag := "[?]"
		switch c.State {
		case "warn":
			tag = "[WARN]"
		case "fail":
			tag = "[FAIL]"
		case "skipped":
			tag = "[SKIP]"
		}
		fmt.Fprintf(&b, "%s %s: %s - %s\n", tag, c.ID, c.Reason, c.Say)
		for i, step := range c.Fix {
			fmt.Fprintf(&b, "  %d. %s\n", i+1, step)
		}
	}
	for _, line := range blackbox.CollectionLines(collections) {
		b.WriteString(line + "\n")
	}
	if len(plan) > 0 {
		titles := make([]string, len(plan))
		for i, p := range plan {
			titles[i] = p.Title
		}
		fmt.Fprintf(&b, "In the Unravis app (Check this PC), after you approve the Windows prompt, these can be run for you: %s.\n", strings.Join(titles, "; "))
	}
	fmt.Fprintf(&b, "Verdict: %s", verdict)
	return b.String()
}

// addBlackboxDoctor adds 'blackbox doctor' to the blackbox group.
func (st *state) addBlackboxDoctor(group *cobra.Command) {
	group.AddCommand(st.blackboxDoctorCmd())
}
