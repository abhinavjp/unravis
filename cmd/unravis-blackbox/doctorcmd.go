package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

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
	nowFn := d.now
	if nowFn == nil {
		nowFn = time.Now
	}
	rep := blackbox.RunDoctor(newDoctorEnv(configPath, d), nowFn())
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
	fmt.Fprintf(&b, "Verdict: %s", rep.Verdict)
	return b.String()
}
