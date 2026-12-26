package cmdtree

import (
	"context"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// `unravis ops doctor` (BL-1100): the Blackbox doctor of this server, run IN THIS PROCESS. It never starts unravis-blackbox.exe, so
// SYSTEM runs no second program. The answer is rebuilt from the closed sets (check ids, states, verdicts and the doctor's reason
// registry), as the MCP tool blackbox_doctor does: facts, the report's own sentences and fix lines (which can name an account, a
// port or an instance) never leave.

// opsRunDoctor is the read-only doctor of this machine. A test replaces it.
var opsRunDoctor = func() blackbox.DoctorReport {
	env := blackbox.NewOSDoctorEnv("")
	env.ProgramFolder = opsBlackboxProgramDir()
	return blackbox.RunDoctor(env, time.Now())
}

const opsDoctorUnknownSay = "This check found a problem this reader cannot describe. Run unravis-blackbox doctor on the server to see it."

type opsDoctorCheck struct {
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Reason string   `json:"reason,omitempty"`
	Say    string   `json:"say,omitempty"`
	Fix    []string `json:"fix,omitempty"`
}

type opsDoctorData struct {
	At          string                      `json:"at"`
	Verdict     string                      `json:"verdict"`
	Elevated    bool                        `json:"elevated"`
	Checks      []opsDoctorCheck            `json:"checks"`
	Collections []blackbox.DoctorCollection `json:"collections"`
	// AutoSnapshots says whether the automatic snapshots that are switched on can and do work (BL-697); believed for its reason only.
	AutoSnapshots *blackbox.DoctorAutoSnapshots `json:"autoSnapshots,omitempty"`
}

// opsDoctorClean rebuilds the report from closed words only. A check with an unknown id or state is left out.
func opsDoctorClean(rep blackbox.DoctorReport) opsDoctorData {
	type key struct{ id, reason string }
	registry := map[key]blackbox.DoctorReasonEntry{}
	for _, e := range blackbox.DoctorReasonRegistryEntries() {
		registry[key{e.CheckID, e.Reason}] = e
	}
	d := opsDoctorData{At: rep.At.UTC().Format(time.RFC3339), Verdict: blackbox.VerdictUnknown, Elevated: rep.Elevated,
		Checks: []opsDoctorCheck{}, Collections: []blackbox.DoctorCollection{}}
	switch rep.Verdict {
	case blackbox.VerdictHealthy, blackbox.VerdictDegraded, blackbox.VerdictFailing:
		d.Verdict = rep.Verdict
	}
	for _, c := range rep.Checks {
		if !blackbox.IsValidDoctorCheckID(c.ID) {
			continue
		}
		out := opsDoctorCheck{ID: c.ID, State: string(c.State)}
		switch c.State {
		case blackbox.DoctorOK:
		case blackbox.DoctorWarn, blackbox.DoctorFail, blackbox.DoctorUnknown, blackbox.DoctorSkipped:
			if e, ok := registry[key{c.ID, c.Reason}]; ok {
				out.Reason, out.Say, out.Fix = e.Reason, e.Say, append([]string(nil), e.Fix...)
			} else {
				out.Reason, out.Say = "unknown", opsDoctorUnknownSay
			}
		default:
			continue
		}
		d.Checks = append(d.Checks, out)
	}
	d.AutoSnapshots = blackbox.RebuildAutoDoctor(rep.AutoSnapshots)
	for _, c := range rep.Collections[:min(len(rep.Collections), blackbox.MaxDoctorCollections)] {
		if col, ok := blackbox.RebuildCollection(c.Group, c.Reason); ok {
			d.Collections = append(d.Collections, col)
		}
	}
	return d
}

func (st *state) opsDoctorCmd() *cobra.Command {
	spec := opsSpec{Op: "ops.doctor", Verb: "doctor"}
	spec.Run = func(ctx context.Context, req opsReq) (opsResult, *clicore.Error) {
		failed := clicore.NewError(clicore.CodeInternal, "The doctor failed, so nothing is returned.", "")
		done := make(chan *blackbox.DoctorReport, 1)
		go func() { // the doctor takes no context; its own calls have short deadlines, and the wall cap ends the wait
			defer func() {
				if recover() != nil {
					done <- nil
				}
			}()
			rep := opsRunDoctor()
			done <- &rep
		}()
		var rep *blackbox.DoctorReport
		select {
		case rep = <-done:
		case <-ctx.Done():
			req.Budget.Expired()
			return opsResult{}, nil
		}
		if rep == nil {
			return opsResult{}, failed
		}
		d := opsDoctorClean(*rep)
		total := len(d.Checks) + len(d.Collections)
		if left := req.Budget.RowsLeft(); total > left {
			d.Checks = d.Checks[:min(len(d.Checks), left)]
			d.Collections = d.Collections[:min(len(d.Collections), left-len(d.Checks))]
		}
		req.Budget.AddRows(total)
		return opsResult{Data: d, Rows: len(d.Checks) + len(d.Collections)}, nil
	}
	c, _ := st.opsVerb(spec, "doctor",
		"Check what this server's Blackbox recorder needs: each check, why it is not ok and how to fix it (one JSON answer, read only)",
		`Runs the Blackbox doctor inside this program (it does not start unravis-blackbox.exe) and prints one JSON answer: a verdict (healthy, degraded, failing or unknown), the checks (id, state, and for a state other than ok a fixed reason word, a sentence and the fix steps) and, per recorded collection, its state and recovery lines; when an automatic snapshot trigger is on, also whether those work. It starts, stops and changes nothing, and opens no SQL connection; the only network use is one connect to the SQL port on 127.0.0.1. The fix lines are text for a person: this reader runs none of them.

Every text comes from fixed lists, so the answer holds no account name, path, port, login or other fact about the server. For those, run unravis-blackbox doctor on the server. A run that is not elevated skips some checks (needs-admin); Salt runs as SYSTEM and skips none. A failing verdict is data, not an error: the exit code is 0. Caps can only be lowered.`,
		"  # First read: run in an elevated PowerShell or as SYSTEM\n  unravis ops doctor --json")
	return c
}
