package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"time"

	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/restarthandoff"
	"api-audit-explorer/internal/server"
)

// The restart after an update (docs/ui/update-restart-flow.md). The copy that starts the setup program writes its port and return secret to a short
// record just before it launches; the copy that starts after the update takes the record, listens on the same port when it can, and opens
// no second browser page when a page that holds the secret comes back to it. The session is always new. Anything unusual falls back to the
// old behaviour: a random port and a new page.

// restartReturnGrace is how long a page opened before the update has to come back before the new copy opens a page of its own. A tab in the
// background probes late because browsers slow its timers, so the new copy waits 45 s: still below the 90 s the page waits, and below the
// record's 2 min life.
const restartReturnGrace = 45 * time.Second

// restartReturnLife is how long a page that holds the handed secret may come back: past the 90 s the page waits, plus a "Check again".
const restartReturnLife = 5 * time.Minute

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
func withRestartHandoff(launch server.Launcher, path string, port int, secret string, d handoffDeps) server.Launcher {
	if launch == nil || path == "" {
		return launch
	}
	return func(setupPath, sha256hex, version string) error {
		wrote := false
		if err := restarthandoff.Write(path, port, secret, d.now(), d.secure); err != nil {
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

// newReturnSecret makes the secret a page is given when an update is launched: as random as a session token, and never one.
func newReturnSecret() (string, error) { return sessionToken(func(string) string { return "" }) }

// listenUnshared listens on a port another program may have had for a moment. It refuses one where such a program still holds a connection it
// accepted there: a browser could reuse that connection, and the program would then see what the page sends to this copy.
func listenUnshared(port int) (net.Listener, error) {
	return listenAlone(port, listenTCP, mcp.PortSharedWithOther)
}

func listenAlone(port int, listen func(int) (net.Listener, error), shared func(int) bool) (net.Listener, error) {
	l, err := listen(port)
	if err != nil {
		return nil, err
	}
	if shared(port) { // asked once the port is ours: from here on nobody else can accept a connection on it
		_ = l.Close()
		return nil, errors.New("another program still holds a connection on the port")
	}
	return l, nil
}

// restartAddress takes the address of the copy before the update. When a record is waiting (interactive starts only, with no token or port
// chosen by the person) and its port can be taken, it returns the listener open on that port and the secret the pages of that copy hold. In
// every other case it returns nothing, and the caller listens as it always did. The record is always consumed. A port that is not free yet is
// asked for again for a few seconds (wait sleeps between tries) before the copy gives up and takes another address.
func restartAddress(path string, eligible bool, now time.Time, listen func(int) (net.Listener, error), wait func(time.Duration)) (secret string, listener net.Listener) {
	if path == "" {
		return "", nil
	}
	if !eligible {
		// A start that will not take the record still must not leave an expired or malformed one behind: it holds a live secret.
		restarthandoff.RemoveExpired(path, now)
		return "", nil
	}
	rec, ok := restarthandoff.Take(path, now)
	if !ok {
		return "", nil
	}
	for waited := time.Duration(0); ; waited += restartListenStep {
		if l, err := listen(rec.Port); err == nil {
			return rec.Secret, l
		}
		if waited+restartListenStep > restartListenWait {
			break
		}
		wait(restartListenStep)
	}
	log.Printf("Update restart: port %d was taken, so this copy starts on a new address", rec.Port)
	return "", nil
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
// token or port means they want exactly that, so no record is written and none is taken.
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
