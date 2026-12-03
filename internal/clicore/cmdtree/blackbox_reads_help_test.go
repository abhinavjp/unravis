package cmdtree

import (
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// The owner rule of 2026-12-03: --help alone must be enough for an AI. Each Blackbox read has a short line, a long text with an Examples
// block, what the output means and the exit codes, and a usage line on every flag.
func TestBlackboxReadsHelpIsSelfDocumenting(t *testing.T) {
	for _, sp := range blackboxReadSpecs() {
		st := &state{}
		cmd := sp.command(st)
		if cmd.Short == "" {
			t.Errorf("%s: no short line", sp.op)
		}
		for _, want := range []string{"Examples:", "Output:", "Exit codes:", "unravis blackbox"} {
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
