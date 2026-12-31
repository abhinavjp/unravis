package setup

// "Turn on for this PC" (BL-1007, docs/prototypes/ai-readable-mark/TURN-ON-DESIGN.md): a just-for-me install becomes the normal install
// for everyone, which has the key keeper. The elevated worker makes that install and nothing else; the person's own copy is then removed by
// the unelevated setup, as the person. Their data folders are never touched.

import (
	"context"
	"os"
	"slices"

	"api-audit-explorer/internal/blackbox"
)

// forThisPC is the install the request asks for: the standard folder and no choices. Whatever else the request says is dropped, because it
// comes from a process without administrator rights.
func forThisPC(o Options, d Dirs) Options {
	return Options{Scope: ScopeMachine, Location: DefaultLocation(ScopeMachine, d), StartAtSignIn: o.StartAtSignIn, CloseRunningApp: true}
}

// detectMachine finds the install for everyone only. The person's own entry is not read: it is theirs to change, and the administrator who
// approved may be another account.
func detectMachine(reg Registry) (*Installed, error) { return DetectIn(reg, HKLM) }

// adoptInstalledBlackbox records a Blackbox that is already on this PC in the new install's choices, so later upgrades keep updating it. The
// recorder itself is not touched. Its settings are read from its own folder under Program Files, never from the person's setup-state.json.
func (p *Plan) adoptInstalledBlackbox(s *State) {
	if st, err := p.r.Sys.Svc.State(blackbox.ServiceName); err != nil || st == blackbox.SvcNotInstalled {
		return
	}
	_, cfgPath, _ := p.Layout.BlackboxPaths()
	if _, err := os.Stat(cfgPath); err != nil {
		return
	}
	c, err := blackbox.LoadConfig(cfgPath)
	if err != nil {
		p.r.logf("state: the settings of the installed Blackbox cannot be read, so it is not recorded: %v", err)
		return
	}
	s.Blackbox = &BlackboxOptions{Name: c.Name, Folder: c.Folder, KeepDays: c.KeepDays, MaxGB: c.MaxGB, MinFreePercent: c.MinFreePercent, Port: c.Port}
	if rule, err := p.r.Sys.FW.Get(FirewallRuleName(c.Port)); err == nil {
		s.Firewall, s.FirewallRule = &FirewallOptions{RemoteAddresses: rule.RemoteAddresses}, rule.Name
	}
}

// RemoveUserCopy removes the person's own just-for-me program after the install for everyone is in place: it closes it, and takes away its
// files, shortcuts, PATH entry and Installed apps entry. Cases, saved connections and a Blackbox stay. It runs as the person.
func (r *Runner) RemoveUserCopy(ctx context.Context, own *Installed) Result {
	c := *own
	c.State.Scope, c.State.Location, c.State.Blackbox, c.State.Firewall = ScopeUser, own.Location, nil, nil
	p, err := r.NewPlan(OpUninstall, Options{}, UninstallOptions{CloseRunningApp: true}, &c)
	if err != nil {
		return Result{Outcome: OutcomeInvalid, Op: OpUninstall, Message: plainError(err)}
	}
	p.Steps = slices.DeleteFunc(p.Steps, func(s Step) bool { return s.ID == "blackbox" })
	return r.Execute(ctx, p)
}
