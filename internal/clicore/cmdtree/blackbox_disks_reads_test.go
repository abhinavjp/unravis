package cmdtree

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// FID-22: 'blackbox disks' and 'blackbox disks plan' are self-documenting like every Blackbox read, and their tables say what they show.
func TestFID22DisksHelpIsSelfDocumenting(t *testing.T) {
	for _, sp := range blackboxDisksSpecs() {
		cmd := sp.command(&state{})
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
		from, to := strings.Index(cmd.Long, "Output:"), strings.Index(cmd.Long, "Exit codes:")
		if from < 0 || to < from {
			t.Fatalf("%s: no Output: text before the Exit codes:", sp.op)
		}
		for _, col := range bbdRowHeader {
			if sp.op == "blackbox.disks.get" && !strings.Contains(cmd.Long[from:to], col) {
				t.Errorf("%s: the column %q is not named in the Output text", sp.op, col)
			}
		}
	}
}

func TestFID22DisksPlanIsPlanOnlyAndSaysSo(t *testing.T) {
	data := json.RawMessage(`{"applied":false,"changed":true,"before":{"mode":"recording","letters":[],"shares":[]},
		"after":{"mode":"selected","letters":["E"],"shares":["\\\\fileserver\\backups"]},"saved":false,
		"addedLetters":["E"],"removedLetters":[],"addedShares":["\\\\fileserver\\backups"],"removedShares":[],"watching":3,"recordingDrive":"D",
		"paths":[{"path":"\\\\fileserver\\backups","type":"share","state":"waiting"}],"notes":["Saving restarts the recorder, so recording pauses for a few seconds."],
		"settings":{},"note":"x"}`)
	var b bytes.Buffer
	if err := blackboxDisksPlanTable(&b, data); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"Changes: watch letters E; watch \\\\fileserver\\backups", "Watching: 3", "waiting", "Nothing was written"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
}

func TestFID22DisksGetTableShowsWaitingAsWaiting(t *testing.T) {
	data := json.RawMessage(`{"saved":true,"selection":{"mode":"selected","letters":["E"],"shares":["\\\\fileserver\\backups"]},"recordingDrive":"D",
		"recorderTakesIt":true,"drives":[{"letter":"D","label":"Data","type":"fixed","pickable":true,"recording":true}],
		"disks":{"mode":"selected","rows":[{"path":"\\\\fileserver\\backups","type":"share","state":"waiting","freePercent":43.9,"lastGoodAt":"2026-12-06T09:56:15Z"},
		{"path":"\\\\old\\share","type":"share","state":"unreachable","reason":"notFound"}]},"note":"x"}`)
	var b bytes.Buffer
	if err := blackboxDisksGetTable(&b, data); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"Mode: selected", "Recording drive: D", "waiting", "43.9% free", "Windows says: notFound"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
}
