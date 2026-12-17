# SWP-1126-5 — independent security review (fresh context, read-only)

Reviewer: a separate agent with no knowledge of this workstream's history, asked to review the branch against a stated threat model
(an operator, a curious local user, or text arriving from a case file supplies a path, a `cmd.run` string, a Salt read call or a
`REMOTE_LOG_PATHS` value; no read may leave the approved roots, nothing may be written, no secret may reach the audit log).
The reviewer verified its findings by dot-sourcing the library and calling the validators in PowerShell 5.1. It changed no file.

Reviewed commit: `59d15f176` (the first implementation).

## Findings and what was done

| # | Level | Finding | Disposition |
|---|-------|---------|-------------|
| 1 | SHOULD | Drive-relative roots were still admitted: `Test-PathCharset 'C:logs'` was true and `Test-PathAllowed 'C:logs\a.log' @('C:logs')` was true, so a root that resolves against the minion's working directory could be configured; `a:metadata` also passed the charset. | **Fixed.** `Test-OnlyDriveColon` now treats a colon as a drive separator only when a single letter at the start is followed by it *and* by `\` or `/`; the match is case sensitive (`-cmatch`) so no look-alike letter counts; an empty or null input returns false. New checks cover `C:logs`, `C:`, `C:a.log`, `a:metadata`, `C:ProgramData\Unravis\a.log`, `c:logs/x.log`, the config root and the recipes. |
| 2 | NOTE | No remaining read escape was found: every path entry point routes through `Test-PathAllowed` → `Test-PathCharsetWild` → the colon check; `..`, UNC, `\\?\` and prefix traps stay refused. The only validators that still accept a colon anywhere are `Test-SafePattern` (a grep pattern, not a path) and the Blackbox counter regex — both pre-existing and unable to redirect a read. | No change. |
| 3 | NOTE | No separator or case-folding confusion between the Windows and Linux branches. | No change. |
| 4 | NOTE | No log injection: `Write-Audit` serialises through `ConvertTo-Json -Compress`, so control characters are escaped; the change adds no attacker-controlled echo. Pre-existing and outside this item: `Deny` in `Invoke-RemoteSalt.ps1` prints the raw reason (with the path) to the console. | No change (not this item's scope). |
| 5 | NOTE | Nothing was weakened against `origin/develop`; the accepted set is a subset of the old one and the 1..260 cap is unchanged. | No change. |
| 6 | NOTE | No new I/O, network call, credential handling or dependency. | No change. |
| 7 | NOTE | The documentation claim is accurate and does not claim junctions are prevented. | No change. |

Verdict as given: **accept with fixes**. The fix for finding 1 is covered by the offline suite (`793 passed, 0 failed`); it was not
re-reviewed by a second independent pass.
