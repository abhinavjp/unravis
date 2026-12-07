// One screen must not contradict itself (strike D-2026-12-05-1: "Free: Not read" beside "The drive has 312.6 GB free").
// These rules run over the visible text lines of EVERY built state, so a contradiction fails the gate whatever the picture looks like.
// They look only at the screen's own words, never at the prototype: the prototype can be inconsistent too, and the build must not be.

const UNREAD = 'Not read';
const CARD_TITLES = new Set(['Disk space']);
const FLOOR = /\b(below|under|stops?|floor|at least|keeps?|up to)\b/i;

const hasNumber = (line) => /\d/.test(line);
const escapeRegExp = (text) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

// R1: a row whose value is "Not read" while another line of the same screen says something about the same measure with a number.
function unreadBesideRead(lines) {
  const found = [];
  for (let i = 0; i + 1 < lines.length; i++) {
    if (lines[i + 1] !== UNREAD || lines[i] === UNREAD || lines[i].length > 40) continue;
    const label = lines[i].replace(/[.:]+$/, '');
    const word = new RegExp('\\b' + escapeRegExp(label) + '\\b', 'i');
    const other = lines.find((line, j) => j !== i && j !== i + 1 && word.test(line) && hasNumber(line));
    if (other) found.push({ rule: 'R1 unread beside read', row: label + ': ' + UNREAD, other });
  }
  return found;
}

// R2: a card titled like the measure says "Not read" while the lines under it state the measure with a number.
function cardUnreadWithNumber(lines) {
  const found = [];
  for (let i = 0; i + 2 < lines.length; i++) {
    if (!CARD_TITLES.has(lines[i]) || lines[i + 1] !== UNREAD) continue;
    const note = lines.slice(i + 2, i + 4).find(hasNumber);
    if (note) found.push({ rule: 'R2 card unread beside a number', row: lines[i] + ': ' + UNREAD, other: note });
  }
  return found;
}

// R3: the same measure is shown with one number everywhere ("63% free" on the card, "63%" in the table, "has 349.6 GB free" under it).
function sameNumber(lines) {
  const percents = [];
  const gigabytes = [];
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const lead = /^(\d+(?:\.\d+)?)%\s+free\b/.exec(line);
    if (lead && !FLOOR.test(line.slice(0, lead[0].length)) && !FLOOR.test(lines[i - 1] ?? '')) percents.push({ at: line, value: Math.round(Number(lead[1])) });
    if (lines[i - 1] === 'Free') {
      const row = /^(\d+(?:\.\d+)?)%(?:\s*\((\d+(?:\.\d+)?)\s*GB\))?/.exec(line);
      if (row) {
        percents.push({ at: 'Free ' + line, value: Math.round(Number(row[1])) });
        if (row[2]) gigabytes.push({ at: 'Free ' + line, value: Number(row[2]) });
      }
    }
    const has = /\bhas (\d+(?:\.\d+)?)\s*GB free\b/.exec(line);
    if (has) gigabytes.push({ at: line, value: Number(has[1]) });
    const hasPercent = /\bhas (\d+(?:\.\d+)?)% free\b/.exec(line);
    if (hasPercent) percents.push({ at: line, value: Math.round(Number(hasPercent[1])) });
  }
  const found = [];
  if (new Set(percents.map(({ value }) => value)).size > 1) found.push({ rule: 'R3 free percent differs', row: percents.map(({ at }) => at).join(' | '), other: '' });
  if (gigabytes.length > 1 && Math.max(...gigabytes.map(({ value }) => value)) - Math.min(...gigabytes.map(({ value }) => value)) > 0.15) {
    found.push({ rule: 'R3 free GB differs', row: gigabytes.map(({ at }) => at).join(' | '), other: '' });
  }
  return found;
}

/** The contradictions on one screen, as gate diffs (always FAIL). `lines` are the visible text lines with their real numbers. */
export function consistencyDiffs(lines) {
  const clean = (lines ?? []).map((line) => String(line).replace(/\s+/g, ' ').trim()).filter(Boolean);
  return [...unreadBesideRead(clean), ...cardUnreadWithNumber(clean), ...sameNumber(clean)]
    .map((hit) => ({ kind: 'consistency', proto: null, built: hit.rule + ': ' + hit.row + (hit.other ? ' / ' + hit.other : ''), severity: 'FAIL' }));
}
