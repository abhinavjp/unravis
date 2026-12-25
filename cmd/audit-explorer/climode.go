package main

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/remote/audit"
	"api-audit-explorer/internal/version"
)

// newCLIHandler is the owner side of the command line (/cli/v1/* on the ag pipe, spec 05). It calls the dashboard handler in this
// process with the session token the process already holds, through the same tool code the MCP bridge runs. The command line itself
// never sees that token: the pipe's peer policy is the gate (BL-318, option B). Identifiers are shown, as in the app for its operator.
// owner is what the app says of itself in hello: "app", "headless" or "shell". stop starts the normal quit (app.stop of a headless owner).
// code is the entrance of "unravis code types|run" into the code-mode broker (BL-371); nil answers ENDPOINT_UNAVAILABLE.
func newCLIHandler(dashboard http.Handler, token, owner string, stop func(), code clisrv.Code, caseLog clisrv.CaseAudit) http.Handler {
	gen := ""
	if start, err := selfStart(); err == nil && !start.IsZero() {
		gen = start.UTC().Format(time.RFC3339Nano) // the locator's startTime, so the command line can match the two
	}
	bridge := mcp.NewLocal(dashboard, token, mcp.WithIdentifiers(true), mcp.WithTextDoor(bbtextgate.CLI))
	return clisrv.Handler(clisrv.Deps{
		Backend:      clisrv.MCPBackend(bridge),
		Internal:     clisrv.NewInternalGET(dashboard, token),
		InternalPost: clisrv.NewInternalPOST(dashboard, token),
		InternalCall: clisrv.NewInternalCall(dashboard, token),
		InternalCase: clisrv.NewInternalCase(dashboard, token),
		CaseAudit:    caseLog,
		Stop:         stop,
		Code:         code,
		Info: func() clisrv.Info {
			return clisrv.Info{PID: os.Getpid(), Gen: gen, AppVersion: version.Version, Owner: owner}
		},
	})
}

// casesAudit is the log of the command line's case writes, cases-audit.jsonl, beside the sealed lists (AUDIT_CONFIG_DIR moves it). It is
// opened at the first write, so a copy that never changes a case makes no file; a log that cannot be opened refuses the write.
type lazyAudit struct {
	getenv func(string) string
	mu     sync.Mutex
	log    *audit.Log
}

// A demo run that was given no AUDIT_CONFIG_DIR keeps no log, so that it never writes into the real profile. It has no cases to change:
// demo cases exist only with AUDIT_CONFIG_DIR set.
func casesAudit(getenv func(string) string, demo bool) clisrv.CaseAudit {
	if demo && getenv("AUDIT_CONFIG_DIR") == "" {
		return discardAudit{}
	}
	return &lazyAudit{getenv: getenv}
}

type discardAudit struct{}

func (discardAudit) Append(audit.Record) error { return nil }

func (l *lazyAudit) Append(r audit.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.log == nil {
		base := l.getenv("AUDIT_CONFIG_DIR")
		if base == "" {
			dir, err := os.UserConfigDir()
			if err != nil {
				return err
			}
			base = filepath.Join(dir, "APIAuditExplorer")
		}
		log, err := audit.Open(filepath.Join(base, "cases-audit.jsonl"))
		if err != nil {
			return err
		}
		l.log = log
	}
	return l.log.Append(r)
}
