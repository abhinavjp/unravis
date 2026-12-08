# P-08 `unravis-blackbox config set services.watch add|remove` and `config show`

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 3 (parallel with P-03, P-05). **Release** rc.84. **Risk** medium (writes the recorder's settings through the locked path; owner rule: never run remotely without his typed message). **Spec** REQ-018, REQ-022, REQ-023, REQ-024.

## Outcome

The owner can add and remove a service name on the server itself with one command, through the same checked, applied, watched and rolled-back path as `counters.extra`. `config show` lists the added names, each marked "found" or "added, not found on this host", and the services left out when more than 16 match; `config validate` checks them. Removing a name that was never added says so and changes nothing.

## Write scope

- `internal/blackbox/configchange.go` (two verbs: `services-add`, `services-remove`; `Describe`; `Apply`; the services lines of `config show`, as `sqlShowText` does for SQL at `cmd/unravis-blackbox/configchange.go:176`)
- `internal/blackbox/configchange_services_test.go` (new)
- `cmd/unravis-blackbox/configchange.go` (usage text, the parser branch and the show lines)
- `cmd/unravis-blackbox/configchange_services_test.go` (new)
- `cmd/unravis-blackbox/main.go` (one call line inside `configShowText`, `main.go:660` area)

## Must not change

- The existing verbs, their parsing and their tests.
- The apply, watch-a-minute and rollback logic (`Manager.change`).
- `tools/remote/*`: no remote verb is added. No remote write is planned; a remote use needs the owner's own typed message (owner rule).

## Changes

1. Verbs `OpServicesAdd` and `OpServicesRemove` with a `Name` field; `Apply` adds (sorted, no duplicate ignoring case, at most 8) or removes, drops the block when empty, and the result passes `Validate` from P-01. Removing a name that is not in the added list returns "That name is not in your added list." and writes nothing. Adding a default name that is already watched is accepted.
2. The command: `unravis-blackbox config set services.watch add|remove "<service name>"`; every other shape is a usage error; the name is checked here (the pattern of REQ-003) and again by `Validate`.
3. `config show` (text) prints each added name with "found" or "added, not found on this host", and "Left out because more than 16 matched: ..." (up to 16 names), using `ServicesWatchReport` from P-02; on a system that is not Windows it prints "cannot be checked on this system". The JSON form already holds the whole `services` block.
4. Usage text in `configUsage` lists the new line.
5. Tests: add then show then remove; a ninth name refused; a name with a space, slash, quote, wildcard or 65 characters refused with a plain sentence; removing an unknown name refused with the sentence above; a rollback test copied from the `counters.extra` one proves a bad apply is put back; the show text with a fake report marks a missing owner name.

## Proof

Evals below. Hand check on the builder PC with a temp settings folder: `unravis-blackbox config set services.watch add Spooler` then `config show --json` lists it.

## Depends on

P-01 (settings block and validation) and P-02 (`ServicesWatchReport`).

## Eval

1. `go test ./internal/blackbox -run '^(TestConfigChangeServicesAddRemove|TestConfigChangeServicesRefusesBadNames|TestConfigChangeServicesRemoveUnknown|TestConfigChangeServicesRollback)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (created here).
2. `go test ./cmd/unravis-blackbox -run '^(TestConfigSetServicesUsage|TestConfigSetServicesShowMarksMissing)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here).
3. `go test ./internal/blackbox -run 'TestConfigChange' -count=1` exits 0 (existing verbs unchanged; the pattern also matches the new tests).
4. `grep -c "services.watch" cmd/unravis-blackbox/configchange.go` is at least 2.
5. `go vet ./internal/blackbox ./cmd/unravis-blackbox` exits 0.
6. `node tools/ci/windows-risk.mjs` exits 0.
7. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-08-settings-cli.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: `unravis-blackbox config set services.watch add|remove <name>` (added here) and `unravis-blackbox config show` (lists it).
- MCP: no: it changes a recorder's settings on the server itself; settings changes are made only on the server and are never an MCP tool (docs/blackbox/WHOLE-STACK.md G3).
- Code mode: no: same reason as MCP; a settings change is not offered to the sandbox.
