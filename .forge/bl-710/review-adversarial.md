# BL-710: independent adversarial review

Fresh-context reviewer, read-only. Verdict: **accept with fixes**. Its own run of
`go test -count=1 ./internal/blackbox -run 'BL710|Update|Reconcile|Marker'` was green (16.0 s) on the reviewed commit.

## Findings and what was done

1. **MUST — `rolled-back` was written after the restarted service had already read `never-started`.** `back()` restarted the previous
   program (`recoverService()`, which blocks on `waitFor(SvcRunning)`) and only then wrote the word. The restarted program starts its
   updater goroutine before it reports Running, and `Run` calls `Reconcile` first, so in the real rollback path the service read the
   stale `never-started`, took the retry branch, removed marker and result, and the helper's later `rolled-back` found no marker and
   was dropped. **Fixed:** the word is written at the top of `back()`, before anything is stopped, put back or started again.
   `TestBL710TheRolledBackWordIsWrittenBeforeTheOldProgramStartsAgain` holds it (red on the reviewed commit, green now).
2. **SHOULD — the helper was not pinned to the marker it was started for.** `noteOutcome` re-read `pending.json` on every call, so an
   app-button update running while a leftover marker existed, or a marker rewritten mid-flight, got a result naming a version it never
   installed. **Fixed:** the updater passes the marker's word (`markerToken`, a digest of from/to/time) as `--for-marker`; the helper
   writes nothing unless the marker on disk still has that word, and an update started without the word writes nothing at all.
   `TestBL710AnUpdateNotStartedForAMarkerWritesNoResult` and `TestBL710AnUpdateStartedForAnotherAttemptWritesNoResult` hold it.
3. **SHOULD — a swap that never happened was recorded as `rolled-back`.** A refused rename entered `back()`, which wrote
   `rolled-back` although the installed program was unchanged, so a transient antivirus hold skipped that version for good.
   **Fixed:** `back` takes `swapped`; only an attempt whose new program was actually put in place writes `rolled-back`, and a
   refused rename leaves `never-started`. `TestBL710ASwapThatNeverHappenedStaysNeverStarted` holds it.
4. **NOTE — the reader is strict, no bypass found.** `os.Lstat` regular-file check, 1024-byte cap re-checked through `LimitReader`,
   `DisallowUnknownFields`, trailing-data check, closed word list, `from`/`to` equality, `at` not before the marker, empty `to`
   rejected. A backwards clock drops to the age rule, which can still skip — pre-existing (`TestAFutureMarkerIsNotStale`).
5. **NOTE — the BL-717 guard holds.** The `never-started` branch still requires `!retriedBefore && noteRetry` and fails closed;
   `done` and `rolled-back` skip unconditionally. No second extra try; a damaged note still reads as tried.
6. **NOTE — three of the original tests were not red.** `TestBL710AResultForAnotherVersionOrOlderThanTheMarkerIsIgnored`,
   `TestBL710ADamagedResultIsIgnored` and `TestBL710HelperWritesNoResultWithoutAMarker` pass before the change as well; they are
   guards. `notes.md` now says which of the eleven were red (eight) and which are guards (three).
7. **NOTE — `green-race.log` ends with `race exit=1`.** The failure is `TestCompositionFootprintGate` (listed in
   `docs/desktop/baseline-go-race.windows.txt`) and `fatal error: checkptr: misaligned pointer conversion` at
   `internal/blackbox/resolve_map_windows.go:126`, both in code this item does not touch. `notes.md` no longer claims a green race run.
8. **NOTE — the write is safe.** `<program folder>\updates\result.json` through `writeFileAtomic`, mode 0600, errors ignored, only
   from/to/outcome/at; it cannot break an otherwise good update. The helper's folder (`ProgramDir()`) and the service's folder
   (`dir(os.Executable())`) differ in principle; a mismatch degrades to the age rule.

## Not changed

- The gap that a new program which starts, judges itself successful and removes the marker, and is then rolled back by the helper,
  leaves no marker to judge: the helper writes nothing when there is no marker, on purpose. That is the behaviour `develop` has today.
- `cleanStage` does not remove `result.json.tmp-*` left by a helper killed mid-write (see the security review, note 5).

## Review round 2 (2026-12-17, whole-diff reviewer)

1. **SHOULD — a late result could judge a newer marker of the same version.** `result.json` was tied to its marker only by
   `from`/`to` and "written no earlier than the marker". `noteOutcome` reads the marker, compares words and then writes; a new marker
   for the same `from`/`to` written in that gap gave the old helper's result a time after the new marker, so `readUpdateResult`
   accepted it for the new attempt. **Fixed:** the result now carries `marker` (the `markerToken` of the marker it was written for)
   and `readUpdateResult` refuses a result whose word is missing or differs from the marker on disk; the from/to, time, closed-word,
   size, regular-file, unknown-key and trailing-data checks stay. `TestBL710AResultForAnEarlierMarkerOfTheSameVersionIsIgnored`
   (red on `2e7a6bce`, `red-marker-token.log`; green, `green-marker-token.log`).
2. **Compatibility.** A `result.json` in the first build's shape (no `marker`) is not a result and the age rule decides:
   `TestBL710AResultWithoutTheMarkerWordIsIgnored` (fails if an empty word is accepted). No older reader exists: `update_result.go`
   is not on `develop` or `master` and no tag contains it, so `DisallowUnknownFields` in an older build cannot meet the new key.
   Within unreleased builds, an earlier reader meeting the new key refuses it and falls back to the age rule, which is safe.
3. Existing tests that write a result for the current marker now give it the marker's word; the "another version/start/older" and
   "damaged" cases carry the right word too, so each is still refused for its own reason. `TestBL710HelperWritesRolledBack` also
   checks that the helper writes the word it was started for.
