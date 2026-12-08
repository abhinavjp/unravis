# P-08 `unravis-blackbox config set services.watch add|remove`

**Wave** W0 step 2 (parallel with P-02, P-04, P-07, P-09). **Release** rc.84. **Risk** medium (writes the recorder's settings through the locked path; owner rule: never run remotely without his typed message). **Spec** REQ-018.

## Outcome

The owner can add and remove a service name on the server itself with one command, through the same checked, applied, watched and rolled-back path as `counters.extra`. `config show` lists the added names; `config validate` checks them.

## Write scope

- `internal/blackbox/configchange.go` (two verbs: `services-add`, `services-remove`; `Describe`; `Apply`)
- `internal/blackbox/configchange_services_test.go` (new)
- `cmd/unravis-blackbox/configchange.go` (usage text and the parser branch)
- `cmd/unravis-blackbox/configchange_services_test.go` (new)

## Must not change

- The existing verbs, their parsing and their tests.
- The apply, watch-a-minute and rollback logic (`Manager.change`).
- `tools/remote/*`: no remote verb is added. No remote write is planned; a remote use needs the owner's own typed message (owner rule).

## Changes

1. Verbs `OpServicesAdd` and `OpServicesRemove` with a `Name` field; `Apply` adds (sorted, no duplicate ignoring case, at most 8) or removes, drops the block when empty, and the result passes `Validate` from P-01.
2. The command: `unravis-blackbox config set services.watch add|remove "<service name>"`; every other shape is a usage error; the name is checked here (the pattern of REQ-003) and again by `Validate`.
3. Usage text in `configUsage` lists the new line.
4. Tests: add then show then remove; a ninth name refused; a name with a space, slash, quote, wildcard or 65 characters refused with a plain sentence; a rollback test copied from the `counters.extra` one proves a bad apply is put back.

## Proof

Evals below. Hand check on the builder PC with a temp settings folder: `unravis-blackbox config set services.watch add Spooler` then `config show --json` lists it.

## Depends on

P-01 (settings block and validation).

## Eval

1. `go test ./internal/blackbox -run 'TestConfigChangeServices' -count=1` exits 0 (names: `TestConfigChangeServicesAddRemove`, `TestConfigChangeServicesRefusesBadNames`, `TestConfigChangeServicesRollback`).
2. `go test ./cmd/unravis-blackbox -run 'TestConfigSetServices' -count=1` exits 0.
3. `go test ./internal/blackbox -run 'TestConfigChange' -count=1` exits 0 (existing verbs unchanged).
4. `grep -c "services.watch" cmd/unravis-blackbox/configchange.go` is at least 2.
5. `go vet ./internal/blackbox ./cmd/unravis-blackbox` exits 0.
6. `node tools/ci/windows-risk.mjs` exits 0.

## Parity

- CLI: `unravis-blackbox config set services.watch add|remove <name>` (added here) and `unravis-blackbox config show` (lists it).
- MCP: no: it changes a recorder's settings on the server itself; settings changes are made only on the server and are never an MCP tool (docs/blackbox/WHOLE-STACK.md G3).
- Code mode: no: same reason as MCP; a settings change is not offered to the sandbox.
