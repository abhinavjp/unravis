package blackbox

import (
	"regexp"
	"slices"
	"strings"
)

const maxPlanItems = 8

var (
	reAdminStep  = regexp.MustCompile(`Run as administrator:\s*(.+)$`)
	reVerb       = regexp.MustCompile(`^unravis-blackbox\s+(\S+)`)
	reProbeInst  = regexp.MustCompile(`probe\.instance\b`)
	reStart      = regexp.MustCompile(`^unravis-blackbox\s+start\s*$`)
	reInstallSQL = regexp.MustCompile(`^unravis-blackbox\s+install-sql\s*$`)
	reSetSQLPort = regexp.MustCompile(`^unravis-blackbox\s+config\s+set\s+probe\.port\b`)
	reUpdate     = regexp.MustCompile(`^unravis-blackbox\s+update\s*$`)
	reApply      = regexp.MustCompile(`^unravis-blackbox\s+apply\s*$`)
	reEnableSQL  = regexp.MustCompile(`^unravis-blackbox\s+enable-sql\s*$`)

	reRepairServiceConfig      = regexp.MustCompile(`^sc\.exe\s+config\s+` + regexp.QuoteMeta(ServiceName) + `\s+start=\s+auto\s*$`)
	reRepairServiceFailure     = regexp.MustCompile(`^sc\.exe\s+failure\s+` + regexp.QuoteMeta(ServiceName) + `\s+reset=\s+86400\s+actions=\s+restart/5000/restart/15000/restart/60000\s*$`)
	reRepairServiceFailureFlag = regexp.MustCompile(`^sc\.exe\s+failureflag\s+` + regexp.QuoteMeta(ServiceName) + `\s+1\s*$`)

	reRepairSQLServiceConfig      = regexp.MustCompile(`^sc\.exe\s+config\s+` + regexp.QuoteMeta(SQLServiceName) + `\s+start=\s+auto\s*$`)
	reRepairSQLServiceFailure     = regexp.MustCompile(`^sc\.exe\s+failure\s+` + regexp.QuoteMeta(SQLServiceName) + `\s+reset=\s+86400\s+actions=\s+restart/5000/restart/15000/restart/60000\s*$`)
	reRepairSQLServiceFailureFlag = regexp.MustCompile(`^sc\.exe\s+failureflag\s+` + regexp.QuoteMeta(SQLServiceName) + `\s+1\s*$`)
)

func verbOfCommand(cmd string) string {
	if strings.HasPrefix(cmd, "sc.exe") {
		return "sc.exe"
	}
	m := reVerb.FindStringSubmatch(cmd)
	if m == nil {
		return ""
	}
	return m[1]
}

func isReadOnlyVerb(verb string) bool {
	switch verb {
	case "status", "sql-status", "mongo-status", "redis-status", "doctor":
		return true
	default:
		return false
	}
}

func actionForCommand(cmd string) (FixAction, bool) {
	verb := verbOfCommand(cmd)
	switch verb {
	case "start":
		if reStart.MatchString(cmd) {
			return FixStartRecorder, true
		}
	case "install-sql":
		if reInstallSQL.MatchString(cmd) {
			return FixInstallSQL, true
		}
	case "config":
		if reSetSQLPort.MatchString(cmd) {
			return FixSetSQLPort, true
		}
	case "update":
		if reUpdate.MatchString(cmd) {
			return FixUpdateRecorder, true
		}
	case "apply":
		if reApply.MatchString(cmd) {
			return FixApplySettings, true
		}
	case "enable-sql":
		if reEnableSQL.MatchString(cmd) {
			return FixEnableSQL, true
		}
	case "sc.exe":
		if reRepairServiceConfig.MatchString(cmd) ||
			reRepairServiceFailure.MatchString(cmd) ||
			reRepairServiceFailureFlag.MatchString(cmd) {
			return FixRepairService, true
		}
		if reRepairSQLServiceConfig.MatchString(cmd) ||
			reRepairSQLServiceFailure.MatchString(cmd) ||
			reRepairSQLServiceFailureFlag.MatchString(cmd) {
			return FixRepairSQLService, true
		}
	}
	return "", false
}

// FixActionForStep returns the Unravis-run fix a recorder fix line maps to, if any.
func FixActionForStep(line string) (FixAction, bool) {
	m := reAdminStep.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	cmd := strings.TrimSpace(m[1])
	verb := verbOfCommand(cmd)
	if isReadOnlyVerb(verb) {
		return "", false
	}
	if reProbeInst.MatchString(cmd) {
		return "", false
	}
	return actionForCommand(cmd)
}

// PlanItem is one fix Unravis could run after the person approves the Windows prompt. Read-only description; no tool can run it.
type PlanItem struct {
	Action    FixAction `json:"action"`
	Title     string    `json:"title"`
	Consent   string    `json:"consent"`
	Checks    []string  `json:"checks"` // the doctor checks whose fix lines named this action, in input order, deduplicated
	NeedsPort bool      `json:"needsPort"`
	Manual    []string  `json:"manual"`
}

// PlanInput is one doctor check as the doors see it: its id and its fix lines.
type PlanInput struct {
	CheckID string
	Fix     []string
}

// PlanFromChecks lists, once per action and in first-seen order, the fixes the checks' fix lines map to, filled from the catalogue (`findFixSpec` in doctor_fix.go). It never runs anything.
func PlanFromChecks(in []PlanInput) []PlanItem {
	out := []PlanItem{}
	indexByAction := make(map[FixAction]int, maxPlanItems)
	for _, c := range in {
		for _, line := range c.Fix {
			action, ok := FixActionForStep(line)
			if !ok {
				continue
			}
			if idx, seen := indexByAction[action]; seen {
				if c.CheckID != "" && !slices.Contains(out[idx].Checks, c.CheckID) {
					out[idx].Checks = append(out[idx].Checks, c.CheckID)
				}
				continue
			}
			if len(out) >= maxPlanItems {
				continue
			}
			spec, found := findFixSpec(action)
			if !found {
				continue
			}
			checks := []string{}
			if c.CheckID != "" {
				checks = append(checks, c.CheckID)
			}
			manual := slices.Clone(spec.Manual)
			if manual == nil {
				manual = []string{}
			}
			indexByAction[action] = len(out)
			out = append(out, PlanItem{
				Action:    spec.Action,
				Title:     spec.Title,
				Consent:   spec.Consent,
				Checks:    checks,
				NeedsPort: spec.NeedsPort,
				Manual:    manual,
			})
		}
	}
	return out
}
