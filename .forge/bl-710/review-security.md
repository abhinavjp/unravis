# BL-710: separate security review

Fresh-context reviewer, read-only, different from the adversarial reviewer. Verdict: **accept with fixes**. Its own run of
`go test -count=1 ./internal/blackbox -run 'BL710|Update|Reconcile|Marker'` was green (17.3 s) on the reviewed commit.

## Findings and what was done

1. **MUST — the same ordering hole as the adversarial review.** `back()` restarted the previous program before writing
   `rolled-back`; the restarted program's updater runs `Reconcile` before the service reports running, so it read the current
   `never-started`, offered the version that had just failed another try, and could delete marker and result first, so
   `rolled-back` was never recorded. On `origin/develop` a fresh marker meant "skip", so this was a regression of the item's own
   risk (a). **Fixed:** the word is written at the top of `back()`, before the stop/restore/recover.
2. **SHOULD — `noteOutcome` adopted whatever `pending.json` was on disk.** The Unravis button path uses the same `m.update()`, so a
   button update could write `done`/`rolled-back` against a marker left by a self-update attempt, and a contradictory `done` then
   skipped a version that never failed. **Fixed:** the helper only writes while the marker on disk still carries the word the
   updater passed (`--for-marker`); the button path passes no word and writes nothing.
3. **SHOULD — the new marker was written before the stale result was removed.** A crash in between left a result whose from/to
   matched a retry of the same version. **Fixed:** the result is removed before the marker is written;
   `TestBL710AnEarlierResultGoesBeforeTheNewMarker` holds it (a marker that cannot be written must not leave the old result behind).
4. **NOTE — the reader holds.** `Lstat` rejects a symlink or folder, the size is re-checked through `LimitReader(1025)`,
   `DisallowUnknownFields`, trailing data, closed word list, from/to equality, `at` not before the marker. A hard link and an
   Lstat→Open swap still pass, but the writer is already an administrator who can write the skip list in the same folder
   (`internal/update/health.go:253`): no new capability. A future `at` is accepted and unused; a clock step back only drops to the
   old age rule.
5. **NOTE — `cleanStage` never removes `result.json.tmp-*` left by a helper killed mid-write.** Not changed: deleting a temp file
   while a helper is writing it (the rollback restart runs `cleanStage` exactly then) could make a good write fail and lose the
   result, and the reader ignores temp files anyway.

## Nothing found

- **Content:** only from/to/outcome/at, mode 0600, same audience as `pending.json` and `retried.json`; no path, error text, hash or
  URL.
- **Where it writes:** only `<program folder>\updates` (`env_os.go:30`); failures are ignored and cannot break an update.
- **Guards:** none weakened — the 4096-byte marker cap, `retriedBefore`/`noteRetry`, `Confirm`, `staleMarker`, the Apply-failure
  marker removal, `ExpectSHA256`, Stage and Apply are unchanged.
- **Dependencies:** no new import, dependency, network call or file outside the update folder. The one added import is
  `crypto/sha256`/`encoding/hex` for the marker word.
