# BL-806: independent review of the documentation packet

Fresh-context reviewer, no file modified by the reviewer. Verdict: **accept with fixes**. All six checks were run against the committed
branch (`409cebb58..HEAD`), not against a description of it.

## Fixed here

1. **SHOULD — row 21 cited the wrong lines for its own statistic.** The row said "recordings-volume free space only" and cited
   `internal/blackbox/sample.go:40-45`, which is CPU / MemAvail / MemCommit / DiskQueue / DiskMs / NetIn. The field it means is
   `DiskFreePct … // free space of the recordings volume` at `internal/blackbox/sample.go:47`. Changed to `sample.go:47-47`. The
   verifier bounds-checks ranges and does not read them, so it had passed; this is exactly the class of error the bounds check cannot
   catch.
2. **NOTE — "not committed" was true of the tree, not of the branch history.** The six Kit copies were committed once (`c12e43804`)
   and untracked again (`c76b75f4c`), so they are still reachable in the branch history. `docs/research/blackbox-sql-vs-brent-ozar.md`
   and `.forge/bl-806/primary-sources.md` now say so and name the commit that still contains them.
3. **NOTE — the verifier's content claim was overstated.** `.forge/bl-806/primary-sources.md` now separates what the verifier checks
   (existence and line bounds) from what was checked by reading (that a cited range names the check the row describes).

## Accepted without change

- **Rows 8 and 10 are two YES rows resting on one field** (`internal/blackbox/sample.go:40`, host CPU). They are two different Kit
  checks mapped to the same collector field, which is what the catalogue records; the totals count rows, not distinct statistics, and no
  sentence claims otherwise.
- **Row 28's only primary citation** (README L306-322) names perfmon counters without naming PLE. The row already states that there is
  no standalone BlitzFirst CheckID for it, so the row is weak rather than wrong.

## Checks that found nothing

- **Citations:** 204 citations, all in-bounds, every numbered row and every group carries at least one pinned link; every cited line
  names the quoted CheckID (spot-checked on 30+ rows and all 8 groups). Row 61's "ID139 absent" claim holds.
- **Code references:** 152 references in 27 files, all existing, all in-bounds, all supporting the wording; the cited directories are
  unchanged between `409cebb58` and HEAD, so the ranges are current.
- **Scores:** 100 unique ordered rows; 21 YES / 45 PARTLY / 34 MISSING and 5 / 2 / 1 for the groups match the text. Every risky word
  ("alert", "threshold", "equivalent", "denominator") appears only as a denial; no percentage, live observation or completeness claim.
- **MISSING spot-checks** (rows 12, 20, 39, 50, 67, 70, 73, 75, 76, 80, 84, 85, 88-100): no matching collection exists; the banned
  columns in `internal/bbsql/allowlist.go:316-327` positively confirm rows 48 and 52.
- **Boundaries:** both boundary sentences present and uncontradicted; live proof stays NLV for every row and group.
- **Matrix:** only the section 0 / SQL-area hunks changed; `## 2.` onward is byte-identical; 21 SQL rows = 5 recorded / 10 partly /
  6 missing, matching the heading.
- **Scope:** no product code, no BACKLOG tick (BL-806 is still `- [ ]`), no `external/PROGRESS.md`, no generated or baseline file. The
  SHA-256 of all six cached copies matches `primary-sources.md`.

## After the fixes

`.forge/bl-806/verify.mjs` re-run on the edited tree: **PASS** (21/45/34, groups 5/2/1, areas 5/10/6, six mutants rejected, six cache
hashes unchanged).
