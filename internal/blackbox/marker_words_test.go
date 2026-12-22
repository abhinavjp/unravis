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
		{"throttled", "failing:sqlLog", "Held back: SQL Server error log. " + markerHeld["failing"]},
		{"throttled", "own-cpu:secretName", markerHeld["own-cpu"]},
		{"scheduled", "facts:3600", "Server details is read less often, by design (once an hour)."},
		// nothing from the host is ever repeated
		{"restart", "SECRET", ""},
		{"restart", "after-stop\n", ""},
		{"throttled", "SECRET:host", ""},
		{"scheduled", "SECRET:60", ""},
		{"scheduled", "facts:999999", ""},
		{"scheduled", "facts:0", ""},
		{"collect-recovered", "rounds=1 seconds=2 C:\\secret", ""},
		{"collect-still-failing", "password=hunter2", ""},
		{"file-missing", `C:\secret\file`, ""},
		{"unknown-kind", "after-stop", ""},
		{"resumed", "", ""},
	} {
		if got := MarkerWords(c.kind, c.detail); got != c.want {
			t.Errorf("MarkerWords(%q, %q) = %q, want %q", c.kind, c.detail, got, c.want)
		}
	}
}

// The words must stay the screen's words. Every fixed string here is looked for in the screen's source.
func TestMarkerWordsMatchScreen(t *testing.T) {
	var src strings.Builder
	for _, f := range []string{"blackboxHappened.ts", "blackboxSeries.ts"} {
		b, err := os.ReadFile("../../web/src/lib/" + f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	ts := strings.ReplaceAll(src.String(), `\u2019`, "\u2019")
	want := []string{markerMainReadings, markerHeldLimit, markerHeldReadCap, markerHeldMemory}
	for _, m := range []map[string]string{markerRestart, markerCause, markerParts} {
		for k, v := range m {
			want = append(want, v)
			if !regexp.MustCompile(`(^|[\s{,])'?` + regexp.QuoteMeta(k) + `'?:`).MatchString(ts) {
				t.Errorf("the screen has no key %q", k)
			}
		}
	}
	for _, v := range want {
		if !strings.Contains(ts, v) {
			t.Errorf("the screen does not say %q", v)
		}
	}
	// Every part the screen names, and every held reason, is known here too.
	for _, block := range []string{`const PART_NAMES[^{]*\{([^}]*)\}`, `export const GROUP_TITLES[^{]*\{([^}]*)\}`} {
		m := regexp.MustCompile(block).FindStringSubmatch(ts)
		if m == nil {
			t.Fatalf("no block %s", block)
		}
		for _, k := range regexp.MustCompile(`(\w+): ['"]`).FindAllStringSubmatch(m[1], -1) {
			if markerParts[k[1]] == "" {
				t.Errorf("part %q is named on the screen only", k[1])
			}
		}
	}
}
