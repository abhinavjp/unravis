package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/items"
	"api-audit-explorer/internal/dbcheck"
	"api-audit-explorer/internal/querytext"
	"api-audit-explorer/internal/stall"
)

// "What does this area record" (BBCK-7): the catalog of everything the recorder can record, and what the Blackbox on this PC records now
// for one area (SQL Server, Redis, MongoDB, Recorder). The catalog is the one Go list (internal/blackbox/items); the page, the command
// line, the MCP tools and Code Mode all read it from here. Changing what an area records goes through the same apply-and-restart path as
// the settings screen, after the same connection check.

// recordTooOld is the answer for custom ticks on a recorder that does not know them. The words are fixed: a screen, a command and a
// tool all show them as they are.
const recordTooOld = "This recorder is too old for custom ticks. Update it first, or pick Standard, Everything or Deep."

// recordTextOld is the answer for keeping query text on a base other than Deep, on a recorder that cannot do that yet. Fixed words, like
// recordTooOld.
// recordScopeOld is the answer for the "all" process scope on a recorder that does not read record.processScope. Fixed words.
const recordScopeOld = "Update the Blackbox on this PC first. Older recorders cannot record every process."

// recordExtrasOld is the answer for switching on a default-off reading or an automatic snapshot on a recorder that does not know it. Fixed words.
const recordExtrasOld = "Update the Blackbox on this PC first. Older recorders do not have these switches."

const recordTextOld = "Update the Blackbox on this PC first. Older recorders keep query text only on the Deep base."

// recordTextConfirm is the answer to a request that ticks query text without the person's confirmation.
const recordTextConfirm = "Keeping query text needs your confirmation: it can show what people searched for or typed. Unravis removes values, comments and anything that looks like a password. Table and column names still show."

// recordIISLogOld is the answer for switching IIS request logs on a recorder older than the setting.
const recordIISLogOld = "Update the Blackbox on this PC first. Older recorders cannot switch IIS request logs off."

const (
	iisLogCollector    = "web.iislog"
	bbReasonTooOld     = "recorder-too-old"
	bbReasonBadRecord  = "bad-record"
	bbReasonCheckBlock = "check-refused"
	bbReasonUnreached  = "check-unreachable"
	bbReasonUnreadable = "config-unreadable"
)

func init() {
	routes = append(routes,
		bbRoute("/api/blackbox/items", bbExact("/api/blackbox/items"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbItems(w, r) })),
		bbRoute("/api/blackbox/this-pc/record", bbExact("/api/blackbox/this-pc/record"), map[string]routeFunc{
			http.MethodGet:  func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbRecordGet(w, r) },
			http.MethodPost: func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbRecordSet(w, r) },
		}),
		bbRoute("/api/blackbox/this-pc/record/plan", bbExact("/api/blackbox/this-pc/record/plan"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbRecordPlanRoute(w, r) })),
	)
}

/* --------------------------------------------------------------- DTOs */

// bbRecordSelection is what one area records, in the picker's own terms.
type bbRecordSelection struct {
	// StartingPoint is the named set the ticks add up to ("standard", "everything", "deep"; "recommended", "light"), or "custom".
	StartingPoint string `json:"startingPoint"`
	// BasedOn is the starting point the ticks are measured against; Changes is how many ticks differ from it.
	BasedOn string `json:"basedOn"`
	Custom  bool   `json:"custom"`
	Changes int    `json:"changes"`
	// Selected lists the ticked item ids, in the catalog's order. Always-on items are not listed: they are not a choice.
	Selected []string `json:"selected"`
	// Counters is the parent tick of the Windows counters (SQL Server only).
	Counters *items.Counters `json:"counters,omitempty"`
	// TextSize is the longest query text kept (SQL Server only). Whether text is kept at all is not set here.
	TextSize int `json:"textSize,omitempty"`
	// ProcessScope is how much of the process list the Recorder area records: top5, top10 (default), top20, top50, top100 or all.
	// Recorder area only.
	ProcessScope string `json:"processScope,omitempty"`
	// LoadWarning is set (SQL Server only) when the Heaviest queries check is on outside the Deep level.
	LoadWarning string `json:"loadWarning,omitempty"`
}

// bbRecordState is the answer of GET /api/blackbox/this-pc/record.
type bbRecordState struct {
	Area string `json:"area"`
	bbRecordSelection
}

type bbRecordRequest struct {
	Area string `json:"area"`
	// StartingPoint sets the area to exactly that named set. Tick and Untick then change single items on top of it, or on top of
	// what is saved when no starting point is given.
	StartingPoint string   `json:"startingPoint"`
	Tick          []string `json:"tick"`
	Untick        []string `json:"untick"`
	// SaveAnyway saves when the server could not be reached for the check. A refused sign-in is never saved over.
	SaveAnyway bool `json:"saveAnyway"`
	// ConfirmQueryText is the person's yes to keeping query text (SQL Server). Ticking qtext without it is refused.
	ConfirmQueryText bool `json:"confirmQueryText,omitempty"`
	// TextSize is the longest query text kept for one statement: 500, 1000, 2000 or 4000. 0 keeps the saved size, or the default.
	TextSize int `json:"textSize,omitempty"`
	// ProcessScope is the Recorder area only: "all" records every process (up to 600 a reading, a lot more disk), "top5"/"top10"/"top20"/"top50"/"top100" record the N busiest by processor and (N+1)/2 largest by memory (top10 is the default). Empty leaves what is saved.
	ProcessScope string `json:"processScope,omitempty"`
}

// bbRecordChange says what a request would change, without changing anything.
type bbRecordChange struct {
	Area    string `json:"area"`
	Changed bool   `json:"changed"`
	// Before is what is saved now, After what the saved settings would read as. Added and Removed are the ids that turn on and off.
	Before  bbRecordSelection `json:"before"`
	After   bbRecordSelection `json:"after"`
	Added   []string          `json:"added"`
	Removed []string          `json:"removed"`
	// Settings is what would be written for this area, in the shape the recorder's blackbox.json holds it.
	Settings map[string]any `json:"settings"`
	// CustomTicks is true when the write holds per-item SQL checks, which only a recorder that reports the capability can read.
	CustomTicks bool `json:"customTicks"`
}

// bbRecordSaved is the answer of a save. Wrote is false when the request changed nothing: the file was left as it is.
type bbRecordSaved struct {
	bbApplyAnswer
	bbRecordChange
	Wrote bool `json:"wrote"`
	// SavedUntested is true when the save went ahead without the connection check (the server could not be reached).
	SavedUntested bool `json:"savedUntested,omitempty"`
	// Check is the connection check that ran before the save. Absent for the Recorder area and for a request that changed nothing.
	Check *dbcheck.Result `json:"check,omitempty"`
}

// bbRecordRefused is a refused save: the plain failure, the check behind it and whether Save anyway is on offer.
type bbRecordRefused struct {
	bbFailure
	Check         *dbcheck.Result `json:"check,omitempty"`
	CanSaveAnyway bool            `json:"canSaveAnyway"`
}

/* --------------------------------------------------------------- the catalog */

func (h *handler) bbItems(w http.ResponseWriter, r *http.Request) {
	body := items.JSON()
	if area := r.URL.Query().Get("area"); area != "" {
		one, ok := items.AreaJSON(area)
		if !ok {
			writeError(w, http.StatusBadRequest, recordAreaWords())
			return
		}
		body = one
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body) //nolint:gosec // JSON built by this package, sent with a JSON content type
}

func recordAreaWords() string {
	return "Area must be one of " + strings.Join(items.Areas(), ", ") + "."
}

/* --------------------------------------------------------------- what is saved */

func selectionView(a items.AreaCatalog, sel items.Selection, area string) bbRecordSelection {
	pick := sel.Pick(a)
	out := bbRecordSelection{StartingPoint: pick, BasedOn: sel.BasedOn, Custom: pick == items.Custom, Changes: sel.Changes(a), Selected: sel.Ticked(a)}
	if c, ok := sel.CounterState(a); ok {
		out.Counters = &c
	}
	if area == items.AreaSQL {
		out.TextSize = sel.TextSize
	}
	if area == items.AreaRecorder {
		out.ProcessScope = sel.ProcessScope
	}
	return out
}

// recordArea reads and checks the area named in a request.
// withLoadWarning adds the load warning of the settings an SQL view was read from.
func withLoadWarning(v bbRecordSelection, cfg blackbox.Config, area string) bbRecordSelection {
	if area == items.AreaSQL && cfg.SQLHeavyOutsideDeep() {
		v.LoadWarning = blackbox.SQLHeavyWarning
	}
	return v
}

func recordArea(w http.ResponseWriter, area string) (items.AreaCatalog, bool) {
	a, ok := items.ForArea(area)
	if !ok {
		writeError(w, http.StatusBadRequest, recordAreaWords())
		return items.AreaCatalog{}, false
	}
	return a, true
}

// recordFound is the Blackbox on this PC and the settings it runs with. A PC with none, or with settings that cannot be read, is
// answered here and ok is false: nothing is ever started from default settings, because a save writes the whole file.
func (h *handler) recordFound(w http.ResponseWriter) (*blackbox.LocalFound, bool) {
	found, err := h.bb.scan()
	if err != nil || found == nil {
		what, next := blackbox.FailureWords(blackbox.ReasonNotInstall)
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: "This PC could not be asked whether a Blackbox is installed.", Reason: blackbox.ReasonNotInstall, What: what, Next: next}, 4096)
		return nil, false
	}
	if !found.Installed {
		what, next := blackbox.FailureWords(blackbox.ReasonNotInstall)
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: what, Reason: blackbox.ReasonNotInstall, What: what, Next: next}, 4096)
		return nil, false
	}
	if found.ConfigUnreadable || found.Settings == nil {
		const what = "The settings file of the Blackbox on this PC could not be read, so nothing was changed."
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: what, Reason: bbReasonUnreadable, What: what, Next: "Open the Blackbox page to see what is wrong with it."}, 4096)
		return nil, false
	}
	return found, true
}

func (h *handler) bbRecordGet(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	area := r.URL.Query().Get("area")
	a, ok := recordArea(w, area)
	if !ok {
		return
	}
	found, ok := h.recordFound(w)
	if !ok {
		return
	}
	sel, err := items.SelectionFromConfig(area, *found.Settings)
	if err != nil {
		writeError(w, http.StatusBadRequest, recordAreaWords())
		return
	}
	writeJSON(w, http.StatusOK, bbRecordState{Area: area, bbRecordSelection: withLoadWarning(selectionView(a, sel, area), *found.Settings, area)}, 16384)
}

/* --------------------------------------------------------------- the plan */

// recordBad is a request that cannot be followed. It is the caller's to fix, so it is a plain 400.
func recordBad(w http.ResponseWriter, format string, args ...any) {
	what := fmt.Sprintf(format, args...)
	writeJSON(w, http.StatusBadRequest, bbFailure{Error: what, Reason: bbReasonBadRecord, What: what}, 4096)
}

// planned is a request worked out against the saved settings: the patch to write and what it changes.
type planned struct {
	iisNew bool // the save names "web.iislog" for the first time
	area   string
	patch  items.Patch
	plan   bbRecordChange
	// textAnyBase is true when the settings that would be saved keep query text on a base other than Deep, which only a newer recorder reads.
	textAnyBase bool
	// scopeNew is true when the settings that would be saved turn a process scope level (top5 to all) on or change it.
	scopeNew bool
	// extrasNew is true when the save turns a default-off collector or an automatic snapshot on, which only a newer recorder reads.
	extrasNew bool
}

// planRecord works out what a request changes. It reads the saved settings and writes nothing. A failure is answered and ok is false.
func (h *handler) planRecord(w http.ResponseWriter, req bbRecordRequest, found *blackbox.LocalFound) (planned, bool) {
	a, ok := recordArea(w, req.Area)
	if !ok {
		return planned{}, false
	}
	if req.StartingPoint == "" && len(req.Tick) == 0 && len(req.Untick) == 0 && req.TextSize == 0 && req.ProcessScope == "" {
		recordBad(w, "Say what to record: a starting point, items to tick or untick, or (Recorder only) a process scope.")
		return planned{}, false
	}
	before, err := items.SelectionFromConfig(req.Area, *found.Settings)
	if err != nil {
		recordBad(w, "%s", recordAreaWords())
		return planned{}, false
	}
	sel := before
	if req.StartingPoint != "" {
		if _, known := a.StartingPoint(req.StartingPoint); !known {
			var names []string
			for _, s := range a.StartingPoints {
				names = append(names, s.ID)
			}
			recordBad(w, "%q is not a starting point for %s. Choose one of: %s.", req.StartingPoint, req.Area, strings.Join(names, ", "))
			return planned{}, false
		}
		sel = items.SelectionFor(a, req.StartingPoint, before.TextSize)
	}
	if req.ProcessScope != "" {
		if req.Area != items.AreaRecorder {
			recordBad(w, "A process scope applies to the Recorder area only.")
			return planned{}, false
		}
		if _, err := blackbox.ParseProcessScope(req.ProcessScope); err != nil {
			recordBad(w, "The process scope must be one of: top5, top10, top20, top50, top100, all.")
			return planned{}, false
		}
	}
	if req.Area == items.AreaRecorder {
		// A starting point is an exact set, and no set records every process. Without one the saved scope stays.
		sel.ProcessScope = before.ProcessScope
		if req.StartingPoint != "" {
			sel.ProcessScope = "top10"
		}
		if req.ProcessScope != "" {
			sel.ProcessScope = req.ProcessScope
		}
	}
	sql := req.Area == items.AreaSQL
	tickText := sql && slices.Contains(req.Tick, items.QueryTextID)
	untickText := sql && slices.Contains(req.Untick, items.QueryTextID)
	if tickText && !req.ConfirmQueryText {
		recordBad(w, "%s", recordTextConfirm)
		return planned{}, false
	}
	if req.TextSize != 0 {
		if !sql {
			recordBad(w, "A query text size applies to SQL Server only.")
			return planned{}, false
		}
		if !slices.Contains(items.QueryTextSizes, req.TextSize) || req.TextSize < querytext.MinMaxChars || req.TextSize > querytext.MaxMaxChars {
			recordBad(w, "The longest query text kept must be 500, 1000, 2000 or 4000 characters.")
			return planned{}, false
		}
	}
	for _, id := range req.Tick {
		if slices.Contains(req.Untick, id) {
			recordBad(w, "%q is in both the ticked and the unticked list.", id)
			return planned{}, false
		}
	}
	var withErr error
	if sel, withErr = sel.With(a, req.Tick, true); withErr == nil {
		sel, withErr = sel.With(a, req.Untick, false)
	}
	if withErr != nil {
		recordBad(w, "%s. Ask for the items of %s to see what it can record.", withErr, req.Area)
		return planned{}, false
	}
	if sql {
		// Keeping query text is saved on its own and needs the heaviest queries check. Text that was already kept follows that check, so it
		// stops when the check is unticked. A tick asked for now is not dropped quietly: the check below says what it needs.
		switch {
		case tickText:
			sel.Ticks[items.QueryTextID] = true
		case untickText:
			sel.Ticks[items.QueryTextID] = false
		default:
			sel.Ticks[items.QueryTextID] = before.Ticks[items.QueryTextID] && sel.Ticks["qhash"]
		}
		textOn := sel.Ticks[items.QueryTextID]
		if req.TextSize != 0 {
			if !textOn {
				recordBad(w, "Choose a text size only when query text is kept.")
				return planned{}, false
			}
			sel.TextSize = req.TextSize
		}
		// Written when the text switch moves, when it is unticked (so a flag that did nothing is cleared too) or when the size moves.
		// Also written (as false) when an old saved queryText:true is still in the file but is not being asked for now: an earlier release left
		// it there, dormant, and a base that has the Heaviest queries check would wake it up without anyone confirming.
		staleText := found.Settings.SQL != nil && found.Settings.SQL.QueryText && !textOn
		sel.WriteText = textOn != before.Ticks[items.QueryTextID] || untickText || staleText || (textOn && sel.TextSize != before.TextSize)
	}
	if req.Area == items.AreaRecorder && sel.ProcessScope == "all" && !sel.Ticks["processes"] {
		recordBad(w, "Every process needs the Process list. Tick processes too, or set the process scope to top10.")
		return planned{}, false
	}
	if item, needs, broken := sel.Needed(a); broken {
		recordBad(w, "%s needs %s. Tick %s too, or untick %s.", item.Label, needs.Label, needs.Label, item.Label)
		return planned{}, false
	}
	patch, err := items.ConfigPatchFromSelection(req.Area, sel)
	if err != nil {
		recordBad(w, "%s", recordAreaWords())
		return planned{}, false
	}
	cfg := *found.Settings
	patch.Apply(&cfg)
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
		return planned{}, false
	}
	after, err := items.SelectionFromConfig(req.Area, cfg)
	if err != nil {
		recordBad(w, "%s", recordAreaWords())
		return planned{}, false
	}
	plan := bbRecordChange{
		Area: req.Area, Before: withLoadWarning(selectionView(a, before, req.Area), *found.Settings, req.Area), After: withLoadWarning(selectionView(a, after, req.Area), cfg, req.Area),
		Added: []string{}, Removed: []string{}, Settings: patch.Settings(), CustomTicks: patch.NeedsPerItemChecks(),
	}
	for _, i := range a.Choosable() {
		switch {
		case after.Ticks[i.ID] && !before.Ticks[i.ID]:
			plan.Added = append(plan.Added, i.ID)
		case before.Ticks[i.ID] && !after.Ticks[i.ID]:
			plan.Removed = append(plan.Removed, i.ID)
		}
	}
	plan.Changed = len(plan.Added)+len(plan.Removed) > 0 || (req.Area == items.AreaRecorder && before.ProcessScope != after.ProcessScope)
	// Text on a base other than Deep is read only by a newer recorder. A plan that leaves an old Deep-only setup as it was needs no gate.
	textAnyBase := false
	if sql {
		on, _ := cfg.SQLQueryText()
		wrote := patch.QueryText != nil && *patch.QueryText
		textAnyBase = on && cfg.SQLProfileName() != blackbox.SQLProfileDeep && (wrote || found.Settings.SQLProfileName() != cfg.SQLProfileName())
	}
	// Writing "all" where "all" was not saved needs a recorder that reads the key; an older one refuses it and stops.
	scopeNew := req.Area == items.AreaRecorder && cfg.Record.ProcessScope != "" && cfg.Record.ProcessScope != found.Settings.Record.ProcessScope
	// Naming "web.iislog" where the saved file does not needs a recorder that knows it; an older one refuses the file and stops.
	_, iisNow := cfg.Collectors[iisLogCollector]
	_, iisSaved := found.Settings.Collectors[iisLogCollector]
	return planned{iisNew: iisNow && !iisSaved, area: req.Area, patch: patch, plan: plan, textAnyBase: textAnyBase, scopeNew: scopeNew, extrasNew: req.Area == items.AreaRecorder && turnsExtraOn(a, plan.Added)}, true
}

// turnsExtraOn says whether any newly ticked row is one only a newer recorder knows.
func turnsExtraOn(a items.AreaCatalog, added []string) bool {
	return slices.ContainsFunc(added, func(id string) bool {
		i, ok := a.Find(id)
		return ok && (i.DefaultOff || i.AutoTrigger != "")
	})
}

// recorderTakesCustomTicks says whether the recorder installed on this PC reports that it reads the per-item SQL settings. One that is
// stopped, cannot be reached, is read from a folder (which has no status) or reports nothing counts as too old: writing the keys to a
// recorder that does not know them would stop it from starting.
func (h *handler) recorderTakesCustomTicks(ctx context.Context) bool {
	return h.recorderReports(ctx, blackbox.SupportsPerItemChecks)
}

// recorderTakesTextAnyBase says whether the installed recorder reports that it keeps query text on any base. The same rule as above:
// anything that cannot be asked counts as too old.
func (h *handler) recorderTakesTextAnyBase(ctx context.Context) bool {
	return h.recorderReports(ctx, blackbox.SupportsTextAnyBase)
}

// recorderReports asks the recorder installed on this PC for its capability words and says whether has accepts them.
func (h *handler) recorderReports(ctx context.Context, has func([]string) bool) bool {
	return h.recorderStatusSays(ctx, func(st *blackbox.StatusDoc) bool { return has(st.Capabilities) })
}

// recorderReadsIISLog says whether the installed recorder is new enough for the IIS request log setting.
func (h *handler) recorderReadsIISLog(ctx context.Context) bool {
	return h.recorderStatusSays(ctx, func(st *blackbox.StatusDoc) bool { return blackbox.SupportsIISLog(st.Version) })
}

// recorderStatusSays asks the recorder installed on this PC for its status. One that cannot be asked counts as too old.
func (h *handler) recorderStatusSays(ctx context.Context, ok func(*blackbox.StatusDoc) bool) bool {
	if h.demo {
		return true
	}
	entry, listed := h.bb.thisPCEntry()
	if !listed {
		return false
	}
	src, err := h.bb.source(entry)
	if err != nil {
		return false
	}
	ctx, cancel := stall.With(ctx, bbProbeTimeout)
	defer cancel()
	rd, err := blackbox.ProbeSource(ctx, src, h.bb.now)
	return err == nil && rd.Status != nil && ok(rd.Status)
}

// recordGate stops a request that needs a newer recorder than the one installed. ok is false when it was answered.
func (h *handler) recordGate(ctx context.Context, w http.ResponseWriter, p planned) bool {
	if p.patch.NeedsPerItemChecks() && !h.recorderTakesCustomTicks(ctx) {
		writeJSON(w, http.StatusConflict, bbFailure{Error: recordTooOld, Reason: bbReasonTooOld, What: recordTooOld, Next: "Update the Blackbox on this PC, then try again."}, 4096)
		return false
	}
	if p.scopeNew && !h.recorderReports(ctx, blackbox.SupportsProcessScope) {
		writeJSON(w, http.StatusConflict, bbFailure{Error: recordScopeOld, Reason: bbReasonTooOld, What: recordScopeOld, Next: "Update the Blackbox on this PC, then try again."}, 4096)
		return false
	}
	if p.extrasNew && !h.recorderReports(ctx, blackbox.SupportsAutoSnapshot) {
		writeJSON(w, http.StatusConflict, bbFailure{Error: recordExtrasOld, Reason: bbReasonTooOld, What: recordExtrasOld, Next: "Update the Blackbox on this PC, then try again."}, 4096)
		return false
	}
	if p.iisNew && !h.recorderReadsIISLog(ctx) {
		writeJSON(w, http.StatusConflict, bbFailure{Error: recordIISLogOld, Reason: bbReasonTooOld, What: recordIISLogOld, Next: "Update the Blackbox on this PC, then try again."}, 4096)
		return false
	}
	if p.textAnyBase && !h.recorderTakesTextAnyBase(ctx) {
		writeJSON(w, http.StatusConflict, bbFailure{Error: recordTextOld, Reason: bbReasonTooOld, What: recordTextOld, Next: "Update the Blackbox on this PC, then try again."}, 4096)
		return false
	}
	return true
}

func (h *handler) bbRecordPlanRoute(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	var req bbRecordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	found, ok := h.recordFound(w)
	if !ok {
		return
	}
	p, ok := h.planRecord(w, req, found)
	if !ok || !h.recordGate(r.Context(), w, p) {
		return
	}
	writeJSON(w, http.StatusOK, p.plan, 16384)
}

/* --------------------------------------------------------------- the save */

// recordBlocks says whether a failed check is a refusal that a save must not go over: the server answered and said no. Anything else
// that is not "works" means it could not be asked, and Save anyway is offered (saved, not tested).
func recordBlocks(reason string) bool {
	switch reason {
	case dbcheck.ReasonLoginRefused, dbcheck.ReasonPermissionMissing, dbcheck.ReasonTooManyRights, dbcheck.ReasonWrongDatabase, dbcheck.ReasonWindowsAuth:
		return true
	}
	return false
}

// checkRedisThisPC checks the recorder's own Redis the way the Blackbox status does: it asks the recorder for its redis-status (a fresh
// read) and turns that state into the closed list of reasons. Nothing is typed. No recorder, no Redis, or no way to ask is "not set up".
func (h *handler) checkRedisThisPC(ctx context.Context) dbcheck.Result {
	if h.demo {
		return dbcheck.Build(checkKindRedis, dbcheck.ReasonOK, "")
	}
	if h.bb == nil || h.bb.deps.Store == nil || h.bb.deps.RedisStatus == nil {
		return dbcheck.Build(checkKindRedis, dbcheck.ReasonNotSetUp, "")
	}
	entries, err := h.bb.deps.Store.List()
	if err != nil {
		return dbcheck.Build(checkKindRedis, dbcheck.ReasonUnavailable, "")
	}
	found, scanErr := h.bb.scan()
	pc := h.bb.thisPCBlock(entries, found, scanErr)
	h.bb.fillRedis(blackbox.FreshRedisStatus(ctx), &pc)
	return dbcheck.Build(checkKindRedis, dbcheck.FromRecorderRedis(pc.RedisState), "")
}

// checkAreaThisPC runs the connection check for an area on this PC. The Recorder area has no database, so it has nothing to check.
func (h *handler) checkAreaThisPC(ctx context.Context, area string) *dbcheck.Result {
	var kind string
	var run func(context.Context) dbcheck.Result
	switch area {
	case items.AreaSQL:
		kind, run = checkKindSQL, h.checkSQLThisPC
	case items.AreaRedis:
		kind, run = checkKindRedis, h.checkRedisThisPC
	case items.AreaMongo:
		kind, run = checkKindMongo, h.checkMongoThisPC
	default:
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, checkBudget)
	defer cancel()
	res := runChecked(ctx, kind, run)
	return &res
}

func (h *handler) bbRecordSet(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	var req bbRecordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	found, ok := h.recordFound(w)
	if !ok {
		return
	}
	p, ok := h.planRecord(w, req, found)
	if !ok || !h.recordGate(r.Context(), w, p) {
		return
	}
	if !p.plan.Changed {
		writeJSON(w, http.StatusOK, bbRecordSaved{bbApplyAnswer: bbApplyAnswer{OK: true}, bbRecordChange: p.plan}, 16384)
		return
	}
	// Check first, then save: a refused sign-in blocks, a server that cannot be reached offers Save anyway.
	check := h.checkAreaThisPC(r.Context(), req.Area)
	untested := false
	if check != nil && !check.OK && check.ReasonCode != dbcheck.ReasonNotSetUp {
		refused := bbRecordRefused{Check: check, CanSaveAnyway: !recordBlocks(check.ReasonCode)}
		switch {
		case recordBlocks(check.ReasonCode):
			refused.bbFailure = bbFailure{Error: check.Plain, Reason: bbReasonCheckBlock, What: check.Plain, Next: check.NextStep.Label}
			writeJSON(w, http.StatusConflict, refused, 8192)
			return
		case !req.SaveAnyway:
			refused.bbFailure = bbFailure{Error: check.Plain, Reason: bbReasonUnreached, What: check.Plain, Next: "Fix the connection and try again, or save the choice without a test."}
			writeJSON(w, http.StatusConflict, refused, 8192)
			return
		}
		untested = true
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	// The settings are read again under the lock: the patch says what to change, and it is laid over what is saved now, so a change
	// made while the check ran is kept.
	found, ok = h.recordFound(w)
	if !ok {
		return
	}
	cfg := *found.Settings
	p.patch.Apply(&cfg)
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	applied, ok := h.bb.bbApplyHeld(ctx, w, pc, found, cfg)
	if !ok {
		return
	}
	h.event(r, "blackbox_record_saved", "area", req.Area, "added", len(p.plan.Added), "removed", len(p.plan.Removed), "untested", untested)
	if p.patch.QueryText != nil {
		// Only the switch and the size are logged: never any statement text.
		value, size := "off", 0
		if *p.patch.QueryText {
			value, size = "on", p.patch.TextSize
		}
		h.event(r, "blackbox_query_text", "value", value, "size", size)
	}
	writeJSON(w, http.StatusOK, bbRecordSaved{bbApplyAnswer: applied, bbRecordChange: p.plan, Wrote: true, SavedUntested: untested, Check: check}, 16384)
}
