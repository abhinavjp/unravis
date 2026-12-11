package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	bbDocMaxSay      = 400
	bbDocMaxFixStep  = 300
	bbDocMaxID       = 64
	bbDocMaxChecks   = 24
	bbDocMaxFixSteps = 8
)

var (
	bbDocVerdicts = []string{"healthy", "degraded", "failing", "unknown"}
	bbDocStates   = []string{"ok", "warn", "fail", "unknown", "skipped"}
)

// BlackboxDoctorCheck is one dependency check in the doctor report, decoded through an allow-list.
type BlackboxDoctorCheck struct {
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Reason string   `json:"reason,omitempty"`
	Say    string   `json:"say"`
	Fix    []string `json:"fix,omitempty"`
}

// BlackboxDoctorResult is the MCP-owned allow-list result of blackbox_doctor.
type BlackboxDoctorResult struct {
	Supported bool                  `json:"supported"`
	Version   string                `json:"version"`
	At        time.Time             `json:"at"`
	Verdict   string                `json:"verdict"`
	Say       string                `json:"say"`
	Checks    []BlackboxDoctorCheck `json:"checks"`
	Text      string                `json:"text"`
}

// bbDoctorIn is the raw JSON decoded from GET /api/blackbox/this-pc/doctor.
type bbDoctorIn struct {
	Supported bool                  `json:"supported"`
	Version   string                `json:"version"`
	At        time.Time             `json:"at"`
	Verdict   string                `json:"verdict"`
	Say       string                `json:"say"`
	Checks    []BlackboxDoctorCheck `json:"checks"`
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

func bbDocFormatText(res BlackboxDoctorResult) string {
	var first string
	if !res.Supported {
		first = "Blackbox doctor is not supported on this machine."
		if res.Say != "" {
			first = "Blackbox doctor is not supported: " + res.Say
		}
	} else {
		switch res.Verdict {
		case "healthy":
			first = "Blackbox doctor verdict: healthy — all checks passed."
		case "degraded":
			first = "Blackbox doctor verdict: degraded — one or more warnings need attention."
		case "failing":
			first = "Blackbox doctor verdict: failing — one or more checks failed."
		default:
			first = "Blackbox doctor verdict: unknown — one or more checks could not be completed."
		}
		if res.Say != "" {
			first = "Blackbox doctor verdict: " + res.Verdict + " — " + res.Say
		}
	}
	lines := []string{first}
	for _, c := range res.Checks {
		if c.State == "ok" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %s", c.ID, c.Say))
		for i, step := range c.Fix {
			lines = append(lines, fmt.Sprintf("  %d. %s", i+1, step))
		}
	}
	lines = append(lines, "Read-only check: nothing was started, stopped, installed, or changed.")
	return strings.Join(lines, "\n")
}

func (b *Bridge) blackboxDoctor(ctx context.Context, raw json.RawMessage) (any, error) {
	if err := b.bbArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	var in bbDoctorIn
	if err := b.bbRequest(ctx, opDoctor, "", nil, &in); err != nil {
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
	for _, c := range rawChecks {
		var fix []string
		if len(c.Fix) > 0 {
			rawFix := capSlice(c.Fix, bbDocMaxFixSteps)
			fix = make([]string, 0, len(rawFix))
			for _, step := range rawFix {
				fix = append(fix, bbDocCleanText(step, bbDocMaxFixStep))
			}
		}
		checks = append(checks, BlackboxDoctorCheck{
			ID:     bbDocCleanText(c.ID, bbDocMaxID),
			State:  c.State,
			Reason: bbDocCleanText(c.Reason, bbDocMaxID),
			Say:    bbDocCleanText(c.Say, bbDocMaxSay),
			Fix:    fix,
		})
	}
	say := bbDocCleanText(in.Say, bbDocMaxSay)
	if !in.Supported && say == "" {
		say = "Blackbox doctor is not supported on this machine."
	}
	res := BlackboxDoctorResult{
		Supported: in.Supported,
		Version:   bbDocCleanText(in.Version, bbDocMaxID),
		At:        in.At.UTC(),
		Verdict:   verdict,
		Say:       say,
		Checks:    checks,
	}
	res.Text = bbDocFormatText(res)
	return res, nil
}
