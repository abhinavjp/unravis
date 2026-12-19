# BL-830: "Leave it out" on a file that is not plain text, verified in the browser

## Goal and current behaviour
Backlog line: built 2026-11-29 (reason `not-plain-text` in `internal/remote/pull/pull.go`, the action in the copy list); live through
the API. Not verified: the "Leave it out" click in the browser; reading UTF-16 itself is a later collector decision (not built here).
Code read: `web/src/components/servers/FailedFiles.svelte` shows the reason (`copySqlReason` for an ERRORLOG of kind sqlserver) and
the button; `ServersFlow.actOnFile` (web/src/lib/serversFlow.svelte.ts) leaves the file out, and when every other file is done it
finishes locally (no new request) and goes to step 7, which lists the file under "What was left out". Flow unit tests already exist
(web/tests/servers.test.cjs "leaving a permanent failure out ...").

## What was left
- A Playwright spec from the home screen that clicks "Leave it out" and checks where it leads: tools/e2e/specs/servers-leave-out.spec.ts
  (written; not run here, no browser in this container).
- CLI parity: the pull help did not say how to leave such a file out. `unravis servers pull` and `pull-status` --help now say it
  (--resume JOB with a --pattern of the other files). MCP and Code mode only plan pulls by design (the help says so); MCP is in
  internal/mcpsrv, off limits for this workstream.

## Failure states checked
- The failed file has a plain reason and one way forward; the button is gone after the press; the server is not asked again when
  nothing is left to copy (spec counts POSTs); the other file stays copied.

## Reuse map
- `tools/e2e/specs/servers-skip-copied.spec.ts` / `servers-copy-progress.spec.ts`: same page.route fake transport.
- `internal/clicore/cmdtree/servers_pull.go`: one shared const `pullLeaveOut` in the two help texts, no new verb (a resume with
  --pattern already does the job).
- `internal/clicore/cmdtree/servers_pull_help_test.go` `pullCommands()`: reused for the new help test.
