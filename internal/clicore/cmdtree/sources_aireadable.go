package cmdtree

import (
	"context"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/ops"
	"api-audit-explorer/internal/ops/scrub"
)

// `unravis sources ai-readable mark | unmark | list` (OPS-R4b-5B): the CLI twin of the mark of docs/ops/OPS-READER-SPEC.md section 6. A person
// with an elevated (administrator) token in a signed-in session says which saved MongoDB link the one-shot AI reader (`unravis ops live`) may
// read, which database and collection, and which typed reads. The key keeper (the Windows service that holds the saved logins) keeps the mark in
// its sealed policy file and checks the caller again: SYSTEM, session 0 and a caller that is not elevated are refused THERE, whatever this
// command does. This command never reads, takes or prints a password or a connection address, never takes a path, and prints no word the
// keeper says: every failure is one fixed sentence. It is NOT reachable from the MCP, Code mode or an automation profile: changing which
// sources an AI may read is a decision of a person (matrix rows sources.aireadable.* are closed to every surface but the person's command line).
//
// Audit: the keeper writes its own audit line for every ops.mark and ops.unmark (the saved link id and the caller's SID). The reader's
// ops-audit folder is NOT used here: it belongs to SYSTEM reads, and an administrator who made it first would make every SYSTEM read fail
// (docs/ops/OPS-READER-SPEC.md section 13a).

const (
	opAIReadableMark   = "sources.aireadable.mark"
	opAIReadableUnmark = "sources.aireadable.unmark"
	opAIReadableList   = "sources.aireadable.list"

	// aiReadableMaxMarks is the keeper's limit of marks (internal/keeper maxOpsMarks).
	aiReadableMaxMarks = 64
	// aiReadableTimeout is how long one keeper call may take.
	aiReadableTimeout = 20 * time.Second
)

// aiReadableCall asks the keeper. It is the one seam of these verbs: a test replaces it, nothing reachable from the command line or the
// environment does. The pipe is the fixed one of the installed keeper (the environment is never read), and the dialer checks that the service
// on it runs in session 0 and is owned as the keeper is. Off Windows the dialer answers keeper.ErrNotRunning.
var aiReadableCall = func(ctx context.Context, op string, args, out any) error {
	return keeper.NewClient(keeper.NewPipeDialer(datadir.DefaultPipe)).Call(ctx, op, args, out)
}

// ---- words ----

const (
	aiReadableElevateHint = "Open a terminal with Run as administrator, signed in to Windows on this PC (not a service or a Salt job), and run the command again."
	aiReadableLong        = "A person can say which saved MongoDB link the AI reader may read. The reader (unravis ops live) can read ONLY a link that was marked here, only its marked databases and collection, only the typed reads that were marked, and only when the key keeper trusts the caller. Marking changes a security policy: it is for a person at the command line, it is not an AI tool, and it is not in the MCP tools or Code mode."
	aiReadableNoSecrets   = "It never takes, reads or prints a password or an address; the saved sign-in stays inside the key keeper."
	aiReadableExits       = "\n\nExit codes: 0 done; 2 a value is wrong (checked before anything is sent) or too many sources are marked; 3 the key keeper is not running or cannot be reached; " +
		"4 not allowed (the key keeper changes the marks only for an administrator in a signed-in Windows session: SYSTEM, Salt and a terminal that is not elevated are refused); " +
		"5 no saved MongoDB link has that id; 1 an internal error. With -o json a failure prints an envelope whose error.code is the name."
)

func aiReadableBad(words, example string) *clicore.Error {
	return clicore.NewError(clicore.CodeInvalidArgument, words, "Run: unravis sources ai-readable "+example+" --help")
}

// aiReadableError turns whatever went wrong into an error with FIXED words. The keeper's own message and detail are never read or printed.
func aiReadableError(err error, write bool) *clicore.Error {
	var we *keeper.WireError
	switch {
	case errors.As(err, &we):
		switch we.Code {
		case keeper.CodeRefused:
			if write {
				return clicore.NewError(clicore.CodePermissionDenied, "Only an administrator in a signed-in Windows session can change which sources are AI-readable.", aiReadableElevateHint)
			}
			return clicore.NewError(clicore.CodePermissionDenied, "The key keeper does not serve that caller.", "Run it as the person who signed in to Windows on this PC.")
		case keeper.CodeNotFound:
			return clicore.NewError(clicore.CodeNotFound, "No saved MongoDB link has that id.", "Run: unravis sources ai-readable list (it shows the saved links and their ids).")
		case keeper.CodeFull:
			return clicore.NewError(clicore.CodeInvalidArgument, "At most "+strconv.Itoa(aiReadableMaxMarks)+" sources can be AI-readable at once, and the policy has a size limit for their databases.", "Unmark one first: unravis sources ai-readable unmark --source ID")
		case keeper.CodeInvalid:
			return clicore.NewError(clicore.CodeInvalidArgument, "The key keeper did not accept the mark.", "Run: unravis sources ai-readable mark --help")
		case keeper.CodeUnavailable, keeper.CodeRateLimited, keeper.CodeBusy, keeper.CodeCorrupt:
			return clicore.NewError(clicore.CodeUpstreamUnavailable, "The key keeper cannot read or change the AI-readable marks right now. Nothing was changed.", "Try again in a moment.")
		}
		return clicore.NewError(clicore.CodeInternal, "The key keeper did not do it, so nothing was changed.", "")
	case errors.Is(err, keeper.ErrImpostor):
		return clicore.NewError(clicore.CodePermissionDenied, "The pipe of the key keeper is not the Unravis service, so nothing was sent.", "")
	case errors.Is(err, keeper.ErrNotRunning):
		return clicore.NewError(clicore.CodeUpstreamUnavailable, "The key keeper of Unravis is not running or cannot be reached on this PC.", "Start the Unravis key keeper service and try again.")
	}
	return clicore.NewError(clicore.CodeUpstreamUnavailable, "The connection to the key keeper failed. Nothing was changed.", "Try again in a moment.")
}

// ---- checks (before any keeper call; the text given is never echoed) ----

// aiReadableSourceOK is a saved link id: the shape ops live takes.
func aiReadableSourceOK(s string) bool { return opsLiveSourceOK(s) }

// The name rules are the key keeper's own (internal/keeper), so these verbs and ops live refuse exactly what the keeper refuses.
func aiReadableDatabaseOK(s string) bool   { return keeper.OpsDatabaseNameOK(s) }
func aiReadableCollectionOK(s string) bool { return keeper.OpsCollectionNameOK(s) }

// aiReadableDatabases checks the list of --database: 1 to 100 names, each one the keeper accepts, none twice in any letter case. The list
// comes back sorted, as the keeper stores it.
func aiReadableDatabases(list []string) ([]string, bool) {
	if len(list) == 0 || len(list) > keeper.MaxOpsDatabases {
		return nil, false
	}
	seen := map[string]bool{}
	for _, d := range list {
		k := strings.ToLower(d)
		if !aiReadableDatabaseOK(d) || seen[k] {
			return nil, false
		}
		seen[k] = true
	}
	out := append([]string(nil), list...)
	sort.Strings(out)
	return out, true
}

// aiReadableOps checks the list of typed reads: at least one, every one of the eight, none twice. Order is kept as given.
func aiReadableOps(list []string) ([]string, bool) {
	if len(list) == 0 {
		return nil, false
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, o := range list {
		o = strings.TrimSpace(o)
		if !opsLiveContains(opsLiveOps, o) || seen[o] {
			return nil, false
		}
		seen[o] = true
		out = append(out, o)
	}
	return out, true
}

// aiReadableNoStray refuses what none of these verbs ever takes (a request file, a file to write), so a call says what it means.
func (st *state) aiReadableNoStray() *clicore.Error {
	switch {
	case st.opts.request != "":
		return usage("--request is not used here. Give each option as a flag.")
	case st.opts.outputFile != "" || st.opts.overwrite:
		return usage("This command writes no file: leave out --output-file and --overwrite.")
	}
	return nil
}

func (st *state) aiReadableCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(st.ctx, aiReadableTimeout)
}

// ---- the group ----

func (st *state) aiReadableCmd() *cobra.Command {
	g := &cobra.Command{
		Use:   "ai-readable",
		Short: "Say which saved MongoDB links the AI reader may read (a person, as administrator)",
		Long: aiReadableLong + "\n\nVerbs: list (the saved links and which are marked), mark (allow one link, its named databases, one collection and some typed reads), unmark (take the mark away), turn-on (install the key keeper on a PC where Unravis is installed just for you). " +
			"The marks live in the key keeper's sealed policy file with a generation number; an administrator of this PC can still roll that file back to an older copy, and unmark takes a mark away at any time. " +
			"A saved link that is rewritten after it was marked reads as not marked until it is marked again. " + aiReadableNoSecrets,
		Example: "  unravis sources ai-readable list\n  unravis sources ai-readable mark --source 0a1b2c3d --database payroll --collection audit --ops analyze,requests\n  unravis sources ai-readable unmark --source 0a1b2c3d",
		Args:    cobra.NoArgs,
		RunE:    func(c *cobra.Command, _ []string) error { return st.groupHelp(c) },
	}
	g.AddCommand(st.aiReadableListCmd(), st.aiReadableMarkCmd(), st.aiReadableUnmarkCmd(), st.aiReadableTurnOnCmd())
	return g
}

// ---- mark ----

type aiReadableMarkData struct {
	Source     string   `json:"source"`
	Database   string   `json:"database,omitempty"`
	Databases  []string `json:"databases,omitempty"`
	Collection string   `json:"collection"`
	Ops        []string `json:"ops"`
	Marked     bool     `json:"marked"`
	Generation uint64   `json:"generation"`
}

func (st *state) aiReadableMarkCmd() *cobra.Command {
	var source, collection string
	var databases, opList []string
	c := &cobra.Command{
		Use:   "mark --source ID --database NAME [--database NAME...] --collection NAME --ops OP[,OP...]",
		Short: "Allow the AI reader to read one saved MongoDB link, its named databases, one collection and some typed reads (administrator only)",
		Long: "Marks one saved MongoDB link AI-readable. After this the one-shot reader (unravis ops live, run by Salt as SYSTEM) may read that link, in the databases you name and that collection, with the typed reads you list, and nothing else. " +
			"Marking again with the same --source REPLACES the earlier mark (databases, collection and reads): the list of databases is exactly the one you give now. There is no \"all databases\", and a database made later is not added. The mark is tied to what the saved link holds now (its address, user and sign-in database): a link that is saved again with other settings is not marked until you mark it again. " +
			"The saved sign-in must be read only, and the key keeper checks that on every read. " + aiReadableNoSecrets + "\n\n" +
			"--source ID       the saved MongoDB link: its id (letters, digits, dot, underscore, dash; at most 64). 'unravis sources ai-readable list' shows the ids. Required.\n" +
			"--database NAME   a database that holds the audit collection (no space, and none of / \\ . \" $ * < > : | ? @; at most 120 characters; not admin, local or config). Required; repeat it for more, up to 100, none twice in any letter case. A comma is part of the name, not a separator.\n" +
			"--collection NAME the audit collection (no / or \\; at most 120 characters). Required.\n" +
			"--ops LIST        the typed reads the AI reader may run, one or more of analyze, requests, activity, breakdown, coverage, stats, slowest, rollup (comma separated, or the option repeated; none twice). Required.\n\n" +
			"Only an administrator in a signed-in Windows session can mark: run it in a terminal opened with Run as administrator. SYSTEM and Salt cannot, and no MCP tool or Code mode function does it. Any process with an elevated token in a signed-in session can run this command, so never run an AI agent in an elevated terminal." + aiReadableExits,
		Example: "  unravis sources ai-readable mark --source 0a1b2c3d --database payroll --collection audit --ops analyze,requests,slowest\n" +
			"  unravis sources ai-readable mark --source 0a1b2c3d --database payroll --database billing --collection audit --ops coverage --ops stats -o json",
		Args:        cobra.NoArgs,
		Annotations: withRequired(emitting(opAIReadableMark), "source", "database", "collection", "ops"),
		RunE: func(c *cobra.Command, _ []string) error {
			if e := st.aiReadableNoStray(); e != nil {
				return e
			}
			if !aiReadableSourceOK(source) {
				return aiReadableBad("--source is the id of a saved MongoDB link: at most 64 characters, letters, digits, dot, underscore and dash, starting with a letter or digit.", "mark")
			}
			dbs, ok := aiReadableDatabases(databases)
			if !ok {
				return aiReadableBad("--database is missing or given more than 100 times, or a name is given twice, is longer than 120 characters, is admin, local or config, or contains a space, a hidden character or one of / \\ . \" $ * < > : | ? @.", "mark")
			}
			if !aiReadableCollectionOK(collection) {
				return aiReadableBad("--collection is missing, longer than 120 characters, starts with system., has a leading or trailing space or a hidden character, or contains $, / or \\.", "mark")
			}
			list, ok := aiReadableOps(opList)
			if !ok {
				return aiReadableBad("--ops must be one or more of analyze, requests, activity, breakdown, coverage, stats, slowest and rollup, none twice.", "mark")
			}
			ctx, cancel := st.aiReadableCtx()
			defer cancel()
			var reply keeper.OpsMarkReply
			args := keeper.OpsMarkArgs{ID: source, Collection: collection, Ops: list}
			// One database is sent as before, so a key keeper that is not updated yet still takes it.
			if len(dbs) == 1 {
				args.Database = dbs[0]
			} else {
				args.Databases = dbs
			}
			if err := aiReadableCall(ctx, keeper.OpOpsMark, args, &reply); err != nil {
				return aiReadableError(err, true)
			}
			d := aiReadableMarkData{Source: source, Database: args.Database, Databases: args.Databases, Collection: collection, Ops: list, Marked: true, Generation: reply.Generation}
			return st.emit(opAIReadableMark, d, clicore.Meta{Coverage: "complete", Identifiers: "shown"}, func(w io.Writer) error {
				return clicore.WriteTable(w, []string{"FIELD", "VALUE"}, [][]string{{"source", d.Source}, {"database", strings.Join(dbs, ", ")}, {"collection", d.Collection},
					{"reads allowed", strings.Join(d.Ops, ",")}, {"AI-readable", "yes"}, {"generation", strconv.FormatUint(d.Generation, 10)}})
			})
		},
	}
	fl := c.Flags()
	fl.StringVar(&source, "source", "", "the saved MongoDB link to mark: its id (letters, digits, dot, underscore, dash; at most 64), required")
	fl.StringArrayVar(&databases, "database", nil, "a database that holds the audit collection (no space or / \\ . \" $ * < > : | ? @; at most 120 characters); repeat for more, up to 100; required")
	fl.StringVar(&collection, "collection", "", "the audit collection (no / or \\; at most 120 characters), required")
	fl.StringSliceVar(&opList, "ops", nil, "the typed reads the AI reader may run: analyze, requests, activity, breakdown, coverage, stats, slowest, rollup (comma separated or repeated; none twice), required")
	return c
}

// ---- unmark ----

type aiReadableUnmarkData struct {
	Source     string `json:"source"`
	Marked     bool   `json:"marked"`
	Generation uint64 `json:"generation"`
}

func (st *state) aiReadableUnmarkCmd() *cobra.Command {
	var source string
	c := &cobra.Command{
		Use:   "unmark --source ID",
		Short: "Take the AI-readable mark away from one saved MongoDB link (administrator only)",
		Long: "Removes the mark of one saved MongoDB link, so the AI reader is refused for it from now on. A link that was not marked is not an error: the answer says it is not marked. " +
			"It does not delete or change the saved link or its sign-in. " + aiReadableNoSecrets + "\n\n" +
			"--source ID   the saved MongoDB link: its id (letters, digits, dot, underscore, dash; at most 64). Required.\n\n" +
			"Only an administrator in a signed-in Windows session can unmark: run it in a terminal opened with Run as administrator." + aiReadableExits,
		Example:     "  unravis sources ai-readable unmark --source 0a1b2c3d\n  unravis sources ai-readable unmark --source 0a1b2c3d -o json",
		Args:        cobra.NoArgs,
		Annotations: withRequired(emitting(opAIReadableUnmark), "source"),
		RunE: func(c *cobra.Command, _ []string) error {
			if e := st.aiReadableNoStray(); e != nil {
				return e
			}
			if !aiReadableSourceOK(source) {
				return aiReadableBad("--source is the id of a saved MongoDB link: at most 64 characters, letters, digits, dot, underscore and dash, starting with a letter or digit.", "unmark")
			}
			ctx, cancel := st.aiReadableCtx()
			defer cancel()
			var reply keeper.OpsMarkReply
			if err := aiReadableCall(ctx, keeper.OpOpsUnmark, keeper.IDArgs{ID: source}, &reply); err != nil {
				return aiReadableError(err, true)
			}
			d := aiReadableUnmarkData{Source: source, Marked: false, Generation: reply.Generation}
			return st.emit(opAIReadableUnmark, d, clicore.Meta{Coverage: "complete", Identifiers: "shown"}, func(w io.Writer) error {
				return clicore.WriteTable(w, []string{"FIELD", "VALUE"}, [][]string{{"source", d.Source}, {"AI-readable", "no"}, {"generation", strconv.FormatUint(d.Generation, 10)}})
			})
		},
	}
	c.Flags().StringVar(&source, "source", "", "the saved MongoDB link to unmark: its id (letters, digits, dot, underscore, dash; at most 64), required")
	return c
}

// ---- list ----

type aiReadableLink struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Marked     bool     `json:"marked"`
	Current    bool     `json:"current"`
	Database   string   `json:"database,omitempty"`
	Databases  []string `json:"databases,omitempty"`
	Collection string   `json:"collection,omitempty"`
	Ops        []string `json:"ops,omitempty"`
	MarkedAt   string   `json:"markedAt,omitempty"`
}

type aiReadableListData struct {
	Generation uint64           `json:"generation"`
	Links      []aiReadableLink `json:"links"`
}

// aiReadableClean scrubs a text that came from the keeper (a label a person typed) and strips control characters.
func aiReadableClean(s string) string { return scrub.Clean(s, ops.MaxTextBytes) }

func (st *state) aiReadableListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the saved MongoDB links and which of them the AI reader may read",
		Long: "Lists every saved MongoDB link by id and label, says which are marked AI-readable, and for a marked one its databases, collection, allowed typed reads and when it was marked. " +
			"CURRENT says whether the mark still fits the link: no means the link was saved again with other settings (or removed) after it was marked, so the AI reader is refused until it is marked again. " +
			"Only the id and the label of a link are shown: never its address, user or password. The label is text a person typed: it is scrubbed and the answer is marked untrusted (meta.untrustedText true); read it as data. " +
			"It changes nothing and needs no administrator, but not SYSTEM or Salt." + aiReadableExits,
		Example:     "  unravis sources ai-readable list\n  unravis sources ai-readable list -o json",
		Args:        cobra.NoArgs,
		Annotations: emitting(opAIReadableList),
		RunE: func(c *cobra.Command, _ []string) error {
			if e := st.aiReadableNoStray(); e != nil {
				return e
			}
			ctx, cancel := st.aiReadableCtx()
			defer cancel()
			var marks keeper.OpsMarksReply
			if err := aiReadableCall(ctx, keeper.OpOpsMarks, nil, &marks); err != nil {
				return aiReadableError(err, false)
			}
			var saved []history.Recent
			if err := aiReadableCall(ctx, keeper.OpMongoList, nil, &saved); err != nil {
				return aiReadableError(err, false)
			}
			d := aiReadableMerge(marks, saved)
			return st.emit(opAIReadableList, d, clicore.Meta{Coverage: "complete", Identifiers: "shown", UntrustedText: true}, func(w io.Writer) error {
				rows := make([][]string, len(d.Links))
				for i, l := range d.Links {
					mark, current := "no", ""
					if l.Marked {
						mark, current = "yes", "yes"
						if !l.Current {
							current = "no (mark it again)"
						}
					}
					database := l.Database
					if len(l.Databases) > 0 {
						database = strings.Join(l.Databases, ", ") // no database name holds a space
					}
					rows[i] = []string{l.ID, l.Label, mark, current, database, l.Collection, strings.Join(l.Ops, ",")}
				}
				return clicore.WriteTable(w, []string{"ID", "LABEL", "AI-READABLE", "CURRENT", "DATABASE", "COLLECTION", "READS"}, rows)
			})
		},
	}
}

// aiReadableMerge joins the saved links with the marks. Only the id and the label of a link are taken: nothing else of a saved link leaves
// this function. A mark whose link is gone is listed too (current no), so it can be unmarked. Every text is scrubbed.
func aiReadableMerge(marks keeper.OpsMarksReply, saved []history.Recent) aiReadableListData {
	d := aiReadableListData{Generation: marks.Generation, Links: []aiReadableLink{}}
	byID := map[string]keeper.OpsMarkInfo{}
	for _, m := range marks.Marks {
		byID[m.ID] = m
	}
	seen := map[string]bool{}
	for _, s := range saved {
		l := aiReadableLink{ID: aiReadableClean(s.ID), Label: aiReadableClean(s.Label)}
		if m, ok := byID[s.ID]; ok {
			aiReadableFill(&l, m)
		}
		seen[s.ID] = true
		d.Links = append(d.Links, l)
	}
	for _, m := range marks.Marks {
		if seen[m.ID] {
			continue
		}
		l := aiReadableLink{ID: aiReadableClean(m.ID), Label: aiReadableClean(m.Label)}
		aiReadableFill(&l, m)
		d.Links = append(d.Links, l)
	}
	sort.SliceStable(d.Links, func(i, j int) bool { return d.Links[i].ID < d.Links[j].ID })
	return d
}

func aiReadableFill(l *aiReadableLink, m keeper.OpsMarkInfo) {
	l.Marked, l.Current = true, m.Current
	l.Database, l.Collection = aiReadableClean(m.Database), aiReadableClean(m.Collection)
	for _, d := range m.Databases {
		l.Databases = append(l.Databases, aiReadableClean(d))
	}
	l.Ops = make([]string, 0, len(m.Ops))
	for _, o := range m.Ops {
		l.Ops = append(l.Ops, aiReadableClean(o))
	}
	if !m.MarkedAt.IsZero() {
		l.MarkedAt = m.MarkedAt.UTC().Format(time.RFC3339)
	}
}
