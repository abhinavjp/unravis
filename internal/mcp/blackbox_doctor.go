package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/state"
)

const (
	bbDocMaxSay               = 400
	bbDocMaxFixStep           = 300
	bbDocMaxID                = 64
	bbDocMaxChecks            = 24
	bbDocMaxFixSteps          = 8
	bbDocMaxOnly              = 12
	bbDocMaxSQLPortCandidates = 8

	bbDocUnsupportedSay = "Blackbox doctor is not supported on this machine."
	bbDocUnknownSay     = "This check found a problem this tool cannot describe. Run unravis-blackbox doctor on the PC to see it."
)

var (
	bbDocVerdicts       = []string{"healthy", "degraded", "failing", "unknown"}
	bbDocStates         = []string{"ok", "warn", "fail", "unknown", "skipped"}
	bbDocSQLPortSources = []string{"registry-static", "registry-dynamic", "default"}
	bbDocVersionPattern = regexp.MustCompile(`^[0-9A-Za-z.+_-]{1,32}$`)
)

type bbDocRegKey struct {
	id     string
	reason string
}

var bbDocAllowedIDs, bbDocRegistry = buildBBDocRegistry()

func buildBBDocRegistry() (map[string]bool, map[bbDocRegKey]blackbox.DoctorReasonEntry) {
	entries := blackbox.DoctorReasonRegistryEntries()
	ids := make(map[string]bool, len(entries))
	reg := make(map[bbDocRegKey]blackbox.DoctorReasonEntry, len(entries))
	for _, e := range entries {
		ids[e.CheckID] = true
		reg[bbDocRegKey{id: e.CheckID, reason: e.Reason}] = e
	}
	return ids, reg
}

// BlackboxDoctorCheck is one dependency check in the doctor report, decoded through an allow-list.
type BlackboxDoctorCheck struct {
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Reason string   `json:"reason,omitempty"`
	Say    string   `json:"say,omitempty"`
	Fix    []string `json:"fix,omitempty"`
	// Answer is the shared internal/blackbox/state word for this check (nil for a healthy check or an
	// unmapped reason). It is decoded straight from the app's JSON: its own UnmarshalJSON already refuses an
	// answer with no evidence, so it needs no re-derivation from the reason registry the way Say and Fix do.
	Answer *state.Answer `json:"answer,omitempty"`
}

// BlackboxDoctorSQLPortCandidate is one SQL Server TCP port candidate returned by blackbox_doctor without machine/instance names.
type BlackboxDoctorSQLPortCandidate struct {
	Port      int    `json:"port"`
	Source    string `json:"source"`
	Listening bool   `json:"listening"`
	Dynamic   bool   `json:"dynamic"`
}

// BlackboxDoctorSQLPort is the read-only SQL port candidates block returned when a plan item needs a port.
type BlackboxDoctorSQLPort struct {
	Found      bool                             `json:"found"`
	Candidates []BlackboxDoctorSQLPortCandidate `json:"candidates"`
}

// BlackboxDoctorResult is the MCP-owned allow-list result of blackbox_doctor.
type BlackboxDoctorResult struct {
	Supported     bool                   `json:"supported"`
	Version       string                 `json:"version"`
	At            *time.Time             `json:"at,omitempty"`
	Verdict       string                 `json:"verdict"`
	Say           string                 `json:"say"`
	Partial       bool                   `json:"partial,omitempty"`
	Only          []string               `json:"only,omitempty"`
	Checks        []BlackboxDoctorCheck  `json:"checks"`
	DroppedChecks int                    `json:"droppedChecks,omitempty"`
	Plan          []blackbox.PlanItem    `json:"plan"`
	SQLPort       *BlackboxDoctorSQLPort `json:"sqlPort,omitempty"`
	// Collections is one entry per recorded collection: its state, why, and the lines to copy to recover it. Text only.
	Collections []blackbox.DoctorCollection `json:"collections,omitempty"`
	// AutoSnapshots says whether the automatic snapshots that are switched on can and do work (BL-697); believed for its reason only.
	AutoSnapshots *blackbox.DoctorAutoSnapshots `json:"autoSnapshots,omitempty"`
	Text          string                        `json:"text"`
}

// bbDoctorIn is the raw JSON decoded from GET /api/blackbox/this-pc/doctor.
type bbDoctorIn struct {
	Supported bool                  `json:"supported"`
	Version   string                `json:"version"`
	At        time.Time             `json:"at"`
	Verdict   string                `json:"verdict"`
	Say       string                `json:"say"`
	Partial   bool                  `json:"partial"`
	Only      []string              `json:"only"`
	Checks    []BlackboxDoctorCheck `json:"checks"`
	// Collections is believed for (group, reason) only; blackbox.RebuildCollection writes every text.
	Collections []blackbox.DoctorCollection `json:"collections"`
	// AutoSnapshots says whether the automatic snapshots that are switched on can and do work (BL-697); believed for its reason only.
	AutoSnapshots *blackbox.DoctorAutoSnapshots `json:"autoSnapshots,omitempty"`
}

// bbSQLPortIn is the raw JSON decoded from GET /api/blackbox/this-pc/doctor/sql-port.
// Instance names and the server's say text are intentionally omitted.
type bbSQLPortIn struct {
	Found      bool `json:"found"`
	Candidates []struct {
		Port      int    `json:"port"`
		Source    string `json:"source"`
		Listening bool   `json:"listening"`
		Dynamic   bool   `json:"dynamic"`
	} `json:"candidates"`
}

func bbDocParseOnly(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > bbDocMaxOnly {
		return nil, coded(CodeInvalidArguments, "only accepts at most 12 doctor check ids")
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, id := range raw {
		if !blackbox.IsValidDoctorCheckID(id) {
			return nil, coded(CodeInvalidArguments, "only must contain only valid doctor check ids: "+strings.Join(blackbox.DoctorCheckIDs(), ", "))
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

func bbDocCleanSQLPort(in bbSQLPortIn) *BlackboxDoctorSQLPort {
	cands := make([]BlackboxDoctorSQLPortCandidate, 0, min(len(in.Candidates), bbDocMaxSQLPortCandidates))
	for _, c := range in.Candidates {
		if c.Port < 1 || c.Port > 65535 {
			continue
		}
		if !slices.Contains(bbDocSQLPortSources, c.Source) {
			continue
		}
		cands = append(cands, BlackboxDoctorSQLPortCandidate{
			Port:      c.Port,
			Source:    c.Source,
			Listening: c.Listening,
			Dynamic:   c.Dynamic,
		})
		if len(cands) >= bbDocMaxSQLPortCandidates {
			break
		}
	}
	return &BlackboxDoctorSQLPort{
		Found:      in.Found && len(cands) > 0,
		Candidates: cands,
	}
}

// bbDocCleanText strips invalid UTF-8, control characters and format characters and caps at maxRunes runes.
func bbDocCleanText(s string, maxRunes int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > maxRunes {
		s = string([]rune(s)[:maxRunes])
	}
	return s
}

func bbDocValidateVerdict(verdict string, supported bool) (string, error) {
	if !supported && verdict == "" {
		return "unknown", nil
	}
	if !slices.Contains(bbDocVerdicts, verdict) {
		return "", coded(CodeInternal, "Blackbox doctor returned an unknown verdict. Update or restart the Unravis app and retry.")
	}
	return verdict, nil
}

func bbDocVerdictSay(verdict string) string {
	switch verdict {
	case "healthy":
		return "All checks passed."
	case "degraded":
		return "One or more warnings need attention."
	case "failing":
		return "One or more checks failed."
	default:
		return "One or more checks could not be completed."
	}
}

func bbDocFormatText(res BlackboxDoctorResult) string {
	var first string
	if !res.Supported {
		first = bbDocUnsupportedSay
	} else {
		first = "Blackbox doctor verdict: " + res.Verdict + " — " + res.Say
	}
	lines := []string{first}
	if len(res.Only) > 0 {
		lines = append(lines, "Re-checked: "+strings.Join(res.Only, ", "))
	}
	for _, c := range res.Checks {
		if c.State == "ok" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %s", c.ID, c.Say))
		for i, step := range c.Fix {
			lines = append(lines, fmt.Sprintf("  %d. %s", i+1, step))
		}
	}
	lines = append(lines, blackbox.CollectionLines(res.Collections)...)
	lines = append(lines, blackbox.AutoDoctorLines(res.AutoSnapshots)...)
	if len(res.Plan) > 0 {
		titles := make([]string, len(res.Plan))
		for i, p := range res.Plan {
			titles[i] = p.Title
		}
		lines = append(lines, "In the Unravis app (Check this PC), after you approve the Windows prompt, these can be run for you: "+strings.Join(titles, "; ")+".")
	}
	if res.SQLPort != nil {
		if !res.SQLPort.Found || len(res.SQLPort.Candidates) == 0 {
			lines = append(lines, "SQL port candidates: none found on this PC.")
		} else {
			parts := make([]string, len(res.SQLPort.Candidates))
			for i, c := range res.SQLPort.Candidates {
				status := "not listening"
				if c.Listening {
					status = "listening"
				}
				kind := c.Source
				if c.Dynamic {
					kind += ", dynamic"
				}
				parts[i] = fmt.Sprintf("port %d (%s, %s)", c.Port, kind, status)
			}
			lines = append(lines, "SQL port candidates: "+strings.Join(parts, "; ")+".")
		}
	}
	lines = append(lines, "Read-only check: nothing was started, stopped, installed, or changed. Nothing in this tool can run a fix.")
	return strings.Join(lines, "\n")
}

// bbDoctorFailure turns the app's doctor failure JSON into a fixed coded error per known reason, never repeating upstream free text.
func bbDoctorFailure(_ int, body []byte) error {
	var f struct {
		Reason string `json:"reason"`
	}
	if json.Unmarshal(body, &f) != nil {
		return nil //nolint:nilerr // nil tells sendWith to keep its default error
	}
	switch f.Reason {
	case "unavailable":
		return coded(CodeBackendUnavailable, "The Blackbox doctor is not available: the Blackbox program is not installed next to the Unravis app. Install or update the Blackbox from the Blackbox screen, then try again.")
	case "rate":
		return coded(CodeBusy, "Too many Blackbox calls in a minute. Wait a minute and try again.")
	case "doctor-unreadable":
		return coded(CodeInternal, "The Blackbox on this PC did not answer the doctor in a form the app understands. Update the Blackbox from the Blackbox screen, then try again.")
	case "doctor-timeout":
		return coded(CodeDeadlineExceeded, "The doctor did not finish in time. Wait a minute and try again; if it keeps happening, run unravis-blackbox doctor on the PC.")
	case "doctor-blocked":
		return coded(CodeBackendUnavailable, "The Blackbox program could not be verified, so the doctor was not run. Reinstall the Blackbox from the Blackbox screen.")
	}
	return nil
}

func (b *Bridge) bbRequestWith(ctx context.Context, op bbOp, id string, input, out any, fail func(status int, body []byte) error) error {
	return b.bbRequestWithOnly(ctx, op, id, nil, input, out, fail)
}

func (b *Bridge) bbRequestWithOnly(ctx context.Context, op bbOp, id string, only []string, input, out any, fail func(status int, body []byte) error) error {
	if err := b.bbScopeCheck(); err != nil {
		return err
	}
	path, err := bbPathWithOnly(op, id, only)
	if err != nil {
		return err
	}
	var payload []byte
	if input != nil {
		if payload, err = json.Marshal(input); err != nil {
			return coded(CodeInternal, "invalid audit request")
		}
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return err
	}
	defer release()
	return b.sendWith(ctx, bbOps[op].method, path, payload, out, fail)
}

func (b *Bridge) blackboxDoctor(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		Only []string `json:"only"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	only, err := bbDocParseOnly(args.Only)
	if err != nil {
		return nil, err
	}
	var in bbDoctorIn
	if err := b.bbRequestWithOnly(ctx, opDoctor, "", only, nil, &in, bbDoctorFailure); err != nil {
		return nil, err
	}
	verdict, err := bbDocValidateVerdict(in.Verdict, in.Supported)
	if err != nil {
		return nil, err
	}
	for _, c := range in.Checks {
		if !slices.Contains(bbDocStates, c.State) {
			return nil, coded(CodeInternal, "Blackbox doctor returned an unknown check state. Update or restart the Unravis app and retry.")
		}
	}
	rawChecks := capSlice(in.Checks, bbDocMaxChecks)
	checks := make([]BlackboxDoctorCheck, 0, len(rawChecks))
	planInputs := make([]blackbox.PlanInput, 0, len(rawChecks))
	dropped := 0
	for _, c := range rawChecks {
		if !bbDocAllowedIDs[c.ID] {
			dropped++
			continue
		}
		// An app build that ignored the filter must not look like a partial re-check of everything.
		if len(only) > 0 && !slices.Contains(only, c.ID) {
			dropped++
			continue
		}
		if c.State == "ok" {
			checks = append(checks, BlackboxDoctorCheck{
				ID:    c.ID,
				State: c.State,
				// A healthy check never carries an answer (FromDoctorCheck's own rule), but c.Answer is
				// already nil for "ok" states, so this is just carrying it through like any other check.
				Answer: c.Answer,
			})
			continue
		}
		entry, found := bbDocRegistry[bbDocRegKey{id: c.ID, reason: c.Reason}]
		if !found {
			checks = append(checks, BlackboxDoctorCheck{
				ID:     c.ID,
				State:  c.State,
				Reason: "unknown",
				Say:    bbDocUnknownSay,
				Answer: c.Answer,
			})
			continue
		}
		var fix []string
		if len(entry.Fix) > 0 {
			rawFix := capSlice(entry.Fix, bbDocMaxFixSteps)
			fix = make([]string, 0, len(rawFix))
			for _, step := range rawFix {
				fix = append(fix, bbDocCleanText(step, bbDocMaxFixStep))
			}
		}
		checks = append(checks, BlackboxDoctorCheck{
			ID:     c.ID,
			State:  c.State,
			Reason: entry.Reason,
			Say:    bbDocCleanText(entry.Say, bbDocMaxSay),
			Fix:    fix,
			Answer: c.Answer,
		})
		planInputs = append(planInputs, blackbox.PlanInput{
			CheckID: c.ID,
			Fix:     fix,
		})
	}
	version := ""
	if bbDocVersionPattern.MatchString(in.Version) {
		version = in.Version
	}
	var at *time.Time
	if in.Supported && !in.At.IsZero() {
		u := in.At.UTC()
		at = &u
	}
	say := bbDocUnsupportedSay
	if in.Supported {
		if len(only) > 0 {
			say = fmt.Sprintf("Re-checked only %s. %s", strings.Join(only, ", "), bbDocVerdictSay(verdict))
		} else {
			say = bbDocVerdictSay(verdict)
		}
	}
	plan := blackbox.PlanFromChecks(planInputs)
	if plan == nil {
		plan = []blackbox.PlanItem{}
	}
	var sqlPort *BlackboxDoctorSQLPort
	needsPort := false
	for _, p := range plan {
		if p.NeedsPort {
			needsPort = true
			break
		}
	}
	if needsPort {
		var portIn bbSQLPortIn
		if err := b.bbRequestCounted(ctx, false, opSQLPort, "", nil, &portIn); err == nil {
			sqlPort = bbDocCleanSQLPort(portIn)
		} else {
			say += " The SQL port candidates could not be read just now; try again in a minute."
		}
	}
	res := BlackboxDoctorResult{
		Supported:     in.Supported,
		Version:       version,
		At:            at,
		Verdict:       verdict,
		Say:           say,
		Partial:       len(only) > 0,
		Only:          only,
		Checks:        checks,
		DroppedChecks: dropped,
		Plan:          plan,
		SQLPort:       sqlPort,
	}
	// A re-check of named checks carries no collections, whatever the app sent.
	if len(only) == 0 {
		res.AutoSnapshots = blackbox.RebuildAutoDoctor(in.AutoSnapshots)
		for _, c := range capSlice(in.Collections, blackbox.MaxDoctorCollections) {
			if col, ok := blackbox.RebuildCollection(c.Group, c.Reason); ok {
				res.Collections = append(res.Collections, col)
			}
		}
	}
	res.Text = bbDocFormatText(res)
	return res, nil
}
