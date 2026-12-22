# RV-DAT-4: event counts follow an import without a full recount

## Found
- `internal/casestore/sqlite/scanplan.go` `eventStats` cached the per-kind event counts keyed on `MAX(imports.id)` and ran `SELECT kind, count(*) FROM events GROUP BY kind` whenever that moved, so once after every import.
- Events carry `import_id` (index `ev_import`), but that index has no `kind`, so counting one import's events per kind would still read each of its rows. The import itself already sees every event it writes (`emit` in `Case.Import`, case.go), so it can count them per kind for free.
- Nothing deletes or undoes an import: no `DELETE FROM imports` or `DELETE FROM events` in the package. Events only arrive with an import, in one transaction with its imports row.
- Plan W-34 (docs/review/PLAN.md:314) asked for a per-kind counts table if `eventStats` was over 2 s; BL-651 measured 0.97 s on 5M events. This change needs no table and no schema change.

## Change
- `Case.Import` reads `MAX(id)` inside its transaction before inserting its imports row, counts written events per kind, and after the commit calls `addImportStats(prev, id, kinds)`.
- `addImportStats` builds a new `evStats` (the stored one is never mutated, callers read it without the lock) only when the cache is exactly generation `prev`; any other cache is left for `eventStats`, whose generation check recounts.
- `eventStats` keeps the full recount as the fallback (first call after open, or a non-matching cache). The recount (`recountEvents`) now reads the newest import id and the GROUP BY in one read-only transaction. Without that, a recount that read the id before an import committed and counted after it would be stored under the old generation, and the import would then add its counts a second time.
- `statsRecounts` (tests read it) and `recountHook` (tests only) added.

## Tests (internal/casestore/sqlite/scanplan_rvdat4_test.go)
- `TestRVDAT4ImportAddsItsOwnCountsWithoutARecount`: several imports (new kinds, empty import), failed, duplicate file, duplicate events, quarantined; after each the counts equal a full GROUP BY and only one recount ran; a reopen recounts once. Failed before the change: "after three more imports eventStats made 4 full recounts, want 1".
- `TestRVDAT4MissingOrStaleCountsFallBackToAFullRecount`: no cache, and a stale wrong cache, both end in a full recount equal to the GROUP BY.
- `TestRVDAT4ImportCommittedDuringARecountIsCountedOnce`: an import commits between the recount's id read and its count. With the id read outside the transaction (mutation checked) it fails with the import counted twice.
- `TestRVDAT4CountsStayExactWhileImportsAndReadsOverlap`: readers recount while imports commit; passes under -race.

## Measurement (synthetic, Linux, 4 cores, not committed)
1,000,000 events: import 57 s; first eventStats after open 0.35 s; per 10,000-event import (2.0-2.3 s): eventStats after it 1-2 ms with the change, a full recount 0.29-0.37 s.

## Review findings (second commit)
- Finding 1 (import waits for `statsMu` while holding `importMu`, the folder lock and its connection): `Case.Import` now sets `statsAfter` after the commit and runs it in its first-registered defer, after `importMu.Unlock`, so after the folder lock is released and the connection closed (defers run last-in first-out). Chosen over `statsMu.TryLock`: TryLock also fails when a reader holds the lock only for its microsecond cache check, and every such skip costs the next reader a full recount (0.3-1 s on 1M events); moving the call keeps every delta and frees everything other imports and readers need. Import itself still returns only after the update.
  Why it stays exact: `prev` is read inside the import's transaction under the import and folder locks, so the import is the only one between `prev` and its id and the delta is exact whenever it is applied. A later import may commit, or apply its own update, first: that one finds no cache at its `prev` and skips; this one moves the cache only to its own id, which `eventStats` recounts because a newer import exists. A cache is only ever stored after its generation committed, so a recount never goes backwards, and a late delta never moves a cache that is past `prev`. No stale window: `eventStats` returns the cache only when its generation is at least the newest import id it just read.
- Finding 2: `eventStats` returns the cache when `c.stats.gen >= gen`. Safe because a case handle's database only grows (`c.db` is set once per open; nothing deletes from imports or events) and the cache only moves by a recount or an exact delta, so a newer cache is newer exact counts.
- Finding 3: comment on `recountHook` that tests setting it must not run in parallel.
- Test `TestRVDAT4ImportDoesNotHoldItsLocksWhileWaitingForTheCounts`: holds `statsMu` while two imports run; both must commit and the import lock must come free; then a read racing the two late updates, and after them, equals a full GROUP BY; then the window is rebuilt by hand (cache of the older generation, two newer imports committed, their updates late): one recount, and the late updates change nothing. With the old case.go it fails ("an import is running on this case").
- Seen, not changed: the import's `PRAGMA wal_checkpoint(TRUNCATE)` after the commit waits (busy_timeout 10 s) for any reader still on an older snapshot, holding `importMu`. A probe with a recount held open kept the import lock for over 12 s; with PASSIVE it came free in 50 ms. That predates RV-DAT-4 and applies to any long read.

## Not done
Not seen on a live case. The first call after opening a case still recounts in full (unchanged; BL-651).
