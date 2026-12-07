package cmdtree

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"sort"
	"strconv"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/sourcelist"
)

// sources import-list (R6, bulk source onboarding). The command reads a list file of names, checks it here (the same rules the app
// applies), sends the entries that pass and prints one line for each entry of the file. The file never carries a secret: a field that
// looks like a password, a token, a key or an address refuses the whole file before anything is sent, and the value is never printed.

// exitStatus is a result that was written and still ends the command with a non-zero code: 6 for a dry run that would change something,
// 7 when at least one entry was refused. Run returns the code and writes no second message.
type exitStatus struct{ code int }

func (e *exitStatus) Error() string { return "exit status " + strconv.Itoa(e.code) }

// asExitStatus reports the code of an exitStatus error.
func asExitStatus(err error) (int, bool) {
	var x *exitStatus
	if errors.As(err, &x) {
		return x.code, true
	}
	return 0, false
}

const importListLong = `Saves many audit sources at once from a list file, as links to connections that are already saved in Unravis. It opens nothing: saved links open at the next start of Unravis or on Start tracing, oldest first, at most 8 sources at a time (the rest stay saved).

Without --yes this is a dry run: it checks every entry and saves nothing. Add --yes to save.

THE LIST FILE (JSON, at most 100 entries and 256 KiB; a list, or an object with one key "sources" holding the list):
  [{"name":"norfolk-live","connection":"Norfolk prod","database":"payroll","collection":"audit"}]
  name        the stable source id: 3 to 48 lowercase letters, digits and single hyphens (this is what 'sources list' and the audit commands call the source)
  connection  the name (as shown in the app) or the id of a connection that is already saved in Unravis, with its password
  database    the database that holds the audit collection (no space, and none of / \ . " $ * < > : | ? @)
  collection  the audit collection
  kind        optional, only "mongodb"
  label       optional, a display name (up to 100 characters, not an address); the name is used when it is missing
The file never holds a password. A field whose name looks like a password, secret, token, key, certificate, cookie, user, host or address (a "password", "uri", "username" or "host" field), or whose name uses non-ASCII letters, anywhere in the file refuses the whole file with exit 2 and the value is never printed. Save the connection once in the app (it seals the password), then name it here. Unravis does not check that the saved connection's user is read-only: use a read-only user.

OUTPUT: one line per entry with POS (its place in the file), NAME, STATUS and DETAIL. With -o json the same lines are data.results, with data.counts (entries for each status), data.links (saved source links now, or as they would be after a dry run), data.maxLinks (64) and data.maxOpen (8).
STATUS:
  valid               dry run only: it would be saved
  saved               saved now
  already-saved       the same name and the same collection are already saved (not an error; running the same file again changes nothing)
  name-taken          the name, or that collection, belongs to another saved or open source
  invalid             the entry is wrong (the detail says what)
  unknown-connection  no saved connection, or more than one, has that name or id
  no-credentials      the saved connection keeps no password, so it could not be reopened by itself
  capacity            the saved source list is full (64 links); nothing is evicted
  failed              the link could not be written
One bad entry never stops the others.

LIMITS: up to 100 entries a file; up to 64 saved source links and 40 saved connections; up to 8 sources open at once. A dry run does not connect, so it cannot tell whether the collection exists or the connection works, and it cannot see a name that was removed earlier (opening it later is refused then). Downgrading to an earlier build after saving more than 20 connections or 32 links makes that build set the file aside; keep a copy first.

EXIT CODES: 0 everything is fine (saved, or nothing to change); 6 dry run, all entries pass and would be saved (add --yes); 7 at least one entry was refused (the others are still handled); 2 usage, an unreadable file, or a secret-like field; 3 the app is not running or saving is unavailable.`

const importListExample = `  unravis sources import-list --file sources.json              # dry run
  unravis sources import-list --file sources.json --yes -o json # save`

type importListOut struct {
	Applied  bool            `json:"applied"`
	Results  []importLineOut `json:"results"`
	Counts   map[string]int  `json:"counts"`
	Links    int             `json:"links"`
	MaxLinks int             `json:"maxLinks"`
	MaxOpen  int             `json:"maxOpen"`
}

type importLineOut struct {
	Pos        int    `json:"pos"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	Connection string `json:"connection"`
	Database   string `json:"database"`
	Collection string `json:"collection"`
}

func (st *state) importListCmd() *cobra.Command {
	var file string
	var yes bool
	cmd := &cobra.Command{
		Use:         "import-list --file FILE [--yes]",
		Short:       "Save many audit sources from a list file (dry run unless --yes; nothing is opened)",
		Long:        importListLong,
		Example:     importListExample,
		Args:        cobra.NoArgs,
		Annotations: withRequired(online("sources.import", ""), "file"),
		RunE: func(c *cobra.Command, _ []string) error {
			if st.opts.request != "" {
				return usage("--request is not used here. Give the list with --file.")
			}
			if file == "" {
				return usage("--file is required.")
			}
			rows, err := st.readImportFile(file)
			if err != nil {
				return err
			}
			return st.runImport(rows, yes)
		},
	}
	f := cmd.Flags()
	f.StringVar(&file, "file", "", "the list file (JSON): names of saved connections, databases and collections; never a password")
	f.BoolVar(&yes, "yes", false, "save the entries (without it this is a dry run that saves nothing)")
	return cmd
}

// readImportFile reads and checks the list file. A failure is a usage error with fixed text: the file name and its content are not
// repeated. A secret-like field refuses the whole file here, before any connection to the app.
func (st *state) readImportFile(path string) ([]sourcelist.Row, error) {
	const unreadable = "The list file cannot be read."
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return nil, usage(unreadable)
	}
	f, err := os.Open(path) //nolint:gosec // the file the person named with --file
	if err != nil {
		return nil, usage(unreadable)
	}
	defer func() { _ = f.Close() }()
	raw, err := st.readLimited(f, 2*sourcelist.MaxFileBytes+2, unreadable)
	if err != nil {
		return nil, err
	}
	text, ok := decodeText(raw)
	if !ok {
		return nil, usage("The list file is not valid text (UTF-8 or UTF-16).")
	}
	rows, ferr := sourcelist.Parse(text)
	if ferr != nil {
		return nil, usage(ferr.Message)
	}
	return rows, nil
}

// runImport sends the entries that passed the checks here, merges the refused ones back by position, prints one line per entry and
// ends with the exit code of the outcome.
func (st *state) runImport(rows []sourcelist.Row, apply bool) error {
	type sent struct {
		Pos int `json:"pos"`
		sourcelist.Entry
	}
	var send []sent
	own := map[int]importLineOut{} // entries refused here
	for _, r := range rows {
		if r.Problem != "" {
			own[r.Pos] = importLineOut{Pos: r.Pos, Name: r.Entry.Name, Status: "invalid", Message: r.Problem}
			continue
		}
		send = append(send, sent{Pos: r.Pos, Entry: r.Entry})
	}
	out := importListOut{Applied: apply, Results: []importLineOut{}, Counts: map[string]int{}, MaxLinks: 64, MaxOpen: 8}
	meta := clicore.Meta{Coverage: "complete", Identifiers: "shown", Warnings: []string{}}
	if len(send) > 0 {
		body, merr := json.Marshal(map[string]any{"apply": apply, "entries": send})
		if merr != nil {
			return clicore.NewError(clicore.CodeInternal, "The request could not be built.", "")
		}
		sess, e := st.attach(st.ctx)
		if e != nil {
			return e
		}
		res, err := st.callOp(sess, "sources.import", body)
		if err != nil {
			return err
		}
		var got struct {
			Results  []importLineOut `json:"results"`
			Links    int             `json:"links"`
			MaxLinks int             `json:"maxLinks"`
			MaxOpen  int             `json:"maxOpen"`
		}
		if json.Unmarshal(res.Data, &got) != nil {
			return clicore.NewErrorAfterWork(clicore.CodeInternal, "The app gave an answer this command line does not understand.", "")
		}
		meta = res.Meta
		out.Links, out.MaxLinks, out.MaxOpen = got.Links, got.MaxLinks, got.MaxOpen
		out.Results = append(out.Results, got.Results...)
	}
	for _, l := range own {
		out.Results = append(out.Results, l)
	}
	sort.SliceStable(out.Results, func(i, j int) bool { return out.Results[i].Pos < out.Results[j].Pos })
	var wouldSave, refused int
	for _, l := range out.Results {
		out.Counts[l.Status]++
		switch l.Status {
		case "valid":
			wouldSave++
		case "saved", "already-saved":
		default:
			refused++
		}
	}
	if refused > 0 {
		meta.Coverage = "partial"
		meta.Warnings = append(meta.Warnings, strconv.Itoa(refused)+" of "+strconv.Itoa(len(out.Results))+" entries were not saved. See the status of each line.")
	}
	if err := st.emit("sources.import", out, meta, func(w io.Writer) error { return importListTable(w, out) }); err != nil {
		return err
	}
	switch {
	case refused > 0:
		return &exitStatus{code: clicore.ExitIncomplete}
	case !apply && wouldSave > 0:
		return &exitStatus{code: clicore.ExitStopped}
	}
	return nil
}

func importListTable(w io.Writer, d importListOut) error {
	rows := make([][]string, len(d.Results))
	for i, l := range d.Results {
		name := l.Name
		if name == "" {
			name = "-"
		}
		detail := l.Message
		if detail == "" && l.Connection != "" {
			detail = l.Connection + ": " + l.Database + "." + l.Collection
		}
		rows[i] = []string{strconv.Itoa(l.Pos), name, l.Status, detail}
	}
	if err := clicore.WriteTable(w, []string{"POS", "NAME", "STATUS", "DETAIL"}, rows); err != nil {
		return err
	}
	foot := "\n"
	switch {
	case d.Applied:
		foot += strconv.Itoa(d.Counts["saved"]) + " saved, " + strconv.Itoa(d.Counts["already-saved"]) + " already saved. Nothing was opened: saved sources open at the next start of Unravis or on Start tracing, up to " +
			strconv.Itoa(d.MaxOpen) + " at a time. Saved links now: " + strconv.Itoa(d.Links) + " of " + strconv.Itoa(d.MaxLinks) + ".\n"
	default:
		foot += "Dry run: nothing was saved. " + strconv.Itoa(d.Counts["valid"]) + " would be saved. Run again with --yes to save.\n"
	}
	_, err := io.WriteString(w, foot)
	return err
}
