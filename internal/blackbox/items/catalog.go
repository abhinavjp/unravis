// Package items is the one Go source of truth for "what the recorder can record" (BBCK-7): the catalog of every check, counter and
// switch with its plain words, and the rules that turn a tick list into the settings the recorder saves and back.
//
// The catalog is catalog.json, embedded as it is. The web picker, the CLI, the MCP tools and Code Mode all read these same bytes, so
// they cannot drift from each other. The web model (web/src/lib/blackboxChecks.ts) and selection.go are two ports of one set of rules;
// both are tested on the same cases (see testdata/selection-cases.json).
package items

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	_ "embed"
)

//go:embed catalog.json
var catalogJSON []byte

// The four areas, in the order the picker shows them.
const (
	AreaSQL      = "sql"
	AreaRedis    = "redis"
	AreaMongo    = "mongo"
	AreaRecorder = "recorder"
)

// Areas lists the area names.
func Areas() []string { return []string{AreaSQL, AreaRedis, AreaMongo, AreaRecorder} }

// Kinds of item. always: recorded on its own, no tick. counter: one Windows counter. check: one query or read. flag: a switch that is not a query.
const (
	KindAlways  = "always"
	KindCounter = "counter"
	KindCheck   = "check"
	KindFlag    = "flag"
)

// Cost words, lightest first.
const (
	CostLight   = "Light"
	CostMedium  = "Medium"
	CostHeavier = "Heavier"
)

// FigureDetail explains one recorded figure in plain words (BL-132).
type FigureDetail struct {
	What   string `json:"what"`
	Why    string `json:"why"`
	Watch  string `json:"watch"`
	Stored string `json:"stored"`
}

// Item is one row of the picker.
type Item struct {
	// ID is the id the recorder knows (a check kind, a sqlHost field name, a settings key) or the Record step's row id.
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Group string `json:"group"`
	Label string `json:"label"`
	Plain string `json:"plain"`
	Cost  string `json:"cost"`
	// Cadence is how often it runs, in words ("Every minute"). Empty when it is not a timed query.
	Cadence string   `json:"cadence"`
	Figures []string `json:"figures"`
	// Details explains each figure, in the order of Figures (one entry when the item lists no figures).
	Details []FigureDetail `json:"details"`
	// Needs lists the ids of the items this one cannot be recorded without.
	Needs []string `json:"needs"`
	// NeedsRight is the right the login must have ("View server state"). Empty when none.
	NeedsRight string `json:"needsRight"`
	// MergedNote is the sentence shown when several figures come from one query.
	MergedNote string `json:"mergedNote"`
	Tag        string `json:"tag"`
	// RecorderIDs are the recorder ids one tick stands for, when it is more than its own id.
	RecorderIDs []string `json:"recorderIds,omitempty"`
	// Collector is the recorder collector a Recorder row switches (for example "web.iislog"). Only Recorder rows carry one; an absent
	// collector entry in the saved settings is on, unless DefaultOff. Every door reads the row-to-collector map from here, never from its own list.
	Collector string `json:"collector,omitempty"`
	// DefaultOff marks a collector row the recorder leaves off until the saved settings name it on.
	DefaultOff bool `json:"defaultOff,omitempty"`
	// AutoTrigger is the automatic-snapshot trigger a Recorder row switches in "autoSnapshot" (one of blackbox.AutoTriggers).
	AutoTrigger string `json:"autoTrigger,omitempty"`
}

// StartingPoint is a named set of ticks (Standard, Everything, Deep, Recommended, Light).
type StartingPoint struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Plain string `json:"plain"`
	// ItemIDs are the choosable items that are on in this set. Always-on items are never listed.
	ItemIDs []string `json:"itemIds"`
}

// Group is a heading the items sit under.
type Group struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// AreaCatalog is everything one area offers.
type AreaCatalog struct {
	StartingPoints []StartingPoint `json:"startingPoints"`
	Groups         []Group         `json:"groups"`
	Items          []Item          `json:"items"`
}

// Catalog is the whole list, by area.
type Catalog struct {
	Areas map[string]AreaCatalog `json:"areas"`
}

var (
	parseOnce sync.Once
	parsed    Catalog
	parseErr  error
)

// Load returns the embedded catalog. It is read and checked once. A catalog that does not parse or validate is a build mistake the
// tests catch, so this panics rather than hand out a half-read list.
func Load() Catalog {
	parseOnce.Do(func() {
		dec := json.NewDecoder(bytes.NewReader(catalogJSON))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&parsed); err != nil {
			parseErr = fmt.Errorf("items catalog does not parse: %w", err)
			return
		}
		parseErr = Validate(parsed)
	})
	if parseErr != nil {
		panic(parseErr)
	}
	return parsed
}

// ForArea returns one area's catalog, or false for a name that is not an area.
func ForArea(area string) (AreaCatalog, bool) {
	a, ok := Load().Areas[area]
	return a, ok
}

// JSON returns the catalog file exactly as embedded: the bytes GET /api/blackbox/items serves.
func JSON() []byte { return bytes.Clone(catalogJSON) }

// AreaJSON returns the catalog narrowed to one area, in the same shape ({"areas":{"sql":...}}). The area's object is the file's own bytes.
func AreaJSON(area string) ([]byte, bool) {
	var raw struct {
		Areas map[string]json.RawMessage `json:"areas"`
	}
	if err := json.Unmarshal(catalogJSON, &raw); err != nil {
		return nil, false
	}
	one, ok := raw.Areas[area]
	if !ok {
		return nil, false
	}
	var b bytes.Buffer
	b.WriteString(`{"areas":{`)
	key, _ := json.Marshal(area)
	b.Write(key)
	b.WriteByte(':')
	b.Write(one)
	b.WriteString("}}")
	return b.Bytes(), true
}

// Find returns the item with this id.
func (a AreaCatalog) Find(id string) (Item, bool) {
	for _, i := range a.Items {
		if i.ID == id {
			return i, true
		}
	}
	return Item{}, false
}

// Choosable are the items a person can tick: everything except the always-on ones.
func (a AreaCatalog) Choosable() []Item {
	var out []Item
	for _, i := range a.Items {
		if i.Kind != KindAlways {
			out = append(out, i)
		}
	}
	return out
}

// StartingPoint returns the starting point with this id.
func (a AreaCatalog) StartingPoint(id string) (StartingPoint, bool) {
	for _, s := range a.StartingPoints {
		if s.ID == id {
			return s, true
		}
	}
	return StartingPoint{}, false
}

// RecorderIDsOrSelf are the recorder ids one tick stands for: its own list, or just its own id.
func (i Item) RecorderIDsOrSelf() []string {
	if len(i.RecorderIDs) > 0 {
		return i.RecorderIDs
	}
	return []string{i.ID}
}

// Validate checks a catalog for the mistakes that would break a picker: a missing area, a repeated id, a group, need or starting
// point item that does not exist, an unknown kind or cost. It does not know the recorder; the tests compare with the recorder.
func Validate(c Catalog) error {
	for _, name := range Areas() {
		a, ok := c.Areas[name]
		if !ok {
			return fmt.Errorf("area %q is missing", name)
		}
		if err := validateArea(name, a); err != nil {
			return err
		}
	}
	for name := range c.Areas {
		if !slices.Contains(Areas(), name) {
			return fmt.Errorf("area %q is not one of %v", name, Areas())
		}
	}
	return nil
}

func validateArea(name string, a AreaCatalog) error {
	if len(a.StartingPoints) == 0 {
		return fmt.Errorf("%s: no starting points", name)
	}
	groups := map[string]bool{}
	for _, g := range a.Groups {
		if g.ID == "" || groups[g.ID] {
			return fmt.Errorf("%s: group id %q is empty or repeated", name, g.ID)
		}
		groups[g.ID] = true
	}
	ids := map[string]Item{}
	for _, i := range a.Items {
		if i.ID == "" {
			return fmt.Errorf("%s: an item has no id", name)
		}
		if _, dup := ids[i.ID]; dup {
			return fmt.Errorf("%s: item id %q is repeated", name, i.ID)
		}
		ids[i.ID] = i
		if !slices.Contains([]string{KindAlways, KindCounter, KindCheck, KindFlag}, i.Kind) {
			return fmt.Errorf("%s: item %q has unknown kind %q", name, i.ID, i.Kind)
		}
		if !slices.Contains([]string{CostLight, CostMedium, CostHeavier}, i.Cost) {
			return fmt.Errorf("%s: item %q has unknown cost %q", name, i.ID, i.Cost)
		}
		if i.Group != "" && !groups[i.Group] {
			return fmt.Errorf("%s: item %q sits in group %q, which does not exist", name, i.ID, i.Group)
		}
		if i.Label == "" || i.Plain == "" {
			return fmt.Errorf("%s: item %q has no label or no plain words", name, i.ID)
		}
		if i.Collector != "" && name != AreaRecorder {
			return fmt.Errorf("%s: item %q names collector %q, but only Recorder rows switch a collector", name, i.ID, i.Collector)
		}
	}
	for _, i := range a.Items {
		for _, n := range i.Needs {
			if n == i.ID || ids[n].ID == "" {
				return fmt.Errorf("%s: item %q needs %q, which is not another item", name, i.ID, n)
			}
		}
	}
	seen := map[string]bool{}
	for _, s := range a.StartingPoints {
		if s.ID == "" || seen[s.ID] {
			return fmt.Errorf("%s: starting point id %q is empty or repeated", name, s.ID)
		}
		seen[s.ID] = true
		for _, id := range s.ItemIDs {
			it, ok := ids[id]
			if !ok || it.Kind == KindAlways {
				return fmt.Errorf("%s: starting point %q lists %q, which is not a choosable item", name, s.ID, id)
			}
		}
	}
	return nil
}
