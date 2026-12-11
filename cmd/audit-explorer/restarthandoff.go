package main

import (
	"context"
	"io"
	"log"
	"net"
	"time"

	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/restarthandoff"
	"api-audit-explorer/internal/server"
)

// The restart after an update (docs/ui/update-restart-flow.md). The copy that starts the setup program writes its port and session to a short
// record just before it launches; the copy that starts after the update takes the record, listens on the same port with the same session
// when it can, and opens no second browser page when the page that pressed Update now comes back to it. Anything unusual falls back to the
// old behaviour: a random port, a new session, and a new page.

// restartReturnGrace is how long a page opened before the update has to come back before the new copy opens a page of its own. A tab in the
// background probes late because browsers slow its timers, so the new copy waits 45 s: still below the 90 s the page waits, and below the
// record's 2 min life.
const restartReturnGrace = 45 * time.Second

// A port the old copy has just closed can take a moment to free (the old process is still exiting, or the system holds it briefly), and a
// new copy that gave up at once would start a second page for nothing. It asks again every restartListenStep for up to restartListenWait
// before it falls back to a new address.
const (
	restartListenWait = 4 * time.Second
	restartListenStep = 250 * time.Millisecond
)

// restartHandoffPath is where the record lives: the session folder, next to the session file. "" when that folder is unknown.
func restartHandoffPath(getenv func(string) string) string {
	dir, err := mcp.SessionDir(getenv)
	if err != nil {
		return ""
	}
	return restarthandoff.Path(dir)
}

// handoffDeps are the outside things withRestartHandoff uses, so a test needs no clock, disk rules or timer of its own.
type handoffDeps struct {
	now    func() time.Time
	secure func(string) error
	logf   func(string, ...any)
	// after runs fn once d has passed (time.AfterFunc in the app).
	after func(d time.Duration, fn func())
}

// withRestartHandoff returns launch wrapped so that the record exists when the setup program starts. It is removed again when the setup
// program could not be started (the app keeps running, so nothing should wait for it), and, if this app is still running once the
// record's life is over, because a setup that was cancelled or failed after it started never took the app down. A record that cannot be
// written is logged and any older one is removed; the launch goes ahead and the update then behaves as it always did.
func withRestartHandoff(launch server.Launcher, path string, port int, token string, d handoffDeps) server.Launcher {
	if launch == nil || path == "" {
		return launch
	}
	return func(setupPath, sha256hex, version string) error {
		wrote := false
		if err := restarthandoff.Write(path, port, token, d.now(), d.secure); err != nil {
			d.logf("Update restart: the address could not be kept for the new copy (%v). The page that started the update will not reload by itself.", err)
			restarthandoff.Remove(path) // never leave an older record for the new copy to adopt
		} else {
			wrote = true
		}
		if err := launch(setupPath, sha256hex, version); err != nil {
			if wrote {
				restarthandoff.Remove(path)
			}
			return err
		}
		if wrote && d.after != nil {
			d.after(restarthandoff.Life+5*time.Second, func() { restarthandoff.RemoveExpired(path, d.now()) })
		}
		return nil
	}
}

// restartSession is the session of this start. When a record is waiting (interactive starts only, with no token or port chosen by the
// person) and its port can be taken, it returns that record's token and the listener already open on that port: the page opened before the
// update still holds this session, and the app is at the address it knows. In every other case it returns a fresh token (mint) and no
// listener, and the caller listens as it always did. The record is always consumed. A port that is not free yet is asked for again for a
// few seconds (wait sleeps between tries) before the copy gives up and takes another address.
func restartSession(path string, eligible bool, now time.Time, listen func(int) (net.Listener, error), mint func() (string, error), wait func(time.Duration)) (token string, listener net.Listener, err error) {
	if path != "" && !eligible {
		// A start that will not take the record still must not leave an expired or malformed one behind: it holds a live session token.
		restarthandoff.RemoveExpired(path, now)
	}
	if eligible && path != "" {
		if rec, ok := restarthandoff.Take(path, now); ok {
			for waited := time.Duration(0); ; waited += restartListenStep {
				l, lerr := listen(rec.Port)
				if lerr == nil {
					return rec.Token, l, nil
				}
				if waited+restartListenStep > restartListenWait {
					break
				}
				wait(restartListenStep)
			}
			log.Printf("Update restart: port %d was taken, so this copy starts on a new address", rec.Port)
		}
	}
	token, err = mint()
	return token, nil, err
}

// openUnlessReturned runs open after grace, unless a page that was open before the update has come back by then (returned closes) or the
// app is shutting down. The check after the wait covers a page that returns in the same instant the wait ends.
func openUnlessReturned(ctx context.Context, returned <-chan struct{}, grace <-chan time.Time, open func()) {
	select {
	case <-returned:
		return
	case <-ctx.Done():
		return
	case <-grace:
	}
	select {
	case <-returned:
		return
	case <-ctx.Done():
		return
	default:
	}
	open()
}

// openRestartPage opens the page after the wait, and when that fails tells the person how to get in: the log gets a plain note, and the
// console gets the one-time link (never the log: it holds a working code), as a start that opened no browser always did.
func openRestartPage(open func() error, lines []string, console io.Writer, logf func(string)) {
	if open() == nil {
		return
	}
	logf("Unravis restarted after an update but could not open your browser. Open Unravis from the Start menu or its tray icon, or use the link on the console.")
	printStartup(lines, false, func(string) {}, console)
}

// restartHandoffEligible is whether this start may take the record, and whether the app that launches a setup may write one: an interactive
// start of the real app (never a pipe-mode run, which is not interactive) whose session and port were not chosen by the person. A chosen
// token or port means they want exactly that, so no record is written (the token would otherwise be copied to disk) and none is taken.
func restartHandoffEligible(f runFlags, interactive bool, getenv func(string) string) bool {
	return interactive && !f.demo && getenv("AUDIT_SESSION_TOKEN") == "" && !f.portSet && f.port == defaultPort
}

// startIsInteractive is whether this start is the person's own copy with its tray and browser: not --no-browser, not a pipe-mode run (whatever
// its --loopback), and only on Windows. Only such a start may write or take a restart record.
func startIsInteractive(f runFlags, goos string) bool {
	pipeMode := f.pipeServer || f.pipeOnly
	return !f.noBrowser && goos == "windows" && !pipeMode
}

// launchCodeLife is how long the one-time link's code stays good. A link opened by this copy at once needs two minutes; after an update
// restart the page opens only after restartReturnGrace and, if that fails, the link is printed for the person to use by hand, so the code
// gets the long life of a printed link.
func launchCodeLife(openBrowser, afterRestart bool) time.Duration {
	if openBrowser && !afterRestart {
		return launchCodeLifeBrowser
	}
	return launchCodeLifeManual
}
