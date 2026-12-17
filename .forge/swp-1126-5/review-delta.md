# SWP-1126-5 — delta re-review of the review fixes (fresh context, read-only)

A third independent pass reviewed only `59d15f176..99c3d0a94` (the fixes for the two earlier reviews). It re-implemented the old rule
in memory to confirm the new checks fail without it, probed the validators in PowerShell 5.1 (drive forms, second colons, UNC, `\?\`,
Unicode look-alikes U+212A/U+0130/U+FF2B/U+0421, null/empty) and re-ran the offline suite.

Verdict: **accept**.

| # | Level | Finding | Disposition |
|---|-------|---------|-------------|
| 1 | SHOULD (text only) | The message thrown for a refused `REMOTE_LOG_PATHS` entry still said "':' only as the drive letter of a Windows path", which contradicts an entry like `C:logs`. | **Fixed**: the message now names the rule and both refused shapes (`C:logs`, `a.log:metadata`). |
| 2 | NOTE | Five of the new `Test-PathAllowed` drive-relative checks and the recipe/pull checks already passed before the fix (not under a root, or already covered); only the two charset checks and the config-root check discriminate. | Kept: they pin behaviour that must not regress. |
| 3 | NOTE | "Refused at start" is true for every action except `Audit`, which returns before the settings are read. | **Fixed** in `docs/ops/REMOTE-SALT.md`: the row now says "refused when the tool reads its settings — every action except `Audit`". |

Suite after the fixes: `793 passed, 0 failed` (`.forge/swp-1126-5/green-windows.log`).
