# P-13 CLI door: `--group services`, the change list and the notes

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 4. **Release** rc.84. **Risk** low. **Spec** REQ-012, REQ-014, REQ-004 (doors), REQ-026. Split out of the first P-05 so that each packet has a handful of files.

## Outcome

`unravis blackbox series --group services` is accepted and documented, `unravis blackbox events` prints a "Service changes" block, and the series output prints the "Added, not found on this host" and "Left out" notes. One test proves the server answer, the MCP answer and the CLI JSON output name the same lines, the same changes and the same notes. The two schema files carry the same words.

## Write scope

- `internal/clicore/cmdtree/blackbox_reads.go` (group help text, events printing of the change list, series printing of the notes)
- `internal/clicore/cmdtree/blackbox_reads_test.go` (events and notes print tests)
- `internal/clicore/cmdtree/blackbox_services_doors_test.go` (new: `TestServicesDoorsAgree`)
- `internal/clicore/schemas/blackbox.series.json` (group enum, description, output property `serviceNotes`)
- `internal/clicore/schemas/blackbox.events.json` (the new optional output property `serviceChanges`)
- Generated, never edited by hand (re-run the command on a conflict; the command is `go test ./internal/capabilities -run TestUpdateGolden -update`): `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt`
- Generated, only if `go test ./internal/clicore/cmdtree` reports a changed snapshot (the command is `UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run 'SnapshotCommandTree|SnapshotAdapterContracts|ParityCompareAndFollowUps'`): `internal/clicore/cmdtree/testdata/commands.golden`, `internal/clicore/cmdtree/testdata/adapter-contracts.golden`, `internal/clicore/cmdtree/testdata/followups.golden` (every path is written in full, so the scope check in Eval 5 matches whole lines)

## Must not change

- The other groups' names, the `maxItems` of `groups` (still 4) and the 40 line cap.
- `internal/mcp/*` (P-05), `contract.go` and `CHANGELOG.md` (SHARED-RULES R2).
- Any other flag of `blackbox series` or `blackbox events` (this packet adds no flag, so `commands.golden` should not change).

## Changes

1. The `--group` help lists `services` with the plain sentence of P-05 Change 1.
2. `unravis blackbox events` prints a "Service changes:" block (TIME, SERVICE, CHANGED TO, RESTART) in the same table style as Gaps and Markers; the "nothing recorded" test counts it.
3. `unravis blackbox series` prints, under the lines, "Added, not found on this host: ..." and "Left out (more than 16 matched): ..." when `serviceNotes` has names (REQ-026).
4. Both schema files get the same words and properties as the MCP answer.
5. `TestServicesDoorsAgree`: from one fake recording of a service that stopped and started, call the server code, then the MCP tool, then the CLI command with `-o json` through the fake bridge, and assert the same line keys, the same unit, the same `serviceChanges` ids and counts and the same `serviceNotes`.
6. Regenerate (see Write scope), read the diffs: they may only add `services`, `serviceChanges`, `serviceNotes` and the new words.

## Proof

Evals below. Read the help text once as a stranger would: no "SCM", no "PID", no number without its word.

## Depends on

- P-05 (the MCP answer this test compares with; also the lane D predecessor).
- Lane D (SHARED-RULES R1): edits `internal/clicore/cmdtree/blackbox_reads.go`; in the lane it runs directly after this item's P-05 and before this item's P-07; no other item's packet sits between them.
- Lane S for `internal/clicore/schemas/blackbox.series.json`: after this item's P-04; the next packet in that lane is BL-1009 P-11.

## Eval

1. `go test ./internal/clicore/cmdtree -run '^(TestServicesDoorsAgree|TestBlackboxServiceChangesPrint|TestBlackboxServiceNotesPrint|TestBlackboxSeriesReads|TestBlackboxEventsReads|TestBlackboxEventsNothingRecorded|TestEveryCommandIsSelfDocumenting|TestReadFlagsMatchToolSchemas)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 8 (the last five exist today: `blackbox_reads_test.go:185`, `:225`, `:249`, `help_complete_test.go:50`, `audit_reads_test.go:184`; the first three are created here).
2. `grep -c "serviceChanges" internal/clicore/schemas/blackbox.events.json` is at least 1 and `grep -c "services" internal/clicore/schemas/blackbox.series.json` is at least 1 and `grep -c "serviceNotes" internal/clicore/schemas/blackbox.series.json` is at least 1.
3. `go test ./internal/clicore/... ./internal/capabilities -count=1` exits 0 (schemas match commands; drift tests pass with the regenerated files).
4. `go vet ./internal/clicore/...` exits 0.
5. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-13-cli-door.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.
6. Allow-list self-check (R2A-24): `sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-13-cli-door.md | grep -o '`[^`]*\.golden`' | grep -vc '/'` prints 0 (no golden file is written as a bare name, which a whole-line match would never accept).

## Parity

- CLI: `unravis blackbox series --group services` and `unravis blackbox events` (exist; this packet adds the group name, the "Service changes" block and the notes).
- MCP: `blackbox_get_series` (group `services`) and `blackbox_get_events` (`serviceChanges`), built in P-05; `TestServicesDoorsAgree` proves the same answer.
- Code mode: `unravis.blackbox_get_series` and `unravis.blackbox_get_events` (typings regenerated in P-05).
