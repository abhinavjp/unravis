package items

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

type sharedCases struct {
	FromSettings []struct {
		Name   string          `json:"name"`
		Area   string          `json:"area"`
		Saved  json.RawMessage `json:"saved"`
		Expect struct {
			BasedOn  string   `json:"basedOn"`
			Ticked   []string `json:"ticked"`
			TextSize int      `json:"textSize"`
		} `json:"expect"`
	} `json:"fromSettings"`
	ToSettings []struct {
		Name    string         `json:"name"`
		Area    string         `json:"area"`
		BasedOn string         `json:"basedOn"`
		Ticked  []string       `json:"ticked"`
		Expect  map[string]any `json:"expect"`
	} `json:"toSettings"`
}

func loadShared(t *testing.T) sharedCases {
	t.Helper()
	b, err := os.ReadFile("testdata/selection-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c sharedCases
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func sorted(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	return out
}

// BBCK-7: the Go port reads a saved blackbox.json the way the web model does. The cases are the web test's (see
// web/tests/blackbox.checks.shared.test.cjs, which proves the file still says what the web model does).
func TestBBCK7SelectionFromConfigMatchesWebModel(t *testing.T) {
	for _, c := range loadShared(t).FromSettings {
		t.Run(c.Name, func(t *testing.T) {
			cfg := blackbox.Default()
			if len(c.Saved) > 0 {
				if err := json.Unmarshal(c.Saved, &cfg); err != nil {
					t.Skipf("the web case has a shape Go cannot even read (%v): the loader refuses such a file anyway", err)
				}
			}
			sel, err := SelectionFromConfig(c.Area, cfg)
			if err != nil {
				t.Fatal(err)
			}
			a, _ := ForArea(c.Area)
			if sel.BasedOn != c.Expect.BasedOn || !reflect.DeepEqual(sorted(sel.Ticked(a)), c.Expect.Ticked) {
				t.Errorf("basedOn %s ticked %v; web says basedOn %s ticked %v", sel.BasedOn, sorted(sel.Ticked(a)), c.Expect.BasedOn, c.Expect.Ticked)
			}
			if c.Area == AreaSQL && sel.TextSize != c.Expect.TextSize {
				t.Errorf("text size %d, web says %d", sel.TextSize, c.Expect.TextSize)
			}
		})
	}
}

// BBCK-7: the Go patch is what the web model's toRecorderSettings gives, except that the server never writes sql.queryText.
func TestBBCK7ConfigPatchMatchesWebModel(t *testing.T) {
	for _, c := range loadShared(t).ToSettings {
		t.Run(c.Name, func(t *testing.T) {
			a, _ := ForArea(c.Area)
			ticks := map[string]bool{}
			for _, i := range a.Choosable() {
				ticks[i.ID] = false
			}
			for _, id := range c.Ticked {
				ticks[id] = true
			}
			p, err := ConfigPatchFromSelection(c.Area, Selection{BasedOn: c.BasedOn, Ticks: ticks, TextSize: 1000})
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]any{}
			for k, v := range c.Expect {
				if k != "queryText" && k != "queryTextMaxChars" {
					want[k] = v
				}
			}
			got := map[string]any{}
			b, _ := json.Marshal(p.Settings())
			_ = json.Unmarshal(b, &got)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Go writes %v; the web model writes %v", got, want)
			}
		})
	}
}

// What a patch writes reads back as the same ticks, for every case the web model writes.
func TestBBCK7PatchReadsBackAsTheSameTicks(t *testing.T) {
	for _, c := range loadShared(t).ToSettings {
		t.Run(c.Name, func(t *testing.T) {
			a, _ := ForArea(c.Area)
			ticks := map[string]bool{}
			for _, i := range a.Choosable() {
				ticks[i.ID] = false
			}
			for _, id := range c.Ticked {
				if id != QueryTextID {
					ticks[id] = true
				}
			}
			p, _ := ConfigPatchFromSelection(c.Area, Selection{BasedOn: c.BasedOn, Ticks: ticks})
			cfg := blackbox.Default()
			cfg.Name = "test-server"
			// A folder and log folder that are real absolute paths on any OS (Default() holds Windows-only paths).
			cfg.Folder = filepath.Join(t.TempDir(), "UnravisBlackbox")
			cfg.LogPaths = []string{t.TempDir()}
			p.Apply(&cfg)
			if err := cfg.Validate(); err != nil {
				t.Fatalf("what the patch writes is refused by the settings check: %v", err)
			}
			sel, err := SelectionFromConfig(c.Area, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(sel.Ticks, ticks) {
				t.Errorf("wrote %v, read back %v", ticks, sel.Ticks)
			}
		})
	}
}

func TestBBCK7ApplyNeverTouchesQueryTextAndKeepsTheOriginal(t *testing.T) {
	orig := blackbox.Default()
	orig.SQL = &blackbox.SQLSettings{Profile: "deep", QueryText: true, QueryTextMaxChars: 2000, Extras: []string{"locks"}}
	orig.Collectors = map[string]blackbox.CollectorSetting{"sql.host": {On: new(bool)}}
	cfg := orig // a shallow copy, as the server takes it from the settings it just read
	a, _ := ForArea(AreaSQL)
	sel := SelectionFor(a, "standard", DefaultTextSize)
	p, err := ConfigPatchFromSelection(AreaSQL, sel)
	if err != nil {
		t.Fatal(err)
	}
	p.Apply(&cfg)
	if cfg.SQL.Profile != "standard" || cfg.SQL.Extras != nil || cfg.SQL.Checks != nil || cfg.SQL.HostCounters != nil {
		t.Errorf("Standard should write the profile and clear the lists: %+v", *cfg.SQL)
	}
	if !cfg.SQL.QueryText || cfg.SQL.QueryTextMaxChars != 2000 {
		t.Errorf("query text was touched: %+v", *cfg.SQL)
	}
	if cfg.Collectors != nil {
		t.Errorf("asking for counters should lift the saved sql.host off: %v", cfg.Collectors)
	}
	if orig.SQL.Profile != "deep" || len(orig.SQL.Extras) != 1 || orig.Collectors["sql.host"].On == nil {
		t.Errorf("Apply changed the value it was copied from: %+v %+v", *orig.SQL, orig.Collectors)
	}
}

func TestBBCK7SelectionHelpers(t *testing.T) {
	a, _ := ForArea(AreaSQL)
	sel := SelectionFor(a, "everything", DefaultTextSize)
	if sel.Pick(a) != "everything" || sel.Changes(a) != 0 {
		t.Fatalf("a starting point should read as itself with no changes: %s %d", sel.Pick(a), sel.Changes(a))
	}
	counters, ok := sel.CounterState(a)
	if !ok || counters.Label != "13 of 13" || counters.State != "all" {
		t.Errorf("counters %+v", counters)
	}
	sel, err := sel.With(a, []string{"latches"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if sel.Pick(a) != Custom || sel.Changes(a) != 1 || sel.BasedOn != "everything" {
		t.Errorf("one change should read Custom, based on Everything, 1 change: %s %s %d", sel.Pick(a), sel.BasedOn, sel.Changes(a))
	}
	if _, err := sel.With(a, []string{"nosuch"}, true); err == nil {
		t.Error("an unknown id was accepted")
	}
	if _, err := sel.With(a, []string{"requests"}, false); err == nil {
		t.Error("an always-on id was accepted")
	}
	sel, _ = sel.With(a, []string{"qtext"}, true)
	if item, need, found := sel.Needed(a); !found || item.ID != "qtext" || need.ID != "qhash" {
		t.Errorf("qtext without qhash should name qtext needing qhash: %v %v %v", item.ID, need.ID, found)
	}
	redis, _ := ForArea(AreaRedis)
	if _, ok := SelectionFor(redis, "standard", 0).CounterState(redis); ok {
		t.Error("Redis has no counters")
	}
	if _, err := SelectionFromConfig("nosuch", blackbox.Default()); err == nil {
		t.Error("an unknown area was accepted")
	}
	if _, err := ConfigPatchFromSelection("nosuch", sel); err == nil {
		t.Error("an unknown area was accepted")
	}
}

// FID-10: a request that touches query text writes sql.queryText and the size, and keeps the person's own base.
func TestFID10TextKeepsTheBaseAndWritesTheFlag(t *testing.T) {
	a, _ := ForArea(AreaSQL)
	sel := SelectionFor(a, "standard", DefaultTextSize)
	sel, err := sel.With(a, []string{"qhash", QueryTextID}, true)
	if err != nil {
		t.Fatal(err)
	}
	sel.TextSize, sel.WriteText = 2000, true
	p, err := ConfigPatchFromSelection(AreaSQL, sel)
	if err != nil {
		t.Fatal(err)
	}
	if p.Profile != "standard" || !p.Custom || len(p.Checks) == 0 || p.QueryText == nil || !*p.QueryText || p.TextSize != 2000 {
		t.Fatalf("patch = %+v", p)
	}
	if got := p.Settings(); got["profile"] != "standard" || got["queryText"] != true || got["queryTextMaxChars"] != 2000 || got["checks"] == nil {
		t.Errorf("settings = %v", got)
	}
	cfg := blackbox.Default()
	p.Apply(&cfg)
	if on, n := cfg.SQLQueryText(); !on || n != 2000 {
		t.Errorf("SQLQueryText = %v, %d", on, n)
	}
	if cfg.SQL.Profile != "standard" || cfg.SQL.Checks == nil {
		t.Errorf("the base moved: %+v", *cfg.SQL)
	}

	// Unticking writes false and leaves the base and the size alone.
	off := sel
	off.Ticks = cloneTicks(sel.Ticks)
	off.Ticks[QueryTextID] = false
	p, _ = ConfigPatchFromSelection(AreaSQL, off)
	if p.QueryText == nil || *p.QueryText || p.Settings()["queryText"] != false {
		t.Fatalf("untick patch = %+v", p)
	}
	p.Apply(&cfg)
	if cfg.SQL.QueryText || cfg.SQL.QueryTextMaxChars != 2000 || cfg.SQL.Profile != "standard" {
		t.Errorf("after the untick: %+v", *cfg.SQL)
	}
	if on, _ := cfg.SQLQueryText(); on {
		t.Error("text is still kept")
	}
}

func TestFID10DeepAndUntouchedSelectionsBehaveAsBefore(t *testing.T) {
	a, _ := ForArea(AreaSQL)
	deep := SelectionFor(a, "deep", DefaultTextSize)
	deep.Ticks[QueryTextID], deep.WriteText = true, true
	p, _ := ConfigPatchFromSelection(AreaSQL, deep)
	if p.Profile != "deep" || p.Custom || p.QueryText == nil || !*p.QueryText || p.TextSize != DefaultTextSize {
		t.Fatalf("deep patch = %+v", p)
	}
	// Without WriteText the key is not in the patch, so the saved flag stays as it is.
	p, _ = ConfigPatchFromSelection(AreaSQL, SelectionFor(a, "standard", DefaultTextSize))
	if p.QueryText != nil || p.TextSize != 0 {
		t.Errorf("an untouched selection wrote query text: %+v", p)
	}
	if _, has := p.Settings()["queryText"]; has {
		t.Error("settings name queryText for an untouched selection")
	}
}
