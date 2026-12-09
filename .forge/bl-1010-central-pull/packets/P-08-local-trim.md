# P-08 Trim old pulled files from a kept-up-to-date folder

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 1. Risk: medium (deletes files on this PC). Release: rc.85. Covers REQ-037, REQ-080 and the numbers for REQ-081.

## Outcome

A function that, after a pull into a stable folder, removes staged recorder files that the server stopped listing more than `keepDays` days ago, and nothing else. It does nothing when the server's list was unreliable, never removes more than half of the staged files at once, and can report what it would remove without removing it.

## Write scope

- `internal/remote/pull/trim.go` (new)
- `internal/remote/pull/trim_test.go` (new)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `pull.Prune` and its safety tests (`prune_safety_test.go`), `pull.Run` and `pull-record.json`.
- Any file the server still lists, any `pull-record.json`, `pull-origin.txt`, or the lock file of P-07.
- Anything inside a pulled folder other than recorder files and their `.state` (the ledger is kept outside the folder, REQ-009).

## Changes

1. `Trim(root *os.Root, listed map[string]bool, listOK bool, ledger *Ledger, keepDays int, now time.Time, dryRun bool) TrimReport`. `listed` holds every name the server's folder list returned (the names in `Plan.Files` and `Plan.Skipped` of `internal/remote/pull/plan.go`, so a file that is only older than the pull window still counts as listed). `listOK` is true only when the list was read without error and holds at least one name; otherwise nothing is removed and the report says `TrimNote: plan-unreliable` (REQ-080).
2. `Ledger` is a map from recorder file name to the time a run first saw it missing, with `LoadLedger(path)` and `Save(path)` (atomic write through a temp file and `os.Rename`). The caller (P-12) gives a path beside `servers-audit.jsonl`; this package never writes inside the pulled folder for it. A name that is listed again is dropped from the ledger.
3. For each local file named `bb-*.ndjson` (and its `.state`) that is not listed: no ledger entry means record `now` and keep the file (first sight never removes); an entry older than `keepDays` makes the file a candidate. If the candidates are more than half of the staged recorder files, remove none and report `TrimNote: too-many` (REQ-080). Otherwise remove the candidates and report `Removed {Files, Bytes}`.
4. Use `os.Root` (no-follow) like `prune.go`; a link, a junction or a name that does not match is skipped and counted, never followed.
5. With `dryRun` true the report says what would be removed (files and bytes) and nothing is removed and the ledger is not changed. P-12 uses it to write the audit line before it removes anything.
6. `WouldRemove(root *os.Root, ledger *Ledger, keepDays int, now time.Time) TrimReport` is a read-only count of the local recorder files whose ledger entry is older than `keepDays` (no server list needed, nothing written). P-09 calls it with the new window for the confirm of REQ-081.

## Proof

- Real data path: the test builds a folder like the 28 Nov job (52 files) plus 10 files the server no longer lists with ledger times 40 days ago and a junction; expected: 10 removed, 52 kept, junction untouched (Windows-only part marked `// winok:`).

## Depends on

None. Needs `decisions.md` D-5 Status answered; if it is still open, build for the recommendation (A) and say so in the PR. No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-08-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/pull -run 'TestTrim' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 9 (created here: `TestTrimKeepsListedFiles`, `TestTrimNeverFollowsLinks`, `TestTrimDryRunRemovesNothing`, `TestTrimEmptyPlanRemovesNothing`, `TestTrimFailedPlanRemovesNothing`, `TestTrimRefusesMoreThanHalf`, `TestTrimUsesTimeLeftThePlan`, `TestTrimFirstSightOnlyRecords`, `TestTrimWouldRemoveCountsWithoutWriting`).
3. `go test ./internal/remote/pull -count=1` passes (existing prune and reuse tests unchanged).
4. `node tools/ci/windows-risk.mjs` exits 0 (or each line carries `// winok: <reason>`).
5. `grep -c 'root.Remove' internal/remote/pull/trim.go` is at least 1 and `grep -c 'os\.Remove(' internal/remote/pull/trim.go` prints 0.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `no: an internal clean-up run by the scheduler; its count appears in servers list pullState (trimNote) and in the audit line`.
- MCP: `no: not a tool; the note is read through servers_list`.
- Code mode: `no: same reason as MCP`.
- Eval: the trimmed count and `trimNote` reach the doors through P-12 eval 6.
