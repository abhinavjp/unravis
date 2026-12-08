# P-03 The import check says which computer a log names, and whether the file was pulled

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W0 step 2 (read-only plumbing: the check only reads the file it is given and the pull record). Risk: low. Release: rc.84. Covers REQ-010, REQ-012, REQ-014, REQ-086.

## Outcome

Each file in the answer of `POST /api/cases/{id}/imports/check` carries `computer: {state, name, label, pulled}` with `state` `listed`, `unlisted` or `none`, and `pulled` true only when the file is named, with its recorded size, in the `pull-record.json` of a stable pull folder. The existing `verdict` values and every existing field stay as they are. Nothing is imported or written.

## Write scope

- `internal/server/import_check.go`
- `internal/server/import_check_computer_test.go` (new)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- The meaning of `verdictNeedsComputer` and `verdictNoComputer` (`import_check.go:48-55`): the BL-979 rule that a log naming an unlisted computer keeps the fix stays.
- Importers (`internal/importer/*`): read `Report.ObservedHosts` only.
- `internal/remote/pullstate/*` (P-01): call it, do not edit it.

## Changes

1. For a file that is `ready`, resolve the observed names through the host list with `importer.HostKey` rules (case, surrounding spaces, one trailing dot, listed short name for a fully qualified name): no name seen gives `none`; every name listed gives `listed` with the label; a name not listed cannot occur on a `ready` file (it would be `needs-computer`), so `unlisted` is set only on `needs-computer` with `name` = the first observed name (the existing `serverName`).
2. For `no-computer` (the file names none and no host was picked) set `computer.state` `none`.
3. Never put a raw name longer than the importer's `maxHostNameBytes` into the answer; never put a name from a `ready` file that is not listed.
4. `computer.pulled`: call `pullstate.IsRecorded(stagingRoot, path)` (P-01) with the staging root from `h.servers.deps.StagingRoot` (`internal/server/servers.go:64`); when the Servers pages are off (`h.servers` is nil) `pulled` is false. A file that is not recorded keeps today's rule; P-17 files a log under the computer's name only when `pulled` is true and `state` is `none` (REQ-086).
5. Keep `serverName` as it is for old callers.

## Proof

- Real data path: the new test imports an HTTPERR-shaped log (names no computer) and an IIS log that names `OTHER-HOST`; one file sits in a fixture stable folder with a `pull-record.json`, one is copied by hand into the same folder. The live check is P-21 step 7 with a real UK-01 log.

## Depends on

P-01 (`pullstate.IsRecorded`). No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-03-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/server -run 'TestImportCheckComputer' -count=1 -v 2>&1 | grep -c -- '--- PASS: TestImportCheckComputer/'` prints 7 (created here; sub-tests `none`, `listed`, `unlisted`, `fqdn-short-name`, `case-and-trailing-dot`, `pulled-recorded`, `copied-by-hand-not-pulled`).
3. `go test ./internal/server -run 'TestImportCheck' -count=1` passes (existing tests unchanged).
4. `grep -c 'pulled' internal/server/import_check.go` is at least 3 (it is 0 before this packet).
5. `go test ./internal/hosts ./internal/importer/... -count=1` passes (nothing else moved).
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `later: BL-954` (import and its check from the CLI with `--yes` is that item; there is no CLI check today).
- MCP: `no: the check reads a file the person hands the app and is part of an import, which MCP never does`.
- Code mode: `no: same reason as MCP, the import is an owner operation`.
- Eval that the field reaches the screen: P-17 eval 1 reads `computer.state` and `computer.pulled` from this packet's golden JSON.
