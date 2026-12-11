package cmdtree

import (
	"encoding/json"
	"io"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"api-audit-explorer/internal/capdata"
	"api-audit-explorer/internal/clicore"
)

// FlagInfo describes one option of a command, as `unravis help --json` prints it.
type FlagInfo struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Default string `json:"default,omitempty"`
	Usage   string `json:"usage"`
}

// CommandInfo describes one command of the live command tree, as `unravis help --json` prints it. It is read from Cobra at the moment
// it is asked for, so it cannot differ from what the command line really accepts.
type CommandInfo struct {
	// Path is the words that name the command, without the program name: "audit compare".
	Path  string `json:"path"`
	Use   string `json:"use"`
	Short string `json:"short"`
	// Op is the operation id of a command that writes a result ("audit.compare"); a command that only groups others, or prints help or a
	// shell script, has none.
	Op string `json:"op,omitempty"`
	// Group is true for a command that only holds others ("audit").
	Group bool `json:"group,omitempty"`
	// Online is true when the command needs the running app. Timeout is its default --timeout then, when it has its own.
	Online  bool   `json:"online"`
	Timeout string `json:"timeout,omitempty"`
	JSONL   bool   `json:"jsonl,omitempty"`
	// Required lists the options the command refuses to run without (a positional argument shows in Use).
	Required []string   `json:"required,omitempty"`
	Flags    []FlagInfo `json:"flags"`
}

func flagInfos(fs *pflag.FlagSet) []FlagInfo {
	out := []FlagInfo{}
	fs.VisitAll(func(f *pflag.Flag) {
		def := f.DefValue
		switch f.Value.Type() {
		case "bool", "stringArray":
			if def == "false" || def == "[]" {
				def = ""
			}
		}
		if def == "0" || def == "0s" {
			def = ""
		}
		out = append(out, FlagInfo{Name: f.Name, Type: f.Value.Type(), Default: def, Usage: f.Usage})
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// walkCommands visits every visible command of the tree except the root, in a stable order (sorted by path).
func walkCommands(root *cobra.Command) []CommandInfo {
	var out []CommandInfo
	var walk func(c *cobra.Command, path string)
	walk = func(c *cobra.Command, path string) {
		for _, sub := range c.Commands() {
			if sub.Hidden || sub.Name() == "help" {
				continue
			}
			p := strings.TrimSpace(path + " " + sub.Name())
			var subs int
			for _, s := range sub.Commands() {
				if !s.Hidden && s.Name() != "help" {
					subs++
				}
			}
			info := CommandInfo{Path: p, Use: sub.Use, Short: sub.Short, Op: sub.Annotations[opAnnotation],
				Group: subs > 0, Online: sub.Annotations[onlineAnnotation] == "1", Timeout: sub.Annotations[timeoutAnnotation],
				JSONL: sub.Annotations[jsonlAnnotation] == "1", Required: requiredOf(sub), Flags: flagInfos(sub.LocalFlags())}
			if info.Group {
				info.Op = "" // a group has no result of its own
			}
			out = append(out, info)
			walk(sub, p)
		}
	}
	walk(root, "")
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func newProbeState() *state {
	return &state{io: IO{Out: io.Discard, Err: io.Discard, Getenv: func(string) string { return "" }}}
}

// Commands lists every visible command of the command line, read from the live Cobra tree.
func Commands() []CommandInfo { return walkCommands(newProbeState().root()) }

// GlobalFlags lists the options every command takes.
func GlobalFlags() []FlagInfo { return flagInfos(newProbeState().root().PersistentFlags()) }

// helpData is the data of `unravis help --json`.
type helpData struct {
	GlobalFlags []FlagInfo    `json:"globalFlags"`
	Commands    []CommandInfo `json:"commands"`
}

// helpJSON answers `unravis help --json [command]`: the whole tree, or one command and the commands below it.
func (st *state) helpJSON(root, target *cobra.Command) error {
	data := helpData{GlobalFlags: flagInfos(root.PersistentFlags()), Commands: walkCommands(root)}
	if target != root {
		prefix := strings.TrimSpace(strings.TrimPrefix(target.CommandPath(), root.Name()))
		var keep []CommandInfo
		for _, c := range data.Commands {
			if c.Path == prefix || strings.HasPrefix(c.Path, prefix+" ") {
				keep = append(keep, c)
			}
		}
		data.Commands = keep
	}
	return st.emit("help", data, clicore.Meta{Coverage: "complete", Identifiers: "hidden"}, func(w io.Writer) error { return target.Help() })
}

// capabilitiesCmd is `unravis capabilities`: the generated manifest of what an AI client can use (MCP tools, commands, code mode).
func (st *state) capabilitiesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "capabilities",
		Short: "Print what an AI tool can use: the MCP tools, the commands and code mode",
		Long: "Prints the capability manifest: every MCP tool, command line command and code mode function with a one-line description, its arguments, " +
			"an example, what it refuses and what it needs (the app running, a case open). Without -o json it prints the short text for an AI client; " +
			"with -o json it prints the full manifest. It works without the app.",
		Example:     "  unravis capabilities\n  unravis capabilities -o json",
		Args:        cobra.NoArgs,
		Annotations: emitting("capabilities"),
		RunE: func(c *cobra.Command, args []string) error {
			return st.emit("capabilities", json.RawMessage(capdata.JSON()), clicore.Meta{Coverage: "complete", Identifiers: "hidden"}, func(w io.Writer) error {
				_, err := io.WriteString(w, capdata.LLMS())
				return err
			})
		},
	}
}

// requiredAnnotation lists, comma separated, the options a command refuses to run without. `help --json` prints them as Required, so an
// AI client knows which options it must give. A test (TestRequiredAnnotationsAreFlags) checks that each one is a real option.
const requiredAnnotation = "unravis.required"

func withRequired(ann map[string]string, flags ...string) map[string]string {
	ann[requiredAnnotation] = strings.Join(flags, ",")
	return ann
}

func requiredOf(c *cobra.Command) []string {
	if v := c.Annotations[requiredAnnotation]; v != "" {
		return strings.Split(v, ",")
	}
	return nil
}
