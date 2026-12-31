package blackbox

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestMarkerWords(t *testing.T) {
	for _, c := range []struct{ kind, detail, want string }{
		{"restart", "after-stop", "The earlier run had stopped cleanly. Nothing for you to do."},
		{"restart", "after-crash", "The earlier run did not stop cleanly (power cut or forced close)."},
		{"collect-still-failing", "code=disk-full rounds=1", "Latest cause: the drive is full. 1 round failed since the last note."},
		{"host-still-slow", "code=nope rounds=3", "3 rounds had no reading of this PC since the last note."},
		{"write-recovered", "rounds=11 seconds=3300", "It failed for 11 rounds over 55 min, then worked again."},
		{"host-recovered", "rounds=2 seconds=7200", "It was slow for 2 rounds over 2 h, then was back to normal."},
		{"recorder-crashed", "crashes=2 at=x", `2 crash files were saved in the "crash" folder inside the recordings folder. Keep it: it shows what the recorder was doing when it stopped.`},
		{"diag-log-resumed", "diag-log-ok", "The recorder can write to the file diagnostics.log in the recordings folder again."},
		{"throttled", "failing:sqlLog", "Held back: SQL Server error log. " + markerText.Held["failing"]},
		{"throttled", "own-cpu:secretName", markerText.Held["own-cpu"]},
		{"scheduled", "facts:3600", "Server details is read less often, by design (once an hour)."},
		{"diag-log-stopped", "diag-log-stuck", markerText.Text["diagStopped"]},
		{"throttled", "still-running:host", "Held back: Machine. The recorder held back this reading while the previous one was still running. Nothing for you to do."},
		{"recorder-crashed", "crashes=1 at=x", `A crash file was saved in the "crash" folder inside the recordings folder. Keep it: it shows what the recorder was doing when it stopped.`},
		{"housekeeping", "removed 144 file(s), 140 of them to keep 10% of the drive free, oldest first: bb-20261215-00.ndjson to bb-20261220-23.ndjson",
			"140 recording files were deleted to keep 10% of the drive free. Free some space on that drive to keep a longer history."},
		{"housekeeping", "removed 1 file(s), 1 of them to keep 5% of the drive free, oldest first: bb-20261215-00.ndjson to bb-20261215-00.ndjson",
			"1 recording file was deleted to keep 5% of the drive free. Free some space on that drive to keep a longer history."},
		// files that went for their age or the size limit are the normal routine: no sentence
		{"housekeeping", "removed 1 file(s), oldest first: bb-20261215-00.ndjson to bb-20261215-00.ndjson", ""},
		{"housekeeping", FloorHeldMessage, ""},
		// nothing from the host is ever repeated
		{"housekeeping", `removed 1 file(s), 1 of them to keep 5% of the drive free, oldest first: C:\SECRET to b`, ""},
		{"housekeeping", "removed 1 file(s), 1 of them to keep 5% of the drive free, oldest first: a to b SECRET", ""},
		{"restart", "SECRET", ""},
		{"restart", "after-stop\n", ""},
		{"throttled", "SECRET:host", ""},
		{"scheduled", "SECRET:60", ""},
		{"scheduled", "facts:999999", ""},
		{"scheduled", "facts:0", ""},
		{"collect-recovered", "rounds=1 seconds=2 SECRET", ""},
		{"collect-still-failing", "password=hunter2", ""},
		{"file-missing", `SECRET\file`, ""},
		{"unknown-kind", "after-stop", ""},
		{"resumed", "", ""},
	} {
		if got := MarkerWords(c.kind, c.detail); got != c.want {
			t.Errorf("MarkerWords(%q, %q) = %q, want %q", c.kind, c.detail, got, c.want)
		}
	}
}

// The words must stay the screen's words: every string in marker_words.json is looked for in the screen's source.
func TestMarkerWordsMatchScreen(t *testing.T) {
	happened, err := os.ReadFile("../../web/src/lib/blackboxHappened.ts")
	if err != nil {
		t.Fatal(err)
	}
	series, err := os.ReadFile("../../web/src/lib/blackboxSeries.ts")
	if err != nil {
		t.Fatal(err)
	}
	ts := strings.ReplaceAll(string(happened)+string(series), `\u2019`, "\u2019")
	// The screen builds the held sentences around a shared one.
	main := regexp.MustCompile(`const MAIN_READINGS = '([^']+)'`).FindStringSubmatch(ts)
	if main == nil {
		t.Fatal("no MAIN_READINGS on the screen")
	}
	ts = strings.ReplaceAll(ts, "' + MAIN_READINGS + '", main[1])
	for _, m := range []map[string]string{markerText.Restart, markerText.Cause, markerText.Held, markerText.Parts, markerText.Text} {
		for k, v := range m {
			if !strings.Contains(ts, v) {
				t.Errorf("%s: the screen does not say %q", k, v)
			}
		}
	}
	// Every restart, cause, part and held reason the screen names is known here too.
	for block, words := range map[string]map[string]string{
		`const RESTART_DETAIL[^{]*\{((?s).*?)\n\}`: markerText.Restart,
		`const FAILURE_CAUSE[^{]*\{((?s).*?)\n\}`:  markerText.Cause,
		`const PART_NAMES[^{]*\{((?s).*?)\n\}`:     markerText.Parts,
		`const GROUP_TITLES[^{]*\{((?s).*?)\n\}`:   markerText.Parts,
		`const HELD_REASONS[^=]*= \{((?s).*?)\n\}`: markerText.Held,
	} {
		m := regexp.MustCompile(block).FindStringSubmatch(ts)
		if m == nil {
			t.Fatalf("no block %s", block)
		}
		body := regexp.MustCompile(`\{ chip:[^}]*\}`).ReplaceAllString(m[1], "0")
		keys := regexp.MustCompile(`(?:^|[,{\n])\s*'?([A-Za-z][A-Za-z0-9-]*)'?:`).FindAllStringSubmatch(body, -1)
		if len(keys) == 0 {
			t.Fatalf("no keys in %s", block)
		}
		for _, k := range keys {
			if words[k[1]] == "" {
				t.Errorf("%q is named on the screen only", k[1])
			}
		}
	}
}
