package hsaction

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/localci"
)

func init() {
	register(
		define("machines.pause", "unravis-ci machines pause <name>", "Stop a machine taking new jobs; optionally hold running jobs after their current step.", machinesPause),
		define("machines.slots", "unravis-ci machines slots <name> <slots>", "Set how many jobs a machine runs at once.", machinesSlots),
		define("machines.start", "unravis-ci machines start <name>", "Start an offline agent on this PC.", machinesStart),
		define("machines.drain", "unravis-ci drain --name N", "Ask a machine to take nothing new, finish what runs, then exit.", machinesDrain),
		define("machines.resume", "unravis-ci machines resume <name>", "Make a paused or draining machine take jobs again.", machinesResume),
		define("machines.allow", "unravis-ci machines allow <name> --project owner/name", "Let a machine run a project's requests.",
			func(env Env, a *MachineRuleArgs) step { return machineRule(env, a, true) }),
		define("machines.deny", "unravis-ci machines deny <name> --project owner/name", "Stop a machine from running a project's requests.",
			func(env Env, a *MachineRuleArgs) step { return machineRule(env, a, false) }),
		define("policy.set", "unravis-ci policy set <owner/name> --any|--only m1,m2|--except m1", "Set which machines may run a project.", policySet),
	)
}

// MachineArgs names one machine.
type MachineArgs struct {
	Name string `json:"name"`
}

// ---------------------------------------------------------------- machines.drain

// DrainLine is how the CLI and the page say a drain was asked.
func DrainLine(name string) string {
	return name + ": asked to drain (it takes nothing new, finishes what runs, then exits)"
}

func machinesDrain(env Env, a *MachineArgs) step {
	if !localci.ValidAgentName(a.Name) {
		st := step{res: Result{Status: Invalid, Field: "name", Message: fmt.Sprintf("%q is not an agent name", a.Name)}}
		return st
	}
	if err := localci.RequestDrain(env.Dir, a.Name); err != nil {
		st := fail(ioOr(err, Invalid), "%v", err)
		st.target = a.Name
		return st
	}
	return step{res: Result{Message: DrainLine(a.Name), Changed: true}, target: a.Name}
}

// ---------------------------------------------------------------- machines.resume

// Resumed is the Data of machines.resume.
type Resumed struct {
	Name      string
	Outcome   string // resumed, not-running, cannot-resume, not-paused or unknown
	Cleared   bool   // a mark was removed
	HeldBuild bool
}

func machinesResume(env Env, a *MachineArgs) step {
	if !localci.ValidAgentName(a.Name) {
		return step{res: Result{Status: Invalid, Field: "name", Message: fmt.Sprintf("%q is not an agent name", a.Name)}}
	}
	name := a.Name
	pause, paused := localci.ReadPause(env.Dir, name)
	cleared, err := localci.ResumeAgent(env.Dir, name)
	if err != nil {
		st := fail(ioOr(err, Invalid), "%v", err)
		st.target = name
		return st
	}
	hbs, err := localci.ReadAgents(env.Dir)
	if err != nil {
		st := fail(Broken, "%v", err)
		st.target = name
		return st
	}
	var hb *localci.Heartbeat
	for i := range hbs {
		if hbs[i].Name == name {
			hb = &hbs[i]
		}
	}
	live := hb != nil && hb.Fresh(env.wall(), env.stale())
	d := Resumed{Name: name, Cleared: cleared, HeldBuild: cleared && paused && pause.HoldRunning}
	var text string
	st := Done
	switch {
	case cleared && live:
		d.Outcome, text = "resumed", name+": it takes jobs again"
		if d.HeldBuild {
			text += " and the held build continues"
		}
	case cleared:
		d.Outcome, text, st = "not-running", name+": the pause or drain mark is cleared, but the machine is not running; start it again with unravis-ci serve", Failed
	case live && hb.State == "draining":
		d.Outcome, text, st = "cannot-resume", name+": it is draining because it was stopped in its own window (Ctrl-C); start it again with unravis-ci serve once it exits", Refused
	case live && hb.State == "paused":
		d.Outcome, text, st = "queue-paused", name+": the whole queue is paused, not just this machine; use Resume queue", Refused
	case live:
		d.Outcome, text = "not-paused", name+": it is not paused; nothing changed"
	case hb != nil:
		d.Outcome, text, st = "not-running", name+": the machine is not running", Refused
	default:
		d.Outcome, text, st = "unknown", name+": no machine of that name is known in "+env.Dir, Refused
	}
	return step{res: Result{Status: st, Message: text, Data: d, Changed: cleared}, target: name}
}

type PauseArgs struct {
	Name        string `json:"name"`
	HoldRunning bool   `json:"holdRunning"`
}
type SlotsArgs struct {
	Name  string `json:"name"`
	Slots int    `json:"slots"`
}
type Started struct {
	Name    string
	Outcome string
}

func machineKnown(env Env, name string) (*localci.Heartbeat, step, bool) {
	if !localci.ValidAgentName(name) {
		return nil, step{res: Result{Status: Invalid, Field: "name", Message: fmt.Sprintf("%q is not an agent name", name)}}, false
	}
	hs, err := localci.ReadAgents(env.Dir)
	if err != nil {
		return nil, fail(Broken, "%v", err), false
	}
	for i := range hs {
		if hs[i].Name == name {
			return &hs[i], step{}, true
		}
	}
	if _, ok := localci.ReadStart(env.Dir, name); ok {
		return &localci.Heartbeat{Name: name}, step{}, true
	}
	return nil, step{res: Result{Status: Refused, Message: name + ": no machine of that name is known"}, target: name}, false
}
func machinesPause(env Env, a *PauseArgs) step {
	_, st, ok := machineKnown(env, a.Name)
	if !ok {
		return st
	}
	by := "cli"
	if env.Actor == "ui" {
		by = "homestretch"
	}
	if err := localci.RequestPause(env.Dir, a.Name, a.HoldRunning, by); err != nil {
		return fail(ioOr(err, Invalid), "%v", err)
	}
	msg := a.Name + ": paused. It takes no new jobs; running jobs finish."
	if a.HoldRunning {
		msg = a.Name + ": paused. It takes no new jobs, and each running job stops after the step it is on, until you resume."
	}
	return step{res: Result{Message: msg, Changed: true}, target: a.Name}
}
func machinesSlots(env Env, a *SlotsArgs) step {
	h, st, ok := machineKnown(env, a.Name)
	if !ok {
		return st
	}
	if a.Slots < 1 || a.Slots > 64 || (h.Specs != nil && h.Specs.LogicalCores > 0 && a.Slots > h.Specs.LogicalCores) {
		return step{res: Result{Status: Invalid, Field: "slots", Message: "slots must be a whole number from 1 to 64 and no more than the machine's logical cores"}, target: a.Name}
	}
	if err := localci.SetSlots(env.Dir, a.Name, a.Slots); err != nil {
		return fail(ioOr(err, Invalid), "%v", err)
	}
	msg := fmt.Sprintf("%s: slots set to %d. Takes effect at once for new jobs; running jobs keep running.", a.Name, a.Slots)
	if len(h.Jobs) > a.Slots {
		msg += fmt.Sprintf(" It stops taking jobs until fewer than %d are running.", a.Slots)
	}
	return step{res: Result{Message: msg, Changed: true}, target: a.Name}
}

var startMu sync.Mutex
var lastStart = map[string]time.Time{}

func machinesStart(env Env, a *MachineArgs) step {
	h, st, ok := machineKnown(env, a.Name)
	if !ok {
		if localci.ValidAgentName(a.Name) {
			st.res.Data = Started{a.Name, "no-start-info"}
		}
		return st
	}
	d := Started{Name: a.Name}
	res := Result{}
	switch {
	case h.Fresh(env.wall(), env.stale()):
		d.Outcome = "already-running"
		res.Message = a.Name + ": already running"
	default:
		info, found := localci.ReadStart(env.Dir, a.Name)
		if !found {
			d.Outcome = "no-start-info"
			res.Status = Refused
			res.Message = a.Name + ": no start information is known"
			break
		}
		host := env.Host
		if host == nil {
			host = os.Hostname
		}
		hostname, err := host()
		if err != nil {
			d.Outcome = "failed"
			res.Status = Failed
			res.Message = err.Error()
			break
		}
		if info.Host != hostname {
			d.Outcome = "other-pc"
			res.Status = Refused
			res.Message = a.Name + ": this agent belongs to another PC"
			break
		}
		if cerr := checkStartInfo(info.Exe, info.Args, env.Dir); cerr != nil {
			// SWP-1129-4: the file can be written by anything that reaches the state folder, so it is not trusted to name a program.
			d.Outcome = "no-start-info"
			res.Status = Refused
			res.Message = a.Name + ": the saved start information is not safe to use (" + cerr.Error() + "); start the agent by hand once"
			break
		}
		spawn := env.Spawn
		if spawn == nil {
			spawn = spawnDetached
		}
		startMu.Lock()
		now := env.wall()
		if last, ok := lastStart[a.Name]; ok && now.Sub(last) < 20*time.Second {
			startMu.Unlock()
			d.Outcome = "already-running"
			res.Message = a.Name + ": already starting"
			break
		}
		lastStart[a.Name] = now
		err = spawn(info.Exe, info.Args, info.Dir)
		if err != nil {
			delete(lastStart, a.Name)
		}
		startMu.Unlock()
		if err != nil {
			d.Outcome = "failed"
			res.Status = Failed
			res.Message = err.Error()
			break
		}
		d.Outcome = "started"
		res.Changed = true
		res.Message = a.Name + ": starting the agent on this PC. It should show as running within a minute."
	}
	res.Data = d
	return step{res: res, target: a.Name}
}

// ---------------------------------------------------------------- policy edits

// PolicyEdit is the Data of policy.set, machines.allow and machines.deny.
type PolicyEdit struct {
	Change localci.PolicyChange
	DryRun bool
	Notes  []string
}

// MachineRuleArgs is the arguments of machines.allow and machines.deny.
type MachineRuleArgs struct {
	Name    string `json:"name"`
	Project string `json:"project"` // owner/name
	// Confirm applies the edit even when it leaves queued runs with no machine (the CLI's --force).
	Confirm bool `json:"confirm,omitempty"`
	// DryRun only measures the edit.
	DryRun bool `json:"dryRun,omitempty"`
	ConfirmBase
}

// ConfirmBase is what a confirm saw in its dry run: Impact.Base and Impact.Stranded, sent back unchanged.
type ConfirmBase struct {
	Base     string   `json:"base,omitempty"`
	Stranded []string `json:"stranded,omitempty"`
}

// PolicySetArgs is the arguments of policy.set.
type PolicySetArgs struct {
	Project  string   `json:"project"`            // owner/name
	Mode     string   `json:"mode"`               // any, only or except
	Machines []string `json:"machines,omitempty"` // for only and except
	Confirm  bool     `json:"confirm,omitempty"`
	DryRun   bool     `json:"dryRun,omitempty"`
	ConfirmBase
}

const maxMachines = 64

// maxStrandedEcho caps the run ids a confirm sends back (the body is at most 16 KiB anyway).
const maxStrandedEcho = 500

func policySet(env Env, a *PolicySetArgs) step {
	if len(a.Machines) > maxMachines {
		return step{res: Result{Status: Invalid, Field: "machines", Message: fmt.Sprintf("at most %d machines", maxMachines)}}
	}
	var mode string
	switch strings.ToLower(strings.TrimSpace(a.Mode)) {
	case localci.PolicyAny:
		mode = localci.PolicyAny
	case localci.PolicyOnly:
		mode = localci.PolicyOnly
	case localci.PolicyExcept:
		mode = localci.PolicyExcept
	default:
		return step{res: Result{Status: Invalid, Field: "mode", Message: "the mode is one of any, only or except"}}
	}
	var names []string
	if mode != localci.PolicyAny {
		names = a.Machines
	}
	pp, err := localci.NewProjectPolicy(mode, names)
	if err != nil {
		return step{res: Result{Status: Invalid, Field: "machines", Message: err.Error()}}
	}
	return policyEdit(env, a.Project, func(localci.ProjectPolicy) (localci.ProjectPolicy, error) { return pp, nil }, a.Confirm, a.DryRun, a.ConfirmBase, nil)
}

func machineRule(env Env, a *MachineRuleArgs, allow bool) step {
	name := a.Name
	if !localci.ValidAgentName(name) {
		return step{res: Result{Status: Invalid, Field: "name", Message: fmt.Sprintf("%q is not a machine name", name)}}
	}
	hbs, err := localci.ReadAgents(env.Dir)
	if err != nil {
		return fail(Broken, "%v", err)
	}
	known := false
	for _, h := range hbs {
		known = known || strings.EqualFold(h.Name, name)
	}
	var notes []string
	if !known {
		notes = append(notes, fmt.Sprintf("no machine named %s is known in this folder yet; the rule applies when it starts", name))
	}
	edit := func(pp localci.ProjectPolicy) (localci.ProjectPolicy, error) {
		if allow {
			return pp.AllowMachine(name), nil
		}
		return pp.DenyMachine(name), nil
	}
	return policyEdit(env, a.Project, edit, a.Confirm, a.DryRun, a.ConfirmBase, notes)
}

// policyEdit runs one edit through localci.ChangePolicy, which measures it first and refuses one that strands queued
// runs unless confirm is set. A dry run is not logged; a refused or applied edit is.
func policyEdit(env Env, project string, edit func(localci.ProjectPolicy) (localci.ProjectPolicy, error), confirm, dry bool, cb ConfirmBase, notes []string) step {
	if _, ok := localci.ProjectKey(project); !ok {
		return step{res: Result{Status: Invalid, Field: "project", Message: fmt.Sprintf("%q is not a project (owner/name)", project)}}
	}
	if len(cb.Stranded) > maxStrandedEcho {
		return step{res: Result{Status: Invalid, Field: "stranded", Message: fmt.Sprintf("at most %d run ids", maxStrandedEcho)}}
	}
	var expect *localci.PolicyExpect
	switch {
	case confirm && !dry && cb.Base != "":
		expect = &localci.PolicyExpect{Base: cb.Base, Stranded: cb.Stranded}
	case confirm && !dry && env.ConfirmNeedsBase:
		return step{res: Result{Status: Invalid, Field: "base", Message: "a confirm sends back the base and stranded runs of its dry run; run the dry run first"}, target: project}
	}
	ch, err := localci.ChangePolicyExpect(env.Dir, project, edit, confirm, dry, expect)
	if errors.Is(err, localci.ErrPolicyMoved) {
		st := step{res: Result{Status: Refused, Message: err.Error() + " (" + ch.Impact.Line() + ")", Impact: impactOf(ch.Impact, ch.Base)}, target: project}
		return st
	}
	if err != nil {
		st := fail(ioOr(err, Invalid), "%v", err)
		st.target = project
		return st
	}
	d := PolicyEdit{Change: ch, DryRun: dry, Notes: notes}
	res := Result{Data: d, Impact: impactOf(ch.Impact, ch.Base), DryRun: dry, Changed: ch.Applied}
	from, to := ch.Before.Describe(), ch.After.Describe()
	switch {
	case ch.Unchanged:
		res.Message = fmt.Sprintf("%s: already %s; nothing changed", ch.Project, to)
	case ch.Refused:
		res.Status = Refused
		res.Message = fmt.Sprintf("refused: %s (%s). Nothing changed. Confirm to apply it anyway; those runs then wait until the rule or the machines change.",
			ch.Impact.Line(), strings.Join(ch.Impact.Stranded, ", "))
	case !ch.Applied:
		res.Message = fmt.Sprintf("%s: would change %s -> %s; %s (dry run, nothing changed)", ch.Project, from, to, ch.Impact.Line())
	default:
		res.Message = fmt.Sprintf("%s: %s -> %s; %s", ch.Project, from, to, ch.Impact.Line())
		if len(ch.Impact.Stranded) > 0 {
			res.Message += fmt.Sprintf(". Confirmed: %s wait until the rule or the machines change", strings.Join(ch.Impact.Stranded, ", "))
		}
	}
	st := step{res: res, target: fmt.Sprintf("%s: %s -> %s", ch.Project, from, to), noLog: dry}
	if ch.Applied && len(ch.Impact.Stranded) > 0 {
		st.reason = "confirmed although " + ch.Impact.Line()
	}
	return st
}
