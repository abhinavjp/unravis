package cmdtree

import (
	"regexp"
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

// Every word of every column header of a table has to be in the Output text of the --help of its verb, in capitals as the table prints
// it, so that the help and the headers cannot drift apart.
func TestBlackboxReadsHelpNamesEveryColumn(t *testing.T) {
	headers := map[string][][]string{
		"blackbox.status":      {bbStatusHeader, bbCardHeader},
		"blackbox.series":      {bbLineHeader, bbStretchHeader, bbGapHeader, bbCoverageHeader, bbTargetStateHeader, bbProcessHeader},
		"blackbox.facts":       {bbFactHeader, bbServiceHeader, bbCertHeader, bbChangeHeader},
		"blackbox.events":      {bbEventIDHeader, bbDumpHeader, bbGapHeader, bbMarkerHeader, bbBreakHeader, bbSlowHeader, bbSpikeHeader, bbMongoOpHeader},
		"blackbox.suspects":    {bbSuspectHeader, bbEvidenceHeader},
		"blackbox.iisroutes":   {bbIISRouteHeader},
		"blackbox.happened":    {bbHappenedHeader, bbHappenedEventHeader, bbHappenedCounterHeader},
		"blackbox.history":     {bbHistorySpanHeader, bbHistoryRowHeader},
		"blackbox.coverage":    {bbTypeHeader, bbWhyHeader},
		"blackbox.hostreading": {bbHostGapHeader},
		"blackbox.diagnostics": {bbDiagHeader},
	}
	for _, sp := range blackboxReadSpecs() {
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
					if word == "%" {
						continue
					}
					if !regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(output) {
						t.Errorf("%s: the column %q (word %q) is not named in the Output text of --help", sp.op, col, word)
					}
				}
			}
		}
	}
}

// BL-1074: the series help names the five recorder groups, in the long text and in the --group flag.
func TestBlackboxSeriesHelpNamesTheRecorderGroups(t *testing.T) {
	o := newOwner(t, nil)
	r := o.run("blackbox", "series", "--help")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, g := range []string{"redis", "mongo", "mongoOps", "sqlLog", "extraCounters"} {
		if strings.Count(r.out, g) < 2 {
			t.Errorf("series help names %s %d times, want it in the text and in the --group flag", g, strings.Count(r.out, g))
		}
	}
}
