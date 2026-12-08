# P-14 administrator-helper

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1-B (new, 2026-12-08), after the P-11 verdict. Risk **high**. **Touches the Keeper** (the helper is the one caller allowed to change the policy) and runs with administrator rights. Release: rc.85 or later. Model: Opus-reviewed, built by Sonnet at high effort (the spec of P-10 fixes every choice; the builder does not design). The exact design (the helper is the existing command run elevated, or a new small program) is the answer of `docs/ops/BL-1007-SWITCH-SPEC.md` and the verdict of P-11; this packet is written for the shape the groomer recommends and the builder re-reads both documents first.

## Outcome

A helper that the window can start, with the Windows administrator prompt, that does exactly two things: mark one saved connection (database, collection, up to eight read names) or unmark one saved connection, by calling the key keeper's `ops.mark` or `ops.unmark`. It checks every value against the strict patterns again, accepts nothing else, writes its answer to a one-call folder, and exits. It never starts another program, never reads a password, and never writes the keeper's file itself.

Recommended shape (UNVERIFIED until P-10 and P-11 confirm it): the existing command `unravis sources ai-readable mark|unmark` (`internal/clicore/cmdtree/sources_aireadable.go:171-260`) run elevated through `ShellExecute` with the verb `runas`, as `internal/blackbox/elevate_windows.go` (`OSElevator`) does for the Blackbox install, with an `--answer-file` argument. Then the keeper's own refusal of a non-elevated caller (`opsMarkCaller`) stays the real gate.

## Write scope

UNVERIFIED names; the builder takes the final list from P-10's document and records it in the PR.

- `internal/aireadable/elevate_windows.go` (new, build tag windows: starts the helper with `runas`, waits, reads the answer file, removes the folder on every path)
- `internal/aireadable/elevate_other.go` (new: every other OS answers "not available" and never starts anything)
- `internal/aireadable/validate.go`, `internal/aireadable/validate_test.go` (new: the strict patterns, one function used by the window and the helper)
- `internal/aireadable/elevate_windows_test.go` (new: with a fake starter; the real prompt is NOT RUN and says so)
- `internal/clicore/cmdtree/sources_aireadable.go` (only the `--answer-file` handling, if the existing command is the helper; the keeper calls and the words stay)

## Must not change

`internal/keeper/*` (no change to who may call, the policy format, or the audit line), the exit codes and fixed words of the command (`sources_aireadable.go:30-52`), `internal/blackbox/elevate_windows.go` (read as the precedent; a shared piece is moved only if P-10 says so, and then in its own commit).

## Changes

1. `aireadable.Validate(id, database, collection string, ops []string) error`: connection id `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` without `..`; database `^[A-Za-z0-9_-]{1,120}$`; collection `^[A-Za-z0-9_.-]{1,120}$` not starting `system.`; reads only from the eight names (analyze, requests, slowest, activity, breakdown, coverage, stats, rollup); at most 8. Any other value is refused before anything starts.
2. The starter builds the helper's argument list from the validated values only (an argument array, never a command string, never `cmd.exe`: its AutoRun entry would run with administrator rights, as `elevate_windows.go` explains). The helper path is the running executable's own path, read once, not taken from the window.
3. The answer file: created in a folder made for this one call under the user's temp folder with only the current user and administrators allowed (UNVERIFIED how `OSElevator` sets this; copy its way); holds only an outcome word from a closed set and the change number; removed on every path including a cancelled prompt.
4. Outcomes: `done`, `cancelled` (the person refused the prompt), `not-administrator` (the prompt asked for an administrator's password and was refused), `keeper-refused`, `keeper-unavailable`, `timeout`, `failed`. No outcome carries text from the keeper beyond its fixed sentence.
5. A timeout (default two minutes, as `OSElevator`) leaves the setting unchanged and the answer file removed; a helper that finishes after the timeout cannot be reported as done (the one-call folder is gone).
6. `SwitchAvailable() (bool, string)`: true only on Windows with the shared key keeper present; the reason string is from a closed set; used by P-13's `canSwitch`.
7. Nothing logs a database, collection or read name; logs hold the outcome word and the change number.
8. Tests created here: `TestValidateRefusesShellCharactersAndBadNames`, `TestValidateAcceptsTheCLIShape`, `TestStarterBuildsAnArgumentArrayOnly`, `TestStarterNeverUsesACommandInterpreter`, `TestAnswerFileIsRemovedOnEveryPath`, `TestCancelledPromptLeavesTheSettingUnchanged`, `TestTimeoutIsNotReportedAsDone`, `TestOtherOSNeverStartsAnything`, `TestSwitchAvailableReasonsAreAClosedSet`.

## Proof

Go tests with a fake starter and a fake keeper. NOT RUN here: the real Windows prompt and the real keeper (P-20, on the owner's PC, after his own typed message).

## Depends on

P-11 (verdict). No edge to P-13: P-13 declares `SwitchAvailable()` as a stub returning false and this packet fills it, so either may merge first and the second rebases (the function sits in `internal/aireadable`, which only this packet writes; P-13 declares an interface in `internal/server`). UNVERIFIED whether `internal/clicore/cmdtree/sources_aireadable.go` is written by another packet: the builder greps `.forge/bl-10*/packets` for it as a write path and records the result; none is expected. P-15 waits for this packet.

## Eval

1. `go test ./internal/aireadable -run '^(TestValidateRefusesShellCharactersAndBadNames|TestValidateAcceptsTheCLIShape|TestStarterBuildsAnArgumentArrayOnly|TestStarterNeverUsesACommandInterpreter|TestAnswerFileIsRemovedOnEveryPath|TestCancelledPromptLeavesTheSettingUnchanged|TestTimeoutIsNotReportedAsDone|TestOtherOSNeverStartsAnything|TestSwitchAvailableReasonsAreAClosedSet)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 9 (all created here).
2. `grep -rn 'cmd.exe\|"cmd"\|powershell' internal/aireadable | grep -v _test.go | wc -l` prints 0.
3. `go test ./internal/keeper -run TestOpsMarkOperationsAreForAnAdministratorOnly -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (exists; the keeper's gate is unchanged) and `git diff --name-only $BASE..HEAD | grep -c '^internal/keeper/'` prints 0.
4. `GOOS=linux go build ./... && GOOS=windows go build ./...` exits 0 (the build tags are right).
5. `git diff --name-only $BASE..HEAD | grep -v '^internal/aireadable/\|^internal/clicore/cmdtree/sources_aireadable.go$' | wc -l` prints 0.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable mark|unmark` (exist; the helper is this command run with administrator rights, or a program that makes the same keeper call).
- MCP: `no: the helper grants an AI access, so no AI door may be able to start it.`
- Code mode: `no: the helper grants an AI access, so no AI door may be able to start it.`
