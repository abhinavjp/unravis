package tracingview

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// GAP-09: the Go suspect rules and the screen's TypeScript rules give the same verdicts. testdata/suspects-golden.json holds made-up tracing
// answers (as the route writes them) and what the screen's rules said about each; web/tests/timelineE.suspectsParity.test.cjs keeps the file
// in step with the screen rules, and this test holds the Go rules to it.

// The file keeps every long string once, in texts, and a verdict that repeats once, in verdicts (see the Node test); expand reads them back.
type goldenFile struct {
	Catalogue json.RawMessage   `json:"catalogue"`
	Verdicts  []json.RawMessage `json:"verdicts"`
	Texts     []string          `json:"texts"`
	Cases     []struct {
		Name     string          `json:"name"`
		Raw      json.RawMessage `json:"raw"`
		Expected struct {
			Suspects    []int           `json:"suspects"`
			View        json.RawMessage `json:"view"`
			ViewAll     json.RawMessage `json:"viewAll"`
			AnyLaneRead bool            `json:"anyLaneRead"`
		} `json:"expected"`
	} `json:"cases"`
}

// generic round-trips a value through JSON so it compares like the golden file does.
func generic(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return decodeGeneric(t, raw)
}

// expand puts the long strings of the golden file back: "~7" is texts[7].
func (g goldenFile) expand(t *testing.T, v any) any {
	t.Helper()
	switch x := v.(type) {
	case string:
		if !strings.HasPrefix(x, "~") {
			return x
		}
		n, err := strconv.Atoi(x[1:])
		if err != nil || n < 0 || n >= len(g.Texts) {
			t.Fatalf("the golden file names a text that is not there: %q", x)
		}
		return g.Texts[n]
	case []any:
		for i := range x {
			x[i] = g.expand(t, x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = g.expand(t, x[k])
		}
	}
	return v
}

// expandRaw reads a case's raw answer back to plain JSON.
func (g goldenFile) expandRaw(t *testing.T, raw json.RawMessage) []byte {
	t.Helper()
	out, err := json.Marshal(g.expand(t, decodeGeneric(t, raw)))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// suspectsOf reads the verdicts a case lists, in order.
func (g goldenFile) suspectsOf(t *testing.T, at []int) any {
	t.Helper()
	list := make([]any, 0, len(at))
	for _, n := range at {
		if n < 0 || n >= len(g.Verdicts) {
			t.Fatalf("the golden file names a verdict that is not there: %d", n)
		}
		list = append(list, g.expand(t, decodeGeneric(t, g.Verdicts[n])))
	}
	return list
}

func decodeGeneric(t *testing.T, raw []byte) any {
	t.Helper()
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type verdict struct {
	ID         string        `json:"id"`
	Colour     string        `json:"colour"`
	Result     string        `json:"result"`
	Why        string        `json:"why"`
	Evidence   []evidenceRow `json:"evidence"`
	MomentSlot *int          `json:"momentSlot"`
	MomentLane *string       `json:"momentLane"`
	MomentWhat string        `json:"momentWhat"`
	Order      int           `json:"order"`
}

type evidenceRow struct {
	Role  string `json:"role"`
	Value string `json:"value"`
	Why   string `json:"why"`
}

// verdictsOf keeps what depends on the data; fixedOf keeps the text that is the same for every answer.
func verdictsOf(list []Suspect) []verdict {
	out := make([]verdict, 0, len(list))
	for _, s := range list {
		v := verdict{ID: s.ID, Colour: s.Colour, Result: s.Result, Why: s.Why, MomentSlot: s.MomentSlot, MomentLane: s.MomentLane, MomentWhat: s.MomentWhat, Order: s.Order, Evidence: []evidenceRow{}}
		for _, e := range s.Evidence {
			v.Evidence = append(v.Evidence, evidenceRow{Role: e.Role, Value: e.Value, Why: e.Why})
		}
		out = append(out, v)
	}
	return out
}

func fixedOf(list []Suspect) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		signals := [][]string{}
		for _, e := range s.Evidence {
			signals = append(signals, []string{e.Signal, e.Role})
		}
		out = append(out, map[string]any{"id": s.ID, "group": s.Group, "title": s.Title, "check": s.Check, "overturn": s.Overturn, "needs": s.Needs, "signals": signals})
	}
	return out
}

func idList(list []Suspect) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, s.ID)
	}
	return out
}

func viewOf(v View) map[string]any {
	return map[string]any{"total": v.Total, "counts": v.Counts, "pinned": idList(v.Pinned), "shown": idList(v.Shown), "green": idList(v.Green), "more": v.More, "anyRanked": v.AnyRanked}
}

func TestSuspectRulesMatchTheScreenRulesOnTheGoldenCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/suspects-golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g goldenFile
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Cases) < 60 {
		t.Fatalf("the golden file holds %d cases", len(g.Cases))
	}
	catalogue := decodeGeneric(t, g.Catalogue)
	for _, c := range g.Cases {
		var r Response
		if err := json.Unmarshal(g.expandRaw(t, c.Raw), &r); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		list := EvaluateSuspects(r)
		if got := generic(t, fixedOf(list)); !reflect.DeepEqual(got, catalogue) {
			t.Errorf("%s: the fixed text of the catalogue (titles, checks, signal labels) differs from the screen's", c.Name)
			continue
		}
		if got, want := generic(t, verdictsOf(list)), g.suspectsOf(t, c.Expected.Suspects); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the Go verdicts differ from the screen's: %s", c.Name, firstDiff(got, want))
			continue
		}
		if got, want := generic(t, viewOf(SuspectsView(list, false))), decodeGeneric(t, c.Expected.View); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the ranked list differs from the screen's", c.Name)
		}
		if got, want := generic(t, viewOf(SuspectsView(list, true))), decodeGeneric(t, c.Expected.ViewAll); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the full ranked list differs from the screen's", c.Name)
		}
		if AnyLaneRead(r) != c.Expected.AnyLaneRead {
			t.Errorf("%s: anyLaneRead differs", c.Name)
		}
	}
}

// firstDiff names the first suspect and field where two lists of verdicts differ, so a failure points at the sentence and not at a wall of JSON.
func firstDiff(got, want any) string {
	g, _ := got.([]any)
	w, _ := want.([]any)
	if len(g) != len(w) {
		return "different number of suspects"
	}
	for i := range g {
		if reflect.DeepEqual(g[i], w[i]) {
			continue
		}
		gm, _ := g[i].(map[string]any)
		wm, _ := w[i].(map[string]any)
		for k := range gm {
			if !reflect.DeepEqual(gm[k], wm[k]) {
				gj, _ := json.Marshal(gm[k])
				wj, _ := json.Marshal(wm[k])
				return gm["id"].(string) + "." + k + ": go " + string(gj) + " screen " + string(wj)
			}
		}
	}
	return "unknown"
}
