import { checkRange } from '../../ci/check-hub-trailer.mjs';

function normalizedPath(header) {
  let name = header.slice(4).split('\t', 1)[0];
  if (name.startsWith('"') && name.endsWith('"')) {
    const escapes = { a: '\x07', b: '\b', f: '\f', n: '\n', r: '\r', t: '\t', v: '\v' };
    const chunks = name.slice(1, -1).match(/\\(?:[0-7]{3}|.)|[^\\]+/gu) ?? [];
    name = Buffer.concat(chunks.map((chunk) => {
      if (!chunk.startsWith('\\')) return Buffer.from(chunk);
      const escape = chunk.slice(1);
      return escape.length === 3 ? Buffer.from([parseInt(escape, 8)]) : Buffer.from(escapes[escape] ?? escape);
    })).toString('utf8');
  }
  return name.replace(/^[ab]\//u, '').replace(/^[A-Z]:/u, (drive) => drive.toLowerCase());
}

function changedFiles(diff) {
  const files = new Map();
  let before;
  let after;
  let added;
  let inHunk = false;
  let hasChanges = false;
  let hasNonTextFile = false;
  for (const line of String(diff ?? '').split(/\r?\n/u)) {
    if (line.startsWith('diff --git ')) {
      if (added === null) hasNonTextFile = true;
      before = after = undefined;
      added = null;
      inHunk = false;
    } else if (line.startsWith('@@ ')) {
      const file = after === '/dev/null' ? before : after;
      if (!file) continue;
      if (!files.has(file)) files.set(file, []);
      added = files.get(file);
      inHunk = true;
    } else if (inHunk && /^[+-]/u.test(line)) {
      hasChanges = true;
      if (line.startsWith('+')) added.push(line.slice(1));
    } else if (!inHunk && line.startsWith('--- ')) before = normalizedPath(line);
    else if (!inHunk && line.startsWith('+++ ')) after = normalizedPath(line);
  }
  return { files, hasChanges, hasNonTextFile: hasNonTextFile || added === null };
}

const substantive = (line) => /[\p{L}\p{N}]/u.test(line) && !/^(?:\/\/|\/\*|\*\/|#(?:\s|$))/u.test(line.trim());
const unresolved = (outcome) => ['unknown', 'unreviewed', 'pending'].includes(outcome);

export function matchOutcome({ patch, mergeDiff, pr, branchExists, noPrOrCommitFound, finished, now = Date.now() }) {
  if (pr?.merged === true) {
    const proposed = changedFiles(patch);
    if (!proposed.hasChanges) return { outcome: 'unknown', basis: typeof patch === 'string' ? 'no-patch' : 'unknown' };
    if (typeof mergeDiff !== 'string') return { outcome: 'unknown', basis: 'unknown' };
    const landed = changedFiles(mergeDiff).files;
    const unchanged = !proposed.hasNonTextFile && [...proposed.files].every(([file, lines]) => {
      const additions = landed.get(file) ?? [];
      return additions.length === lines.length && lines.every((line, i) => line === additions[i]);
    });
    const hasSubstantiveAddition = [...proposed.files.values()].some((lines) => lines.some(substantive));
    return { outcome: unchanged && hasSubstantiveAddition ? 'accepted' : 'reworked', basis: 'patch-lines' };
  }
  if (pr?.closed === true && pr?.merged === false) return { outcome: 'rejected', basis: 'pr-closed' };
  if (branchExists === false && Number.isFinite(finished) && now - finished * 1000 >= 7 * 86400000) {
    return { outcome: !pr && noPrOrCommitFound === true ? 'abandoned' : 'unknown', basis: 'unknown' };
  }
  return { outcome: 'unreviewed', basis: 'unknown' };
}

export function deriveEntry(entry, evidence, now) {
  if (entry.basis === 'claude-verified') return entry;
  const result = matchOutcome({ ...evidence, now });
  if (result.outcome === 'unreviewed') return entry;
  if (!unresolved(entry.outcome) && (result.outcome === 'unknown' || result.outcome === 'abandoned')) return entry;
  if (['accepted', 'reworked'].includes(entry.outcome) && result.outcome === 'rejected') return entry;
  if (entry.outcome === 'unknown' && entry.outcomeBasis === 'no-patch' && result.outcome === 'unknown' && result.basis === 'unknown') return entry;
  if (entry.outcome === result.outcome && entry.basis === 'derived' && entry.outcomeBasis === result.basis) return entry;
  return { ...entry, outcome: result.outcome, firstPassAccepted: result.outcome === 'accepted' ? true : result.outcome === 'reworked' ? false : null,
    basis: 'derived', outcomeBasis: result.basis };
}

export function checkMergedRange(range, options) {
  return checkRange(range, options);
}
