package blackboxwords

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The golden file is written and checked by web/tests/blackbox.happened.words.test.cjs from the screen's own TypeScript, so a pass
// here means Go says what the screen says for the same answer.
func TestSentencesEqualTheScreens(t *testing.T) {
	raw, err := os.ReadFile("testdata/happened_golden.json") // winok: parsed as JSON, not compared byte for byte
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Aligned []struct {
			In   [3]float64 `json:"in"`
			Want [3]int64   `json:"want"`
		} `json:"aligned"`
		Cases []struct {
			Name        string          `json:"name"`
			FirstSample string          `json:"firstSample"`
			LastSample  string          `json:"lastSample"`
			Answer      Answer          `json:"answer"`
			Want        json.RawMessage `json:"want"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 30 || len(file.Aligned) == 0 {
		t.Fatalf("golden file is too small: %d cases, %d requests", len(file.Cases), len(file.Aligned))
	}
	for _, a := range file.Aligned {
		got := AlignedRequest(time.UnixMilli(int64(a.In[0])), time.UnixMilli(int64(a.In[1])), a.In[2])
		if have := [3]int64{got.Start.UnixMilli(), got.End.UnixMilli(), int64(got.Points)}; have != a.Want {
			t.Errorf("request %v = %v, the screen sends %v", a.In, have, a.Want)
		}
	}
	for _, c := range file.Cases {
		stamp := func(s string) *time.Time {
			if at, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return &at
			}
			return nil
		}
		var want, got any
		if err := json.Unmarshal(c.Want, &want); err != nil {
			t.Fatal(err)
		}
		// The command reads only NeededLines of an answer: every sentence must be the same without the others.
		cut := c.Answer
		keys := make([]string, len(cut.Lines))
		for i, l := range cut.Lines {
			keys[i] = l.Key
		}
		cut.Lines = nil
		for i, keep := range NeededLines(keys) {
			if keep {
				cut.Lines = append(cut.Lines, c.Answer.Lines[i])
			}
		}
		if !reflect.DeepEqual(Say(cut, stamp(c.FirstSample), stamp(c.LastSample)), Say(c.Answer, stamp(c.FirstSample), stamp(c.LastSample))) {
			t.Errorf("%s: the cut answer says something else", c.Name)
		}
		said, _ := json.Marshal(Say(c.Answer, stamp(c.FirstSample), stamp(c.LastSample)))
		if err := json.Unmarshal(said, &got); err != nil {
			t.Fatal(err)
		}
		diff(t, c.Name, got, want)
	}
}

func diff(t *testing.T, path string, got, want any) {
	t.Helper()
	switch w := want.(type) {
	case map[string]any:
		g, _ := got.(map[string]any)
		if len(g) != len(w) {
			t.Errorf("%s: fields %d, want %d", path, len(g), len(w))
		}
		for k, v := range w {
			diff(t, path+"."+k, g[k], v)
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			t.Errorf("%s: %d entries, want %d (%v)", path, len(g), len(w), got)
			return
		}
		for i, v := range w {
			diff(t, path+"."+string(rune('0'+i/100))+string(rune('0'+i/10%10))+string(rune('0'+i%10)), g[i], v)
		}
	default:
		if got != want {
			t.Errorf("%s:\n got  %q\n want %q", path, got, want)
		}
	}
}

func TestRecordedTextIsNotRepeated(t *testing.T) {
	var a Answer
	if err := json.Unmarshal([]byte(`{"start":"2026-01-02T10:00:00Z","end":"2026-01-02T11:00:00Z",
		"state":{"state":"stopped","label":"Stopped","detail":"\\planted\\tail"},
		"markers":[{"t":"2026-01-02T10:01:00Z","kind":"a-failed","detail":"planted-secret"},
			{"t":"2026-01-02T10:02:00Z","kind":"collect-still-failing","detail":"code=planted rounds=2 planted"},
			{"t":"2026-01-02T10:03:00Z","kind":"throttled","detail":"planted:planted"}],
		"dumps":[{"name":"C:\\planted\\a\udb40\udc41.dmp","target":"D:\\planted\\w.exe","size":1,"mtime":"2026-01-02T10:04:00Z"}]}`), &a); err != nil { // winok: planted text inside JSON, never opened as a path
		t.Fatal(err)
	}
	out, _ := json.Marshal(Say(a, nil, nil))
	if strings.Contains(string(out), "planted") || strings.ContainsRune(string(out), 0xE0041) {
		t.Fatalf("recorded text got through: %s", out)
	}
}

// BL-1351: history cut short by a nearly full drive says so in What happened; an ordinary removal has no sentence.
func TestSpaceRemovalSaysWhy(t *testing.T) {
	for detail, want := range map[string]string{
		"removed 144 file(s), 140 of them to keep 10% of the drive free, oldest first: bb-20261215-00.ndjson to bb-20261220-23.ndjson": "140 recording files were deleted to keep 10% of the drive free. Free some space on that drive to keep a longer history.",
		"removed 1 file(s), oldest first: bb-20261215-00.ndjson to bb-20261215-00.ndjson":                                              "",
	} {
		a := Answer{Start: "2026-12-20T10:00:00Z", End: "2026-12-20T11:00:00Z", Markers: []Marker{{T: "2026-12-20T10:05:00Z", Kind: "housekeeping", Detail: detail}}}
		got := Say(a, nil, nil)
		if len(got.Items) != 1 || got.Items[0].Title != "Old recordings were removed" || got.Items[0].Detail != want {
			t.Errorf("%q: %+v, want detail %q", detail, got.Items, want)
		}
	}
}
