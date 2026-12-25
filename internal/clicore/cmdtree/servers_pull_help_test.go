package cmdtree

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func pullSpecs() []readSpec {
	return []readSpec{serversPullSpec, serversPullsSpec, serversPullStatusSpec, serversPullDiscardSpec}
}

func pullCommands() map[string]string {
	st := &state{}
	return map[string]string{
		"servers.pull": st.pullCmd().Long, "servers.pulls": serversPullsSpec.command(st).Long,
		"servers.pull.status": serversPullStatusSpec.command(st).Long, "servers.pull.discard": st.pullDiscardCmd().Long,
	}
}

// --help alone must be enough for an AI: each verb has Examples, Output, Exit codes, the dry-run rule and a usage line on every flag.
func TestServersPullHelpIsSelfDocumenting(t *testing.T) {
	st := &state{}
	for name, long := range pullCommands() {
		for _, want := range []string{"Examples:", "Output:", "Exit codes:", "unravis servers"} {
			if !strings.Contains(long, want) {
				t.Errorf("%s: the long help lacks %q", name, want)
			}
		}
	}
	for _, c := range []interface{ Flags() *pflag.FlagSet }{st.pullCmd(), st.pullDiscardCmd(), serversPullsSpec.command(st), serversPullStatusSpec.command(st)} {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			if strings.TrimSpace(f.Usage) == "" {
				t.Errorf("flag --%s has no usage line", f.Name)
			}
		})
	}
}

// The help names the limits, the dry run, the stop-is-not-delete rule and the reach of the AI tools, so nobody has to guess.
func TestServersPullHelpSaysWhatItDoes(t *testing.T) {
	c := pullCommands()
	for _, want := range []string{"--yes", "dry run", "512 MiB", "4 GiB", "2000 files", "--resume", "--fresh", "--wait", "never changes", "actor cli", "only plan"} {
		if !strings.Contains(c["servers.pull"], want) {
			t.Errorf("the pull help lacks %q", want)
		}
	}
	for _, want := range []string{"does NOT delete", "stay on this PC", "--yes", "actor cli"} {
		if !strings.Contains(c["servers.pull.discard"], want) {
			t.Errorf("the pull-discard help lacks %q", want)
		}
	}
	if !strings.Contains(c["servers.pulls"], "in memory") {
		t.Errorf("the pulls help must say the list is in memory")
	}
}

// Every word of every column header has to be in the Output text of the --help of its verb.
func TestServersPullHelpNamesEveryColumn(t *testing.T) {
	headers := map[string][][]string{
		"servers.pull":         {pullFileHeader, srvSkippedHeader},
		"servers.pulls":        {pullListHeader},
		"servers.pull.status":  {pullFileHeader, srvSkippedHeader},
		"servers.pull.discard": {pullFileHeader, srvSkippedHeader},
	}
	for name, long := range pullCommands() {
		from := strings.Index(long, "Output:")
		to := strings.Index(long, "Exit codes:")
		if from < 0 || to < from {
			t.Fatalf("%s: no Output: text before the Exit codes:", name)
		}
		output := long[from:to]
		for _, header := range headers[name] {
			for _, col := range header {
				for _, word := range strings.Fields(col) {
					if !regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(output) {
						t.Errorf("%s: the column %q (word %q) is not named in the Output text of --help", name, col, word)
					}
				}
			}
		}
	}
}

// BL-830: the Servers screen's "Leave it out" for a file that is not plain text (a UTF-16 SQL Server ERRORLOG) has a CLI
// equivalent, and the help of the verbs that show such a failure says how to do it, so an AI never retries it for ever.
func TestBL830PullHelpSaysHowToLeaveAnUnreadableFileOut(t *testing.T) {
	c := pullCommands()
	for _, name := range []string{"servers.pull", "servers.pull.status"} {
		for _, want := range []string{"not plain text", "Leave it out", "--resume JOB", "--pattern", "already copied are kept"} {
			if !strings.Contains(c[name], want) {
				t.Errorf("%s: the help lacks %q", name, want)
			}
		}
	}
}
