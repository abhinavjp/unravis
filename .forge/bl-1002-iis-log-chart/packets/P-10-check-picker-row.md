# P-10 Check picker: "IIS request logs (numbers only)" row (only if D-2 is option A)

Wave W1a (after approval). Release rc.85. Risk medium (writes a recorder setting from the screen and the doors). If D-2 is B, this packet shrinks to one figure line in the `web` row of the catalog and nothing else.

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
3. Check the other readers of the recorder rows: `web/src/lib/blackboxStatusCapture.ts:18`, `web/src/lib/blackboxWizard.ts`, `web/src/lib/blackboxCatalogue.ts` (UNVERIFIED which of them list rows by hand: grep `RECORDER_COLLECTORS` and `facts.*paths` in `web/src` and extend each, adding it to this scope in the PR).

## Proof
Go and node tests; live: set and read back on this PC's recorder (P-11), never on a remote server.

## Depends on
Prototype approval; D-2 = A.

## Eval
1. `go test ./internal/blackbox/items -count=1` passes (including `TestBBCK7OtherAreasMatchRecorderSettings` and `TestBBCK7SelectionFromConfigMatchesWebModel`).
2. `go test ./internal/blackbox -run 'TestCatalogue|TestCollector' -count=1` passes.
3. `go test ./internal/mcp ./internal/clicore/cmdtree -run 'Record|Items' -count=1` passes.
4. `cd web && node --test tests/blackbox.checks.iislog.test.cjs tests/blackbox.wizard.copy.test.cjs tests/blackbox.review.render.test.cjs` exits 0.
5. `node -e "const c=require('./internal/blackbox/items/catalog.json');process.exit(c.areas.recorder.items.some(i=>i.id==='iisLog'&&i.kind==='check')?0:1)"` exits 0.
6. `grep -c "web.iislog" internal/blackbox/items/recorder_map.go web/src/lib/blackboxChecks.ts` prints at least 1 per file.
7. `cd web && npm run check` exits 0.

## Parity
- CLI: `unravis blackbox items --area recorder` and `unravis blackbox record set --area recorder --untick iisLog`
- MCP: `blackbox_list_items` and `blackbox_set_record`
- Code mode: `unravis.blackbox_list_items` and `unravis.blackbox_set_record` (names as declared in `internal/codemode/bindings/testdata/unravis.d.ts`; UNVERIFIED, grep `blackbox_list_items` there before writing the PR)
Eval: `go test ./internal/blackbox/items -run TestBBCK7ConfigPatchMatchesWebModel -count=1` (web model equals recorder patch, the screen-equals-door proof for this row).
