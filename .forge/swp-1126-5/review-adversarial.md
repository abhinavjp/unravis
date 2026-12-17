# SWP-1126-5 — independent adversarial review (fresh context, read-only)

Reviewer: a separate agent with no knowledge of this workstream's history. It read the diff, traced every path entry point
(`file.read`/`stats`/`file_exists`, the free-form `cmd.run` gate, the recipes, the pull gate, `MasterTail`, the config roots) and
re-ran the offline suite (`767 passed, 0 failed` at the reviewed commit). It changed no file.

Reviewed commit: `59d15f176` (the first implementation).

## Findings and what was done

| # | Level | Finding | Disposition |
|---|-------|---------|-------------|
| 1 | — | No escape route found; drive-relative forms were admitted only when a root was literally `C:`. | See the security review's SHOULD, now fixed by requiring a separator after the drive letter. |
| 2 | SHOULD | An existing `REMOTE_LOG_PATHS` entry that contains a colon (legal on Linux, e.g. `/var/log/app:v2`) now stops the whole tool at start, because `Get-RemoteConfig` runs before every action, and nothing told the operator why. | **Fixed.** The `REMOTE_LOG_PATHS` row in `docs/ops/REMOTE-SALT.md` and the comment in `tools/remote/remote.env.example` now say that a colon is allowed only as a drive letter followed by a separator, that such an entry is refused at start, and what to do about it. |
| 3 | NOTE | `Test-OnlyDriveColon` alone returned true for `$null`/`''` (string coercion); both wrappers guard the length first. | **Fixed** anyway: the helper now returns false for an empty or null input, so it is safe if it is ever called directly. |
| 4 | NOTE | The drive exemption used case-insensitive `-match`, so the Kelvin sign (U+212A) counted as a drive letter. It could not admit a second colon, but it was a look-alike. | **Fixed** with `-cmatch`. |
| 5 | — | The 1..260 cap is unchanged (the old regex capped the whole string; the explicit length test is equivalent). | No change. |
| 6 | NOTE | Test gaps: the recipe builder (`New-ReadRecipe`) and the pull gate (`Test-PullPath`) were covered only transitively, and the red log had been hand-filtered (no summary line). | **Fixed.** Four recipe checks, one pull check and six drive-relative checks were added; `.forge/swp-1126-5/red-windows.log` is now the raw output of the final test file against the original validators (`748 passed, 45 failed`). |
| 7 | — | The documentation is honest: paths are checked as text, the tool cannot see the minion's disk, and no technical prevention is claimed for junctions. | No change. |
| 8 | NOTE (pre-existing, outside scope) | A bare drive root (`C:`) in `REMOTE_LOG_PATHS` made `Test-PathAllowed` accept anything on that drive; `docs/remote/SERVERS-DESIGN.md` already lists "not a whole drive" as a future rule. | The separator rule now refuses `C:` as an entry, so this particular shape is closed; the wider "not a whole drive" rule stays a future item and is not claimed here. |

Verdict as given: **accept with fixes**. All SHOULD and the actionable NOTEs were fixed; the offline suite is green afterwards
(`793 passed, 0 failed`). The fixes were not re-reviewed by a second independent pass.
