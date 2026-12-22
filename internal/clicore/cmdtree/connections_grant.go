package cmdtree

import (
	"encoding/json"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/dbhealth"
)

// BL-1070 (GAP-53): the audit-source side of a database's rights, the twins of the Connections drawer's grant panel and Check access.
//
//	unravis connections grant-script KIND [--sql-version 2019|2022] [--login NAME] [--database NAME]   the grant text (GET /api/grant-scripts)
//	unravis connections access-check NAME                                                         Check access of a SAVED SQL Server connection
//
// Both run the tool code of the MCP bridge (connections_grant_script, connections_check_access), which reads the dashboard's own routes, so the
// script is the window's script and the access answer the window's answer. Neither takes a password (BBRS-3): the access check names a saved
// connection and the app signs in with the login it saved; the grant script only fills a login or database NAME into a placeholder.

var grantKindsText = strings.Join(dbhealth.GrantKinds, ", ")

const grantExits = "\n\nExit codes: 0 done (an access check that finds a missing right is still a finished check: read the Verdict line, or verdict in the JSON); " +
	"2 a value is wrong (a kind that is not one of the list, an --sql-version that is not 2019 or 2022 or is given for a kind other than sql, a name that is empty or too long, an option that does not exist); " +
	"3 the Unravis app is not running or not reachable, the saved connections cannot be read, the key keeper refused this saved login (check it in the app), " +
	"the key keeper is not running, this build cannot check a login the key keeper holds, or the key keeper or the call limit is busy (OWNER_BUSY: wait, then run it again); " +
	"5 no saved SQL Server connection has that name; 1 an internal error. " +
	"With -o json a failure prints an envelope whose error.code is the name (INVALID_ARGUMENT, NOT_FOUND, OWNER_BUSY and so on), and the exit code is the number above."

var grantScriptOp = "connections.grantscript"

func (st *state) connectionsGrantScriptCmd() *cobra.Command {
	var version, login, database string
	cmd := &cobra.Command{
		Use:   "grant-script KIND [--sql-version 2019|2022] [--login NAME] [--database NAME]",
		Short: "The grant script an audit source's database owner runs, as the grant panel shows it (text only)",
		Long: "Prints the text the grant panel of the Unravis window shows for an audit source (Connections drawer, grant script). KIND is one of: " + grantKindsText + ". " +
			"sql is the SQL Server grant for the read lanes, written for --sql-version 2022 (the default, as the window; SQL Server 2022 or later) or 2019 (2019 or earlier, which name some rights differently), " +
			"with the one grant each SQL check needs; mongo is the MongoDB roles script for mongosh; mongo-profiler is the guide to switch the MongoDB profiler on and off. " +
			"--login and --database fill the names into the script; left out, or not safe as a name, they stay a visible placeholder. They are names, never a password: " +
			"the command has no password option, and no script ever holds a password. Nothing is run and no server is read: it only prints text. " +
			"To see which rights a saved SQL Server login has now, run 'unravis connections access-check NAME'. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input) instead of the kind and the options.\n\n" +
			"Output: KIND and VERSION (sql), then SCRIPT, the text to run, line by line; for sql also EACH CHECK NEEDS, a CHECK and PERMISSION row per SQL check; " +
			"for mongo-profiler the guide: its title, WHY, COST, STEPS numbered, CHECK, SWITCH ON and SWITCH OFF. " +
			"With -o json it prints the same data as the MCP tool connections_grant_script (kind, version, script, checks, guide, note), which is the answer of GET /api/grant-scripts; " +
			"the script field is the exact text to save and run." +
			grantExits + "\n\nExamples:\n  unravis connections grant-script sql\n  unravis connections grant-script sql --sql-version 2019 --login unravis_ro --database AuditDb\n" +
			"  unravis connections grant-script mongo --login reader --database audit -o json\n  unravis connections grant-script mongo-profiler --database audit",
		Args:        cobra.MaximumNArgs(1),
		Annotations: online(grantScriptOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a kind.")
			}
			a, err := st.requestOr(c, []string{"sql-version", "login", "database"}, func() (json.RawMessage, error) {
				if len(args) != 1 || !slices.Contains(dbhealth.GrantKinds, args[0]) {
					return nil, usage("connections grant-script needs the kind first; it must be one of: " + grantKindsText + ".")
				}
				body := map[string]any{"kind": args[0]}
				v, set, err := bbcFlagText(c, "sql-version", version)
				if err != nil {
					return nil, err
				}
				if set {
					if args[0] != dbhealth.GrantKindSQL {
						return nil, usage("--sql-version is for the kind sql only.")
					}
					if _, ok := dbhealth.ParseEra(v); !ok {
						return nil, usage("--sql-version must be 2019 or 2022.")
					}
					body["version"] = strings.TrimSpace(v)
				}
				for _, f := range [...]struct{ name, value string }{{"login", login}, {"database", database}} {
					text, set, err := bbcFlagText(c, f.name, f.value)
					if err != nil {
						return nil, err
					}
					if set {
						body[f.name] = text
					}
				}
				return json.Marshal(body)
			})
			if err != nil {
				return err
			}
			return st.runOp(grantScriptOp, a, grantScriptTable)
		},
	}
	cmd.Flags().StringVar(&version, "sql-version", "", "sql only: the version the grant is written for (the version field of the request and the answer): 2022 (the default; SQL Server 2022 or later) or 2019 (SQL Server 2019 or earlier)")
	cmd.Flags().StringVar(&login, "login", "", "sql and mongo: the login or user name the script grants to (a name, never a password); left out, the script shows a placeholder")
	cmd.Flags().StringVar(&database, "database", "", "the audit database the script names; left out, the script shows a placeholder")
	return cmd
}

func grantScriptTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Kind    string                       `json:"kind"`
		Version string                       `json:"version"`
		Script  string                       `json:"script"`
		Checks  map[string]dbhealth.GrantFix `json:"checks"`
		Guide   *dbhealth.ProfilerGuide      `json:"guide"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Kind == "" {
		return pretty(w, data)
	}
	lines := []string{"Kind: " + d.Kind}
	if d.Version != "" {
		lines = append(lines, "Version: "+d.Version)
	}
	if d.Script != "" {
		lines = append(lines, "", "Script:")
		lines = append(lines, textLines(d.Script)...)
	}
	if g := d.Guide; g != nil {
		lines = append(lines, "", g.Title, "Why: "+g.Why, "Cost: "+g.Cost, "Steps:")
		for i, s := range g.Steps {
			lines = append(lines, "  "+itoa(i+1)+". "+s)
		}
		for _, part := range [...]struct{ head, text string }{{"Check:", g.Check}, {"Switch on:", g.SwitchOn}, {"Switch off:", g.SwitchOff}} {
			lines = append(append(lines, part.head), textLines(part.text)...)
		}
	}
	for _, l := range lines {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	if len(d.Checks) == 0 {
		return nil
	}
	if err := writeLine(w, "\nEach check needs:"); err != nil {
		return err
	}
	ids := make([]string, 0, len(d.Checks))
	for id := range d.Checks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	rows := make([][]string, len(ids))
	for i, id := range ids {
		rows[i] = []string{id, d.Checks[id].Permission}
	}
	return clicore.WriteTable(w, []string{"CHECK", "PERMISSION"}, rows)
}

var accessCheckOp = "connections.access"

var accessHeader = []string{"CHECK", "STATE", "WHAT IT CHECKS", "DETAIL"}

func (st *state) connectionsAccessCheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "access-check NAME",
		Short: "Which rights a saved SQL Server login has and which it is missing, as Check access shows it (a live check)",
		Long: "Runs the access check of the Unravis window (Check access) on a SAVED SQL Server connection: the app signs in with the login it saved for that connection, " +
			"reads which rights the login has, tries each read the Blackbox needs once, and changes nothing. NAME is the name of a saved SQL Server connection, as 'unravis connections list --kind sql' shows it. " +
			bbcNoPassword + " Only the saved connection's name is sent; no server name, login or password. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time, and the app's own limit on connection tests applies. Give the same argument as one JSON object with --request FILE (or - for the input) instead of the name, as {\"connection\":\"NAME\"}.\n\n" +
			"Output: VERDICT is ready (every right is there), needs-grant (a right is missing: the script below grants it), too-many-rights (the login holds more than the Blackbox accepts) or unreadable; " +
			"REACHED says if the sign-in worked; VERSION is the SQL Server version it reached. Then one row per check: CHECK is its id, STATE is passed (the right is there), failed (it is missing), warning or skipped, " +
			"WHAT IT CHECKS and DETAIL say it in fixed words. WRITABLE DATABASES counts the databases the login could change data in (names are not shown). SCRIPT is the grant a SQL administrator runs, only when a right is missing; Unravis never runs it. " +
			"With -o json it prints the same data as the MCP tool connections_check_access (reached, ready, verdict, version, checks[] with id, state, label, detail, script, writableDatabases, note), which is the answer of POST /api/sql-connections/access." +
			grantExits + "\n\nExamples:\n  unravis connections access-check \"Prod SQL\"\n  unravis connections access-check \"Prod SQL\" -o json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: online(accessCheckOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a name.")
			}
			a, err := st.requestOr(c, nil, func() (json.RawMessage, error) {
				if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
					return nil, usage("connections access-check needs the name of a saved SQL Server connection ('unravis connections list --kind sql' shows them).")
				}
				return json.Marshal(map[string]any{"connection": args[0]})
			})
			if err != nil {
				return err
			}
			return st.runOp(accessCheckOp, a, accessCheckTable)
		},
	}
	return cmd
}

func accessCheckTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Reached bool   `json:"reached"`
		Verdict string `json:"verdict"`
		Version string `json:"version"`
		Checks  []struct {
			ID     string `json:"id"`
			State  string `json:"state"`
			Label  string `json:"label"`
			Detail string `json:"detail"`
		} `json:"checks"`
		Script            string `json:"script"`
		WritableDatabases int    `json:"writableDatabases"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Verdict == "" {
		return pretty(w, data)
	}
	reached := "no"
	if d.Reached {
		reached = "yes"
	}
	head := []string{"Verdict: " + d.Verdict, "Reached: " + reached}
	if d.Version != "" {
		head = append(head, "Version: "+d.Version)
	}
	if d.WritableDatabases > 0 {
		head = append(head, "Writable databases: "+itoa(d.WritableDatabases))
	}
	for _, l := range head {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	rows := make([][]string, len(d.Checks))
	for i, ch := range d.Checks {
		rows[i] = []string{ch.ID, ch.State, ch.Label, ch.Detail}
	}
	if len(rows) > 0 {
		if err := clicore.WriteTable(w, accessHeader, rows); err != nil {
			return err
		}
	}
	if d.Script == "" {
		return nil
	}
	if err := writeLine(w, "\nScript:"); err != nil {
		return err
	}
	for _, line := range textLines(d.Script) {
		if err := writeLine(w, line); err != nil {
			return err
		}
	}
	return nil
}

// textLines splits a script into the lines writeLine prints one by one (it would print a line break as a space).
func textLines(s string) []string {
	return strings.Split(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
}
