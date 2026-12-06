package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// FID-22: two Blackbox tools for "which drives to watch" on the Disk space card: blackbox_get_disks (the saved choice, the drives of this PC and
// the recorder's own rows) and blackbox_plan_disks (what a choice would change). They are the MCP twins of the picker and of the routes
// GET /blackbox/this-pc/disks and POST /blackbox/this-pc/disks/plan.
//
// blackbox_plan_disks WRITES NOTHING. BBM-1 keeps every change to the recorder's settings in the app window, so the tool calls the plan
// route and the person applies it in the app (POST /blackbox/this-pc/disks is window-only). The drives of this PC come with the get tool
// (it also answers what GET /blackbox/this-pc/drives answers), so there is no third tool for them.
//
// Checking a path never waits: with check true the plan starts a read of each new share on the app's side and answers "waiting" at once; ask
// again to see the result. A slow share is never an error (owner rule LOAD NOT DURATION). Both tools go through the Blackbox tools' own limits
// (one call at a time, six a minute, refused on a scoped bridge).

const (
	bbdMaxPaths  = 16  // shares and folders in one choice (the recorder's own limit counts drives and paths together)
	bbdMaxDrives = 26  // letters of this PC
	bbdMaxRows   = 16  // rows of the recorder's /status
	bbdMaxPath   = 260 // characters of one path
)

// bbdOld is the sentence the dashboard sends for a recorder that does not read the drive choice (a 409 with the reason recorder-too-old).
// It is matched whole so the tool can answer with its own copy of the words.
const bbdOld = "This recorder is too old to choose which drives to watch. Update it first."

var bbdLetterPattern = regexp.MustCompile(`^[A-Za-z]:?$`)

var bbdModes = []string{"recording", "all", "selected"}

// cleanDiskPath strips control and format characters from a path and caps it at 260 characters.
func cleanDiskPath(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > bbdMaxPath {
		s = string([]rune(s)[:bbdMaxPath])
	}
	return s
}

func cleanDiskPaths(in []string, n int) []string {
	out := []string{}
	for _, s := range capSlice(in, n) {
		out = append(out, cleanDiskPath(s))
	}
	return out
}

// ---- what the tools return: MCP-owned structs, the allow-list ----

// BlackboxDisksSelection is the choice: the mode (recording, all or selected), the chosen drive letters and the shares and folders.
type BlackboxDisksSelection struct {
	Mode    string   `json:"mode"`
	Letters []string `json:"letters"`
	Shares  []string `json:"shares"`
}

// BlackboxDiskDrive is one local drive of this PC.
type BlackboxDiskDrive struct {
	Letter     string  `json:"letter"`
	Label      string  `json:"label"`
	Type       string  `json:"type"`
	System     bool    `json:"system"`
	FreeBytes  *uint64 `json:"freeBytes"`
	TotalBytes *uint64 `json:"totalBytes"`
	Pickable   bool    `json:"pickable"`
	Recording  bool    `json:"recording,omitempty"`
	Note       string  `json:"note,omitempty"`
}

// BlackboxDiskRow is one row the recorder reports for the Disk space card: a drive, a share or a folder with its state.
type BlackboxDiskRow struct {
	Letter      string     `json:"letter,omitempty"`
	Path        string     `json:"path,omitempty"`
	Label       string     `json:"label,omitempty"`
	Type        string     `json:"type"`
	Recording   bool       `json:"recording,omitempty"`
	State       string     `json:"state"`
	Reason      string     `json:"reason,omitempty"`
	FreePercent *float64   `json:"freePercent,omitempty"`
	FreeBytes   *uint64    `json:"freeBytes,omitempty"`
	TotalBytes  *uint64    `json:"totalBytes,omitempty"`
	LastGoodAt  *time.Time `json:"lastGoodAt,omitempty"`
}

// BlackboxDiskStatus is the recorder's own view: the mode it runs with and its rows.
type BlackboxDiskStatus struct {
	Mode string            `json:"mode"`
	Rows []BlackboxDiskRow `json:"rows"`
	More int               `json:"more,omitempty"`
}

// BlackboxDiskPathCheck is the check of one new share or folder: waiting (a read is running, ask again), ok or unreachable.
type BlackboxDiskPathCheck struct {
	Path        string     `json:"path"`
	Type        string     `json:"type"`
	State       string     `json:"state"`
	Reason      string     `json:"reason,omitempty"`
	FreePercent *float64   `json:"freePercent,omitempty"`
	FreeBytes   *uint64    `json:"freeBytes,omitempty"`
	TotalBytes  *uint64    `json:"totalBytes,omitempty"`
	CheckedAt   *time.Time `json:"checkedAt,omitempty"`
}

type bbdStateIn struct {
	Saved           bool                   `json:"saved"`
	Selection       BlackboxDisksSelection `json:"selection"`
	RecordingDrive  string                 `json:"recordingDrive"`
	RecorderTakesIt bool                   `json:"recorderTakesIt"`
	TooOld          string                 `json:"tooOld"`
	Drives          []BlackboxDiskDrive    `json:"drives"`
	Disks           *BlackboxDiskStatus    `json:"disks"`
}

type bbdPlanIn struct {
	Changed        bool                    `json:"changed"`
	Before         BlackboxDisksSelection  `json:"before"`
	After          BlackboxDisksSelection  `json:"after"`
	Saved          bool                    `json:"saved"`
	AddedLetters   []string                `json:"addedLetters"`
	RemovedLetters []string                `json:"removedLetters"`
	AddedShares    []string                `json:"addedShares"`
	RemovedShares  []string                `json:"removedShares"`
	Watching       int                     `json:"watching"`
	RecordingDrive string                  `json:"recordingDrive"`
	Paths          []BlackboxDiskPathCheck `json:"paths"`
	Notes          []string                `json:"notes"`
}

type bbdPlanBody struct {
	Mode    string   `json:"mode"`
	Letters []string `json:"letters"`
	Shares  []string `json:"shares"`
	Check   bool     `json:"check,omitempty"`
}

func cleanDisksSelection(s BlackboxDisksSelection) BlackboxDisksSelection {
	return BlackboxDisksSelection{Mode: cleanText(s.Mode), Letters: cleanList(s.Letters, bbdMaxDrives), Shares: cleanDiskPaths(s.Shares, bbdMaxPaths)}
}

func cleanDiskRow(r BlackboxDiskRow) BlackboxDiskRow {
	r.Letter, r.Path, r.Label = cleanText(r.Letter), cleanDiskPath(r.Path), cleanText(r.Label)
	r.Type, r.State, r.Reason = cleanText(r.Type), cleanText(r.State), cleanText(r.Reason)
	return r
}

func cleanPathCheck(c BlackboxDiskPathCheck) BlackboxDiskPathCheck {
	c.Path, c.Type, c.State, c.Reason = cleanDiskPath(c.Path), cleanText(c.Type), cleanText(c.State), cleanText(c.Reason)
	return c
}

// bbdFailure turns the failure body of a disks route into one of the fixed errors below. Only these reasons count; anything else is left
// to the bridge's own status handling. A refused choice names which entry is wrong, in the fixed sentences of the recorder's own rules.
func bbdFailure(_ int, body []byte) error {
	var f struct {
		Reason   string `json:"reason"`
		What     string `json:"what"`
		Problems []struct {
			Field   string `json:"field"`
			Index   *int   `json:"index"`
			Message string `json:"message"`
		} `json:"problems"`
	}
	if json.Unmarshal(body, &f) != nil {
		return nil //nolint:nilerr // a body that is not the failure shape is left to the bridge's own status handling
	}
	switch f.Reason {
	case "recorder-too-old":
		if f.What == bbdOld {
			return coded(CodeBackendUnavailable, bbdOld)
		}
	case "bad-disks":
		var parts []string
		for _, p := range capSlice(f.Problems, bbdMaxPaths+2) {
			where := cleanText(p.Field)
			if p.Index != nil {
				where = fmt.Sprintf("%s entry %d", where, *p.Index+1)
			}
			parts = append(parts, where+": "+cleanText(p.Message))
		}
		if len(parts) == 0 {
			parts = append(parts, "that choice cannot be made")
		}
		return coded(CodeInvalidArguments, "That choice of drives cannot be made. "+strings.Join(parts, " "))
	}
	return bbrFailure(0, body)
}

type bbdOp int

const (
	bbdOpGet bbdOp = iota + 1
	bbdOpPlan
)

var bbdOps = map[bbdOp]bbrRouteSpec{
	bbdOpGet:  {http.MethodGet, "/this-pc/disks", bbrAreaNone},
	bbdOpPlan: {http.MethodPost, "/this-pc/disks/plan", bbrAreaNone},
}

func (b *Bridge) bbdRequest(ctx context.Context, op bbdOp, input, out any) error {
	if err := b.bbScopeCheck(); err != nil {
		return err
	}
	spec, ok := bbdOps[op]
	if !ok {
		return coded(CodeInternal, "Blackbox operation is not allowed")
	}
	path, err := blackboxLocalPath(spec, "")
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
	return b.sendWith(ctx, spec.method, path, payload, out, bbdFailure)
}

// ---- the tools ----

func (b *Bridge) blackboxGetDisks(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	var in bbdStateIn
	if err := b.bbdRequest(ctx, bbdOpGet, nil, &in); err != nil {
		return nil, err
	}
	drives := []BlackboxDiskDrive{}
	for _, d := range capSlice(in.Drives, bbdMaxDrives) {
		d.Letter, d.Label, d.Type, d.Note = cleanText(d.Letter), cleanText(d.Label), cleanText(d.Type), cleanText(d.Note)
		drives = append(drives, d)
	}
	var disks any
	if in.Disks != nil {
		rows := []BlackboxDiskRow{}
		for _, r := range capSlice(in.Disks.Rows, bbdMaxRows) {
			rows = append(rows, cleanDiskRow(r))
		}
		disks = BlackboxDiskStatus{Mode: cleanText(in.Disks.Mode), Rows: rows, More: in.Disks.More}
	}
	var tooOld any
	if in.TooOld != "" {
		tooOld = bbdOld
	}
	return map[string]any{
		"saved": in.Saved, "selection": cleanDisksSelection(in.Selection), "recordingDrive": cleanText(in.RecordingDrive),
		"recorderTakesIt": in.RecorderTakesIt, "tooOld": tooOld, "drives": drives, "disks": disks,
		"note": "Which drives and shares the Disk space card watches on this PC. selection.mode is recording (only the recording drive), all (every fixed drive, including one added later) or selected (the recording drive plus selection.letters); selection.shares are full paths such as \\\\fileserver\\backups or E:\\Archive, allowed in every mode. saved false means the settings file has no choice yet and the card shows the recording drive only. recordingDrive is always watched. drives lists the local drives of this PC (pickable is true for a fixed drive; any other kind is listed but never read). disks is what the recorder itself reports, one row per watched drive or path, absent until it reports them: state is ok, waiting (a read is running or has not answered yet, never an error; the last good figures are kept), unreachable (Windows said no; reason is notFound, accessDenied, unavailable, notReady or unreadable) or skipped (a removable, mapped network or optical drive is never read). recorderTakesIt false means the recorder on this PC is too old to take a choice (tooOld says so). Use blackbox_plan_disks to see what a change would do.",
	}, nil
}

func (b *Bridge) blackboxPlanDisks(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Mode    string   `json:"mode"`
		Letters []string `json:"letters"`
		Shares  []string `json:"shares"`
		Check   bool     `json:"check"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	var err error
	switch {
	case !containsString(bbdModes, args.Mode):
		err = coded(CodeInvalidArguments, "mode must be one of: "+strings.Join(bbdModes, ", "))
	case len(args.Letters) > bbdMaxDrives || len(args.Shares) > bbdMaxPaths:
		err = coded(CodeInvalidArguments, "too many letters or paths: at most 16 drives and paths can be watched")
	}
	for i := 0; err == nil && i < len(args.Letters); i++ {
		if !bbdLetterPattern.MatchString(args.Letters[i]) {
			err = coded(CodeInvalidArguments, "letters must each be one drive letter from A to Z, such as E")
		}
	}
	for i := 0; err == nil && i < len(args.Shares); i++ {
		if utf8.RuneCountInString(args.Shares[i]) > bbdMaxPath*2 {
			err = coded(CodeInvalidArguments, "a path can have up to 260 characters")
		}
	}
	if err != nil {
		return nil, err
	}
	body := bbdPlanBody{Mode: args.Mode, Letters: nonNilStrings(args.Letters), Shares: nonNilStrings(args.Shares), Check: args.Check}
	var in bbdPlanIn
	if err := b.bbdRequest(ctx, bbdOpPlan, body, &in); err != nil {
		return nil, err
	}
	after := cleanDisksSelection(in.After)
	paths := []BlackboxDiskPathCheck{}
	for _, c := range capSlice(in.Paths, bbdMaxPaths) {
		paths = append(paths, cleanPathCheck(c))
	}
	return map[string]any{
		"applied": false, "changed": in.Changed, "before": cleanDisksSelection(in.Before), "after": after, "saved": in.Saved,
		"addedLetters": cleanList(in.AddedLetters, bbdMaxDrives), "removedLetters": cleanList(in.RemovedLetters, bbdMaxDrives),
		"addedShares": cleanDiskPaths(in.AddedShares, bbdMaxPaths), "removedShares": cleanDiskPaths(in.RemovedShares, bbdMaxPaths),
		"watching": in.Watching, "recordingDrive": cleanText(in.RecordingDrive), "paths": paths, "notes": cleanList(in.Notes, bbdMaxPaths),
		"settings": map[string]any{"diskDrives": map[string]any{"mode": after.Mode, "letters": after.Letters, "shares": after.Shares}},
		"note":     "Nothing was written: this is the plan of the choice, worked out against the settings saved on this PC (a plan replaces the whole choice: give every letter and path you want watched). watching counts the drives and paths the card would show, the recording drive included. paths is present only with check true: each new share or folder is read on the app's side, which never waits, so state waiting means a read is still running (a slow share is not an error): call again with the same arguments to see ok or unreachable. A refused choice names the entry that is wrong. To make the change, open the Blackbox page of the Unravis app: choosing drives is done in the app window, not by a tool.",
	}, nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// ---- catalog ----

func blackboxDisksTools() []map[string]any {
	modes := make([]any, len(bbdModes))
	for i, m := range bbdModes {
		modes[i] = m
	}
	common := "Read-only: it never changes the recorder's settings. Reads the Blackbox on this PC only. Works only for an AI tool run by the person on this PC, never for an AI host with a limited grant. It counts against the Blackbox tools' limit of 6 calls a minute, one at a time."
	defs := []struct {
		name, description string
		schema            map[string]any
	}{
		{"blackbox_get_disks", "Live query. Which drives and shares the Disk space card of the Blackbox on this PC watches: the saved choice (recording drive only, every fixed drive, or the recording drive plus chosen letters, and any share or folder paths), the local drives of this PC, and the rows the recorder reports for each watched drive or path with its state (ok, waiting, unreachable, skipped) and last good reading. It also says whether the recorder on this PC is new enough to take a choice. " + common,
			object(map[string]any{})},
		{"blackbox_plan_disks", "Live query. Plan a choice of which drives and shares the Disk space card watches. PLAN ONLY: nothing is written. Give the whole choice: a mode (recording, all or selected), the drive letters for selected, and any shares or folders as full paths (\\\\fileserver\\backups or E:\\Archive). It answers what would change, how many drives and paths the card would show, and refuses a bad path with the plain reason and which entry is wrong. With check true it also starts a read of each new share and answers waiting at once: call again to see the result; a slow share is never an error. The choice itself is made by the person in the Blackbox page of the Unravis app. A recorder that is too old to take a choice is refused with a plain message. " + common,
			object(map[string]any{
				"mode":    map[string]any{"type": "string", "enum": modes, "description": "recording: only the recording drive. all: every fixed drive, including one added later. selected: the recording drive plus letters."},
				"letters": map[string]any{"type": "array", "maxItems": bbdMaxDrives, "uniqueItems": true, "description": "Drive letters to watch, only with mode selected; the recording drive is always watched, listed or not.", "items": map[string]any{"type": "string", "pattern": bbdLetterPattern.String()}},
				"shares":  map[string]any{"type": "array", "maxItems": bbdMaxPaths, "description": "Full paths to shares or local folders in any mode, such as \\\\fileserver\\backups. At most 16 drives and paths together, counting the recording drive.", "items": map[string]any{"type": "string", "maxLength": bbdMaxPath * 2}},
				"check":   map[string]any{"type": "boolean", "description": "Also start a read of each new share. It never waits: waiting means a read is still running, so call again. The read signs in to that server as the Unravis program's Windows account."},
			}, "mode")},
	}
	out := make([]map[string]any, 0, len(defs))
	for _, d := range defs {
		out = append(out, map[string]any{"name": d.name, "description": d.description, "inputSchema": d.schema, "annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}})
	}
	return out
}
