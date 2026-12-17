# BL-700 slice: per-program groups with a no-name series identity

## Goal
The `blackbox-source` reader skipped the per-program groups of a recording (`proc10`, `procIO`, `clr`) because the recorder
names each watched program by its app pool or service (`pool:<name>`, `svc:<name>`), and those names must never reach an
event or series ("BL-700 copies no names or paths"). This slice gives those programs a series identity with no name and reads
their figures. No new collector (the recorder already writes the groups) and no new screen (the per-program lanes in the
Investigation timeline are not built: they would need a prototype first).

## Current behaviour (before)
- `line` had no `proc10`/`procIO`/`clr` members; the decoder skipped them. The known-gap sentence said "its per-program, CLR
  and other groups are not in the timeline yet".

## Acceptance
1. Each figure of a watched program becomes one counter event: object `Blackbox Programs` (proc10, procIO) or
   `Blackbox Programs .NET` (clr), the Windows counter name the recorder reads, and instance `pool-<hex>` or `service-<hex>`.
2. The hex is the case's keyed pseudonym (casestore HMAC under the case key, kind `program`, value the whole recorder key), so
   the same program keeps its label in the case, a pool and a service of the same name differ, and the label holds no name.
3. No name, piece of a name or path reaches any event field (sentinel test over the whole marshalled event, pieces of 8+
   characters), with a good pseudonymizer and with bad ones.
4. A program the case cannot label (no pseudonymizer, one that fails closed, echoes the name, or answers anything but 4-16
   hex) is left out, never filed under its name or a shared `other`; the report says so (GapProgramsUnlabelled).
5. Bounded: at most 32 programs per group and sample (cut noted), a target that is not `pool:`/`svc:` or a label seen twice is
   left out as damaged, a damaged group costs only itself, a figure not read gives no event (never 0), slots follow the
   labels (never the name order).
6. The case export keeps the object and counter names (enums updated) and keys the instance again under the export key.
7. Through the real import route the events carry `pool-` + 8 hex and the `/api/cases/{id}/series` answer reads the series;
   neither holds the name.

## Failure states
- Old recording with none of the groups: nothing changes.
- Case closed / key gone: pseudonymizer answers "" -> programs left out, gap sentence; host figures kept.
- Damaged `targets`: GapGroupDamaged, rest of the sample kept.

## Reuse map
- Keyed label: `importer.Options.Pseudonymize` (casestore HMAC), the same one `procsnap.ProcessLabel` uses for the busiest
  processes; this slice takes only its hex tail and builds the label itself, so a leaky pseudonymizer cannot pass a name.
- Event shape and index slots: `wincsv.NewEvent`, the naming rule and units of groups.go ("Blackbox" objects for figures the
  recorder joins itself), `notes`/known gaps of bbsource.go.
- Test data from the recorder's own `blackbox.Sample` type (as the round-trip test), so a tag drift fails here.
- Export: `counterObjects`/`counterNames` in evidence/caseexport_enums.go; instance policy unchanged (keyed again).

## What an attacker would try (security notes)
- A crafted recording with names in other members of a target (extra fields): only the listed numbers and `target` are read.
- A key that is not a pool or service key (`pool:` alone, a path): left out as damaged, never echoed. Any text after `pool:`
  or `svc:` (control characters included) only feeds the HMAC and never reaches an event.
- Two keys meant to collide in one series: a label seen twice in a sample is dropped as damaged.
- A huge `targets` list: capped at 32 per group.
- Order side channel: event slots are assigned by label order, not by name order.
- Residual risk: with a pseudonymizer that echoes its input, a name whose last `-` part is 4-16 hex would pass that tail. The
  real case pseudonymizer is an HMAC, so this needs a broken case store; noted, not guarded further.

## Not done / left (for the backlog line)
- The per-program lanes (timeline picker) need a prototype first; the data now exists for them.
- No CLI or MCP for case series (GET /api/cases/{id}/series is "planned OPS-14" in parity-routes.txt); not added here.
- Extra counters, paths and facts groups, network totals, reading a bundle zip on the server: not in this slice.
- Not verified on a real recording from a server.

## Evidence
- Red (label made from the key): `--- FAIL: TestEachWatchedProgramIsASeriesWithNoName ... a program name ("ZZSENTINELqx7")
  reached an event`, same in TestAProgramWithNoKeyedLabelIsLeftOut. Green: `ok api-audit-explorer/internal/importer/bbsource`.
- Export red (enums reverted): `Blackbox Programs / % Processor Time exported as map[... object:[removed]]`. Green: ok.
- Real route: `--- PASS: TestBlackboxProgramFiguresImportWithNoName`.
- `go test -race ./internal/importer/bbsource -run Program -count=3`: ok.

## Gate (prepush, in a throwaway copy of 6c619898 merged with origin/develop)
- Steps 2-12 and 14 ok (Go tests of the affected packages ok, lint ok, web ok). Step 1 FAILED: develop moved 3 commits during
  the run. Step 13 FAILED only on the blackbox-status fidelity attestation, which comes from FID-24 (this branch carries it);
  BL-700's own files touch no screen. Verdict `prepush: NOT ready to push (3 problem(s)).`
- An earlier run flagged a drive-letter string in programs_test.go (windows-risk); it is a key string the reader must refuse,
  never a path on disk, and is marked `// winok:` (c439a3aa).

## Review fixes (2026-12-16, after merging external2/fid-24)
- MUST 3: idxPrograms was 1<<23, the service-state base. One line with a Redis or MongoDB state change and a program group
  gave two events one id (the first program figure took Redis's, the second Mongo's). Now 1<<24 (free: the other bases are
  1<<16..1<<23 sums; the program block is 3*32*16 = 1536 slots). Tests: TestOneLineWithServiceStatesAndEveryProgramGroupHasDistinctIDs
  (a real sample with Redis and Mongo states plus proc10, procIO and clr; red: "two events share the id ... redis"),
  TestProgramIndexRangeIsItsOwn.
- MUST 4: a label seen twice kept the first target. Now every target under that label is dropped (and the group counts as
  damaged). Test: TestALabelSeenTwiceKeepsNeitherTarget (red: the first CPU figure was kept).
- SHOULD: the label is taken only from exactly "program-<hex>" (CutPrefix, not the text after the last dash). Test: three new
  cases in TestAProgramWithNoKeyedLabelIsLeftOut (red without the change).
- SHOULD: TestProgramNamesAreKnownToTheCaseExport checks objects against counterObjects and counters against counterNames, not
  the whole file (checked by moving "Page File Bytes" into the objects list: the old form passed, the new one fails).
- SHOULD: What's New now says what a person can see: the figures are kept in the case and its export carries them.

## Standalone branch (external2/bl-700-standalone)
- Built from external2/swp-1129-3 with only BL-700's own changes (the diff external2/fid-24..external2/bl-700, applied whole), so
  BL-700 can be integrated without FID-24. The gate note above about the FID-24 fidelity attestation is about the chained branch;
  this branch carries no FID-24 change.
- Fix round (whole-diff review): the What's New fragment bl700-program-figures.json is removed. The per-program lanes are not built and there is no CLI or MCP for the case series, so this is a backend-only slice (THREAD-GATE section 4: no What's New note).
