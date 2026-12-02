// Sharding of the UI audit: which screens one shard of a split run checks, and how the shards' results are put back together.
// Pure functions and file copies, no browser: tests/shard.test.mjs covers them.
//   node run-audit.mjs --shard 2/3     (or UIAUDIT_SHARD=2/3)   checks every 3rd screen of the name-sorted list, starting at the 2nd
//   node merge-shards.mjs --out report --expect 3 <shard report dir> ...   merges the reports of all shards into one verdict
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

/** "2/3" -> { index: 2, total: 3 }. Anything else (0/3, 4/3, 1.5/3, "x") throws: a typo must never mean "all screens". */
export function parseShard(text) {
  const m = /^(\d+)\/(\d+)$/.exec(String(text ?? '').trim());
  if (!m) throw new Error(`Bad shard "${text}": use N/M, for example 2/3.`);
  const index = Number(m[1]), total = Number(m[2]);
  if (total < 1 || index < 1 || index > total) throw new Error(`Bad shard "${text}": N must be from 1 to M, and M at least 1.`);
  return { index, total };
}

/**
 * The ids one shard checks. The ids are sorted by name and dealt out round-robin, so neighbours of one screen group (p1-..., x-..., r1-...)
 * land in different shards and the shards stay close in size and cost. The result does not depend on the order of the lists or on the OS.
 * An id that appears twice is an error: a screen must be in exactly one shard.
 */
export function shardIds(ids, { index, total }) {
  const sorted = [...ids].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
  for (let i = 1; i < sorted.length; i++) if (sorted[i] === sorted[i - 1]) throw new Error(`The screen id "${sorted[i]}" is listed twice.`);
  return sorted.filter((_, i) => i % total === index - 1);
}

/** Looks of one screen: the data file names are `<id>__<look>.json`. */
const isData = (f) => f.endsWith('.json');

/**
 * Copies the data files and screenshots of every shard report folder into one folder, ready for `run-audit.mjs --report-only`.
 * Returns the problems found: a shard folder that is not there, one with no data file, one that says its job did not succeed
 * (shard-status.json, written by the workflow), and a data file that two shards both wrote (the shards overlap).
 * A missing shard is always a problem, so a merge can never pass because a shard did not run.
 */
export function mergeShardDirs(shardDirs, outDir, expect = shardDirs.length) {
  const problems = [];
  if (shardDirs.length !== expect) problems.push(`Expected ${expect} shard reports, got ${shardDirs.length}.`);
  const dataOut = join(outDir, 'data'), shotsOut = join(outDir, 'shots');
  mkdirSync(dataOut, { recursive: true });
  mkdirSync(shotsOut, { recursive: true });
  const seen = new Map();
  shardDirs.forEach((dir, i) => {
    const label = `shard ${i + 1} (${dir})`;
    const data = join(dir, 'data');
    if (!existsSync(data)) { problems.push(`${label}: no report folder (that shard did not upload its report).`); return; }
    const files = readdirSync(data).filter(isData);
    if (!files.length) problems.push(`${label}: no screen results in it.`);
    const status = join(dir, 'shard-status.json');
    if (existsSync(status)) {
      try {
        const s = JSON.parse(readFileSync(status, 'utf8'));
        if (s.job_status !== 'success') problems.push(`${label}: its job ended as "${s.job_status}".`);
      } catch (e) { problems.push(`${label}: shard-status.json is unreadable (${e.message}).`); }
    } else problems.push(`${label}: no shard-status.json (the job did not get to its last step).`);
    for (const f of files) {
      if (seen.has(f)) { problems.push(`${f} is in ${seen.get(f)} and in ${label}: the shards overlap.`); continue; }
      seen.set(f, label);
      copyFileSync(join(data, f), join(dataOut, f));
    }
    const shots = join(dir, 'shots');
    if (existsSync(shots)) for (const f of readdirSync(shots)) copyFileSync(join(shots, f), join(shotsOut, f));
  });
  return problems;
}
