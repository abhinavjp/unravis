# P-10 Check picker: "IIS request logs (numbers only)" row (only if D-2 is option A)

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 1 (after approval). Release rc.85. Risk medium (writes a recorder setting from the screen and the doors). If D-2 is B, this packet shrinks to one figure line in the `web` row of the catalog and nothing else.

## Outcome
In What to record (Recorder area) a person can see "IIS request logs (numbers only)", default on, with its cost word and the folder right it needs, and switch it off. The same row is listed by `unravis blackbox items --area recorder` and MCP `blackbox_list_items` and set by `unravis blackbox record set --area recorder --untick iisLog` and MCP `blackbox_set_record`.

## Write scope
- `internal/blackbox/items/catalog.json`
- `internal/blackbox/items/recorder_map.go`
- `internal/blackbox/items/catalog_test.go` (only if a count or list in it is pinned)
- `internal/blackbox/items/testdata/selection-cases.json` (only if a case lists the recorder rows)
- `web/src/lib/blackboxChecks.ts` (the `RECORDER_COLLECTORS` map at line 246)
- `web/tests/blackbox.checks.iislog.test.cjs` (new)

## Must not change
- The always-on `web` row's figures and the ids of the other rows; `internal/blackbox/catalogue.go` (the collector `web.iislog` exists); the three record switches.

## Changes
1. Add item id `iisLog`, kind `check`, group `included`, plain text, cost "Light", cadence "Every 15 s", figures (requests and status counts, slow requests, slowest times), `needsRight` from `Needs` (`catalogue.go:67`).
2. `recorderCollectors` gets `"iisLog": "web.iislog"`; `RECORDER_COLLECTORS` gets the same pair.
3. Check the other readers of the recorder rows: `web/src/lib/blackboxStatusCapture.ts:18`, `web/src/lib/blackboxWizard.ts`, `web/src/lib/blackboxCatalogue.ts` (UNVERIFIED which of them list rows by hand: grep `RECORDER_COLLECTORS` and `facts.*paths` in `web/src` and extend each, adding it to this scope in the PR). If a lane U file (`web/src/components/BlackboxStatusDialog.svelte`, `web/src/lib/blackbox.ts`, `web/src/components/BlackboxPanel.svelte`) must change, add it to this scope too; BL-1002 keeps its turn in the lane (before BL-1003 and later items).
4. Copy (REQ-027): unticking the row shows "Earlier recordings are kept; no new IIS log numbers are recorded."; the row text says what "numbers only" means (no address, no page names, no user names). The web test asserts both sentences.

## Proof
Go and node tests; live: set and read back on this PC's recorder (P-11), never on a remote server.

## Depends on
Prototype BL-1011 approval (Eval 0 shows it); `decisions.md` D-2 Status answered A (if still open when the packet starts, build A and say so in the PR). Lane: `web/src/lib/blackboxChecks.ts` is in no lane; see Changes 3 for the lane U files.

## Eval
0. Precondition, run before starting: `head -1 docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `go test ./internal/blackbox/items -run 'TestBBCK7OtherAreasMatchRecorderSettings|TestBBCK7SelectionFromConfigMatchesWebModel|TestBBCK7ConfigPatchMatchesWebModel' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (existing, `catalog_test.go:180`, `selection_test.go:55,80`), and `go test ./internal/blackbox/items -count=1` exits 0.
2. `go test ./internal/blackbox -run 'TestCatalogue|TestCollector' -count=1` exits 0 (existing, `catalogue_test.go:41,102,141,166`).
3. `go test ./internal/mcp ./internal/clicore/cmdtree -run 'Record|Items' -count=1` exits 0.
4. `cd web && node --test tests/blackbox.checks.iislog.test.cjs tests/blackbox.wizard.copy.test.cjs tests/blackbox.review.render.test.cjs` exits 0.
5. `node -e "const c=require('./internal/blackbox/items/catalog.json');process.exit(c.areas.recorder.items.some(i=>i.id==='iisLog'&&i.kind==='check')?0:1)"` exits 0.
6. `grep -c "web.iislog" internal/blackbox/items/recorder_map.go web/src/lib/blackboxChecks.ts` prints at least 1 per file.
7. `cd web && npm run check` exits 0.
8. `grep -c "Earlier recordings are kept" web/tests/blackbox.checks.iislog.test.cjs` is at least 1.
9. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox items --area recorder` and `unravis blackbox record set --area recorder --untick iisLog`
- MCP: `blackbox_list_items` and `blackbox_set_record`
- Code mode: `unravis.blackbox_list_items` and `unravis.blackbox_set_record` (names as declared in `internal/codemode/bindings/testdata/unravis.d.ts`; UNVERIFIED, grep `blackbox_list_items` there before writing the PR)
Eval: `go test ./internal/blackbox/items -run TestBBCK7ConfigPatchMatchesWebModel -count=1` (web model equals recorder patch, the screen-equals-door proof for this row).
