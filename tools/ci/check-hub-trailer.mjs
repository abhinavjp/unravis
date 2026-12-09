#!/usr/bin/env node
// Check a caller-selected commit range for hub job references. Findings are advisory to callers.
import { spawnSync } from 'node:child_process';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// Input is git log --format=%H%x00%B%x00: alternating commit IDs and full messages.
export function unlinkedCommits(log) {
  const fields = log.split('\0');
  const unlinked = [];
  for (let i = 0; i + 1 < fields.length; i += 2) {
    const sha = fields[i].trim();
    const message = fields[i + 1];
    if (!sha) continue;
    if (!/^\s*Hub-Job:\s*\d+\s*$/im.test(message) && !/\bhub job\s+\d+\b/i.test(message)) unlinked.push(sha);
  }
  return unlinked;
}

export function checkRange(range, { run = spawnSync } = {}) {
  if (!range || range.startsWith('-')) throw new Error('a commit range is required');
  const result = run('git', ['log', '--no-merges', '--format=%H%x00%B%x00', range, '--'], { encoding: 'utf8', windowsHide: true });
  if (result.error || result.status !== 0) throw new Error('git log failed: ' + (result.error?.message || String(result.stderr || '').trim() || 'unknown error'));
  return unlinkedCommits(result.stdout);
}

export function main(args, { out = console.log, error = console.error, run = spawnSync } = {}) {
  if (args.length !== 1) { error('usage: node tools/ci/check-hub-trailer.mjs <commit-range>'); return 2; }
  try {
    const missing = checkRange(args[0], { run });
    for (const sha of missing) out(`unlinked: ${sha}`);
    return missing.length ? 1 : 0;
  } catch (e) { error(e.message); return 2; }
}

if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) process.exitCode = main(process.argv.slice(2));
