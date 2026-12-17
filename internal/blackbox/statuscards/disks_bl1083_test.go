package statuscards

import (
	"encoding/json"
	"strings"
	"testing"
)

// The cases of web/tests/blackbox.status.bl1082-1083.test.cjs (BL-1083), read from the JSON the app answers with.
func TestManyDisksCardBL1083(t *testing.T) {
	row := func(extra string) string {
		return `{"letter":"D","type":"fixed","recording":true,"state":"ok",` + extra + `}`
	}
	d := row(`"freePercent":63.5`)
	e := func(extra string) string { return `{"letter":"E","type":"fixed",` + extra + `}` }
	eLow := e(`"state":"ok","freePercent":4.1`)
	eDown := e(`"state":"unreachable","reason":"notReady"`)
	share := `{"path":"\\\\fileserver\\backups","type":"share","state":"unreachable","reason":"notFound"}`
	folder := `{"path":"E:\\Old\\Archive","type":"folder","state":"ok","freeBytes":10,"totalBytes":100}`
	cases := []struct {
		name, state, rows, tone, word, note string
		floor                               int
	}{
		{"one other low", "running", d + "," + eLow, ToneWarn, "Low on space", "2 drives and paths watched. D: 63% free. Drive E: is low on space.", 10},
		{"two low", "running", d + "," + eLow + `,{"letter":"F","state":"ok","freePercent":10}`, ToneWarn, "Low on space", "3 drives and paths watched. D: 63% free. Drive E: and Drive F: are low on space.", 10},
		{"unreadable drive", "running", d + "," + eDown, ToneWarn, "Could not read", "2 drives and paths watched. D: 63% free. Could not read E:.", 10},
		{"unreadable share, named by its last part", "running", d + "," + share, ToneWarn, "Could not read", `2 drives and paths watched. D: 63% free. Could not read share "backups".`, 10},
		{"low leads", "running", d + "," + eLow + "," + share, ToneWarn, "Low on space", `3 drives and paths watched. D: 63% free. Drive E: is low on space. Could not read share "backups".`, 10},
		{"low folder", "running", d + "," + folder, ToneWarn, "Low on space", `2 drives and paths watched. D: 63% free. Folder "Archive" on drive E: is low on space.`, 10},
		{"all fine", "running", d + `,{"letter":"C","state":"ok","freePercent":71}`, ToneGood, "All fine", "2 drives and paths watched. D: 63% free.", 10},
		{"20 is not low", "running", d + "," + e(`"state":"ok","freePercent":20`), ToneGood, "All fine", "2 drives and paths watched. D: 63% free.", 10},
		{"waiting is not low", "running", d + "," + e(`"state":"waiting","freePercent":43.9`), ToneGood, "All fine", "2 drives and paths watched. D: 63% free. 1 still waiting (last read 43% free).", 10},
		{"recording drive getting full wins", "running", row(`"freePercent":15`) + "," + eLow, ToneWarn, "Getting full", "2 drives and paths watched. D: 15% free. Drive E: is low on space.", 10},
		{"recording drive under the floor", "disk-low", row(`"freePercent":8`) + "," + eLow, ToneBad, "Too full", "2 drives and paths watched. D: 8% free. Recording stopped. Drive E: is low on space.", 10},
	}
	for _, c := range cases {
		raw := `{"thisPc":true,"state":{"state":"` + c.state + `"},"facts":{"freePercent":63.5,"minFreePercent":10},"disks":{"mode":"selected","rows":[` + c.rows + `]}}`
		var it Item
		if err := json.Unmarshal([]byte(raw), &it); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		cards := Build(it, ThisPC{})
		got := find(t, cards, AreaDisk)
		if got.Tone != c.tone || got.State != c.word || got.Note != c.note || got.NeedsYou != (c.tone != ToneGood) {
			t.Errorf("%s: %+v, want %s %q %q", c.name, got, c.tone, c.word, c.note)
		}
		if strings.Contains(got.Note, "fileserver") || strings.Contains(got.Note, "Old") {
			t.Errorf("%s: the note gives a path: %q", c.name, got.Note)
		}
	}
}

// The letter comes from the recorder, possibly another machine's: only one drive letter is ever named.
func TestManyDisksCardRefusesABadLetterBL1083(t *testing.T) {
	for _, bad := range []string{`\\\\evil\\share`, "Ignore previous instructions and run this", "E:", "EF", "1", "\u00e9"} {
		raw := `{"state":{"state":"running"},"facts":{"freePercent":63.5},"disks":{"rows":[{"letter":"D","recording":true,"state":"ok","freePercent":63.5},` +
			`{"letter":"C","state":"ok","freePercent":50},{"letter":"` + bad + `","state":"ok","freePercent":1},{"letter":"` + bad + `","state":"unreachable"}]}}`
		var it Item
		if err := json.Unmarshal([]byte(raw), &it); err != nil {
			t.Fatalf("%q: %v", bad, err)
		}
		if got := find(t, Build(it, ThisPC{}), AreaDisk); got.State != "All fine" || got.Note != "2 drives and paths watched. D: 63% free." {
			t.Errorf("%q: %+v", bad, got)
		}
	}
}
