package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// Which drives and shares the Disk space card watches (FID-22). A sibling of "What to record" (blackbox_record.go): get, plan, apply.
// The recorder side is internal/blackbox/diskdrives.go (config) and diskrows.go (the rows /status carries); the contract is
// docs/blackbox/FID-22-contract.md and the HTTP shape is docs/blackbox/FID-22-api.md.
//
// A plan never writes. An apply goes through bbApplyHeld (saves blackbox.json, restarts the recorder) and is window-only. Nothing here
// reads a drive or a share on the request's goroutine: the rows are the recorder's own, and a path test is bbPaths (blackbox_diskpath.go).

// disksTooOld is the answer for a drive selection on a recorder that does not know the setting. The words are fixed: a screen, a
// command and a tool all show them as they are.
const disksTooOld = "This recorder is too old to choose which drives to watch. Update it first."

// disksListFull is the picker's words for a list that is already at the limit.
const disksListFull = "You can watch up to 16 drives and paths."

// bbReasonBadDisks is a selection that cannot be followed. It is the caller's to fix.
const bbReasonBadDisks = "bad-disks"

func init() {
	routes = append(routes,
		bbRoute("/api/blackbox/this-pc/disks", bbExact("/api/blackbox/this-pc/disks"), map[string]routeFunc{
			http.MethodGet:  func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDisksGet(w, r) },
			http.MethodPost: func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDisksSet(w, r) },
		}),
		bbRoute("/api/blackbox/this-pc/disks/plan", bbExact("/api/blackbox/this-pc/disks/plan"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDisksPlanRoute(w, r) })),
		bbRoute("/api/blackbox/this-pc/disks/test", bbExact("/api/blackbox/this-pc/disks/test"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDiskTest(w, r) })),
	)
}

/* --------------------------------------------------------------- DTOs */

// bbDisksSelection is the choice in the picker's terms. Letters and Shares are always lists (never null).
type bbDisksSelection struct {
	// Mode is recording, all or selected.
	Mode    string   `json:"mode"`
	Letters []string `json:"letters"`
	Shares  []string `json:"shares"`
}

// bbDiskDrive is one local drive of this PC for the picker's list.
type bbDiskDrive struct {
	bbDriveInfo
	// Pickable is true for a fixed drive: the only kind the recorder reads. Any other letter can still be chosen, and then shows as
	// "skipped"; Note says why.
	Pickable bool `json:"pickable"`
	// Recording marks the drive that holds the recordings. It is always watched.
	Recording bool   `json:"recording,omitempty"`
	Note      string `json:"note,omitempty"`
}

// bbDisksState is the answer of GET /api/blackbox/this-pc/disks.
type bbDisksState struct {
	// Saved is false when blackbox.json has no diskDrives: Selection then reads as mode "recording" (the Disk space card shows the
	// recording drive today).
	Saved     bool             `json:"saved"`
	Selection bbDisksSelection `json:"selection"`
	// RecordingDrive is the letter of the drive that holds the recordings, "" when the folder is not on a lettered drive.
	RecordingDrive string `json:"recordingDrive"`
	// RecorderTakesIt is false for a recorder that does not report capability disk.drives (or cannot be asked): saving is refused and
	// TooOld says why.
	RecorderTakesIt bool   `json:"recorderTakesIt"`
	TooOld          string `json:"tooOld,omitempty"`
	// Drives are the local drives of this PC (no network reads). Disks are the recorder's own rows from /status: absent until the
	// recorder reports them.
	Drives []bbDiskDrive        `json:"drives"`
	Disks  *blackbox.DiskStatus `json:"disks,omitempty"`
}

// bbDisksRequest is the whole choice to plan or save: it replaces what is saved.
type bbDisksRequest struct {
	Mode    string   `json:"mode"`
	Letters []string `json:"letters"`
	Shares  []string `json:"shares"`
	// Check also starts a read of each share that is not already saved, so the plan can say what Windows answers. It never waits: see
	// blackbox_diskpath.go. Off by default, because a read signs in to the typed server as this program's Windows account.
	Check bool `json:"check,omitempty"`
}

// bbDiskProblem is one thing wrong with a request. Field is mode, letters, shares or selection; Index is the position in that list.
type bbDiskProblem struct {
	Field   string `json:"field"`
	Index   *int   `json:"index,omitempty"`
	Value   string `json:"value,omitempty"`
	Message string `json:"message"`
}

// bbDisksRefused is a request that cannot be followed: the plain first problem, and every problem found.
type bbDisksRefused struct {
	bbFailure
	Problems []bbDiskProblem `json:"problems"`
}

// bbDisksChange says what a request would change, without changing anything.
type bbDisksChange struct {
	Changed bool             `json:"changed"`
	Before  bbDisksSelection `json:"before"`
	After   bbDisksSelection `json:"after"`
	// Saved is whether blackbox.json has diskDrives now. Choosing "recording" on a file without it IS a change: the recorder then
	// writes only the recording drive into each sample line.
	Saved          bool     `json:"saved"`
	AddedLetters   []string `json:"addedLetters"`
	RemovedLetters []string `json:"removedLetters"`
	AddedShares    []string `json:"addedShares"`
	RemovedShares  []string `json:"removedShares"`
	// Watching is how many drives and paths the card would show, the recording drive counted.
	Watching       int    `json:"watching"`
	RecordingDrive string `json:"recordingDrive"`
	// Paths holds the check of each new share, when the request asked for it (check: true). Ask again to see a "waiting" one finish.
	Paths []bbPathCheck `json:"paths,omitempty"`
	// Notes are plain sentences: a removable drive that will never be read, a restart.
	Notes []string `json:"notes"`
	// Settings is what would be written, in the shape blackbox.json holds it.
	Settings map[string]any `json:"settings"`
}

// bbDisksSaved is the answer of a save. Wrote is false when the request changed nothing: the file was left as it is.
type bbDisksSaved struct {
	bbApplyAnswer
	bbDisksChange
	Wrote bool `json:"wrote"`
}

/* --------------------------------------------------------------- reading the recorder */

// recorderStatus asks the recorder installed on this PC for its status. nil when it cannot be asked (stopped, not listed, read from a
// folder, demo).
func (h *handler) recorderStatus(ctx context.Context) *blackbox.StatusDoc {
	if h.demo {
		return nil
	}
	entry, listed := h.bb.thisPCEntry()
	if !listed {
		return nil
	}
	src, err := h.bb.source(entry)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, bbProbeTimeout)
	defer cancel()
	rd, err := blackbox.ProbeSource(ctx, src, h.bb.now)
	if err != nil {
		return nil
	}
	return rd.Status
}

// recorderTakesDisks says whether the installed recorder reports capability disk.drives. Anything that cannot be asked counts as too old:
// writing the key to a recorder that does not know it would stop it from starting (LoadConfig refuses unknown keys).
func (h *handler) recorderTakesDisks(ctx context.Context) bool {
	return h.recorderReports(ctx, blackbox.SupportsDiskDrives)
}

func disksTooOldAnswer(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, bbFailure{Error: disksTooOld, Reason: bbReasonTooOld, What: disksTooOld, Next: "Update the Blackbox on this PC, then try again."}, 4096)
}

/* --------------------------------------------------------------- the saved choice */

func diskSelectionOf(d *blackbox.DiskDrivesSettings) bbDisksSelection {
	out := bbDisksSelection{Mode: d.EffectiveMode(), Letters: []string{}, Shares: []string{}}
	if d != nil {
		out.Letters = append(out.Letters, d.Letters...)
		out.Shares = append(out.Shares, d.Shares...)
	}
	return out
}

func diskDriveView(d bbDriveInfo, rec string) bbDiskDrive {
	v := bbDiskDrive{bbDriveInfo: d, Pickable: d.Type == blackbox.DiskTypeFixed, Recording: d.Letter == rec}
	if !v.Pickable {
		v.Note = "Not read: a USB stick, network drive or optical drive can disappear or hang, and the recorder never waits for one."
	}
	return v
}

func (h *handler) bbDisksGet(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	found, ok := h.recordFound(w)
	if !ok {
		return
	}
	rec := blackbox.RecordingLetter(found.Settings.Folder)
	out := bbDisksState{
		Saved:          found.Settings.DiskDrives != nil,
		Selection:      diskSelectionOf(found.Settings.DiskDrives),
		RecordingDrive: rec,
		Drives:         []bbDiskDrive{},
	}
	for _, d := range bbDrivesRead() {
		out.Drives = append(out.Drives, diskDriveView(d, rec))
	}
	if h.demo {
		out.RecorderTakesIt = true
	} else if st := h.recorderStatus(r.Context()); st != nil {
		out.RecorderTakesIt = blackbox.SupportsDiskDrives(st.Capabilities)
		out.Disks = st.Disks
	}
	if !out.RecorderTakesIt {
		out.TooOld = disksTooOld
	}
	writeJSON(w, http.StatusOK, out, 64<<10)
}

/* --------------------------------------------------------------- the plan */

// plannedDisks is a request worked out against the saved settings.
type plannedDisks struct {
	settings blackbox.DiskDrivesSettings
	plan     bbDisksChange
}

func diskAddProblem(ps *[]bbDiskProblem, field string, index int, value, msg string) {
	p := bbDiskProblem{Field: field, Value: value, Message: msg}
	if index >= 0 {
		i := index
		p.Index = &i
	}
	*ps = append(*ps, p)
}

// diskCleanLetter reads one drive letter the way a person writes it: "e", "E" and "E:" all mean E.
func diskCleanLetter(raw string) (string, bool) {
	t := strings.ToUpper(strings.TrimSpace(raw))
	t = strings.TrimSuffix(t, ":")
	if len(t) == 1 && t[0] >= 'A' && t[0] <= 'Z' {
		return t, true
	}
	return "", false
}

// diskDiff returns what is in after and not in before, and the reverse (case ignored), in list order.
func diskDiff(before, after []string) (added, removed []string) {
	added, removed = []string{}, []string{}
	has := func(list []string, s string) bool {
		return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
	}
	for _, s := range after {
		if !has(before, s) {
			added = append(added, s)
		}
	}
	for _, s := range before {
		if !has(after, s) {
			removed = append(removed, s)
		}
	}
	return added, removed
}

// diskProblems checks a request with the recorder's own rules (Config.Validate, NormalizeDiskPath) and the picker's words. It returns the
// settings to save when there is no problem. Every problem found is returned, not just the first.
func diskProblems(req bbDisksRequest, rec string) (blackbox.DiskDrivesSettings, []bbDiskProblem) {
	var ps []bbDiskProblem
	set := blackbox.DiskDrivesSettings{Mode: strings.ToLower(strings.TrimSpace(req.Mode))}
	switch set.Mode {
	case blackbox.DiskModeRecording, blackbox.DiskModeAll, blackbox.DiskModeSelected:
	default:
		diskAddProblem(&ps, "mode", -1, req.Mode, "Mode must be recording, all or selected.")
	}
	if set.Mode != blackbox.DiskModeSelected && len(req.Letters) > 0 && set.Mode != "" {
		diskAddProblem(&ps, "letters", -1, "", "Drive letters can be chosen only when the mode is selected.")
	}
	letters := map[string]bool{}
	for i, raw := range req.Letters {
		l, ok := diskCleanLetter(raw)
		switch {
		case !ok:
			diskAddProblem(&ps, "letters", i, raw, "A drive letter is one letter from A to Z, such as E.")
		case letters[l]:
			diskAddProblem(&ps, "letters", i, raw, "That drive is already in the list.")
		default:
			letters[l] = true
			set.Letters = append(set.Letters, l)
		}
	}
	paths := map[string]bool{}
	for i, raw := range req.Shares {
		n, err := blackbox.NormalizeDiskPath(raw)
		switch {
		case err != nil:
			diskAddProblem(&ps, "shares", i, raw, err.Error())
			continue
		case paths[strings.ToLower(n)]:
			diskAddProblem(&ps, "shares", i, raw, "That path is already in the list.")
			continue
		}
		paths[strings.ToLower(n)] = true
		if root := n[:1]; len(n) == 3 && n[1] == ':' && (letters[root] || root == rec) {
			diskAddProblem(&ps, "shares", i, raw, "That drive is already in the list.")
			continue
		}
		set.Shares = append(set.Shares, n)
	}
	if len(ps) == 0 {
		count := len(set.Letters) + len(set.Shares)
		if count > blackbox.MaxDiskEntries {
			diskAddProblem(&ps, "selection", -1, "", disksListFull)
		}
	}
	return set, ps
}

// watching counts the drives and paths the card shows for a selection: the recording drive, the chosen letters and the paths. With
// "all" the fixed drives of this PC stand in for the letters.
func diskWatching(set blackbox.DiskDrivesSettings, rec string, drives []bbDriveInfo) int {
	have := map[string]bool{}
	if rec != "" {
		have[rec] = true
	}
	switch set.Mode {
	case blackbox.DiskModeSelected:
		for _, l := range set.Letters {
			have[l] = true
		}
	case blackbox.DiskModeAll:
		for _, d := range drives {
			if d.Type == blackbox.DiskTypeFixed {
				have[d.Letter] = true
			}
		}
	}
	return len(have) + len(set.Shares)
}

// planDisks works out what a request changes. It reads the saved settings and writes nothing. A failure is answered and ok is false.
func (h *handler) planDisks(w http.ResponseWriter, req bbDisksRequest, found *blackbox.LocalFound) (plannedDisks, bool) {
	rec := blackbox.RecordingLetter(found.Settings.Folder)
	set, problems := diskProblems(req, rec)
	if len(problems) == 0 {
		// The recorder's own rules decide last, so a plan never says yes to what a save would refuse (the 16 with the recording drive, ...).
		cfg := *found.Settings
		cfg.DiskDrives = &set
		if err := cfg.Validate(); err != nil {
			if strings.Contains(err.Error(), "at most") {
				diskAddProblem(&problems, "selection", -1, "", disksListFull)
			} else {
				writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
				return plannedDisks{}, false
			}
		}
	}
	if len(problems) > 0 {
		msg := problems[0].Message
		writeJSON(w, http.StatusUnprocessableEntity, bbDisksRefused{
			bbFailure: bbFailure{Error: msg, Reason: bbReasonBadDisks, What: msg},
			Problems:  problems,
		}, 16384)
		return plannedDisks{}, false
	}
	before := diskSelectionOf(found.Settings.DiskDrives)
	after := diskSelectionOf(&set)
	drives := bbDrivesRead()
	plan := bbDisksChange{
		Before: before, After: after, Saved: found.Settings.DiskDrives != nil, RecordingDrive: rec,
		Watching: diskWatching(set, rec, drives), Notes: []string{},
		Settings: map[string]any{"diskDrives": set},
	}
	plan.AddedLetters, plan.RemovedLetters = diskDiff(before.Letters, after.Letters)
	plan.AddedShares, plan.RemovedShares = diskDiff(before.Shares, after.Shares)
	plan.Changed = !plan.Saved || before.Mode != after.Mode || len(plan.AddedLetters)+len(plan.RemovedLetters)+len(plan.AddedShares)+len(plan.RemovedShares) > 0
	for _, l := range set.Letters {
		for _, d := range drives {
			if d.Letter == l && d.Type != blackbox.DiskTypeFixed {
				plan.Notes = append(plan.Notes, fmt.Sprintf("%s: is a %s drive. It is listed but never read, because it can disappear or hang.", l, d.Type))
			}
		}
	}
	if plan.Changed {
		plan.Notes = append(plan.Notes, "Saving restarts the recorder, so recording pauses for a few seconds.")
	}
	if req.Check {
		now := time.Now().UTC()
		for _, p := range plan.AddedShares {
			plan.Paths = append(plan.Paths, bbPaths.check(p, now))
		}
	}
	return plannedDisks{settings: set, plan: plan}, true
}

// disksGate stops a request for a recorder that does not read the setting. ok is false when it was answered.
func (h *handler) disksGate(ctx context.Context, w http.ResponseWriter) bool {
	if !h.recorderTakesDisks(ctx) {
		disksTooOldAnswer(w)
		return false
	}
	return true
}

func (h *handler) bbDisksPlanRoute(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	var req bbDisksRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	found, ok := h.recordFound(w)
	if !ok {
		return
	}
	p, ok := h.planDisks(w, req, found)
	if !ok || !h.disksGate(r.Context(), w) {
		return
	}
	writeJSON(w, http.StatusOK, p.plan, 16384)
}

/* --------------------------------------------------------------- the save */

func (h *handler) bbDisksSet(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	var req bbDisksRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Check = false // a save never starts reads of its own
	found, ok := h.recordFound(w)
	if !ok {
		return
	}
	p, ok := h.planDisks(w, req, found)
	if !ok || !h.disksGate(r.Context(), w) {
		return
	}
	if !p.plan.Changed {
		writeJSON(w, http.StatusOK, bbDisksSaved{bbApplyAnswer: bbApplyAnswer{OK: true}, bbDisksChange: p.plan}, 16384)
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	// The settings are read again under the lock: only diskDrives is replaced, so a change made meanwhile to anything else is kept.
	found, ok = h.recordFound(w)
	if !ok {
		return
	}
	cfg := *found.Settings
	set := p.settings
	cfg.DiskDrives = &set
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	applied, ok := bbApplyHeld(ctx, w, pc, found, cfg)
	if !ok {
		return
	}
	// Only the mode and the counts are logged: never a share name.
	h.event(r, "blackbox_disks_saved", "mode", set.Mode, "letters", len(set.Letters), "shares", len(set.Shares))
	writeJSON(w, http.StatusOK, bbDisksSaved{bbApplyAnswer: applied, bbDisksChange: p.plan, Wrote: true}, 16384)
}
