# P-07 File reader group, service names through it, and the Salt allow-list

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 5. **Release** rc.84. **Risk** high (changes what the AI-facing reader prints; security-adjacent: needs a fresh Sonnet reviewer, Opus only if the review finds a rights issue). **Spec** REQ-015, REQ-016, REQ-014 (ops), REQ-026.

## Outcome

`unravis ops blackbox --group services` and MCP `ops_blackbox` read the recorded group from the files on a server, with the service names, the states and the `notFound` and `leftOut` lists visible without `--include-text` (D-5 option A), nothing else from a service. The Salt module accepts the group name, and a test stops the Salt allow-list from drifting from the reader's group names again.

## Write scope

- `internal/clioffline/blackbox_group.go` (copier for `services`)
- `internal/clioffline/blackbox_window.go` (presence rule for `services`)
- `internal/clioffline/blackbox_services_test.go` (new)
- `internal/clicore/cmdtree/ops_blackbox.go` (the name rule for the `services` group only; the help sentence)
- `internal/clicore/cmdtree/ops_blackbox_services_test.go` (new)
- `internal/clicore/schemas/ops.blackbox.json` (description words only: the group list names `services`)
- `tools/salt/_modules/unravis.py` (the allow-list tuple)
- `tools/salt/tests/test_unravis.py` (allow-list tests)
- Generated, never edited by hand: `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt`, `internal/codemode/bindings/testdata/unravis.d.ts` (the two update commands of P-05 Change 6)

## Must not change

- The general rule that text is not printed without `--include-text` for every other group and field; the host-ish name filter (`opsHostishKey`).
- Caps, exit codes, the audit line, the reader slots.
- Which Salt verbs exist, their argument checks, the lock order, the audit folder rule.
- No new Salt argument (no `include_text` pass-through).

## Changes

1. Copier and presence entries for `services` (`d.Services = s.Services`, `s.Services != nil`).
2. In the ops reader, inside the `services` group only: the `name` text passes when it matches `^[A-Za-z0-9_.$#-]{1,64}$` (and is still run through the untrusted marking), the names inside `notFound` and `leftOut` follow the same rule, and a key built from such a name is printed as it is (the `$` and `#` are allowed there for this group only). Anything else under the group (a path, an account, a long text) follows today's rule: dropped. A test plants the six markers `PLANTED_BINARY_PATH`, `PLANTED_CMDLINE`, `PLANTED_ACCOUNT`, `PLANTED_SID`, `PLANTED_DISPLAY`, `PLANTED_DESCRIPTION` (as extra fields and inside a name) and asserts they never print, with and without `--include-text`.
3. Salt: add `"services"` to `_BLACKBOX_GROUPS` (`tools/salt/_modules/unravis.py:33`). Add a Python test that reads the tuple and fails for any name that is not in a short list of the reader's names kept in the test file, and a Go test `TestSaltAllowListNamesAreReaderGroups` in `internal/clioffline` that reads `tools/salt/_modules/unravis.py` with a regexp and compares with `GroupNames()`. The four names that fail today (`counters`, `queries`, `sessions`, `waiting`; grep proof in `context.md` evidence) are reported in the PR; they are removed from the tuple only if the Salt module owner (the BL-990 and BL-991 thread) agrees in the PR. The first version of the test lists them as known drift with a one-line reason each, so the test is green now and red for any new drift.
4. The help sentence of `ops blackbox` says that the group `services` shows the service names.
5. Regenerate the generated files (the help sentence reaches them) and read the diffs.

## Proof

Evals below. Read the `ops blackbox` help once for words an AI can use alone.

## Depends on

- P-01 (the sample field and the safe-name rule) and P-13 (lane D predecessor). Decision D-5 option A (`decisions.md` D-5 must read `answered` before merge; if it is `open`, build option A and say so in the PR). If D-5 is B: skip change 2, keep 1, 3, 4 and 5, and add "services answers need `--include-text`" to the help; the Salt door then returns no names (say so in the PR).
- Lane D (SHARED-RULES R1): edits `internal/clioffline/blackbox_window.go`, `internal/clicore/cmdtree/ops_blackbox.go`, `tools/salt/_modules/unravis.py` and its test; in the lane it runs after this item's P-13; the next packet in the lane is BL-1009 P-09 (it starts after this one).

## Eval

1. `go test ./internal/clioffline -run '^(TestServicesGroupCopiedAndPresent|TestServicesGroupPrivacy|TestSaltAllowListNamesAreReaderGroups)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here).
2. `go test ./internal/clioffline -run 'TestGroupsPresent|TestInspect' -count=1` exits 0 (existing: `blackbox_window_test.go:44`, `blackbox_group_test.go:54`).
3. `go test ./internal/clicore/cmdtree -run '^(TestOpsBlackboxServicesNamesPass|TestOpsBlackboxServicesPrivacy|TestOpsBlackboxServicesNotesPass)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here); `go test ./internal/clicore/cmdtree -run 'TestOpsBlackbox' -count=1` exits 0 (existing tests of `ops_blackbox_test.go`).
4. `python -m pytest tools/salt/tests/test_unravis.py -q` exits 0 and its last line says `passed` (Python 3 on the builder PC; if Python is missing, say so in the PR and rely on Eval 1).
5. `grep -c '"services"' tools/salt/_modules/unravis.py` is at least 1.
6. `grep -n "include_text\|include-text" tools/salt/_modules/unravis.py` prints nothing (grep exit 1: no pass-through added; prints nothing today).
7. `go test ./internal/clioffline ./internal/clicore/... ./internal/capabilities ./internal/codemode/bindings -count=1` exits 0.
8. `go vet ./internal/clioffline ./internal/clicore/...` exits 0.
9. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-07-ops-reader-and-salt.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: `unravis ops blackbox --group services` (the command exists; the group name and the name rule are added).
- MCP: `ops_blackbox` (group `services`).
- Code mode: `unravis.ops_blackbox` (typings regenerated here); the Salt module `unravis.blackbox` takes `group=['services']` (the module function exists; the allow-list gains the name).
