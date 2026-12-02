package main

import (
	"context"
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

// restartReturnGrace is how long a page opened before the update has to come back before the new copy opens a page of its own.
const restartReturnGrace = 20 * time.Second

// restartHandoffPath is where the record lives: the session folder, next to the session file. "" when that folder is unknown.
func restartHandoffPath(getenv func(string) string) string {
	dir, err := mcp.SessionDir(getenv)
	if err != nil {
		return ""
	}
	return restarthandoff.Path(dir)
}

// withRestartHandoff returns launch wrapped so that the record exists when the setup program starts, and is removed again when the setup
// program could not be started (the app keeps running, so nothing should wait for it). A record that cannot be written is logged and the
// launch goes ahead: the update then behaves as it always did.
func withRestartHandoff(launch server.Launcher, path string, port int, token string, now func() time.Time, secure func(string) error, logf func(string, ...any)) server.Launcher {
	if launch == nil || path == "" {
		return launch
	}
	return func(setupPath, sha256hex, version string) error {
		wrote := false
		if err := restarthandoff.Write(path, port, token, now(), secure); err != nil {
			logf("Update restart: the address could not be kept for the new copy (%v). The page that started the update will not reload by itself.", err)
		} else {
			wrote = true
		}
		if err := launch(setupPath, sha256hex, version); err != nil {
			if wrote {
				restarthandoff.Remove(path)
			}
			return err
		}
		return nil
	}
}

// restartSession is the session of this start. When a record is waiting (interactive starts only, with no token or port chosen by the
// person) and its port can be taken, it returns that record's token and the listener already open on that port: the page opened before the
// update still holds this session, and the app is at the address it knows. In every other case it returns a fresh token (mint) and no
// listener, and the caller listens as it always did. The record is always consumed.
func restartSession(path string, eligible bool, now time.Time, listen func(int) (net.Listener, error), mint func() (string, error)) (token string, listener net.Listener, err error) {
	if eligible && path != "" {
		if rec, ok := restarthandoff.Take(path, now); ok {
			if l, lerr := listen(rec.Port); lerr == nil {
				return rec.Token, l, nil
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

// restartHandoffEligible is whether this start may take the record: an interactive start of the real app whose session and port were not
// chosen by the person (a chosen token or port means they want exactly that, so the record is left alone and ages out).
func restartHandoffEligible(f runFlags, interactive bool, getenv func(string) string) bool {
	return interactive && !f.demo && getenv("AUDIT_SESSION_TOKEN") == "" && !f.portSet && f.port == defaultPort
}
