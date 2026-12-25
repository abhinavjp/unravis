import { pictureLimit } from '../../gate/region.mjs';

// Measured per-screen limits on the number of changed 8x8 blocks (blockDelta 70). The screenId has a short hash suffix, so each entry is a PREFIX (an entry ending in $ must match the whole screenId, for a screen with no hash suffix whose name starts other screens too).
// To re-measure, see "picture-check" in docs/prototypes/PIPELINE.md.
export const pictureBaselines = [
  // Measured on 2026-12-06 over 206 known-good states: max 5 changed blocks (histogram 0:14 2:86 3:2 4:88 5:16).
  // The same recorder "What to record" form. BL-AUD-076 adds IIS request logs to its Recommended list, so the form's screen id now reads
  // "...-catalogue-iis-..." where it read "...-catalogue-ser-..."; the limit follows the form, it is not raised. Windows gate run 50171217638
  // (external2/fidelity-ci-win): 1,585 states of this form compared, max 3 changed blocks, always the clipped text line under the sticky footer.
  ['recorder-form-recommended-process-list-iis-log-catalogue-iis', 5],
  // Measured on 2026-12-06 over 67 known-good states: max 3 changed blocks.
  ['redis', 3],
  // Measured on 2026-12-06 over 58 known-good states: max 3 changed blocks.
  ['mongodb', 3],
  // Measured on 2026-12-06 over 32 known-good states: always exactly 3 changed blocks (a steady known difference; a seeded tick/chevron drift gives 6-7).
  ['disk-space-form-all-drives-every-drive-in-this-pc-including', 3],
  // Measured on 2026-12-06 (gate run 5, 10001 states): LCD against grayscale anti-aliasing of small text in a code block or a tinted pill ("View only"), a steady difference in dark and light. The longer SQL guide prefixes come first so that 'sql-server' does not take them.
  ['sql-server-guide-give-the-login-access', 5],
  ['sql-server-guide-create-the-login-first', 5],
  // Gate run 6 (10056 states): the SQL "What to record" form in the light theme at 1440 has one 8 px wide strip of LCD anti-aliasing beside a text edge (3 blocks, 6 states, nothing else).
  ['sql-server-form-standard-the-13-windows-counters-a', 3],
  // The SQL Server "Use a saved connection" form: the built Connection name field (and the select) show the sample connection name with the demo-data label " (example)" while the prototype's Connection name field shows it without; a picture-only difference of 7 to 11 changed 8x8 blocks at 1440 px in 22 states (gate run7, exe 91f10359b, 10522 states). Approved as the "(example)" label class by nachi, 14 Dec 2026 18:24 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM36tHUmC6ZhfqGgei7W2mkv, "Approved man. Go ahead"). The limit is per screen and cannot be keyed by viewport, so it also applies at 390 px, where the same label is already covered by DEV-24. Re-baseline under BL-1110 due 19 Dec 2026.
  // Only the two screens measured (the other variant of this form, -251891, keeps the default).
  ['sql-server-form-use-a-saved-connection-server-name-authentic-b915cc', 11],
  ['sql-server-form-use-a-saved-connection-server-name-authentic-7be07c', 11],
  ['sql-server$', 6],
  ['gaps$', 4],
  ['time-zone$', 4]
];

/** The limit for one screen: the default, with `blocks` replaced by the baseline of the first matching prefix. `measured` marks a screen with a baseline. */
export function pictureLimitFor(screenId, base = pictureLimit) {
  const id = String(screenId ?? '');
  const found = pictureBaselines.find(([prefix]) => prefix.endsWith('$') ? id === prefix.slice(0, -1) : id.startsWith(prefix));
  return found ? { ...base, blocks: found[1], measured: true } : { ...base, blocks: base.blocks };
}
