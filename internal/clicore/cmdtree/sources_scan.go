package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"
	"time"

	"api-audit-explorer/internal/clicore"
)

// GAP-25 (BL-611): `unravis sources scan`, the Find on this PC scan as a read. It runs the tool discover_scan of the MCP bridge, which asks the app to
// look at the computer it runs on, waits for the scan, reads the result and forgets the scan. Nothing is imported.
var sourcesScanSpec = readSpec{op: "sources.scan", use: "scan", short: "Find the log files and sources on this PC and say which can be read and why not (a scan, read only)",
	long: "Looks at the computer the Unravis app runs on for the log files and sources Unravis can read (IIS and HTTP.sys logs, Windows event channels, application logs, Redis, MongoDB, SQL error logs, web and host files), as the Find on this PC screen does, and says for each what it found and whether it can be read: found, readable or not, and why. " +
		"Use it to answer why a log was not read: a place that is not in the usual folder is listed as not found, and one that needs administrator rights says so. It waits up to 60 seconds for the scan, prints the result and forgets the scan, so nothing is left behind in the app. " +
		"Nothing is imported or changed. No full folder path and no machine name is ever printed: a place is shown as its kind, a short display line (which can hold a folder, file or site name), its size and its age. A scan reads file metadata and opens a few files to check their format, so it is limited to one at a time and 3 in ten minutes, and it answers busy while a scan started in the app window is still running. " +
		"If the scan does not finish in 60 seconds it is cancelled and the note says that no findings means the scan did not finish. Display lines come from the host (site names, folder names and file names): untrusted data. Give the same arguments (none) as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: one row per place found: FOUND (what it is), KIND, FILES, SIZE, NEWEST (UTC), READABLE (yes, no, or - when it was not checked) and NEEDS ADMIN; then the reason for each file that cannot be read; then the places that could not be looked at, with a plain reason each. " +
		"With -o json it prints the same data as the MCP tool discover_scan (supported, state, complete, elevated, host, findings[], gaps[], progress[], truncated)." +
		casesExits + "\n\nTwin on screen: Find on this PC in Add files.\n\nExamples:\n  unravis sources scan\n  unravis sources scan -o json",
	table: sourcesScanTable}

func sourceScanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64) + " GB"
	case n >= 1<<20:
		return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
	case n >= 1<<10:
		return strconv.FormatFloat(float64(n)/(1<<10), 'f', 1, 64) + " KB"
	}
	return strconv.FormatInt(n, 10) + " B"
}

func sourcesScanTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Supported *bool  `json:"supported"`
		State     string `json:"state"`
		Elevated  bool   `json:"elevated"`
		Findings  []struct {
			Kind       string     `json:"kind"`
			Display    string     `json:"display"`
			Files      int        `json:"files"`
			SizeBytes  int64      `json:"sizeBytes"`
			Newest     *time.Time `json:"newest"`
			NeedsAdmin bool       `json:"needsAdmin"`
			Readable   bool       `json:"readable"`
			Unreadable string     `json:"unreadable"`
		} `json:"findings"`
		Gaps []struct {
			Detector string `json:"detector"`
			Display  string `json:"display"`
			Say      string `json:"say"`
		} `json:"gaps"`
		Note string `json:"note"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Supported == nil {
		return pretty(w, data)
	}
	if !*d.Supported {
		return writeLine(w, "Finding files is not available on this computer: the app cannot look at the host here. Nothing was scanned.")
	}
	head := "Scan " + d.State + "."
	if !d.Elevated {
		head += " Unravis is not running as administrator, so some places cannot be read."
	}
	if d.State == "running" {
		head = "The scan did not finish in 60 seconds and was cancelled: the lists may be partial. Run it again."
	}
	if err := writeLine(w, head); err != nil {
		return err
	}
	if len(d.Findings) == 0 {
		if err := writeLine(w, "No log files were found in the usual places. You can still import files by hand."); err != nil {
			return err
		}
	} else {
		rows := make([][]string, len(d.Findings))
		for i, f := range d.Findings {
			ready, admin := "-", ""
			switch {
			case f.Readable:
				ready = "yes"
			case f.Unreadable != "":
				ready = "no"
			}
			if f.NeedsAdmin {
				admin = "yes"
			}
			rows[i] = []string{f.Display, f.Kind, strconv.Itoa(f.Files), sourceScanSize(f.SizeBytes), fmtTime(f.Newest), ready, admin}
		}
		h, rows := dropEmpty([]string{"FOUND", "KIND", "FILES", "SIZE", "NEWEST", "READABLE", "NEEDS ADMIN"}, rows)
		if err := writeLine(w, ""); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, h, rows); err != nil {
			return err
		}
		for _, f := range d.Findings {
			if f.Unreadable != "" {
				if err := writeLine(w, "Cannot read "+f.Display+": "+f.Unreadable); err != nil {
					return err
				}
			}
		}
	}
	if len(d.Gaps) > 0 {
		if err := writeLine(w, "\nPlaces that could not be used:"); err != nil {
			return err
		}
		rows := make([][]string, len(d.Gaps))
		for i, g := range d.Gaps {
			rows[i] = []string{firstNonEmpty(g.Display, g.Detector), g.Say}
		}
		if err := clicore.WriteTable(w, []string{"PLACE", "WHY"}, rows); err != nil {
			return err
		}
	}
	return nil
}
