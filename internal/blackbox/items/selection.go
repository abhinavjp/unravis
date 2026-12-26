package items

import (
	"fmt"
	"slices"

	"api-audit-explorer/internal/blackbox"
)

// selection.go is the Go port of the web model's selection rules (web/src/lib/blackboxChecks.ts: selectionFor, matchingSet,
// fromRecorderSettings and toRecorderSettings). Both ports are run on the same cases, testdata/selection-cases.json, so the page and
// the server read a saved blackbox.json the same way.

// Custom is the name shown when the ticks match none of the starting points.
const Custom = "custom"

// QueryTextSizes are the sizes of kept query text the picker offers; DefaultTextSize is used when none is saved.
var QueryTextSizes = []int{500, 1000, 2000, 4000}

// DefaultTextSize is the query text size used when none is saved or the saved one is not offered.
const DefaultTextSize = 1000

// QueryTextID is the id of the "keep query text" tick. It is a flag, not a check: whether text is kept is saved as sql.queryText.
const QueryTextID = "qtext"

// Selection is what is ticked in one area. Ticks has one entry for every choosable item.
type Selection struct {
	// BasedOn is the starting point the ticks are measured against.
	BasedOn string
	Ticks   map[string]bool
	// TextSize is the longest query text kept, read from the saved settings. Only the SQL area has it.
	TextSize int
	// WriteText says the request touched query text, so the patch writes sql.queryText (and the size when text is on). False leaves what
	// is saved alone, so a change that has nothing to do with query text never moves it.
	WriteText bool
	// ProcessScope is the Recorder area only: how much of the process list is recorded ("top5", "top10", "top20", "top50", "top100", "all"; empty or "top" reads as "top10"). It is not an
	// item, so no picker lists it; it is read from record.processScope and written back by the patch.
	ProcessScope string
}

// SelectionFor is a selection that is exactly a starting point. An unknown or empty one reads as the area's first.
func SelectionFor(a AreaCatalog, startingPoint string, textSize int) Selection {
	sp, ok := a.StartingPoint(startingPoint)
	if !ok {
		sp = a.StartingPoints[0]
	}
	on := map[string]bool{}
	for _, id := range sp.ItemIDs {
		on[id] = true
	}
	ticks := map[string]bool{}
	for _, i := range a.Choosable() {
		ticks[i.ID] = on[i.ID]
	}
	return Selection{BasedOn: sp.ID, Ticks: ticks, TextSize: textSize}
}

// MatchingSet is the starting point the ticks add up to, or "" when they match none.
func MatchingSet(a AreaCatalog, ticks map[string]bool) string {
	for _, s := range a.StartingPoints {
		same := true
		for _, i := range a.Choosable() {
			if ticks[i.ID] != slices.Contains(s.ItemIDs, i.ID) {
				same = false
				break
			}
		}
		if same {
			return s.ID
		}
	}
	return ""
}

// withTicks gives new ticks: a set they equal becomes the starting point they are measured against.
func (s Selection) withTicks(a AreaCatalog, ticks map[string]bool) Selection {
	if hit := MatchingSet(a, ticks); hit != "" {
		s.BasedOn = hit
	}
	s.Ticks = ticks
	return s
}

// Pick is the starting point shown: its id, or Custom when the ticks match none.
func (s Selection) Pick(a AreaCatalog) string {
	if hit := MatchingSet(a, s.Ticks); hit != "" {
		return hit
	}
	return Custom
}

// Changes is how many choosable items differ from the starting point the selection is measured against.
func (s Selection) Changes(a AreaCatalog) int {
	base, _ := a.StartingPoint(s.BasedOn)
	n := 0
	for _, i := range a.Choosable() {
		if s.Ticks[i.ID] != slices.Contains(base.ItemIDs, i.ID) {
			n++
		}
	}
	return n
}

// Ticked lists the ticked items in the catalog's own order.
func (s Selection) Ticked(a AreaCatalog) []string {
	out := []string{}
	for _, i := range a.Choosable() {
		if s.Ticks[i.ID] {
			out = append(out, i.ID)
		}
	}
	return out
}

// Counters is the parent tick of the Windows counters: none, some or all, and "n of 13".
type Counters struct {
	State string `json:"state"`
	On    int    `json:"on"`
	Total int    `json:"total"`
	Label string `json:"label"`
}

// CounterState counts the ticked Windows counters. Only the SQL area has any; the others get ok false.
func (s Selection) CounterState(a AreaCatalog) (Counters, bool) {
	total, on := 0, 0
	for _, i := range a.Items {
		if i.Kind == KindCounter {
			total++
			if s.Ticks[i.ID] {
				on++
			}
		}
	}
	if total == 0 {
		return Counters{}, false
	}
	state := "some"
	switch on {
	case 0:
		state = "none"
	case total:
		state = "all"
	}
	return Counters{State: state, On: on, Total: total, Label: fmt.Sprintf("%d of %d", on, total)}, true
}

// Needed finds the first tick whose needed item is not ticked, so the server can say "Label needs Other"; ok is false when every link holds.
func (s Selection) Needed(a AreaCatalog) (item, needs Item, ok bool) {
	for _, i := range a.Choosable() {
		if !s.Ticks[i.ID] {
			continue
		}
		for _, n := range i.Needs {
			if need, found := a.Find(n); found && need.Kind != KindAlways && !s.Ticks[n] {
				return i, need, true
			}
		}
	}
	return Item{}, Item{}, false
}

// With sets single ticks. An id that is not a choosable item of the area is an error naming it; an always-on id is one too, because it
// is not a choice.
func (s Selection) With(a AreaCatalog, ids []string, on bool) (Selection, error) {
	ticks := make(map[string]bool, len(s.Ticks))
	for k, v := range s.Ticks {
		ticks[k] = v
	}
	for _, id := range ids {
		item, ok := a.Find(id)
		if !ok {
			return s, fmt.Errorf("%q is not something this area can record", id)
		}
		if item.Kind == KindAlways {
			return s, fmt.Errorf("%q is always recorded, so it is not a choice", id)
		}
		ticks[id] = on
	}
	return s.withTicks(a, ticks), nil
}

// SelectionFromConfig is what the saved settings add up to (the Go port of fromRecorderSettings). Ids the catalog does not list are ignored.
func SelectionFromConfig(area string, cfg blackbox.Config) (Selection, error) {
	a, ok := ForArea(area)
	if !ok {
		return Selection{}, fmt.Errorf("%q is not an area", area)
	}
	switch area {
	case AreaRecorder:
		return recorderSelection(a, cfg), nil
	case AreaSQL:
		return sqlSelection(a, cfg), nil
	}
	var profile string
	override := map[string]*bool{}
	if area == AreaRedis && cfg.Redis != nil {
		profile = cfg.Redis.Profile
		override = map[string]*bool{"slowlog": cfg.Redis.Slowlog, "latency": cfg.Redis.Latency, "clients": cfg.Redis.Clients}
		if cfg.Redis.SlowArgs {
			t := true
			override["slowArgs"] = &t
		}
	}
	if area == AreaMongo && cfg.Mongo != nil {
		profile = cfg.Mongo.Profile
		override = map[string]*bool{"ops": cfg.Mongo.Ops, "slow": cfg.Mongo.Slow}
	}
	start := SelectionFor(a, profile, DefaultTextSize)
	ticks := cloneTicks(start.Ticks)
	for id, v := range override {
		if _, choosable := ticks[id]; choosable && v != nil {
			ticks[id] = *v
		}
	}
	return start.withTicks(a, ticks), nil
}

func cloneTicks(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func sqlSelection(a AreaCatalog, cfg blackbox.Config) Selection {
	var block blackbox.SQLSettings
	if cfg.SQL != nil {
		block = *cfg.SQL
	}
	textSize := DefaultTextSize
	if slices.Contains(QueryTextSizes, block.QueryTextMaxChars) {
		textSize = block.QueryTextMaxChars
	}
	start := SelectionFor(a, block.Profile, textSize)
	ticks := cloneTicks(start.Ticks)
	byRecorderID := map[string]string{}
	for _, i := range a.Items {
		if i.Kind == KindCheck {
			for _, r := range i.RecorderIDsOrSelf() {
				byRecorderID[r] = i.ID
			}
		}
	}
	if block.Checks != nil {
		for _, i := range a.Items {
			if i.Kind == KindCheck {
				ticks[i.ID] = false
			}
		}
	}
	for _, r := range append(slices.Clone(block.Checks), block.Extras...) {
		if id, ok := byRecorderID[r]; ok {
			ticks[id] = true
		}
	}
	counterOff := cfg.Collectors[sqlHostCollector].On != nil && !*cfg.Collectors[sqlHostCollector].On
	for _, i := range a.Items {
		if i.Kind != KindCounter {
			continue
		}
		if block.HostCounters != nil {
			ticks[i.ID] = slices.Contains(block.HostCounters, i.ID)
		}
		if counterOff {
			ticks[i.ID] = false
		}
	}
	ticks[QueryTextID] = block.QueryText && ticks["qhash"]
	return start.withTicks(a, ticks)
}

func recorderSelection(a AreaCatalog, cfg blackbox.Config) Selection {
	ticks := map[string]bool{}
	for _, i := range a.Choosable() {
		ticks[i.ID] = false
	}
	ticks["processes"] = cfg.Record.Processes
	ticks["logsCatalogue"] = cfg.Record.LogsCatalogue
	ticks["copyLogsOnSnapshot"] = cfg.Record.CopyLogsOnSnapshot
	for row, id := range recorderCollectors {
		on := cfg.Collectors[id].On
		if on == nil {
			ticks[row] = !defaultOffCollectors[id]
		} else {
			ticks[row] = *on
		}
	}
	triggers := cfg.AutoSnapshotOn()
	for row, trigger := range autoRows {
		ticks[row] = slices.Contains(triggers, trigger)
	}
	ticks["counters"] = cfg.Counters != nil && len(cfg.Counters.Extra) > 0
	sel := SelectionFor(a, "", DefaultTextSize).withTicks(a, ticks)
	sel.ProcessScope = cfg.Record.ProcessScopeName()
	return sel
}
