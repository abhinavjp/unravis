package cmdtree

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
)

// FID-22: 'blackbox disks get' reads the saved Disk space choice, the local drives and the recorder's rows.
// 'blackbox disks plan' says what a choice would do. They run the tool code of the MCP bridge
// (blackbox_get_disks, blackbox_plan_disks), so the call limit (6 a minute, one at a time, shared with the other Blackbox verbs) and the
// checks of the arguments are the ones of that code and are checked there, not here.
//
// 'disks plan' WRITES NOTHING. BBM-1 keeps every change to the recorder's settings in the app window, so the verb runs the plan operation
// (blackbox.disks.plan) and prints what would change. It is a plan by its name, so it needs no --yes. The choice itself is made in the
// Blackbox page of the app.

const bbdExits = "\n\nExit codes: 0 done; 2 a flag or value is wrong (a missing --mode, a mode that does not exist, a drive letter that is not A to Z, a path that is not a full path such as \\\\fileserver\\backups or D:\\Archive, a path or drive listed twice, more than 16 drives and paths); " +
	"3 the Unravis app is not running or not reachable, no Blackbox is installed on this PC, its settings cannot be read, the recorder is too old to take a choice of drives, or the call limit was hit (OWNER_BUSY: wait a minute and run it again); " +
	"4 not allowed (for example the case is locked); 6 stopped or timed out; 1 an internal error. " +
	"With -o json a failure prints an envelope whose error.code is the name (INVALID_ARGUMENT, UPSTREAM_UNAVAILABLE, OWNER_BUSY and so on), and the exit code is the number above."

var blackboxDisksGetSpec = readSpec{op: "blackbox.disks.get", use: "get", short: "Which drives and shares the Disk space card watches, and how each one reads (a live read)",
	long: "Reads which drives and shares the Disk space card of the Blackbox on this PC watches: the saved choice, the local drives of this PC, and the rows the recorder reports for each watched drive or path. " +
		"Read only. It reads the Blackbox installed on this PC only. At most 6 Blackbox calls a minute are allowed, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input); there are none.\n\n" +
		"Output: MODE is recording (only the recording drive), all (every fixed drive, including one added later) or selected (the recording drive plus the chosen letters), with LETTERS and SHARES under it; " +
		"a Blackbox with no saved choice shows recording and says so. RECORDING DRIVE is always watched. RECORDER says whether it is new enough to take a choice. DRIVES lists the local drives of this PC; one that is not a fixed drive is listed but never read. " +
		"Then one row per watched drive or path: WHERE is the drive letter or the path; KIND is fixed, removable, network, optical, other, share or folder; " +
		"STATE is ok, waiting (a read is running or has not answered yet: never an error, the last good reading is kept), unreachable (Windows said no; the reason follows) or skipped (never read); FREE is the last good reading with its age. " +
		"With -o json it prints the same data as the MCP tool blackbox_get_disks." +
		bbdExits + "\n\nExamples:\n  unravis blackbox disks get\n  unravis blackbox disks get -o json",
	table: blackboxDisksGetTable}

var blackboxDisksPlanSpec = readSpec{op: "blackbox.disks.plan", use: "plan --mode MODE [--letter L] [--share PATH] [--check]", short: "Say what a choice of drives and shares would do (a plan: nothing is written)",
	long: "Works out what a choice of which drives and shares the Disk space card watches would do, against the settings saved now. Give the whole choice: --mode, the drive letters for selected (repeat --letter) and any shares or folders (repeat --share). " +
		"NOTHING IS WRITTEN: the choice is made in the Blackbox page of the Unravis app, never by the command line (the owner's rule BBM-1). " +
		"A path is checked with the recorder's own rules and refused with the plain reason and the entry that is wrong (exit 2). A recorder that is too old to take a choice is refused with exit 3. " +
		"With --check each new share is also read, on the app's side, as the app's Windows account. The check never waits: STATE waiting means a read is still running (a slow share is not an error), so run the same command again to see ok or unreachable. " +
		"At most 6 Blackbox calls a minute are allowed, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: MODE is the mode, then CHANGES (what would be added and removed, or that nothing would change), BEFORE and AFTER (the choice now and the choice it would become), WATCHING (how many drives and paths the card would show, the recording drive included), " +
		"the NOTES (a drive that is never read, the restart a save causes), the CHECK of each new share when --check was given (WHERE, STATE, and the reading or reason), and a line that nothing was written. " +
		"With -o json it prints the same data as the MCP tool blackbox_plan_disks (applied is always false)." +
		bbdExits + "\n\nExamples:\n  unravis blackbox disks plan --mode recording\n  unravis blackbox disks plan --mode selected --letter E --share \\\\fileserver\\backups\n  unravis blackbox disks plan --mode all --share D:\\Archive --check -o json",
	flags: []fieldFlag{{"mode", "mode", "recording (only the recording drive), all (every fixed drive) or selected (the recording drive plus --letter)", kString, true},
		{"letter", "letters", "a drive letter to watch, only with --mode selected (repeat for more); the recording drive is always watched", kStrings, false},
		{"share", "shares", `a full path to a share or local folder, such as \\fileserver\backups, in any mode (repeat for more); at most 16 drives and paths together`, kStrings, false},
		{"check", "check", "also read each new share, on the app's side; it never waits, so run the command again while STATE is waiting", kBool, false}},
	table: blackboxDisksPlanTable}

func blackboxDisksSpecs() []readSpec {
	return []readSpec{blackboxDisksGetSpec, blackboxDisksPlanSpec}
}

// bbdSelection is the choice, as the answers carry it.
type bbdSelection struct {
	Mode    string   `json:"mode"`
	Letters []string `json:"letters"`
	Shares  []string `json:"shares"`
}

// words says a choice in one line: "recording", or "selected: E, F and 2 paths".
func (s bbdSelection) words() string {
	out := s.Mode
	if out == "" {
		out = "recording"
	}
	var parts []string
	if len(s.Letters) > 0 {
		parts = append(parts, "letters "+strings.Join(s.Letters, ", "))
	}
	if len(s.Shares) > 0 {
		parts = append(parts, strings.Join(s.Shares, ", "))
	}
	if len(parts) > 0 {
		out += " (" + strings.Join(parts, "; ") + ")"
	}
	return out
}

// bbdRow is one row the recorder reports.
type bbdRow struct {
	Letter      string   `json:"letter"`
	Path        string   `json:"path"`
	Type        string   `json:"type"`
	Recording   bool     `json:"recording"`
	State       string   `json:"state"`
	Reason      string   `json:"reason"`
	FreePercent *float64 `json:"freePercent"`
	LastGoodAt  string   `json:"lastGoodAt"`
}

var bbdRowHeader = []string{"WHERE", "KIND", "STATE", "FREE"}

// bbdRowFree says the last good reading of a row, or why there is none.
func bbdRowFree(r bbdRow) string {
	var parts []string
	if r.FreePercent != nil {
		parts = append(parts, trimFloat(*r.FreePercent)+"% free")
	}
	if r.LastGoodAt != "" {
		parts = append(parts, "read "+r.LastGoodAt)
	}
	if r.Reason != "" {
		parts = append(parts, "Windows says: "+r.Reason)
	}
	return strings.Join(parts, ", ")
}

func trimFloat(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

func blackboxDisksGetTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Saved           bool         `json:"saved"`
		Selection       bbdSelection `json:"selection"`
		RecordingDrive  string       `json:"recordingDrive"`
		RecorderTakesIt bool         `json:"recorderTakesIt"`
		TooOld          string       `json:"tooOld"`
		Drives          []struct {
			Letter    string `json:"letter"`
			Label     string `json:"label"`
			Type      string `json:"type"`
			Pickable  bool   `json:"pickable"`
			Recording bool   `json:"recording"`
		} `json:"drives"`
		Disks *struct {
			Mode string   `json:"mode"`
			Rows []bbdRow `json:"rows"`
			More int      `json:"more"`
		} `json:"disks"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Selection.Mode == "" {
		return pretty(w, data)
	}
	mode := "Mode: " + d.Selection.words()
	if !d.Saved {
		mode += " (nothing is saved yet: the card shows the recording drive only)"
	}
	lines := []string{mode}
	if d.RecordingDrive != "" {
		lines = append(lines, "Recording drive: "+d.RecordingDrive+" (always watched)")
	}
	if d.RecorderTakesIt {
		lines = append(lines, "Recorder: takes a choice of drives")
	} else {
		lines = append(lines, "Recorder: "+d.TooOld)
	}
	var drives []string
	for _, x := range d.Drives {
		s := x.Letter
		if x.Label != "" {
			s += " " + x.Label
		}
		if !x.Pickable {
			s += " (" + x.Type + ", never read)"
		}
		drives = append(drives, s)
	}
	if len(drives) > 0 {
		lines = append(lines, "Drives of this PC: "+strings.Join(drives, "; "))
	}
	for _, l := range lines {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	if d.Disks == nil || len(d.Disks.Rows) == 0 {
		return writeLine(w, "The recorder has not reported any rows yet.")
	}
	rows := make([][]string, len(d.Disks.Rows))
	for i, r := range d.Disks.Rows {
		where := r.Letter
		if r.Path != "" {
			where = r.Path
		} else if r.Recording {
			where += " (recording)"
		}
		rows[i] = []string{where, r.Type, r.State, bbdRowFree(r)}
	}
	if err := clicore.WriteTable(w, bbdRowHeader, rows); err != nil {
		return err
	}
	if d.Disks.More > 0 {
		return writeLine(w, itoa(d.Disks.More)+" more local drives are not shown: the card holds 16 rows.")
	}
	return nil
}

func blackboxDisksPlanTable(w io.Writer, data json.RawMessage) error {
	var p struct {
		Changed        bool         `json:"changed"`
		Before         bbdSelection `json:"before"`
		After          bbdSelection `json:"after"`
		AddedLetters   []string     `json:"addedLetters"`
		RemovedLetters []string     `json:"removedLetters"`
		AddedShares    []string     `json:"addedShares"`
		RemovedShares  []string     `json:"removedShares"`
		Watching       int          `json:"watching"`
		Paths          []struct {
			Path        string   `json:"path"`
			Type        string   `json:"type"`
			State       string   `json:"state"`
			Reason      string   `json:"reason"`
			FreePercent *float64 `json:"freePercent"`
		} `json:"paths"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal(data, &p); err != nil || p.After.Mode == "" {
		return pretty(w, data)
	}
	var changes []string
	add := func(verb string, list []string) {
		if len(list) > 0 {
			changes = append(changes, verb+" "+strings.Join(list, ", "))
		}
	}
	add("watch letters", p.AddedLetters)
	add("stop watching letters", p.RemovedLetters)
	add("watch", p.AddedShares)
	add("stop watching", p.RemovedShares)
	said := "nothing would change"
	switch {
	case len(changes) > 0:
		said = strings.Join(changes, "; ")
	case p.Changed:
		said = "save the choice: " + p.After.Mode
	}
	lines := []string{"Changes: " + said, "Before: " + p.Before.words(), "After: " + p.After.words(), "Watching: " + itoa(p.Watching) + " drives and paths"}
	for _, n := range p.Notes {
		lines = append(lines, "Note: "+n)
	}
	for _, l := range lines {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	if len(p.Paths) > 0 {
		rows := make([][]string, len(p.Paths))
		for i, c := range p.Paths {
			free := ""
			if c.FreePercent != nil {
				free = trimFloat(*c.FreePercent) + "% free"
			}
			if c.Reason != "" {
				free = "Windows says: " + c.Reason
			}
			rows[i] = []string{c.Path, c.Type, c.State, free}
		}
		if err := clicore.WriteTable(w, bbdRowHeader, rows); err != nil {
			return err
		}
	}
	return writeLine(w, "Nothing was written. Make the change in the Blackbox page of the Unravis app.")
}

// addBlackboxDisks adds the 'blackbox disks' group with its get and plan commands.
func (st *state) addBlackboxDisks(group *cobra.Command) {
	disks := &cobra.Command{Use: "disks", Short: "Which drives and shares the Disk space card watches", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return st.groupHelp(c) }}
	disks.AddCommand(blackboxDisksGetSpec.command(st), blackboxDisksPlanSpec.command(st))
	group.AddCommand(disks)
}
