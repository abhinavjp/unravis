package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"api-audit-explorer/internal/blackbox"
)

// BBCK-7: three Blackbox tools that say what the recorder on this PC can record and what it records now (blackbox_list_items,
// blackbox_get_record), and plan a change to it (blackbox_set_record). They are the MCP twins of the Blackbox page's "what to record"
// picker and of the routes GET /blackbox/items, GET /blackbox/this-pc/record and POST /blackbox/this-pc/record/plan.
//
// blackbox_set_record WRITES NOTHING. BBM-1 keeps every change to the recorder's settings in the app window (the owner's rule: a Blackbox
// write is never started by a tool), so the tool calls the plan route, which reads the saved settings and answers what a request would
// change. The person applies it in the app. All three go through the Blackbox tools' own limits (one call at a time, six a minute,
// refused on a scoped bridge) and through an allow-list of three operations, like blackbox.go.

const bbrIDMax = 40

// bbrQueryTextRefused is what a tool says to a request that would switch query text on. The text can show what people searched for or
// typed, so only a person who confirms it may switch it on: in the Unravis window, or on the command line. Fixed words.
const bbrQueryTextRefused = "Keeping query text can only be switched on in the Unravis window or the command line, where a person confirms it."

// bbrQueryTextConfirm is what the command line is told when it ticks query text without --confirm-query-text. Fixed words.
const bbrQueryTextConfirm = "Keeping query text needs your confirmation: it can show what people searched for or typed. Add --confirm-query-text to say you have read that, and see what it would do."

// bbrTextOld is the sentence the dashboard sends for a recorder that keeps query text only on the Deep base (a 409 with the reason
// recorder-too-old). It is matched whole so the tool can answer with its own copy of the words.
const bbrTextOld = "Update the Blackbox on this PC first. Older recorders keep query text only on the Deep base."

// bbrScopeWords is the plain cost of the "all" process scope, the same words every door shows (internal/blackbox ProcessScopeCostWords; a test keeps them equal).
// bbrScopeValues are the process list levels the recorder reads (internal/blackbox ProcessScopeLevels, plus the legacy top; a test keeps them equal).
var bbrScopeValues = []string{"top5", "top10", "top20", "top50", "top100", "all", "top"}

const bbrScopeWords = "Every process records every program on the server (up to 600 a reading) with its id and start time, instead of the busiest 10 by processor and the 5 largest by memory. " +
	"It costs disk space, not processor: about 85 KB a reading instead of 2 KB, which is about 490 MB a day instead of 14 MB for the process list " +
	"(measured on a PC with about 650 programs, one reading every 15 seconds). With the default 2 GB history limit that keeps about 4 days of history instead of 7. " +
	"The default, top10, is light."

// bbrScopeOld is the sentence the dashboard sends for a recorder that cannot record every process (a 409 with the reason recorder-too-old).
const bbrScopeOld = "Update the Blackbox on this PC first. Older recorders cannot record every process."

// bbrIISLogOld is the sentence the dashboard sends for a recorder older than the IIS request log setting (same reason).
const bbrIISLogOld = "Update the Blackbox on this PC first. Older recorders cannot switch IIS request logs off."

// bbrTextSizes are the sizes of kept query text the dashboard accepts (internal/blackbox/items QueryTextSizes).
var bbrTextSizes = []int{500, 1000, 2000, 4000}

// personConfirmKey marks a context as one that belongs to a person's own command line. Only the command line's backend sets it; the
// MCP server and Code Mode never do, so for them a tick of query text is always refused.
type personConfirmKey struct{}

// WithPersonConfirm marks ctx as coming from a person's own command line, which may tick query text when the person confirms it.
func WithPersonConfirm(ctx context.Context) context.Context {
	return context.WithValue(ctx, personConfirmKey{}, true)
}

func personConfirmed(ctx context.Context) bool {
	ok, _ := ctx.Value(personConfirmKey{}).(bool)
	return ok
}

// bbrAreas are the four areas of the catalog (internal/blackbox/items). A test keeps this list equal to items.Areas().
var bbrAreas = []string{"sql", "redis", "mongo", "recorder"}

// bbrIDPattern is the shape of every id in the catalog: letters and digits, starting with a letter. Checked before any request is built.
var bbrIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,39}$`)

const (
	bbrMaxIDs   = 60  // ticked or unticked ids in one request
	bbrMaxItems = 100 // items shown per area
	bbrMaxOther = 20  // starting points and groups per area
)

type bbrOp int

const (
	bbrOpItems bbrOp = iota + 1
	bbrOpGet
	bbrOpPlan
)

// bbrAreaUse says how an operation takes the area: in the query, optional or required, or not at all (the plan carries it in its body).
type bbrAreaUse int

const (
	bbrAreaNone bbrAreaUse = iota
	bbrAreaOptional
	bbrAreaRequired
)

type bbrRouteSpec struct {
	method, suffix string
	area           bbrAreaUse
}

// bbrOps is the route allow-list for the record tools.
var bbrOps = map[bbrOp]bbrRouteSpec{
	bbrOpItems: {http.MethodGet, "/items", bbrAreaOptional},
	bbrOpGet:   {http.MethodGet, "/this-pc/record", bbrAreaRequired},
	bbrOpPlan:  {http.MethodPost, "/this-pc/record/plan", bbrAreaNone},
}

func bbrArea(area string) error {
	if !slices.Contains(bbrAreas, area) {
		return coded(CodeInvalidArguments, "area must be one of: "+strings.Join(bbrAreas, ", "))
	}
	return nil
}

// bbrPath builds the exact request target of an operation. The area is checked first; the target is built with net/url and parsed back,
// and must come out as meant: the fixed path, and a query with the one key area (or none), no fragment and no host.
func bbrPath(op bbrOp, area string) (string, error) {
	spec, ok := bbrOps[op]
	if !ok {
		return "", coded(CodeInternal, "Blackbox operation is not allowed")
	}
	return blackboxLocalPath(spec, area)
}

func blackboxLocalPath(spec bbrRouteSpec, area string) (string, error) {
	switch {
	case spec.area == bbrAreaNone && area != "", spec.area == bbrAreaRequired && area == "":
		return "", coded(CodeInternal, "Blackbox operation is not allowed")
	case area != "":
		if err := bbrArea(area); err != nil {
			return "", err
		}
	}
	// Written in two parts, like bbPath: internal/clicore/cmdtree scans this package for whole "/api/..." literals.
	want := "/api" + "/blackbox" + spec.suffix
	u := url.URL{Path: want}
	if area != "" {
		u.RawQuery = url.Values{"area": {area}}.Encode()
	}
	back, err := url.Parse(u.String())
	if err != nil || back.Path != want || back.Fragment != "" || back.Opaque != "" || back.Host != "" || len(back.Query()) > 1 || back.Query().Get("area") != area {
		return "", coded(CodeInternal, "Blackbox operation is not allowed")
	}
	return u.String(), nil
}

// bbrRequest is the one way these tools reach the dashboard. out must be an MCP-owned struct.
func (b *Bridge) bbrRequest(ctx context.Context, op bbrOp, area string, input, out any) error {
	if err := b.bbScopeCheck(); err != nil {
		return err
	}
	path, err := bbrPath(op, area)
	if err != nil {
		return err
	}
	var payload []byte
	if input != nil {
		if payload, err = json.Marshal(input); err != nil {
			return coded(CodeInternal, "invalid Blackbox request")
		}
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return err
	}
	defer release()
	return b.sendWith(ctx, bbrOps[op].method, path, payload, out, bbrFailure)
}

// bbrReason is what the tools say for one failure reason of the record routes. The text is ours and fixed: nothing the server wrote is
// repeated, so a request's own ids never come back through an error.
type bbrReason struct{ code, text string }

var bbrReasons = map[string]bbrReason{
	"recorder-too-old":  {CodeBackendUnavailable, "This recorder is too old for custom ticks. Update it first, or pick Standard, Everything or Deep."},
	"bad-record":        {CodeInvalidArguments, "That change cannot be made. Use a startingPoint and item ids from blackbox_list_items for the same area, and tick the items an item needs (its needs list) too."},
	"not-installed":     {CodeBackendUnavailable, "No Blackbox is installed on this PC, so there is nothing to read or plan. Install it from the Blackbox page of the Unravis app."},
	"config-unreadable": {CodeBackendUnavailable, "The settings file of the Blackbox on this PC could not be read, so nothing was planned. Open the Blackbox page of the Unravis app to see what is wrong with it."},
}

// bbrFailure turns the failure body of a record route into one of the fixed errors above. Only a reason in the table counts; anything
// else is left to the bridge's own status handling.
func bbrFailure(_ int, body []byte) error {
	var f struct {
		Reason string `json:"reason"`
		What   string `json:"what"`
	}
	if json.Unmarshal(body, &f) != nil {
		return nil //nolint:nilerr // a body that is not the failure shape is left to the bridge's own status handling
	}
	if f.Reason == "recorder-too-old" && f.What == bbrTextOld {
		return coded(CodeBackendUnavailable, bbrTextOld)
	}
	if f.Reason == "recorder-too-old" && f.What == bbrIISLogOld {
		return coded(CodeBackendUnavailable, bbrIISLogOld)
	}
	if f.Reason == "recorder-too-old" && f.What == bbrScopeOld {
		return coded(CodeBackendUnavailable, bbrScopeOld)
	}
	r, ok := bbrReasons[f.Reason]
	if !ok {
		return nil
	}
	return coded(r.code, r.text)
}

// ---- what the tools return: MCP-owned structs, the allow-list ----

// BlackboxStartingPoint is a named set of ticks (Standard, Everything, Deep, Recommended, Light).
type BlackboxStartingPoint struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Plain   string   `json:"plain"`
	ItemIDs []string `json:"itemIds"`
}

// BlackboxItemGroup is a heading the items sit under.
type BlackboxItemGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// BlackboxCatalogItem is one thing that can be recorded, in plain words. kind is always (recorded on its own, not a choice), counter (one
// Windows counter), check (one query or read) or flag (a switch). cost is Light, Medium or Heavier.
type BlackboxCatalogItem struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Group       string   `json:"group"`
	Label       string   `json:"label"`
	Plain       string   `json:"plain"`
	Cost        string   `json:"cost"`
	Cadence     string   `json:"cadence"`
	Figures     []string `json:"figures"`
	Needs       []string `json:"needs"`
	NeedsRight  string   `json:"needsRight"`
	MergedNote  string   `json:"mergedNote"`
	Tag         string   `json:"tag"`
	RecorderIDs []string `json:"recorderIds,omitempty"`
}

// BlackboxItemArea is everything one area (sql, redis, mongo or recorder) can record.
type BlackboxItemArea struct {
	Area           string                  `json:"area"`
	StartingPoints []BlackboxStartingPoint `json:"startingPoints"`
	Groups         []BlackboxItemGroup     `json:"groups"`
	Items          []BlackboxCatalogItem   `json:"items"`
}

// BlackboxCounters is the parent tick of the Windows counters: none, some or all, and "n of 13".
type BlackboxCounters struct {
	State string `json:"state"`
	On    int    `json:"on"`
	Total int    `json:"total"`
	Label string `json:"label"`
}

// BlackboxRecordSelection is what one area records: the starting point the ticks add up to (or custom), the one they are measured
// against, how many ticks differ from it, and the ticked item ids.
type BlackboxRecordSelection struct {
	StartingPoint string            `json:"startingPoint"`
	BasedOn       string            `json:"basedOn"`
	Custom        bool              `json:"custom"`
	Changes       int               `json:"changes"`
	Selected      []string          `json:"selected"`
	Counters      *BlackboxCounters `json:"counters,omitempty"`
	TextSize      int               `json:"textSize,omitempty"`
	ProcessScope  string            `json:"processScope,omitempty"`
	LoadWarning   string            `json:"loadWarning,omitempty"`
}

type bbrItemsIn struct {
	Areas map[string]BlackboxItemArea `json:"areas"`
}

type bbrStateIn struct {
	Area string `json:"area"`
	BlackboxRecordSelection
}

type bbrPlanIn struct {
	Area        string                  `json:"area"`
	Changed     bool                    `json:"changed"`
	Before      BlackboxRecordSelection `json:"before"`
	After       BlackboxRecordSelection `json:"after"`
	Added       []string                `json:"added"`
	Removed     []string                `json:"removed"`
	Settings    map[string]any          `json:"settings"`
	CustomTicks bool                    `json:"customTicks"`
}

type bbrPlanBody struct {
	Area          string   `json:"area"`
	StartingPoint string   `json:"startingPoint,omitempty"`
	Tick          []string `json:"tick"`
	Untick        []string `json:"untick"`

	// ConfirmQueryText and TextSize are sent only for a person's own command line (see blackboxSetRecord).
	ConfirmQueryText bool   `json:"confirmQueryText,omitempty"`
	TextSize         int    `json:"textSize,omitempty"`
	ProcessScope     string `json:"processScope,omitempty"`
}

func cleanItemArea(name string, in BlackboxItemArea) BlackboxItemArea {
	out := BlackboxItemArea{Area: name, StartingPoints: []BlackboxStartingPoint{}, Groups: []BlackboxItemGroup{}, Items: []BlackboxCatalogItem{}}
	for _, s := range capSlice(in.StartingPoints, bbrMaxOther) {
		out.StartingPoints = append(out.StartingPoints, BlackboxStartingPoint{ID: cleanText(s.ID), Label: cleanText(s.Label), Plain: cleanText(s.Plain), ItemIDs: cleanList(s.ItemIDs, bbrMaxItems)})
	}
	for _, g := range capSlice(in.Groups, bbrMaxOther) {
		out.Groups = append(out.Groups, BlackboxItemGroup{ID: cleanText(g.ID), Label: cleanText(g.Label)})
	}
	for _, i := range capSlice(in.Items, bbrMaxItems) {
		i.ID, i.Kind, i.Group, i.Cost = cleanText(i.ID), cleanText(i.Kind), cleanText(i.Group), cleanText(i.Cost)
		i.Label, i.Plain, i.Cadence, i.NeedsRight, i.MergedNote, i.Tag = cleanText(i.Label), cleanText(i.Plain), cleanText(i.Cadence), cleanText(i.NeedsRight), cleanText(i.MergedNote), cleanText(i.Tag)
		i.Figures, i.Needs = cleanList(i.Figures, bbrMaxItems), cleanList(i.Needs, bbrMaxItems)
		if i.RecorderIDs != nil {
			i.RecorderIDs = cleanList(i.RecorderIDs, bbrMaxItems)
		}
		out.Items = append(out.Items, i)
	}
	return out
}

func cleanSelection(s BlackboxRecordSelection) BlackboxRecordSelection {
	s.StartingPoint, s.BasedOn = cleanText(s.StartingPoint), cleanText(s.BasedOn)
	s.Selected = cleanList(s.Selected, bbrMaxItems)
	if s.LoadWarning != "" {
		s.LoadWarning = blackbox.SQLHeavyWarning // our own words, never the server's
	}
	return s
}

// ---- tool input ----

func bbrParseID(name, id string) error {
	if !bbrIDPattern.MatchString(id) {
		return coded(CodeInvalidArguments, name+" must be an id from blackbox_list_items: letters and digits, at most "+"40 characters")
	}
	return nil
}

func bbrParseIDs(name string, ids []string) ([]string, error) {
	if len(ids) > bbrMaxIDs {
		return nil, coded(CodeInvalidArguments, name+" holds too many ids (at most 60)")
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if err := bbrParseID(name, id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// ---- the tools ----

func (b *Bridge) blackboxListItems(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Area string `json:"area"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	if args.Area != "" {
		if err := bbrArea(args.Area); err != nil {
			return nil, err
		}
	}
	var in bbrItemsIn
	if err := b.bbrRequest(ctx, bbrOpItems, args.Area, nil, &in); err != nil {
		return nil, err
	}
	areas := make([]BlackboxItemArea, 0, len(in.Areas))
	for _, name := range bbrAreas {
		if a, ok := in.Areas[name]; ok {
			areas = append(areas, cleanItemArea(name, a))
		}
	}
	return map[string]any{
		"areas": areas,
		"note":  "Everything the recorder can record, in four areas: sql (SQL Server), redis, mongo (MongoDB) and recorder (the recorder's own switches). startingPoints are named sets of ticks (itemIds are the items that are on in each). items are what can be ticked: kind always is recorded on its own and is not a choice; cost is Light, Medium or Heavier (how much it asks of the server); needs lists items that must be ticked too, and needsRight is the right the sign-in must have. Use these ids with blackbox_get_record and blackbox_set_record.",
	}, nil
}

func (b *Bridge) blackboxGetRecord(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Area string `json:"area"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	if err := bbrArea(args.Area); err != nil {
		return nil, err
	}
	var in bbrStateIn
	if err := b.bbrRequest(ctx, bbrOpGet, args.Area, nil, &in); err != nil {
		return nil, err
	}
	sel := cleanSelection(in.BlackboxRecordSelection)
	var textSize any
	if args.Area == "sql" && sel.TextSize > 0 {
		textSize = sel.TextSize
	}
	var processScope any
	if args.Area == "recorder" && sel.ProcessScope != "" {
		processScope = sel.ProcessScope
	}
	return map[string]any{
		"area": args.Area, "startingPoint": sel.StartingPoint, "basedOn": sel.BasedOn, "custom": sel.Custom, "changes": sel.Changes,
		"selected": sel.Selected, "counters": sel.Counters, "textSize": textSize, "processScope": processScope,
		"note": "What the Blackbox on this PC records now for this area, read from its saved settings. startingPoint is the named set the ticks add up to, or custom when they match none; basedOn is the set they are measured against and changes is how many ticks differ from it. selected are the ticked item ids (always-on items are not listed: they are not a choice). counters is the parent tick of the Windows counters (SQL Server only, otherwise null). textSize is how many characters of a heavy query's text are kept (SQL Server only; whether text is kept is decided elsewhere and is not shown here). processScope is how much of the process list the recorder area records, top5, top10, top20, top50, top100 or all (recorder only, otherwise null): " + bbrScopeWords,
	}, nil
}

func (b *Bridge) blackboxSetRecord(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Area          string   `json:"area"`
		StartingPoint string   `json:"startingPoint"`
		Tick          []string `json:"tick"`
		Untick        []string `json:"untick"`

		// These two exist for the person's command line. For any other caller they are refused below.
		ConfirmQueryText bool   `json:"confirmQueryText"`
		QueryTextSize    int    `json:"queryTextSize"`
		ProcessScope     string `json:"processScope"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	err := bbrArea(args.Area)
	if err == nil && args.StartingPoint != "" {
		err = bbrParseID("startingPoint", args.StartingPoint)
	}
	var tick, untick []string
	if err == nil {
		tick, err = bbrParseIDs("tick", args.Tick)
	}
	if err == nil {
		untick, err = bbrParseIDs("untick", args.Untick)
	}
	if err == nil && args.StartingPoint == "" && len(tick) == 0 && len(untick) == 0 && args.QueryTextSize == 0 && args.ProcessScope == "" {
		err = coded(CodeInvalidArguments, "say what to record: a startingPoint, ids to tick or untick, or (recorder only) a processScope")
	}
	if err != nil {
		return nil, err
	}
	// Switching query text on (or choosing its size) is for a person who confirms it. An AI tool and Code Mode are always refused, and
	// nothing is sent. Unticking is allowed for everyone.
	tickText := args.Area == "sql" && slices.Contains(tick, "qtext")
	if tickText || args.QueryTextSize != 0 || args.ConfirmQueryText {
		if !personConfirmed(ctx) {
			return nil, coded(CodeInvalidArguments, bbrQueryTextRefused)
		}
		if args.QueryTextSize != 0 && !slices.Contains(bbrTextSizes, args.QueryTextSize) {
			return nil, coded(CodeInvalidArguments, "the query text size must be 500, 1000, 2000 or 4000 characters")
		}
		if tickText && !args.ConfirmQueryText {
			return nil, coded(CodeInvalidArguments, bbrQueryTextConfirm)
		}
	}
	if args.ProcessScope != "" {
		if args.Area != "recorder" {
			return nil, coded(CodeInvalidArguments, "processScope applies to the recorder area only")
		}
		if !slices.Contains(bbrScopeValues, args.ProcessScope) {
			return nil, coded(CodeInvalidArguments, "processScope must be one of: top5, top10, top20, top50, top100, all")
		}
	}
	var in bbrPlanIn
	if err := b.bbrRequest(ctx, bbrOpPlan, "", bbrPlanBody{Area: args.Area, StartingPoint: args.StartingPoint, Tick: tick, Untick: untick, ConfirmQueryText: args.ConfirmQueryText, TextSize: args.QueryTextSize, ProcessScope: args.ProcessScope}, &in); err != nil {
		return nil, err
	}
	if in.Settings == nil {
		in.Settings = map[string]any{}
	}
	return map[string]any{
		"area": args.Area, "applied": false, "changed": in.Changed, "before": cleanSelection(in.Before), "after": cleanSelection(in.After),
		"added": cleanList(in.Added, bbrMaxItems), "removed": cleanList(in.Removed, bbrMaxItems), "settings": in.Settings, "customTicks": in.CustomTicks,
		"note": "Nothing was written: this is the plan of the change, worked out against the settings saved on this PC. added and removed are the item ids that would turn on and off; before and after are what the area records now and what it would record. settings is what would be saved for this area. customTicks true means the plan holds a custom set of SQL checks, which the recorder on this PC can read. To make the change, open the Blackbox page of the Unravis app: changes to what the recorder records are made in the app window, not by a tool.",
	}, nil
}

// ---- catalog ----

func blackboxRecordTools() []map[string]any {
	areaEnum := make([]any, len(bbrAreas))
	for i, a := range bbrAreas {
		areaEnum[i] = a
	}
	area := func(description string) map[string]any {
		return map[string]any{"type": "string", "enum": areaEnum, "description": description}
	}
	idList := func(description string) map[string]any {
		return map[string]any{"type": "array", "maxItems": bbrMaxIDs, "uniqueItems": true, "description": description,
			"items": map[string]any{"type": "string", "pattern": bbrIDPattern.String()}}
	}
	textSize := map[string]any{"type": "integer", "description": "Command line only: the longest query text kept for one statement (500, 1000, 2000 or 4000). An AI tool is refused."}
	scopeProp := map[string]any{"type": "string", "enum": []any{"top5", "top10", "top20", "top50", "top100", "all", "top"}, "description": "Recorder area only: top5, top10 (default), top20, top50, top100 or all. Top10 (the default) records the busiest 10 programs by processor and the 5 largest by memory; all records every program (up to 600 a reading), which uses far more disk. " + bbrScopeWords}
	textConfirm := map[string]any{"type": "boolean", "description": "Command line only: a person's yes to keeping query text. An AI tool is refused."}
	common := "Read-only: it never changes the recorder's settings. Reads the Blackbox on this PC only. Works only for an AI tool run by the person on this PC, never for an AI host with a limited grant. It counts against the Blackbox tools' limit of 6 calls a minute, one at a time."
	defs := []struct {
		name, description string
		schema            map[string]any
	}{
		{"blackbox_list_items", "Live query. Everything the Blackbox recorder can record, in plain words: for each area (sql, redis, mongo, recorder) the starting points (Standard, Everything, Deep, ...), the groups and every item with its kind, cost (Light, Medium, Heavier), how often it runs, what it needs and the figures it gives. It is the one catalog the Unravis app, the command line and Code Mode read. Leave area out for all four. " + common,
			object(map[string]any{"area": area("One area; leave out for all four")})},
		{"blackbox_get_record", "Live query. What the Blackbox on this PC records now for one area, read from its saved settings: the starting point the ticks add up to (or custom), how many ticks differ from it and the ticked item ids. Use the ids with blackbox_list_items. For the recorder area it also gives processScope (top5, top10, top20, top50, top100 or all): how much of the process list is recorded. Every process (all) is opt-in and costs disk, not processor: about 85 KB a reading instead of 2 KB, about 490 MB a day instead of 14 MB, about 4 days of history at the default 2 GB limit instead of 7. " + common,
			object(map[string]any{"area": area("The area to read")}, "area")},
		{"blackbox_set_record", "Live query. Plan a change to what the Blackbox on this PC records for one area. PLAN ONLY: nothing is written. Give a startingPoint (a name from blackbox_list_items), and/or ids to tick or untick on top of it (or on top of what is saved). It answers what would change: the ids that would turn on and off, what the area would record, and the settings that would be saved. An id that needs another (see needs) must have that one ticked too. The change itself is made by the person in the Blackbox page of the Unravis app. Ticking qtext (keeping query text) is refused here: it can only be switched on in the Unravis window or the command line, where a person confirms it; unticking it is allowed. A custom SQL set needs a recorder that can read it; an older one is refused with a plain message. For the recorder area you can also give processScope: top5, top10 (default), top20, top50, top100 or all. All records every program (up to 600 a reading) instead of the busiest 10 by processor and 5 by memory, uses far more disk (about 85 KB a reading instead of 2 KB, about 490 MB a day instead of 14 MB, about 4 days of history at the default 2 GB limit instead of 7) and needs a recorder that can read it. " + common,
			object(map[string]any{"area": area("The area to plan a change for"),
				"startingPoint": map[string]any{"type": "string", "pattern": bbrIDPattern.String(), "description": "A starting point id from blackbox_list_items for the same area, for example standard, everything or deep (sql). The ticks and unticks are applied on top of it."},
				"tick":          idList("Item ids to turn on"), "untick": idList("Item ids to turn off"), "queryTextSize": textSize, "confirmQueryText": textConfirm, "processScope": scopeProp}, "area")},
	}
	out := make([]map[string]any, 0, len(defs))
	for _, d := range defs {
		out = append(out, map[string]any{"name": d.name, "description": d.description, "inputSchema": d.schema, "annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}})
	}
	return out
}
