package cmdtree

import (
	"bufio"
	"io"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Self-documenting rule (owner, 2026-12-03): an AI must be able to learn every command from `--help` alone.
// Every visible command needs a Short line; a command that does work (a leaf) also needs an example; every flag needs a usage line.
// Gaps that existed before this rule are listed in testdata/help-debt.txt. The list may only shrink: a new gap fails, and a listed gap
// that is fixed must be removed from the list.

func helpGaps() []string {
	st := &state{io: IO{Out: io.Discard, Err: io.Discard, Getenv: func(string) string { return "" }}}
	root := st.root()
	var gaps []string
	var walk func(c *cobra.Command, path string)
	walk = func(c *cobra.Command, path string) {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" {
			return
		}
		if strings.TrimSpace(c.Short) == "" {
			gaps = append(gaps, path+" | no Short line")
		}
		leaf := !c.HasAvailableSubCommands()
		if leaf && c.Name() != "unravis" && strings.TrimSpace(c.Example) == "" && !strings.Contains(c.Long, "Example") {
			gaps = append(gaps, path+" | no example")
		}
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if !f.Hidden && strings.TrimSpace(f.Usage) == "" {
				gaps = append(gaps, path+" | flag --"+f.Name+" has no usage text")
			}
		})
		for _, sub := range c.Commands() {
			walk(sub, path+" "+sub.Name())
		}
	}
	walk(root, "unravis")
	sort.Strings(gaps)
	return gaps
}

func TestEveryCommandIsSelfDocumenting(t *testing.T) {
	debt := map[string]bool{}
	if f, err := os.Open("testdata/help-debt.txt"); err == nil {
		defer func() { _ = f.Close() }()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if l := strings.TrimSpace(sc.Text()); l != "" && !strings.HasPrefix(l, "#") {
				debt[l] = true
			}
		}
	}
	seen := map[string]bool{}
	for _, g := range helpGaps() {
		seen[g] = true
		if !debt[g] {
			t.Errorf("new help gap: %s\nFix the command's Short/Example/flag text (an AI reads only --help). Do not add it to testdata/help-debt.txt.", g)
		}
	}
	for g := range debt {
		if !seen[g] {
			t.Errorf("help-debt.txt lists a gap that is fixed or gone: %s (remove the line)", g)
		}
	}
}

func TestWriteHelpDebt(t *testing.T) {
	if os.Getenv("UNRAVIS_WRITE_HELP_DEBT") == "" {
		t.Skip("set UNRAVIS_WRITE_HELP_DEBT=1 to regenerate testdata/help-debt.txt (it must only shrink)")
	}
	body := "# Help gaps that existed when the self-documenting rule began. This list may only shrink.\n" + strings.Join(helpGaps(), "\n") + "\n"
	if err := os.WriteFile("testdata/help-debt.txt", []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
