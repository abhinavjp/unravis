package cmdtree

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

var bbDoctorOp = "blackbox.doctor"

func (st *state) blackboxDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "doctor",
		Short:   "Check every dependency of the Blackbox recorder on this PC and say what to do about each problem",
		Example: "  unravis blackbox doctor\n  unravis blackbox doctor -o json",
		Long: "Runs a read-only check of every dependency of the Blackbox recorder on this PC (elevation, host service, recording folder, settings, SQL Server, MongoDB, Redis, program folder permissions and leftovers). " +
			"It never starts, stops, installs or changes anything. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time.\n\n" +
			"Output: one line per check ([ok] id, or [WARN|FAIL|SKIP|?] id: reason - say followed by numbered fix steps), then when plan is non-empty a line naming the fixes the Unravis app (Check this PC) could run for you after you approve the Windows prompt (read-only here), then a final Verdict: line (healthy, degraded, failing or unknown). " +
			"When Blackbox doctor is not supported on this host, it prints the explanation line only. " +
			"With -o json it prints the same data as the MCP tool blackbox_doctor (supported, version, at, verdict, say when unsupported, checks[] with id, state, reason, say and fix, and plan: the fixes the Unravis app could run for you after you approve the Windows prompt, read-only here).\n\n" +
			"Exit codes: 0 when the check finishes (including for a degraded or failing verdict: read the Verdict line, or verdict in the JSON); " +
			"2 an unexpected argument or invalid request; 3 the Unravis app is not running or not reachable, or the call limit was hit (OWNER_BUSY: wait a minute and run it again); " +
			"4 not allowed; 6 stopped or timed out; 1 an internal error. With -o json a failure prints an envelope whose error.code is the name and the exit code is the number above.\n\n" +
			"Examples:\n  unravis blackbox doctor\n  unravis blackbox doctor -o json",
		Args:        cobra.NoArgs,
		Annotations: online(bbDoctorOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			a, err := st.requestOr(c, nil, func() (json.RawMessage, error) {
				return json.RawMessage(`{}`), nil
			})
			if err != nil {
				return err
			}
			return st.runOp(bbDoctorOp, a, blackboxDoctorTable)
		},
	}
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

func blackboxDoctorTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Supported bool               `json:"supported"`
		Verdict   string             `json:"verdict"`
		Say       string             `json:"say"`
		Checks    []bbDoctorCheck    `json:"checks"`
		Plan      []bbDoctorPlanItem `json:"plan"`
	}
	if err := json.Unmarshal(data, &d); err != nil || (!d.Supported && d.Say == "") || (d.Supported && d.Verdict == "") {
		return pretty(w, data)
	}
	if !d.Supported {
		return writeLine(w, d.Say)
	}
	for _, line := range strings.Split(formatBlackboxDoctorText(d.Checks, d.Plan, d.Verdict), "\n") {
		if err := writeLine(w, line); err != nil {
			return err
		}
	}
	return nil
}

// formatBlackboxDoctorText formats checks and verdict identically to formatDoctorText in cmd/unravis-blackbox/doctorcmd.go when plan is empty;
// when plan is non-empty, it differs by inserting the Unravis app plan sentence before the Verdict line.
func formatBlackboxDoctorText(checks []bbDoctorCheck, plan []bbDoctorPlanItem, verdict string) string {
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
