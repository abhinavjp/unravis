// Package cmdtree is the Cobra command tree of the command line (spec 05-cli D3, 3.1). Only this package and cmd/unravis import Cobra;
// policy, data and server packages never do. This slice holds the commands that need no running app: version, schema, completion and
// `blackbox inspect --offline`. The online commands come with the attach layer.
package cmdtree

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"api-audit-explorer/internal/clicore"
)

// IO is what a run reads and writes. A test passes buffers; main passes the process streams.
type IO struct {
	In     io.Reader
	Out    io.Writer
	Err    io.Writer
	Getenv func(string) string // nil means the allowed environment variables only
	Exe    func() (string, error)
	// Attach opens the session with the running app. Nil means the real one (the locator and the pipe); a test passes its own.
	Attach func(context.Context) (*clicore.Session, *clicore.Error)
	// StartHeadless starts the app program as a headless owner (`app start --headless`). Nil means this build cannot.
	StartHeadless clicore.Starter
	// ProcessGone tells whether the process pid that was started at the given time has ended (`app stop` waits for it). Nil means the
	// locator alone says it.
	ProcessGone func(pid int, started time.Time) bool
}

// Default and largest --timeout (spec 3.2).
const (
	DefaultTimeout = 30 * time.Second
	MaxTimeout     = time.Hour
	// DefaultServersTimeout is the default of "servers browse" and "servers plan", which ask a server over SSH or Salt (BL-952): the
	// dashboard route allows such a read 90 seconds, so the command line does not give up sooner unless --timeout or UNRAVIS_TIMEOUT says so.
	DefaultServersTimeout = 90 * time.Second
)

// state is what the commands of one run share.
type state struct {
	io      IO
	mode    clicore.Mode
	reqID   string
	ctx     context.Context
	opts    globalFlags
	flagSet bool // a flag named the output mode
	cancel  context.CancelFunc
}

type globalFlags struct {
	output     string
	json       bool
	timeout    time.Duration
	quiet      bool
	noColor    bool
	outputFile string
	overwrite  bool
	request    string
	profile    string
}

// opAnnotation names the operation id of a command, for the error envelope of a usage error.
const opAnnotation = "unravis.op"

// emitsAnnotation marks a command that writes a result through emit (the others write help or a shell script, or nothing). Only
// those take --output-file. Only the commands marked with jsonlAnnotation have a JSON Lines form; the others refuse -o jsonl before they run.
const emitsAnnotation = "unravis.emits"

func emitting(op string) map[string]string {
	return map[string]string{opAnnotation: op, emitsAnnotation: "1"}
}

func init() {
	// Cobra's own Explorer double-click notice sleeps and exits 1; the notice of spec 3.8 comes with the Windows slice.
	cobra.MousetrapHelpText = ""
}

// legacyFlags are the options of the app program (unravis.exe) that the command line does not take (spec D5). "--version" is answered
// here; "--quit" and "--check-update" are forwarded to the app program in a later slice.
var legacyFlags = map[string]bool{
	"demo": true, "port": true, "no-browser": true, "mcp": true, "mcp-allow-identifiers": true, "allow-broad-scans": true,
	"docs-examined-budget": true, "owner": true, "quit": true, "check-update": true, "background": true, "pipe-server": true, "pipe-only": true, "loopback": true,
}

// Run runs the command line and returns its exit code. Output goes to io; nothing else is written anywhere.
func Run(ctx context.Context, args []string, io IO) int {
	if io.Getenv == nil {
		io.Getenv = clicore.Getenv
	}
	if args == nil {
		args = []string{} // a nil slice would make Cobra read the process arguments
	}
	st := &state{io: io, reqID: clicore.NewRequestID(), mode: clicore.PeekOutputMode(args, io.Getenv)}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		stop() // after the first Ctrl+C the next one gets the default action, so a read stuck in a blocking call can be killed
	}()
	st.ctx = ctx

	root := st.root()
	if code, handled := st.legacy(root, args); handled {
		return code
	}
	root.SetArgs(args)
	root.SetContext(ctx)
	executed, err := root.ExecuteC()
	if st.cancel != nil {
		st.cancel()
	}
	if err == nil {
		return 0
	}
	if errors.Is(err, errOutputClosed) {
		return clicore.ExitCode(clicore.CodeCanceled) // nobody reads stdout any more: no text anywhere
	}
	if code, ok := asExitStatus(err); ok {
		return code // the result was written already (a dry run that would change something, or entries that were refused)
	}
	op := "unknown"
	if executed != nil {
		if v, ok := executed.Annotations[opAnnotation]; ok {
			op = v
		}
	}
	return clicore.WriteError(io.Err, st.mode, op, st.reqID, st.convert(err, executed))
}

// legacy answers an argument (before "--") that is an option of the app program, wherever it stands: a host that puts another switch
// first ("-o json --mcp") still gets LEGACY_OPTION. One or two dashes are read, like the flag package of the app does. The word after
// a flag that takes a value is that value, not an option ("--request --demo" is a request named "--demo"), so it is not read; root
// tells which flags take a value, so "--json --mcp" (a switch, then an option) is still caught.
func (st *state) legacy(root *cobra.Command, args []string) (int, bool) {
	cur := root
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return 0, false
		}
		if !strings.HasPrefix(a, "-") || strings.HasPrefix(a, "---") {
			for _, sub := range cur.Commands() { // follow the command words, so the flags of that command are known
				if sub.Name() == a || sub.HasAlias(a) {
					cur = sub
					break
				}
			}
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-")
		if name == "version" {
			return st.versionLine(), true
		}
		name, _, hasValue := strings.Cut(name, "=")
		if legacyFlags[name] {
			e := clicore.NewError(clicore.CodeLegacyOption, "That option belongs to "+st.appExe()+", not to the command line.", "")
			return clicore.WriteError(st.io.Err, st.mode, "unknown", st.reqID, e), true
		}
		if !hasValue && flagTakesValue(cur, a) {
			i++ // the next argument is this flag's value
		}
	}
	return 0, false
}

// flagTakesValue says whether arg ("--name" or "-x") names a flag of cmd, or one it inherits, that reads the next argument as its
// value. A name the command does not know takes none (Cobra refuses it later).
func flagTakesValue(cmd *cobra.Command, arg string) bool {
	long := strings.HasPrefix(arg, "--")
	name := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if name == "" || (!long && len(name) != 1) {
		return false // "-ojson" and "-qo" carry their own value or are several switches
	}
	for c := cmd; c != nil; c = c.Parent() {
		for _, set := range []*pflag.FlagSet{c.Flags(), c.PersistentFlags()} {
			f := set.Lookup(name)
			if !long {
				f = set.ShorthandLookup(name)
			}
			if f != nil {
				return f.NoOptDefVal == ""
			}
		}
	}
	return false
}

// appExe is the absolute path of the app program (unravis.exe) in the install folder of this program (spec D5).
func (st *state) appExe() string {
	f := st.io.Exe
	if f == nil {
		f = os.Executable
	}
	if p, err := f(); err == nil && filepath.IsAbs(p) {
		return filepath.Join(clicore.InstallDir(p), "unravis.exe")
	}
	return "unravis.exe in the Unravis folder"
}

var (
	reUnknownFlag = regexp.MustCompile(`unknown (?:shorthand )?flag: ('?-[-A-Za-z0-9_]+'?)`)
	reBadValue    = regexp.MustCompile(`for ("?-[-A-Za-z0-9_]+"?|'[A-Za-z0-9]'|"[-A-Za-z0-9_]+") flag`)
	reNeedsValue  = regexp.MustCompile(`flag needs an argument: ('?-[-A-Za-z0-9_]+'?|'[A-Za-z0-9]' in -[A-Za-z0-9])`)
	reFlagName    = regexp.MustCompile(`^--?[a-z][a-z0-9-]{0,31}$`)
)

// convert turns what Cobra or a command returns into a command line error. A usage message never repeats the value the person typed.
func (st *state) convert(err error, executed *cobra.Command) *clicore.Error {
	var ce *clicore.Error
	if errors.As(err, &ce) {
		return ce
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return clicore.NewError(clicore.CodeTimeout, "The command ran out of time.", "")
	}
	if errors.Is(err, context.Canceled) {
		return clicore.NewError(clicore.CodeCanceled, "Canceled.", "")
	}
	msg := err.Error()
	hint := "Run 'unravis --help' to see the commands and options."
	switch {
	case strings.HasPrefix(msg, "unknown command") && executed != nil && executed.HasParent() && !executed.HasSubCommands():
		return clicore.NewError(clicore.CodeInvalidArgument, "The command was given an argument it does not take.", hint)
	case strings.HasPrefix(msg, "unknown command"):
		return clicore.NewError(clicore.CodeUnknownOperation, "That is not a command.", hint)
	case reUnknownFlag.MatchString(msg):
		// Only a short, plain flag name is repeated: whatever else was typed (a pasted token) never reaches the output.
		if n := strings.Trim(reUnknownFlag.FindStringSubmatch(msg)[1], `'"`); reFlagName.MatchString(n) {
			return clicore.NewError(clicore.CodeInvalidArgument, "Unknown option "+n+".", hint)
		}
		return clicore.NewError(clicore.CodeInvalidArgument, "Unknown option.", hint)
	case reNeedsValue.MatchString(msg):
		return clicore.NewError(clicore.CodeInvalidArgument, "An option needs a value.", hint)
	case reBadValue.MatchString(msg):
		return clicore.NewError(clicore.CodeInvalidArgument, "The value of "+strings.Trim(reBadValue.FindStringSubmatch(msg)[1], `'"`)+" is not valid.", hint)
	case strings.Contains(msg, "accepts") && strings.Contains(msg, "arg"):
		return clicore.NewError(clicore.CodeInvalidArgument, "The command was given arguments it does not take.", hint)
	}
	return clicore.NewError(clicore.CodeInvalidArgument, "The command line is not valid.", hint)
}

func usage(msg string) *clicore.Error {
	return clicore.NewError(clicore.CodeInvalidArgument, msg, "Run 'unravis --help' to see the commands and options.")
}

// root builds the command tree of one run.
func (st *state) root() *cobra.Command {
	root := &cobra.Command{
		Use:           "unravis",
		Short:         "Unravis command line",
		Long:          "The Unravis command line. Commands that need no running app: version, schema, completion and blackbox inspect --offline.",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.NoArgs,
		RunE:          func(c *cobra.Command, args []string) error { return st.groupHelp(c) },
	}
	root.SetOut(st.io.Out)
	root.SetErr(st.io.Err)
	root.SetIn(st.io.In)
	root.SetFlagErrorFunc(func(c *cobra.Command, err error) error { return err })
	root.CompletionOptions.DisableDefaultCmd = true // our own static `completion` command takes its place
	root.SetHelpCommand(st.helpCmd())
	f := root.PersistentFlags()
	f.StringVarP(&st.opts.output, "output", "o", "table", "output format: table, json or jsonl")
	f.BoolVar(&st.opts.json, "json", false, "same as -o json")
	f.DurationVar(&st.opts.timeout, "timeout", DefaultTimeout, "give up after this long (at most 1h)")
	f.BoolVarP(&st.opts.quiet, "quiet", "q", false, "no progress text on stderr")
	f.BoolVar(&st.opts.noColor, "no-color", false, "no colour (there is none yet)")
	f.StringVar(&st.opts.outputFile, "output-file", "", "write JSON output to a new file (json mode only)")
	f.BoolVar(&st.opts.overwrite, "overwrite", false, "with --output-file: replace an existing file")
	f.StringVar(&st.opts.request, "request", "", "the arguments of the operation as one JSON object, from a file or - for the input")
	f.StringVar(&st.opts.profile, "profile", "", "run as an automation profile (not available yet)")
	root.PersistentPreRunE = func(c *cobra.Command, args []string) error {
		err := st.preRun(c, args)
		if err != nil && opsLiveOp(c.Annotations[opAnnotation]) {
			st.opsEarlyRefusal(c, err) // a refusal of an ops data verb before its body: one best-effort audit line
		}
		return err
	}
	root.AddCommand(st.versionCmd(), st.schemaCmd(), st.blackboxCmd(), st.serversCmd(), st.updateCmd(), st.completionCmd(), st.capabilitiesCmd(), st.auditCmd(), st.sourcesCmd(), st.casesCmd(), st.ledgerCmd(), st.importCmd(), st.hostsCmd(), st.callCmd(), st.connectionsCmd(), st.codeCmd(), st.doctorCmd(), st.appCmd(), st.opsCmd(), st.logsCmd(), st.diagCmd(), st.glossaryCmd())
	return root
}

// preRun is the check of the global options before a command runs (the root PersistentPreRunE).
func (st *state) preRun(c *cobra.Command, args []string) error {
	fl := c.Flags()
	st.flagSet = fl.Changed("output") || fl.Changed("json")
	if !fl.Changed("timeout") {
		if v := st.io.Getenv("UNRAVIS_TIMEOUT"); v != "" {
			d, err := time.ParseDuration(v)
			if err != nil {
				return usage("UNRAVIS_TIMEOUT is not a duration like 30s.")
			}
			st.opts.timeout = d
		} else if serversLiveOp(c.Annotations[opAnnotation]) {
			st.opts.timeout = DefaultServersTimeout
		} else if opsLiveOp(c.Annotations[opAnnotation]) {
			st.opts.timeout = opsDefaultTimeout
		} else if c.Annotations[opAnnotation] == opAIReadableTurnOn {
			st.opts.timeout = aiReadableTurnOnTimeout
		}
	}
	if st.opts.timeout <= 0 || st.opts.timeout > MaxTimeout {
		return usage("The timeout must be more than 0 and at most 1h.")
	}
	// The mode that Cobra parsed must be the one the peek found: when a flag took another flag as its value ("--output-file
	// --json") they differ, and the request is unclear, so it is refused instead of guessed.
	parsed, perr := st.parsedMode(c)
	if perr != nil {
		return perr
	}
	if parsed != st.mode {
		return usage("The output format is given twice in different ways, or a flag took another flag as its value.")
	}
	if strings.HasPrefix(st.opts.outputFile, "-") {
		return usage("--output-file needs a file name (the next argument looks like a flag).")
	}
	emits := c.Annotations[emitsAnnotation] == "1"
	if st.opts.outputFile != "" && (!emits || st.mode != clicore.ModeJSON) {
		return usage("--output-file needs a command that writes a result, with -o json.")
	}
	if st.opts.overwrite && st.opts.outputFile == "" {
		return usage("--overwrite goes with --output-file.")
	}
	if err := st.preOnline(c); err != nil {
		return err
	}
	if emits && st.mode == clicore.ModeJSONL && c.Annotations[jsonlAnnotation] != "1" {
		return clicore.NewError(clicore.CodeUnsupportedFormat, "This command has no JSON Lines form. Use -o json.", "")
	}
	if c.Annotations[waitAnnotation] == "1" && fl.Changed("wait") && fl.Lookup("wait").Value.String() == "true" {
		// A command that follows a background job to its end (servers pull --wait) has no overall deadline: --timeout and its default bound each
		// call to the app, not the waiting, and Ctrl+C ends it.
		st.ctx, st.cancel = context.WithCancel(st.ctx)
		return nil
	}
	st.ctx, st.cancel = context.WithTimeout(st.ctx, st.opts.timeout) // Run cancels it when the command ends
	return nil
}

// parsedMode is the output mode as Cobra parsed the flags (and the variable when no flag names one).
func (st *state) parsedMode(c *cobra.Command) (clicore.Mode, *clicore.Error) {
	fl := c.Flags()
	switch {
	case fl.Changed("output"):
		m, ok := clicore.ParseMode(st.opts.output)
		if !ok {
			return "", clicore.NewError(clicore.CodeUnsupportedFormat, "The output format must be table, json or jsonl.", "")
		}
		return m, nil
	case fl.Changed("json") && st.opts.json:
		return clicore.ModeJSON, nil
	}
	if v := st.io.Getenv("UNRAVIS_OUTPUT"); v != "" {
		m, ok := clicore.ParseMode(v)
		if !ok {
			return "", clicore.NewError(clicore.CodeUnsupportedFormat, "UNRAVIS_OUTPUT must be table, json or jsonl.", "")
		}
		return m, nil
	}
	return clicore.ModeTable, nil
}

// groupHelp is the body of a command that only groups others (the root, blackbox): bare, it prints its help in table mode; with an
// unknown word or in a machine mode it is an error, so a script that mistyped a name never sees exit 0.
func (st *state) groupHelp(c *cobra.Command) error {
	if st.mode != clicore.ModeTable {
		return usage("A command is needed. Run 'unravis --help' to see the commands.")
	}
	return c.Help()
}

// helpCmd is `unravis help [command]`; an unknown command is an error, not the root help with exit 0. With -o json (or --json) it prints the
// live command tree as data, for an AI client or a script; -o jsonl is refused.
func (st *state) helpCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "help [command]",
		Short:       "Help about a command",
		Annotations: map[string]string{opAnnotation: "help"},
		RunE: func(c *cobra.Command, args []string) error {
			target, rest, err := c.Root().Find(args)
			if err != nil || target == nil || len(rest) > 0 {
				return clicore.NewError(clicore.CodeUnknownOperation, "That is not a command.", "Run 'unravis --help' to see the commands.")
			}
			switch st.mode {
			case clicore.ModeTable:
				return target.Help()
			case clicore.ModeJSON:
				return st.helpJSON(c.Root(), target)
			}
			return usage("Help is text, or data with -o json. Use -o table or -o json.")
		},
	}
}

var shells = []string{"bash", "zsh", "fish", "powershell"}

// completionCmd prints a completion script for a shell. The script only offers the fixed names of commands and options: no
// candidate comes from a function, a file or the app (spec D24).
func (st *state) completionCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "completion bash|zsh|fish|powershell",
		Short:       "Print a shell completion script",
		Args:        cobra.ExactArgs(1),
		ValidArgs:   shells,
		Annotations: map[string]string{opAnnotation: "completion"},
		RunE: func(c *cobra.Command, args []string) error {
			if st.mode != clicore.ModeTable {
				return clicore.NewError(clicore.CodeUnsupportedFormat, "A completion script is text. Use -o table.", "")
			}
			if st.opts.outputFile != "" {
				return usage("--output-file does not go with completion.")
			}
			root := c.Root()
			var err error
			switch args[0] {
			case "bash":
				err = root.GenBashCompletionV2(st.io.Out, false)
			case "zsh":
				err = root.GenZshCompletion(st.io.Out)
			case "fish":
				err = root.GenFishCompletion(st.io.Out, false)
			case "powershell":
				err = root.GenPowerShellCompletion(st.io.Out)
			default:
				return usage("The shell must be bash, zsh, fish or powershell.")
			}
			return writeErr(err)
		},
	}
}

// emit writes the result of a command: a JSON line (or a file) in json mode, the table in table mode, and an error for jsonl, which
// only the paging commands have.
func (st *state) emit(op string, data any, meta clicore.Meta, table func(io.Writer) error) error {
	switch st.mode {
	case clicore.ModeJSON:
		b, err := clicore.MarshalSuccess(op, st.reqID, data, meta)
		if err != nil {
			return clicore.NewError(clicore.CodeInternal, "The result could not be written.", "")
		}
		if st.opts.outputFile != "" {
			if e := clicore.WriteNewFile(st.opts.outputFile, b, st.opts.overwrite); e != nil {
				return e
			}
			return nil
		}
		err = writeErr(writeContext(st.ctx, st.io.Out, b))
		return err
	case clicore.ModeJSONL:
		return clicore.NewError(clicore.CodeUnsupportedFormat, "This command has no JSON Lines form. Use -o json.", "")
	}
	err := writeErr(table(st.io.Out))
	if err == nil {
		st.notices(meta)
	}
	return err
}

// notices tells a person of a partial result in table mode: the table alone would look complete. It goes to stderr, cleaned.
func (st *state) notices(meta clicore.Meta) {
	if meta.Coverage == "partial" {
		_, _ = io.WriteString(st.io.Err, "unravis: the result is partial.\n")
	}
	st.warnings(meta.Warnings, nil)
}

func (st *state) warnings(warnings []string, seen map[string]bool) {
	for _, w := range warnings {
		text := clicore.Printable(w)
		if seen != nil {
			if seen[text] {
				continue
			}
			seen[text] = true
		}
		_, _ = io.WriteString(st.io.Err, "unravis: "+text+"\n")
	}
}

// An arbitrary io.Writer cannot be interrupted, so its write must not hold the command's deadline.
func writeContext(ctx context.Context, w io.Writer, p []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		n, err := w.Write(p)
		if err == nil && n != len(p) {
			err = io.ErrShortWrite
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// writeErr maps a failed write. A reader that closed the pipe (EPIPE; ERROR_BROKEN_PIPE and ERROR_NO_DATA on Windows) stops the program
// quietly with the stopped code (Run writes no error text for it). Any other failure (a full disk, an I/O error) is reported.
func writeErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var no syscall.Errno
	if errors.As(err, &no) {
		if no == syscall.EPIPE || (runtime.GOOS == "windows" && (no == 109 || no == 232)) {
			return errOutputClosed
		}
	}
	return clicore.NewError(clicore.CodeInternal, "The result could not be written.", "")
}

var errOutputClosed = errors.New("the output was closed")

func fmtTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
