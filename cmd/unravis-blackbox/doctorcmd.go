package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/state"
)

const doctorMaxOnlyIDs = 12

// parseDoctorOnly parses a comma-separated list of doctor check IDs against the
// closed set, trimming whitespace, collapsing duplicates, and rejecting empty
// values, unknown IDs, or more than 12 items.
func parseDoctorOnly(raw string) ([]string, error) {
	parts := strings.Split(raw, ",")
	if len(parts) > doctorMaxOnlyIDs {
		return nil, fmt.Errorf("--only accepts at most %d check ids", doctorMaxOnlyIDs)
	}
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		id := strings.TrimSpace(p)
		if id == "" {
			return nil, errors.New("--only check id cannot be empty")
		}
		if !blackbox.IsValidDoctorCheckID(id) {
			return nil, fmt.Errorf("unknown doctor check id %q", id)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// newDoctorEnv constructs the DoctorEnv for `doctor`; tests may replace it.
var newDoctorEnv = func(configPath string, d deps) blackbox.DoctorEnv {
	env := blackbox.NewOSDoctorEnv(configPath)
	if d.mgr != nil && d.mgr.Svc != nil {
		env.Svc = d.mgr.Svc
		if dr, ok := d.mgr.Svc.(blackbox.ServiceDetailReader); ok {
			env.DetailSvc = dr
		}
	}
	if d.disk != nil {
		env.Disk = d.disk
	}
	return env
}

// runDoctor is `unravis-blackbox doctor`: read-only check of every recorder dependency.
func runDoctor(configPath string, d deps, ans answer) int {
	return runDoctorOnly(configPath, d, ans, nil)
}

// runDoctorArgs parses doctor-specific flags (such as --only id1,id2) and runs doctor.
// Bad flags or invalid --only values write a usage error to stderr and return exit code 2
// with no partial output on ans.out.
func runDoctorArgs(configPath string, d deps, ans answer, args []string) int {
	var only []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			ans.asJSON = true
		case arg == "--only":
			if i+1 >= len(args) {
				_, _ = fmt.Fprintln(os.Stderr, "usage: unravis-blackbox doctor [--json] [--only id1,id2]\n--only requires a value")
				return 2
			}
			i++
			parsed, err := parseDoctorOnly(args[i]) //nolint:gosec // i+1 < len(args) was checked above
			if err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "usage: unravis-blackbox doctor [--json] [--only id1,id2]\n%v\n", err)
				return 2
			}
			only = parsed
		case strings.HasPrefix(arg, "--only="):
			parsed, err := parseDoctorOnly(strings.TrimPrefix(arg, "--only="))
			if err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "usage: unravis-blackbox doctor [--json] [--only id1,id2]\n%v\n", err)
				return 2
			}
			only = parsed
		default:
			_, _ = fmt.Fprintf(os.Stderr, "usage: unravis-blackbox doctor [--json] [--only id1,id2]\nunknown flag: %s\n", arg)
			return 2
		}
	}
	return runDoctorOnly(configPath, d, ans, only)
}

func runDoctorOnly(configPath string, d deps, ans answer, only []string) int {
	nowFn := d.now
	if nowFn == nil {
		nowFn = time.Now
	}
	env := newDoctorEnv(configPath, d)
	var rep blackbox.DoctorReport
	if len(only) > 0 {
		rep = blackbox.RunDoctorOnly(env, nowFn(), only)
	} else {
		rep = blackbox.RunDoctor(env, nowFn())
	}
	rep.Version = version

	if ans.asJSON {
		_ = json.NewEncoder(ans.out).Encode(rep)
	} else {
		_, _ = fmt.Fprintln(ans.out, formatDoctorText(rep))
	}
	if rep.Verdict == blackbox.VerdictHealthy {
		return exitOK
	}
	return exitFail
}

// writeDoctorCollection prints one collection that is not arriving, with the lines that recover it. A recorded one is
// left out; one that is off is one line, so optional checks do not bury a failure.
func writeDoctorCollection(b *strings.Builder, st state.State, class, group, say string, fix []string) {
	switch {
	case st == state.StateObserved:
	case st == state.StateDisabled && len(fix) == 1:
		fmt.Fprintf(b, "[off] %s %s: %s\n", class, group, fix[0])
	default:
		fmt.Fprintf(b, "[%s] %s %s: %s\n", st, class, group, say)
		for i, step := range fix {
			fmt.Fprintf(b, "  %d. %s\n", i+1, step)
		}
	}
}

func formatDoctorText(rep blackbox.DoctorReport) string {
	var b strings.Builder
	for _, c := range rep.Checks {
		if c.State == blackbox.DoctorOK {
			fmt.Fprintf(&b, "[ok] %s\n", c.ID)
			continue
		}
		tag := "[?]"
		switch c.State {
		case blackbox.DoctorWarn:
			tag = "[WARN]"
		case blackbox.DoctorFail:
			tag = "[FAIL]"
		case blackbox.DoctorSkipped:
			tag = "[SKIP]"
		}
		fmt.Fprintf(&b, "%s %s: %s - %s\n", tag, c.ID, c.Reason, c.Say)
		for i, step := range c.Fix {
			fmt.Fprintf(&b, "  %d. %s\n", i+1, step)
		}
	}
	for _, c := range rep.Collections {
		writeDoctorCollection(&b, c.State, c.Class, c.Group, c.Say, c.Fix)
	}
	fmt.Fprintf(&b, "Verdict: %s", rep.Verdict)
	return b.String()
}
