package cmdtree

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/blackbox/statuscards"
	"api-audit-explorer/internal/clicore"
)

// BBCK-8 and BBRS-3: the saved connections of the Blackbox and what the Open status cards say to do about them.
//
//	unravis blackbox check KIND [--connection NAME]   one read-only check of a SAVED connection (or of the recorder on this PC)
//	unravis blackbox fix-script KIND [--why WHY]      the text of the fix script a card names (placeholders only)
//	unravis connections list [--kind KIND]            the saved connections by name, host, port and user
//	unravis connections save                          a documented refusal: a connection holds a password, which is typed in the window
//	unravis connections forget KIND NAME [--yes]      says if a saved connection has that name; it removes nothing
//	unravis connections grant-script KIND             the read-only grant script of the Connections drawer (BL-1070, text only)
//	unravis connections access NAME                   the drawer's access check of a saved SQL Server connection (BL-1070)
//
// BBRS-3 decision: the command line, the AI tools and Code Mode NEVER take a password, in an argument, a file, the input or a prompt. A
// saved connection is made, changed and removed in the Blackbox page of the Unravis app, where the password is typed into a field of the
// window and kept by the app's own store. The tools only name a connection that is already saved; the app signs in with the password it
// holds, and no password comes back in any answer. So 'connections save' is a refusal with a pointer to the window, and 'connections
// forget' is a plan: it says whether the name exists and asks for --yes, but the removal is the window's (the owner's rule BBM-1 keeps
// every write of the Blackbox there). They run the tool code of the MCP bridge (blackbox_check_connection, blackbox_get_fix_script,
// connections_list, connections_forget), so the call limit (6 a minute, one at a time) and the checks of kind and name are that code's.

const (
	bbcKindUsage = "the database: sql (SQL Server), redis or mongo (MongoDB)"
	bbcNameUsage = "the name of a saved connection of that kind, as 'unravis connections list' shows it"
)

const bbcExits = "\n\nExit codes: 0 done (a check that finds a problem is still a finished check: read the Result line, or ok in the JSON); " +
	"2 a value is wrong (a kind that is not sql, redis or mongo, a name that is empty or too long, a flag with no value, a Redis check with no saved connection); " +
	"3 the Unravis app is not running or not reachable, the saved connections cannot be read, or the call limit was hit (OWNER_BUSY: wait a minute and run it again); " +
	"4 not allowed (for 'connections save': a connection holds a password, so it is saved in the Unravis app); 5 no saved connection of that kind has that name; " +
	"6 stopped (for 'connections forget': --yes was not given, so nothing happened); 1 an internal error. " +
	"With -o json a failure prints an envelope whose error.code is the name (INVALID_ARGUMENT, NOT_FOUND, OWNER_BUSY, PERMISSION_DENIED, CANCELED and so on), and the exit code is the number above."

const bbcNoPassword = "It never takes, prints or logs a password: the command has no password option, and the saved sign-in stays inside the Unravis app."

// bbcKindArg reads the kind from the words after the command. A wrong value is never repeated: it could be a password typed in the wrong place.
func bbcKindArg(args []string, want int, form string) (string, error) {
	if len(args) != want {
		return "", usage(form + " is required: the kind (sql, redis or mongo) first.")
	}
	for _, k := range statuscards.Kinds {
		if args[0] == k {
			return k, nil
		}
	}
	return "", usage("The kind must be sql, redis or mongo.")
}

// bbcFlagText reads a text flag the person gave: it must not be empty.
func bbcFlagText(c *cobra.Command, name, value string) (string, bool, error) {
	if !c.Flags().Changed(name) {
		return "", false, nil
	}
	if strings.TrimSpace(value) == "" {
		return "", false, usage("--" + name + " needs a value.")
	}
	return value, true, nil
}

// ---- check ----

var bbCheckOp = "blackbox.check.saved"

func (st *state) blackboxCheckCmd() *cobra.Command {
	var connection string
	cmd := &cobra.Command{
		Use:   "check KIND [--connection NAME]",
		Short: "One read-only check of a database for the Blackbox, with a saved connection (a live check)",
		Long: "Checks that Unravis can sign in to a database and read it, and if it cannot, says why in plain words and what to do next. KIND is sql, redis or mongo. " +
			"Give --connection with the name of a SAVED connection ('unravis connections list' shows the names), and the Unravis app signs in with the password it holds for it. " +
			"Leave --connection out for sql or mongo to check the recorder on this PC with its own login. Redis has no such default: it needs a saved connection. " +
			bbcNoPassword + " It sends read commands only and writes nothing. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input) instead of the kind and --connection.\n\n" +
			"Output: KIND is the database; CHECKED says what was checked (the recorder on this PC, or a saved connection); RESULT says OK or Not OK with a short code; WHAT HAPPENED says it in plain words; " +
			"NEXT STEP says what to do when it did not work; VERSION is the version of the database the sign-in reached; TOOK is how long the check took. A line with nothing to show is left out. " +
			"With -o json it prints the same data as the MCP tool blackbox_check_connection (kind, target, ok, reasonCode, plain, nextStep, version, tookMs)." +
			bbcExits + "\n\nExamples:\n  unravis blackbox check sql\n  unravis blackbox check redis --connection \"cache one\"\n  unravis blackbox check mongo --connection \"audit mongo\" -o json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: online(bbCheckOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a kind.")
			}
			a, err := st.requestOr(c, []string{"connection"}, func() (json.RawMessage, error) {
				kind, err := bbcKindArg(args, 1, "blackbox check")
				if err != nil {
					return nil, err
				}
				body := map[string]any{"kind": kind}
				name, set, err := bbcFlagText(c, "connection", connection)
				if err != nil {
					return nil, err
				}
				if set {
					body["connection"] = name
				}
				return json.Marshal(body)
			})
			if err != nil {
				return err
			}
			return st.runOp(bbCheckOp, a, blackboxCheckTable)
		},
	}
	cmd.Flags().StringVar(&connection, "connection", "", bbcNameUsage+"; leave it out to check the recorder on this PC (sql or mongo)")
	return cmd
}

func blackboxCheckTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Kind       string `json:"kind"`
		Target     string `json:"target"`
		OK         bool   `json:"ok"`
		ReasonCode string `json:"reasonCode"`
		Plain      string `json:"plain"`
		NextStep   struct {
			Label string `json:"label"`
		} `json:"nextStep"`
		Version string `json:"version"`
		TookMs  int64  `json:"tookMs"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Kind == "" {
		return pretty(w, data)
	}
	checked := "a saved connection"
	if d.Target == "this-pc" {
		checked = "the recorder on this PC"
	}
	result := "OK"
	if !d.OK {
		result = "Not OK"
		if d.ReasonCode != "" {
			result += " (" + d.ReasonCode + ")"
		}
	}
	lines := [][2]string{{"Kind", d.Kind}, {"Checked", checked}, {"Result", result}, {"What happened", d.Plain}, {"Next step", d.NextStep.Label}, {"Version", d.Version}}
	if d.TookMs > 0 {
		lines = append(lines, [2]string{"Took", itoa(int(d.TookMs)) + " ms"})
	}
	for _, l := range lines {
		if l[1] == "" {
			continue
		}
		if err := writeLine(w, l[0]+": "+l[1]); err != nil {
			return err
		}
	}
	return nil
}

// ---- fix-script ----

var bbFixOp = "blackbox.fixscript"

func (st *state) blackboxFixScriptCmd() *cobra.Command {
	var why, login string
	cmd := &cobra.Command{
		Use:   "fix-script KIND [--why WHY] [--login NAME]",
		Short: "The steps and the script that fix a database card of the Open status (text only)",
		Long: "Prints the text the Unravis app window shows for a database card that needs a fix: the steps a person follows, and the script to run. KIND is sql, redis or mongo. " +
			"The script is safe to run twice. It holds a placeholder or a prompt where a password goes, never a password: replace the placeholder with a password of your own, or type it when the tool asks. " +
			"Nothing is run by this command and no server is read: it only prints text. The Open status ('unravis blackbox status') names the command for each card that has a fix. " +
			"For sql, --why grant (the default) lets the recorder's login read the server, and --why stopped starts the recorder's own SQL service. " +
			"When the recorder signs in with a saved SQL login (sqlSignIn sql in the this-PC block), add --login NAME with that login: the grant then names it, as a bracketed identifier, instead of the recorder's Windows login, and creates nothing. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input) instead of the kind and --why.\n\n" +
			"Output: KIND and WHY (sql only), then STEPS, numbered, then SCRIPT, the text to run, line by line. With -o json it prints the same data as the MCP tool blackbox_get_fix_script (kind, why, steps, script); " +
			"the script field is the exact text to save and run." +
			bbcExits + "\n\nExamples:\n  unravis blackbox fix-script sql\n  unravis blackbox fix-script sql --why stopped\n  unravis blackbox fix-script sql --login blackbox_reader\n  unravis blackbox fix-script redis -o json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: online(bbFixOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a kind.")
			}
			a, err := st.requestOr(c, []string{"why", "login"}, func() (json.RawMessage, error) {
				kind, err := bbcKindArg(args, 1, "blackbox fix-script")
				if err != nil {
					return nil, err
				}
				body := map[string]any{"kind": kind}
				text, set, err := bbcFlagText(c, "why", why)
				if err != nil {
					return nil, err
				}
				if set {
					body["why"] = text
				}
				text, set, err = bbcFlagText(c, "login", login)
				if err != nil {
					return nil, err
				}
				if set {
					body["login"] = text
				}
				return json.Marshal(body)
			})
			if err != nil {
				return err
			}
			return st.runOp(bbFixOp, a, blackboxFixTable)
		},
	}
	cmd.Flags().StringVar(&why, "why", "", "sql only: grant (the default) lets the recorder's login read the server; stopped starts the recorder's own SQL service")
	cmd.Flags().StringVar(&login, "login", "", "sql grant only: the SQL login the recorder signs in with; the grant names it (as [NAME], with ] doubled) instead of the recorder's Windows login. 1 to 128 printable characters, no ; and no -- /* */")
	return cmd
}

func blackboxFixTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Kind   string   `json:"kind"`
		Why    string   `json:"why"`
		Steps  []string `json:"steps"`
		Script string   `json:"script"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Kind == "" {
		return pretty(w, data)
	}
	if err := writeLine(w, "Kind: "+d.Kind); err != nil {
		return err
	}
	if d.Why != "" {
		if err := writeLine(w, "Why: "+d.Why); err != nil {
			return err
		}
	}
	if err := writeLine(w, "Steps:"); err != nil {
		return err
	}
	for i, s := range d.Steps {
		if err := writeLine(w, "  "+itoa(i+1)+". "+s); err != nil {
			return err
		}
	}
	if err := writeLine(w, ""); err != nil {
		return err
	}
	if err := writeLine(w, "Script:"); err != nil {
		return err
	}
	for _, line := range strings.Split(strings.ReplaceAll(d.Script, "\r\n", "\n"), "\n") {
		if err := writeLine(w, line); err != nil {
			return err
		}
	}
	return nil
}

// ---- connections ----

var connectionsListSpec = readSpec{op: "connections.list", use: "list [--kind KIND]", short: "The saved database connections of the Blackbox, by name, host, port and user (a live read)",
	long: "Lists the connections the Unravis app has saved for the Blackbox, by kind, name, host, port and user. A password, a connection string or an id is never shown: " + bbcNoPassword + " " +
		"Use a name with 'unravis blackbox check KIND --connection NAME'. Saving or removing a connection is done in the Unravis app. Read only. " +
		"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: one row per saved connection: KIND is sql, redis or mongo; NAME is what to give --connection; HOST and PORT are where it points; USER is the sign-in name. A column with nothing to show is left out. " +
		"A kind whose saved file cannot be read (a locked key keeper, for one) is named under the rows. With none saved it says so and exits 0. " +
		"With -o json it prints the same data as the MCP tool connections_list (connections[] with kind, name, host, port, user, and unreadable[])." +
		bbcExits + "\n\nExamples:\n  unravis connections list\n  unravis connections list --kind redis\n  unravis connections list -o json",
	flags: []fieldFlag{{"kind", "kind", bbcKindUsage + "; leave it out for all three", kString, false}},
	table: connectionsTable}

var bbConnectionHeader = []string{"KIND", "NAME", "HOST", "PORT", "USER"}

func connectionsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Connections []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
			Host string `json:"host"`
			Port int    `json:"port"`
			User string `json:"user"`
		} `json:"connections"`
		Unreadable []string `json:"unreadable"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Connections == nil {
		return pretty(w, data)
	}
	if len(d.Connections) == 0 {
		if err := writeLine(w, "No connection is saved. Save one in the Unravis app (Blackbox page), then run this again."); err != nil {
			return err
		}
	} else {
		rows := make([][]string, len(d.Connections))
		for i, c := range d.Connections {
			port := ""
			if c.Port > 0 {
				port = itoa(c.Port)
			}
			rows[i] = []string{c.Kind, c.Name, c.Host, port, c.User}
		}
		h, rows := dropEmpty(bbConnectionHeader, rows)
		if err := clicore.WriteTable(w, h, rows); err != nil {
			return err
		}
	}
	if len(d.Unreadable) > 0 {
		return writeLine(w, "Could not read the saved connections of: "+strings.Join(d.Unreadable, ", ")+". Open the Unravis app and unlock its key keeper, then run this again.")
	}
	return nil
}

// connectionsSaveCmd is the documented refusal of BBRS-3. It takes any words and any options, so a password typed after it is swallowed and
// never repeated: the answer is the same fixed text whatever came after the command.
func (st *state) connectionsSaveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "save",
		Short: "Not available here: a connection holds a password, so it is saved in the Unravis app",
		Long: "Always refuses (exit 4), and shows what it was given to nobody. A saved connection holds a password. The command line, the AI tools and Code Mode never take a password, " +
			"in an argument, a file or the input, so a connection is saved, changed and removed in the Blackbox page of the Unravis app, where the password is typed into the window and kept by the app's own store. " +
			"Once it is saved, 'unravis connections list' shows it by name and 'unravis blackbox check KIND --connection NAME' checks it without a password.\n\n" +
			"Output: nothing on success, because there is no success: the answer is the refusal, with the exit code 4 and, with -o json, the error PERMISSION_DENIED." +
			bbcExits + "\n\nExamples:\n  unravis connections save",
		Args:               cobra.ArbitraryArgs,
		FParseErrWhitelist: cobra.FParseErrWhitelist{UnknownFlags: true},
		Annotations:        map[string]string{opAnnotation: "connections.save"},
		RunE: func(*cobra.Command, []string) error {
			return clicore.NewError(clicore.CodePermissionDenied,
				"A connection is saved in the Unravis app, not here: it holds a password, and the command line never takes one.",
				"Open the Unravis app, go to the Blackbox page and add the connection there. Then 'unravis connections list' shows it by name.")
		},
	}
}

var bbForgetOp = "connections.forget.plan"

func (st *state) connectionsForgetCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "forget KIND NAME [--yes]",
		Short: "Say whether a saved connection has that name; it removes nothing (a plan, gated by --yes)",
		Long: "Looks for a saved connection of that kind with that name. NOTHING IS REMOVED, with or without --yes: forgetting a saved connection removes a stored sign-in, and that is done in the Blackbox page of the Unravis app (the owner's rule BBM-1). " +
			"The command is gated like a write, so a plan cannot be taken for a done change: with no saved connection of that name it exits 5; with one, and no --yes, it exits 6; with one and --yes, it says so and exits 0. " +
			bbcNoPassword + " At most 6 Blackbox calls a minute are allowed, one at a time. " +
			"Give the same arguments as one JSON object with --request FILE (or - for the input) instead of the kind and the name; --yes is not part of the request.\n\n" +
			"Output: a line that says if a saved connection of that kind has that name, and that nothing was removed. With -o json it prints the same data as the MCP tool connections_forget (kind, found, applied which is always false). " +
			"Without --yes and with -o json the answer is the error CANCELED." +
			bbcExits + "\n\nExamples:\n  unravis connections forget redis \"cache one\"\n  unravis connections forget redis \"cache one\" --yes\n  unravis connections forget sql old-sql --yes -o json",
		Args:        cobra.MaximumNArgs(2),
		Annotations: online(bbForgetOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a kind or a name.")
			}
			a, err := st.requestOr(c, nil, func() (json.RawMessage, error) {
				if len(args) != 2 {
					return nil, usage("connections forget needs the kind (sql, redis or mongo) and the name of a saved connection.")
				}
				kind, err := bbcKindArg(args[:1], 1, "connections forget")
				if err != nil {
					return nil, err
				}
				if strings.TrimSpace(args[1]) == "" {
					return nil, usage("The name of the saved connection is empty.")
				}
				return json.Marshal(map[string]any{"kind": kind, "connection": args[1]})
			})
			if err != nil {
				return err
			}
			sess, e := st.attach(st.ctx)
			if e != nil {
				return e
			}
			res, err := st.callOp(sess, bbForgetOp, a)
			if err != nil {
				return err
			}
			var p struct {
				Kind  string `json:"kind"`
				Found bool   `json:"found"`
			}
			if json.Unmarshal(res.Data, &p) != nil || p.Kind == "" {
				return clicore.NewError(clicore.CodeInternal, "The answer could not be read.", "")
			}
			if !p.Found {
				return clicore.NewError(clicore.CodeNotFound, "No saved "+p.Kind+" connection has that name.", "Run 'unravis connections list' to see the saved names.")
			}
			if !yes {
				return clicore.NewError(clicore.CodeCanceled, "Not confirmed: a saved "+p.Kind+" connection has that name. Nothing was removed.",
					"Add --yes to confirm. The removal itself is made in the Blackbox page of the Unravis app.")
			}
			return st.emit(bbForgetOp, res.Data, res.Meta, func(w io.Writer) error {
				return writeLine(w, "A saved "+p.Kind+" connection has that name. Nothing was removed: forget it in the Blackbox page of the Unravis app.")
			})
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm; without it the exit code is 6 (nothing is removed either way: the Unravis app removes a saved connection)")
	return cmd
}

// ---- grant-script and access (BL-1070) ----

var bbGrantOp = "connections.grantscript"

func (st *state) connectionsGrantScriptCmd() *cobra.Command {
	var login, database, sqlVersion string
	cmd := &cobra.Command{
		Use:   "grant-script KIND [--login NAME] [--database NAME] [--sql-version 2019|2022]",
		Short: "The read-only grant script for the sign-in Unravis reads with (text only)",
		Long: "Prints the grant script the Connections drawer of the Unravis app shows, for a database administrator to run. KIND is sql (SQL Server) or mongo (MongoDB). " +
			"It is for the sign-in Unravis itself reads with. 'unravis blackbox fix-script' is the different script for the login of the Blackbox recorder, and 'unravis connections access' prints only the grants one saved login is missing. " +
			"Nothing is run by this command and no server is read: it only prints text. It holds no password. A login or database name that is left out, or cannot be written safely, is a placeholder to replace before the script is run. " +
			"For sql, --sql-version is 2022 (the default, SQL Server 2022 or later) or 2019 (2019 or earlier); it is not for mongo. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input) instead of the kind and the options.\n\n" +
			"Output: the script text only, line by line, so it can be saved to a file. With -o json it prints the same data as the MCP tool connections_get_grant_script (kind, sqlVersion, script, note)." +
			bbcExits + "\n\nExamples:\n  unravis connections grant-script sql\n  unravis connections grant-script sql --sql-version 2019 --login audit_reader --database AppDb\n  unravis connections grant-script mongo --login auditReader --database Audit -o json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: online(bbGrantOp, ""),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a kind.")
			}
			a, err := st.requestOr(c, []string{"login", "database", "sql-version"}, func() (json.RawMessage, error) {
				if len(args) != 1 || (args[0] != statuscards.KindSQL && args[0] != statuscards.KindMongo) {
					return nil, usage("connections grant-script needs the kind first: sql or mongo.")
				}
				body := map[string]any{"kind": args[0]}
				for _, f := range [][3]string{{"login", "login", login}, {"database", "database", database}, {"sql-version", "sqlVersion", sqlVersion}} {
					text, set, err := bbcFlagText(c, f[0], f[2])
					if err != nil {
						return nil, err
					}
					if set {
						body[f[1]] = text
					}
				}
				return json.Marshal(body)
			})
			if err != nil {
				return err
			}
			return st.runOp(bbGrantOp, a, connectionsGrantTable)
		},
	}
	cmd.Flags().StringVar(&login, "login", "", "the login name the script grants to (never a password)")
	cmd.Flags().StringVar(&database, "database", "", "the application (sql) or audit (mongo) database")
	cmd.Flags().StringVar(&sqlVersion, "sql-version", "", "sql only: 2022 (default) or 2019")
	return cmd
}

func connectionsGrantTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Script string `json:"script"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Script == "" {
		return pretty(w, data)
	}
	return writeScript(w, d.Script)
}

// writeScript writes a script line by line, without a last empty line.
func writeScript(w io.Writer, script string) error {
	for _, line := range strings.Split(strings.TrimRight(strings.ReplaceAll(script, "\r\n", "\n"), "\n"), "\n") {
		if err := writeLine(w, line); err != nil {
			return err
		}
	}
	return nil
}

var bbAccessOp = "connections.access"

func (st *state) connectionsAccessCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "access NAME",
		Short: "Check what a saved SQL Server login may read and change (a live check)",
		Long: "Runs the access check of the Connections drawer with a saved SQL Server connection, by the name 'unravis connections list' shows. " +
			"It says if Unravis can read the server with it, if the login holds more rights than it needs, which databases it can change, and prints the grant to run when a right is missing. " +
			"The Unravis app signs in with the password it holds. " + bbcNoPassword + " It sends read statements only and changes nothing. It may take up to 90 seconds. " +
			"MongoDB and Redis have no access check: use 'unravis blackbox check KIND --connection NAME'. " +
			"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input) instead of the name.\n\n" +
			"Output: RESULT (ready, needs-grant, too-many-rights or unreadable), VERSION of the server, one line for each check (state, label, detail), the number of databases the login can change with their names, " +
			"and, when a right is missing, the script a person runs. A check that finds a problem is still a finished check (exit 0). " +
			"With -o json it prints the same data as the MCP tool connections_check_access (ready, verdict, reached, version, checks[], writableDatabases, writableNames[], script, note)." +
			bbcExits + "\n\nExamples:\n  unravis connections access \"Prod SQL\"\n  unravis connections access \"Prod SQL\" -o json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: online(bbAccessOp, DefaultServersTimeout.String()),
		RunE: func(c *cobra.Command, args []string) error {
			if st.opts.request != "" && len(args) > 0 {
				return usage("--request cannot be combined with a name.")
			}
			a, err := st.requestOr(c, nil, func() (json.RawMessage, error) {
				if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
					return nil, usage("connections access needs the name of a saved SQL Server connection.")
				}
				return json.Marshal(map[string]any{"connection": args[0]})
			})
			if err != nil {
				return err
			}
			return st.runOp(bbAccessOp, a, connectionsAccessTable)
		},
	}
}

func connectionsAccessTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Verdict string `json:"verdict"`
		Version string `json:"version"`
		Checks  []struct {
			State  string `json:"state"`
			Label  string `json:"label"`
			Detail string `json:"detail"`
		} `json:"checks"`
		WritableDatabases int      `json:"writableDatabases"`
		WritableNames     []string `json:"writableNames"`
		Script            string   `json:"script"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Verdict == "" {
		return pretty(w, data)
	}
	lines := []string{"Result: " + d.Verdict}
	if d.Version != "" {
		lines = append(lines, "Version: "+d.Version)
	}
	for _, c := range d.Checks {
		lines = append(lines, "  "+c.State+"  "+c.Label+": "+c.Detail)
	}
	if d.WritableDatabases > 0 {
		lines = append(lines, "Databases it can change: "+itoa(d.WritableDatabases)+" ("+strings.Join(d.WritableNames, ", ")+")")
	}
	if d.Script != "" {
		lines = append(lines, "", "Script:")
	}
	for _, l := range lines {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	if d.Script == "" {
		return nil
	}
	return writeScript(w, d.Script)
}

// addBlackboxConnections adds 'blackbox check' and 'blackbox fix-script' to the blackbox group.
func (st *state) addBlackboxConnections(group *cobra.Command) {
	group.AddCommand(st.blackboxCheckCmd(), st.blackboxFixScriptCmd())
}

// connectionsCmd is the 'connections' group.
func (st *state) connectionsCmd() *cobra.Command {
	g := &cobra.Command{Use: "connections", Short: "The saved database connections of the Blackbox (names only, never a password)", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return st.groupHelp(c) }}
	g.AddCommand(connectionsListSpec.command(st), st.connectionsSaveCmd(), st.connectionsForgetCmd(), st.connectionsGrantScriptCmd(), st.connectionsAccessCmd())
	return g
}
