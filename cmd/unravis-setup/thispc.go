package main

import (
	"context"
	"fmt"
	"strings"

	"api-audit-explorer/internal/setup"
	"api-audit-explorer/internal/version"
)

// runForThisPC is --silent --for-this-pc (BL-1007, docs/prototypes/ai-readable-mark/TURN-ON-DESIGN.md). The elevated worker makes the
// install for everyone, or repairs or upgrades the one that is there. Only when that is done does this unelevated part, as the person,
// close and remove their own copy and open the installed one. Until then their copy keeps running, so a No in Windows changes nothing.
func runForThisPC(o options, e env) int {
	r, d, err := newRunner(e)
	if err != nil {
		fmt.Fprintln(e.stderr, "unravis-setup:", err)
		return setup.OutcomePreflightFailed.ExitCode()
	}
	l, logPath := openLog(o, e, d.LocalAppData, false)
	defer closeLog(l)
	r.Log = l.Line
	say := func(format string, a ...any) {
		msg := fmt.Sprintf(format, a...)
		fmt.Fprintln(e.stdout, msg)
		l.Line(msg)
	}
	l.Line("turn on for this PC started by " + version.Short())
	// The other half runs as the person: their own copy, their links, the app opened again. Elevated, it could be another account,
	// and the program folder of a just-for-me install would be acted on with administrator rights.
	if r.Sys.Mach.IsAdmin() {
		say("Unravis is running as administrator, so it cannot turn itself on for this PC. Close it, open it the normal way and try again. Nothing was changed.")
		return setup.OutcomePreflightFailed.ExitCode()
	}
	if r.Payload, err = e.payload(); err != nil {
		say("%s Nothing was changed.", err)
		return setup.OutcomePreflightFailed.ExitCode()
	}
	release, err := verifyExpect(o, e, payloadVersionOf(r))
	defer release()
	if err != nil {
		say("%s", err)
		return setup.OutcomePreflightFailed.ExitCode()
	}
	own, err := setup.DetectIn(r.Sys.Reg, setup.HKCU)
	if err != nil {
		say("Setup could not read what is installed for you: %v. Nothing was changed.", err)
		return setup.OutcomePreflightFailed.ExitCode()
	}
	wasOpen := false
	req := setup.WorkRequest{Op: setup.OpInstall, ForThisPC: true, Silent: true}
	if own != nil {
		own.State.Scope, own.State.Location = setup.ScopeUser, own.Location
		r.DeriveStartAtSignIn(setup.OpUpgrade, own.State.Options(), &req.Options)
		wasOpen, _ = appRunning(e, own.Location)
	}
	u := d.User()
	req.User = &u
	say("This needs administrator approval; Windows will ask.")
	res := setup.RunWorker(context.Background(), e.elevator(r.SetupExe, o.expectArgs()), req, nil, func(s string) { l.Line("worker: " + s) })
	report(say, res, logPath)
	if res.Outcome != setup.OutcomeDone {
		return res.Outcome.ExitCode()
	}
	if own != nil && !strings.EqualFold(own.Location, setup.DefaultLocation(setup.ScopeMachine, d)) {
		gone := r.RemoveUserCopy(context.Background(), own)
		l.Line("own copy: " + gone.Message)
		for _, x := range gone.Left {
			l.Line("own copy, left: " + x)
		}
	}
	r.ApplyProfileLinks(setup.Options{Scope: setup.ScopeMachine, StartAtSignIn: req.Options.StartAtSignIn}, &res, func(s string) { l.Line("links: " + s) })
	if wasOpen && e.startApp != nil {
		if err := e.startApp(res.AppExe); err != nil {
			l.Line("restart: could not start Unravis: " + err.Error())
			if e.notice != nil {
				e.notice("Unravis", "Unravis is on for this PC, but it could not be opened again. Open it from the Start menu.")
			}
		}
	}
	return 0
}
