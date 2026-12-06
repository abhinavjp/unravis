import { pictureLimit } from '../../gate/region.mjs';

// Measured per-screen limits on the number of changed 8x8 blocks (blockDelta 70). The screenId has a short hash suffix, so each entry is a PREFIX (an entry ending in $ must match the whole screenId, for a screen with no hash suffix whose name starts other screens too).
// To re-measure, see "picture-check" in docs/prototypes/PIPELINE.md.
export const pictureBaselines = [
  // Measured on 2026-12-06 over 206 known-good states: max 5 changed blocks (histogram 0:14 2:86 3:2 4:88 5:16).
  ['recorder-form-recommended-process-list-iis-log-catalogue-ser', 5],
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
