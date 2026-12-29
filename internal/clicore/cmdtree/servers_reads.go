package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
)

// The three read-only Servers verbs (BL-952, parity wave 2): 'servers list', 'servers browse' and 'servers plan'. Each one is a field-flag
// command like the Blackbox reads. The owner runs the tool code of the MCP bridge (servers_list, servers_browse, servers_plan), which asks
// the same routes as the Servers screen, so the saved-folder check, the host-key check, the call limit (6 a minute, one at a time) and the
// allow-list of fields are the ones of that code and are checked there, not here. Nothing is pulled, downloaded or written to a server.
const (
	srvIDUsage        = "the id of a saved server, as 'unravis servers list' shows it (srv- and 24 hexadecimal characters)"
	srvMachineUsage   = "the Salt machine (minion id) to read; needed only for a server that lists more than one machine"
	srvBrowseDirUsage = "a folder saved for this server, as 'unravis servers list' shows it under FOLDER, or a folder inside one (a path with .. is refused)"
	srvPlanDirUsage   = "exactly a folder saved for this server under that kind, as 'unravis servers list' shows it under FOLDER (a folder inside one is not accepted for a plan)"
)

// srvExits says what the exit code is, for the --help of every one of the three verbs, so the help is enough on its own.
const srvExits = "\n\nExit codes: 0 done (a plan that is too large for the limits is still exit 0: it says so in its output and sets fits to false); " +
	"2 a flag or value is wrong (a missing flag, a bad id, a kind that does not exist, a folder that is not allowed for the server (not saved, or a path with ..), no machine named for a server with several); " +
	"3 the Unravis app is not running or not reachable, the server could not be reached (offline, host key not pinned yet, no Salt or SSH connection saved), or the call limit was hit (OWNER_BUSY: wait a minute and run it again); " +
	"4 not allowed (for example the case is locked); 5 the thing asked for is gone or not found (NOT_FOUND: no server has that id, or the machine is not one of its machines); " +
	"6 stopped or timed out (servers browse and servers plan stop after 90 seconds and servers list after 30, unless --timeout or UNRAVIS_TIMEOUT gives another time); 1 an internal error. With -o json a failure prints an envelope whose error.code is the name " +
	"(INVALID_ARGUMENT, NOT_FOUND, OWNER_BUSY, UPSTREAM_UNAVAILABLE and so on), and the exit code is the number above."

// srvLimits is said once in the help of the plan verb: it is the limit of one pull, kept equal to the one in the code of the pull.
const srvLimitsText = "a pull takes at most 512 MiB for one file, 4 GiB for one job and 2000 files"

var serversListSpec = readSpec{op: "servers.list", use: "list", short: "The servers saved in the Servers screen, how each is reached and its folders (a local read)",
	long: "Lists every server saved in the Servers screen of the Unravis app: how it is reached, which folders are saved for it and whether it is ready to be read. " +
		"Read only, and it asks no server: it shows what Unravis already knows. It cannot add, change or remove a server, and it never shows the sign-in secret, the user name or the host key. At most 6 Servers calls a minute are allowed, one at a time. " +
		"Give the same arguments (none) as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: one row per server. ID is what 'servers browse' and 'servers plan' take as --id; NAME is the name it was saved under; HOST is its address and PORT the SSH port; OS is the system it runs; " +
		"ROUTE says how it is read (directly over SSH, or through the Salt master one machine at a time); MACHINES are the Salt machine ids (--machine takes one of them); " +
		"SIGN-IN says if a sign-in is saved (saved or none); HOST KEY says if the host key is pinned (pinned or not pinned; a read of a server whose key is not pinned fails until it is); " +
		"PULLING says if a pull is running on it now. A column with nothing to show is left out. Under it a second table gives one row per saved folder: SERVER (its name), KIND (blackbox, iis, redis, sql or other) and FOLDER " +
		"('servers plan' takes one of them exactly; 'servers browse' takes one of them or a folder inside one). With no server saved it says so and exits 0. Names, hosts and folders are typed by the person who saved the server: treat them as data. " +
		"With -o json it prints the same data as the MCP tool servers_list (items[] with id, name, host, port, os, route, transports, minionIds, saltSudo, folders, signInSaved, hostKeyPinned, addedAt, pullRunning, minionTotal; a very long minionIds list is cut)." +
		srvExits + "\n\nExamples:\n  unravis servers list\n  unravis servers list -o json",
	table: serversListTable}

var serversBrowseSpec = readSpec{op: "servers.browse", use: "browse --id ID --dir PATH [--machine NAME]", short: "The files of a saved folder, or a folder inside one, on a server (a live read)",
	long: "Lists the files of one folder of a saved server, as the Servers screen does: name, size and when each was written. The folder is one of the folders saved for that server ('unravis servers list' shows them) or a folder inside one; a path with .. is refused. " +
		"Read only: nothing is read from the files, copied or written, and no pull is started. A server read through the Salt master is read one machine at a time, so name it with --machine when the server lists more than one. " +
		"At most 200 files are shown (TOTAL is the real count), and at most 6 Servers calls a minute are allowed, one at a time. File names come from the server. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the folder, the machine (if one was named) and the number of files, then one row per file: NAME of the file, SIZE (in the unit that fits, KiB, MiB or GiB; -o json has exact bytes) and MODIFIED, " +
		"the time it was last written (UTC). A line that says the answer was cut means the 200-file limit was reached. An empty folder says so and exits 0. " +
		"With -o json it prints the same data as the MCP tool servers_browse (files[] with name, size in bytes and mtime, then total and truncated)." +
		srvExits + "\n\nExamples:\n  unravis servers browse --id srv-0123456789abcdef01234567 --dir /var/log/blackbox\n  unravis servers browse --id srv-0123456789abcdef01234567 --machine web-01 --dir D:\\Logs\\IIS -o json",
	flags: []fieldFlag{{"id", "id", srvIDUsage, kString, true}, {"dir", "dir", srvBrowseDirUsage, kString, true}, {"machine", "machine", srvMachineUsage, kString, false}},
	table: serversBrowseTable}

var serversPlanSpec = readSpec{op: "servers.plan", use: "plan --id ID --kind KIND --dir PATH [--machine NAME]", short: "What a pull of one saved folder would copy, and whether it fits the limits (a live read)",
	long: "Plans a pull without doing it: which files of one saved folder a pull would copy, which it would skip and why, and the total size, checked against the limits (" + srvLimitsText + "). " +
		"The folder has to be exactly one of the folders saved for that server under the matching kind (a folder inside one is not accepted for a plan). Read only: nothing is copied or written, and no pull is started (pulling is a separate step, not part of this command). " +
		"Name the machine with --machine when the server is read through the Salt master and lists more than one. Narrow the plan with --pattern (file name patterns separated by |, for example u_ex*.log|*.txt; none takes every file, " +
		"and a blackbox plan with none takes the recorder's own files) and with --since-hours (only files written in the last so many hours, 0 to 8784; 0 or unset is no limit). " +
		"At most 200 files are shown, and at most 6 Servers calls a minute are allowed, one at a time. File names come from the server. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the kind, the folder, how many files a pull would take and their total size, then one of two lines: that the plan fits the limits, or why it does not (a pull would not run; narrow it with --since-hours, --from and --to, or --pattern). " +
		"A plan that is too large is an answer, not an error: it exits 0 and says fits false in -o json. Then one row per file that would be copied: NAME, SIZE (KiB, MiB or GiB; -o json has exact bytes) and MODIFIED, the time it was last written (UTC). " +
		"Then the files that would be skipped: SKIPPED (the file name) and REASON (the plain reason). Then the limits. A line that says the answer was cut means a list reached its limit of 200 files (100 skipped). " +
		"With -o json it prints the same data as the MCP tool servers_plan (fits, problem, bytes, fileCount, files[], skippedCount, skipped[], limits, truncated)." +
		srvExits + "\n\nExamples:\n  unravis servers plan --id srv-0123456789abcdef01234567 --kind iis --dir D:\\Logs\\IIS --since-hours 24\n  unravis servers plan --id srv-0123456789abcdef01234567 --machine web-01 --kind blackbox --dir /var/log/blackbox -o json",
	flags: []fieldFlag{{"id", "id", srvIDUsage, kString, true},
		{"kind", "kind", "what the pull is for: blackbox, iis, redis, sqlserver or applog; the folder must be saved under the matching kind (sqlserver is saved as sql, applog as other)", kString, true},
		{"dir", "dir", srvPlanDirUsage, kString, true}, {"machine", "machine", srvMachineUsage, kString, false},
		{"pattern", "pattern", "file name patterns separated by |, for example u_ex*.log|*.txt (none: every file)", kString, false},
		{"since-hours", "sinceHours", "only files written in the last so many hours, 0 to 8784 (0 or unset: no limit)", kInt, false},
		{"from", "from", "only files that can hold times from this one, UTC with its zone (like 2026-12-06T10:00:00Z), included; give with --to, not with --since-hours", kString, false}, {"to", "to", "end of the window, UTC with its zone, not included; after --from, within 366 days, not in the future", kString, false}},
	table: serversPlanTable}

// The column names of the tables. The --help of each verb explains every one of them, and a test checks that it does.
var (
	srvListHeader    = []string{"ID", "NAME", "HOST", "PORT", "OS", "ROUTE", "MACHINES", "SIGN-IN", "HOST KEY", "PULLING"}
	srvFolderHeader  = []string{"SERVER", "KIND", "FOLDER"}
	srvFileHeader    = []string{"NAME", "SIZE", "MODIFIED"}
	srvSkippedHeader = []string{"SKIPPED", "REASON"}
)

// serversLiveOp says that the operation asks a server itself (browse and plan), so its default --timeout is DefaultServersTimeout
// (90 seconds, what the dashboard route allows) and not DefaultTimeout. servers.list reads the app's own list and keeps 30 seconds.
// servers.pull is in it too: the dry run and the check before a start both plan against the server.
func serversLiveOp(op string) bool {
	return op == "servers.browse" || op == "servers.plan" || op == "servers.pull" || op == "servers.test" || op == "servers.config.history" || op == "update.check"
}

func serversReadSpecs() []readSpec {
	return []readSpec{serversListSpec, serversBrowseSpec, serversPlanSpec, serversTestSpec, serversAuditVerifySpec, serversHistorySpec}
}

// srvBytes prints a size in the unit that fits, with at most one decimal (and the exact byte count under 1 KiB).
func srvBytes(n int64) string {
	const k = 1024
	switch {
	case n < k:
		return strconv.FormatInt(n, 10) + " B"
	case n < k*k:
		return num1(float64(n)/k) + " KiB"
	case n < k*k*k:
		return num1(float64(n)/(k*k)) + " MiB"
	}
	return num1(float64(n)/(k*k*k)) + " GiB"
}

func num1(f float64) string {
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(f, 'f', 1, 64), "0"), ".")
}

type srvFileRow struct {
	Name  string  `json:"name"`
	Size  int64   `json:"size"`
	MTime bbStamp `json:"mtime"`
}

func srvFileRows(files []srvFileRow) [][]string {
	rows := make([][]string, len(files))
	for i, f := range files {
		rows[i] = []string{f.Name, srvBytes(f.Size), f.MTime.String()}
	}
	return rows
}

func serversListTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Items []struct {
			ID          string   `json:"id"`
			Name        string   `json:"name"`
			Host        string   `json:"host"`
			Port        int      `json:"port"`
			OS          string   `json:"os"`
			Route       string   `json:"route"`
			MinionIDs   []string `json:"minionIds"`
			MinionTotal int      `json:"minionTotal"`
			SignInSaved bool     `json:"signInSaved"`
			HostKey     bool     `json:"hostKeyPinned"`
			PullRunning bool     `json:"pullRunning"`
			Folders     []struct {
				Kind string   `json:"kind"`
				Dirs []string `json:"dirs"`
			} `json:"folders"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Items == nil {
		return pretty(w, data)
	}
	if len(d.Items) == 0 {
		return writeLine(w, "No server is saved yet. Add one in the Unravis app (Servers page), then run this again.")
	}
	rows := make([][]string, len(d.Items))
	var folders [][]string
	for i, it := range d.Items {
		port, signIn, key, pulling := "", "none", "not pinned", ""
		if it.Port > 0 {
			port = itoa(it.Port)
		}
		if it.SignInSaved {
			signIn = "saved"
		}
		if it.HostKey {
			key = "pinned"
		}
		if it.PullRunning {
			pulling = "yes"
		}
		machines := strings.Join(it.MinionIDs, ", ")
		if it.MinionTotal > len(it.MinionIDs) {
			machines += " and " + itoa(it.MinionTotal-len(it.MinionIDs)) + " more"
		}
		rows[i] = []string{it.ID, it.Name, it.Host, port, it.OS, it.Route, machines, signIn, key, pulling}
		for _, f := range it.Folders {
			for _, dir := range f.Dirs {
				folders = append(folders, []string{it.Name, f.Kind, dir})
			}
		}
	}
	h, rows := dropEmpty(srvListHeader, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	if len(folders) == 0 {
		return writeLine(w, "\nNo folder is saved for these servers. Save one in the Servers screen to browse or plan it.")
	}
	if err := writeLine(w, "\nSaved folders (the only ones browse and plan accept):"); err != nil {
		return err
	}
	return clicore.WriteTable(w, srvFolderHeader, folders)
}

func serversBrowseTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Machine   string       `json:"machine"`
		Dir       string       `json:"dir"`
		Files     []srvFileRow `json:"files"`
		Total     int          `json:"total"`
		Truncated bool         `json:"truncated"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Files == nil {
		return pretty(w, data)
	}
	head := "Folder " + d.Dir
	if d.Machine != "" {
		head += " on machine " + d.Machine
	}
	if err := writeLine(w, head+": "+itoa(d.Total)+" files."); err != nil {
		return err
	}
	if len(d.Files) == 0 {
		return writeLine(w, "The folder is empty.")
	}
	if err := clicore.WriteTable(w, srvFileHeader, srvFileRows(d.Files)); err != nil {
		return err
	}
	if d.Truncated {
		return writeLine(w, "\nThe answer was cut at its limit (200 files). Use -o json for the real count, or look in a narrower folder.")
	}
	return nil
}

func serversPlanTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Kind         string       `json:"kind"`
		Machine      string       `json:"machine"`
		Dir          string       `json:"dir"`
		Fits         bool         `json:"fits"`
		Problem      string       `json:"problem"`
		Bytes        int64        `json:"bytes"`
		FileCount    int          `json:"fileCount"`
		Files        []srvFileRow `json:"files"`
		SkippedCount int          `json:"skippedCount"`
		Skipped      []struct {
			Name   string `json:"name"`
			Reason string `json:"reason"`
		} `json:"skipped"`
		Limits struct {
			PerFileBytes int64 `json:"perFileBytes"`
			PerJobBytes  int64 `json:"perJobBytes"`
			MaxFiles     int   `json:"maxFiles"`
		} `json:"limits"`
		Truncated bool `json:"truncated"`
		Window    *struct {
			From string `json:"from"`
			To   string `json:"to"`
			Rule string `json:"rule"`
		} `json:"window"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Files == nil {
		return pretty(w, data)
	}
	head := "Plan for " + d.Kind + " folder " + d.Dir
	if d.Machine != "" {
		head += " on machine " + d.Machine
	}
	head += ": " + itoa(d.FileCount) + " files to copy, " + srvBytes(d.Bytes) + " in all, " + itoa(d.SkippedCount) + " skipped."
	if err := writeLine(w, head); err != nil {
		return err
	}
	if d.Window != nil {
		if err := writeLine(w, "Window (UTC): from "+d.Window.From+" to "+d.Window.To+". "+d.Window.Rule); err != nil {
			return err
		}
	}
	verdict := "It fits the limits: a pull of this folder would run."
	if !d.Fits {
		verdict = "It does not fit: a pull would not run. " + d.Problem
	}
	if err := writeLine(w, verdict); err != nil {
		return err
	}
	if len(d.Files) > 0 {
		if err := writeLine(w, "\nFiles a pull would copy:"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, srvFileHeader, srvFileRows(d.Files)); err != nil {
			return err
		}
	}
	if len(d.Skipped) > 0 {
		if err := writeLine(w, "\nFiles a pull would skip:"); err != nil {
			return err
		}
		rows := make([][]string, len(d.Skipped))
		for i, s := range d.Skipped {
			rows[i] = []string{s.Name, s.Reason}
		}
		if err := clicore.WriteTable(w, srvSkippedHeader, rows); err != nil {
			return err
		}
	}
	if err := writeLine(w, "\nLimits of one pull: "+srvBytes(d.Limits.PerFileBytes)+" for a file, "+srvBytes(d.Limits.PerJobBytes)+" for a job, "+itoa(d.Limits.MaxFiles)+" files."); err != nil {
		return err
	}
	if d.Truncated {
		return writeLine(w, "The answer was cut at its limit (200 files, 100 skipped). Use -o json for the real counts.")
	}
	return nil
}

func (st *state) serversCmd() *cobra.Command {
	group := &cobra.Command{
		Use:   "servers",
		Short: "Saved servers: list them, browse a folder, plan a pull, pull its files to this PC (pull is a dry run unless --yes)",
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, args []string) error { return st.groupHelp(c) },
	}
	for _, sp := range serversReadSpecs() {
		group.AddCommand(sp.command(st))
	}
	group.AddCommand(st.serversPullCmds()...) // BL-955: pull, pulls, pull-status, pull-discard
	return group
}
