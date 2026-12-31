package cmdtree

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// The owner rule of 2026-12-03: --help alone must be enough for an AI. Each Servers read has a short line, a long text with an Examples
// block, what the output means and the exit codes, and a usage line on every flag.
func TestServersReadsHelpIsSelfDocumenting(t *testing.T) {
	for _, sp := range serversReadSpecs() {
		cmd := sp.command(&state{})
		if cmd.Short == "" {
			t.Errorf("%s: no short line", sp.op)
		}
		for _, want := range []string{"Examples:", "Output:", "Exit codes:", "unravis servers", "Read only"} {
			if !strings.Contains(cmd.Long, want) {
				t.Errorf("%s: the long help lacks %q", sp.op, want)
			}
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if strings.TrimSpace(f.Usage) == "" {
				t.Errorf("%s: flag --%s has no usage line", sp.op, f.Name)
			}
		})
	}
}

// Every word of every column header of a table has to be in the Output text of the --help of its verb, in capitals as the table prints
// it, so that the help and the headers cannot drift apart.
func TestServersReadsHelpNamesEveryColumn(t *testing.T) {
	headers := map[string][][]string{
		"servers.list":           {srvListHeader, srvFolderHeader},
		"servers.browse":         {srvFileHeader},
		"servers.plan":           {srvFileHeader, srvSkippedHeader},
		"servers.test":           {srvTestFolderHeader},
		"servers.audit.verify":   {srvAuditHeader},
		"servers.config.history": {srvHistoryHeader},
	}
	for _, sp := range serversReadSpecs() {
		long := sp.command(&state{}).Long
		from := strings.Index(long, "Output:")
		to := strings.Index(long, "Exit codes:")
		if from < 0 || to < from {
			t.Fatalf("%s: no Output: text before the Exit codes:", sp.op)
		}
		output := long[from:to]
		tables := headers[sp.op]
		if len(tables) == 0 {
			t.Fatalf("%s: no headers listed in this test", sp.op)
		}
		for _, header := range tables {
			for _, col := range header {
				for _, word := range strings.Fields(col) {
					if !regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(output) {
						t.Errorf("%s: the column %q (word %q) is not named in the Output text of --help", sp.op, col, word)
					}
				}
			}
		}
	}
}

// The help says that a plan too large for the limits is an answer with exit 0, and names the limits, so an AI does not take it for a failure.
func TestServersPlanHelpSaysTooLargeIsAnAnswer(t *testing.T) {
	long := serversPlanSpec.command(&state{}).Long
	for _, want := range []string{"fits false", "exit 0", "512 MiB", "4 GiB", "2000 files", "--since-hours", "--pattern"} {
		if !strings.Contains(long, want) {
			t.Errorf("the plan help lacks %q", want)
		}
	}
}
