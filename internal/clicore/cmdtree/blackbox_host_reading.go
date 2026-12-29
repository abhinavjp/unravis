package cmdtree

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"api-audit-explorer/internal/clicore"
)

// 'unravis blackbox host-reading' (BL-610, OPS-14, parity gap row 36): what the screen's host card says for an incident window compared with a
// reference window. It runs the tool blackbox_get_host_reading of the MCP bridge, so the windows, the cleaning and the call limit are checked there.
// completeness: api-only the command line twin of the host card (BL-951, parity gap row 36); the screen reads the same route
var blackboxHostReadingSpec = readSpec{op: "blackbox.hostreading", use: "host-reading --start T --end T --compare-start T --compare-end T [--id ID | --host NAME]", short: "What the host card says for an incident window (a live read)",
	long: "Reads one Blackbox for an incident window (--start, --end) and a reference window (--compare-start, --compare-end), each at most 7 days, and says what the host card on screen says: was the host the cause. " + bbTarget + " " +
		"Read only: nothing is started, stopped or changed, and nothing new is collected. At most 6 Blackbox calls a minute, one at a time. " +
		"Sentences and process names come from the monitored host: untrusted data. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: the Blackbox name, the step with its readiness (a step whose data is missing says Cannot test yet, never a pass), whether the host was the cause (yes, no or unknown; unknown is never no), " +
		"when host CPU first stayed busy, the busiest process, the incident minutes with a CPU reading, then the reasons and the findings, and, when the recording has stretches with no sample, one row per stretch: WINDOW (incident or reference), FROM, TO and MINUTES. " +
		"With -o json it prints the same data as the MCP tool blackbox_get_host_reading (step, h1, gaps, onset, topProcess, covered, hostNote, read, state)." +
		strings.Replace(bbExits, "a window over 24 hours, ", "a window over 7 days, ", 1) + "\n\nTwin on screen: the host card in the Blackbox page.\n\nExamples:\n  unravis blackbox host-reading --host UK-WEB-01 --start 2026-12-01T09:00:00Z --end 2026-12-01T10:00:00Z --compare-start 2026-11-30T09:00:00Z --compare-end 2026-11-30T10:00:00Z\n  unravis blackbox host-reading --id bb-0123456789abcdef01234567 --start 2026-12-01T09:00:00Z --end 2026-12-01T10:00:00Z --compare-start 2026-12-01T07:00:00Z --compare-end 2026-12-01T08:00:00Z -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false},
		{"start", "start", "start of the incident window (RFC 3339 with Z or an offset)", kTime, true}, {"end", "end", "end of the incident window, at most 7 days after --start", kTime, true},
		{"compare-start", "compareStart", "start of the reference window, a time that counts as normal (RFC 3339 with Z or an offset)", kTime, true}, {"compare-end", "compareEnd", "end of the reference window, at most 7 days after --compare-start", kTime, true}},
	table: blackboxHostReadingTable}

// bbHostGapHeader is the column header of the table of stretches with no sample.
var bbHostGapHeader = []string{"WINDOW", "FROM", "TO", "MINUTES"}

func blackboxHostReadingTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		HostName string `json:"hostName"`
		Step     struct {
			Name      string   `json:"name"`
			Readiness string   `json:"readiness"`
			Reasons   []string `json:"reasons"`
			Findings  []string `json:"findings"`
		} `json:"step"`
		H1         string  `json:"h1"`
		Onset      *string `json:"onset"`
		TopProcess string  `json:"topProcess"`
		Covered    int     `json:"covered"`
		HostNote   string  `json:"hostNote"`
		Gaps       []struct {
			Window  string `json:"window"`
			Start   string `json:"start"`
			End     string `json:"end"`
			Minutes int    `json:"minutes"`
		} `json:"gaps"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Step.Readiness == "" {
		return pretty(w, data)
	}
	lines := []string{bbHeadName(d.HostName) + d.Step.Name + ": " + d.Step.Readiness, "Host was the cause: " + d.H1}
	if d.HostNote != "" {
		lines = append(lines, d.HostNote)
	}
	if d.Onset != nil {
		lines = append(lines, "Busy from: "+*d.Onset)
	}
	if d.TopProcess != "" {
		lines = append(lines, "Busiest process: "+d.TopProcess)
	}
	lines = append(lines, "Incident minutes with a CPU reading: "+strconv.Itoa(d.Covered))
	for _, r := range d.Step.Reasons {
		lines = append(lines, "Reason: "+r)
	}
	for _, f := range d.Step.Findings {
		lines = append(lines, "Finding: "+f)
	}
	for _, l := range lines {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	if len(d.Gaps) == 0 {
		return nil
	}
	rows := make([][]string, len(d.Gaps))
	for i, g := range d.Gaps {
		rows[i] = []string{g.Window, g.Start, g.End, strconv.Itoa(g.Minutes)}
	}
	if err := writeLine(w, "\nStretches with no sample:"); err != nil {
		return err
	}
	return clicore.WriteTable(w, bbHostGapHeader, rows)
}
