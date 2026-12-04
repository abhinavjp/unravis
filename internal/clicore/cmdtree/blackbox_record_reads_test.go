package cmdtree

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// BBCK-7: the three verbs that say what the Blackbox can record and what it records now.
func bbrCommands() map[string]*cobra.Command {
	st := &state{}
	return map[string]*cobra.Command{
		"blackbox.items":       blackboxItemsSpec.command(st),
		"blackbox.record.get":  blackboxRecordGetSpec.command(st),
		"blackbox.record.plan": st.recordSetCmd(),
	}
}

// BBCK-7: each verb is self-documenting, as the owner rule of 2026-12-03 asks of every Blackbox read.
func TestBBCK7RecordHelpIsSelfDocumenting(t *testing.T) {
	for op, cmd := range bbrCommands() {
		if cmd.Short == "" {
			t.Errorf("%s: no short line", op)
		}
		for _, want := range []string{"Examples:", "Output:", "Exit codes:", "unravis blackbox"} {
			if !strings.Contains(cmd.Long, want) {
				t.Errorf("%s: the long help lacks %q", op, want)
			}
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if strings.TrimSpace(f.Usage) == "" {
				t.Errorf("%s: flag --%s has no usage line", op, f.Name)
			}
		})
	}
}

// BBCK-7: every word of every column header is named in the Output text of the --help of its verb.
func TestBBCK7RecordHelpNamesEveryColumn(t *testing.T) {
	headers := map[string][][]string{"blackbox.items": {bbPointHeader, bbItemHeader}}
	cmds := bbrCommands()
	for op, tables := range headers {
		long := cmds[op].Long
		from, to := strings.Index(long, "Output:"), strings.Index(long, "Exit codes:")
		if from < 0 || to < from {
			t.Fatalf("%s: no Output: text before the Exit codes:", op)
		}
		for _, header := range tables {
			for _, col := range header {
				for _, word := range strings.Fields(col) {
					if !regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).MatchString(long[from:to]) {
						t.Errorf("%s: the column %q (word %q) is not named in the Output text of --help", op, col, word)
					}
				}
			}
		}
	}
}

// BBCK-7: the plan table says what would change, and says that nothing was written.
func TestBBCK7RecordSetTableSaysNothingWasWritten(t *testing.T) {
	data := json.RawMessage(`{"area":"sql","applied":false,"changed":true,
		"before":{"startingPoint":"standard","basedOn":"standard","custom":false,"changes":0,"selected":["counters"]},
		"after":{"startingPoint":"custom","basedOn":"standard","custom":true,"changes":2,"selected":["counters","tempdb"]},
		"added":["tempdb"],"removed":["locks"],"settings":{},"customTicks":true,"note":"x"}`)
	var b bytes.Buffer
	if err := blackboxRecordSetTable(&b, data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Area: sql", "turn on tempdb; turn off locks", "Before: standard", "After: custom (2 ticks differ from standard)", "Nothing was written"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the plan table lacks %q:\n%s", want, b.String())
		}
	}
	if got := (bbrPlan{}).changes(); got != "nothing would change" {
		t.Errorf("an empty plan says %q", got)
	}
}

// BBCK-7: the items table puts the cost and the needs in plain words, one row per item.
func TestBBCK7ItemsTableShowsCostAndNeeds(t *testing.T) {
	data := json.RawMessage(`{"areas":[{"area":"sql","startingPoints":[{"id":"standard","label":"Standard","plain":"The usual set","itemIds":["counters","tempdb"]}],
		"groups":[],"items":[{"id":"tempdb","kind":"check","label":"Tempdb use","cost":"Medium","cadence":"every minute","needs":["counters"],"needsRight":"VIEW SERVER STATE"},
		{"id":"facts","kind":"always","label":"Facts","cost":"Light","cadence":"hourly"}]}],"note":"n"}`)
	var b bytes.Buffer
	if err := blackboxItemsTable(&b, data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Area: sql", "STARTING POINT", "standard", "Tempdb use", "Medium", "VIEW SERVER STATE", "always on"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the items table lacks %q:\n%s", want, b.String())
		}
	}
}
