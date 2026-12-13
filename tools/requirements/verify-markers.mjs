#!/usr/bin/env node
// Cheap, deterministic verification of "built but never verified" requirements: the UI strings, CLI commands and routes the backlog item
// itself quotes must be in the built binary. No AI, one pass over the exe.
//   node tools/requirements/verify-markers.mjs <requirements.jsonl> <exe> [--write]
import { readFileSync, writeFileSync } from 'node:fs';
import { parseBacklog } from './lib/sources.mjs';
import { loadHaystack } from './proto-coverage.mjs';
const [, , file, exe, ...rest] = process.argv;
const items = new Map(parseBacklog().map(i => [i.id, i.text]));
const hay = exe.split(',').map(loadHaystack).join('\n');
const markers = t => [...new Set([...t.matchAll(/"([^"\n]{6,70})"/g)].map(m => m[1]).filter(s => /[A-Za-z]{3}/.test(s) && !/^(true|false|yes|no)$/i.test(s) && !/[{}=;]/.test(s)),
  ...[...t.matchAll(/`((?:unravis|unravis-blackbox)[ a-z-]{3,40})`/g)].map(m => m[1]))];
const rows = readFileSync(file, 'utf8').split('\n').filter(Boolean).map(JSON.parse); let n = 0, ok = 0, bad = 0, none = 0;
for (const r of rows) {
  if (!['shipped-unverified', 'delivered-untraced'].includes(r.trace) || !r.covering_item || !items.has(r.covering_item)) continue;
  const ms = markers(items.get(r.covering_item)).slice(0, 8); n++;
  if (!ms.length) { r.artifact_check = { markers: [], result: 'no-markers' }; none++; continue; }
  const found = ms.filter(m => hay.includes(m.toLowerCase().replace(/\s+/g, ' ')));
  r.artifact_check = { markers: ms, found: found.length, missing: ms.filter(m => !found.includes(m)), result: found.length === ms.length ? 'all-present' : found.length ? 'some-missing' : 'none-present' };
  r.artifact_check.result === 'all-present' ? ok++ : bad++;
}
if (rest.includes('--write')) writeFileSync(file, rows.map(r => JSON.stringify(r)).join('\n') + '\n');
console.log(JSON.stringify({ checked: n, allPresent: ok, someOrNoneMissing: bad, noMarkersToCheck: none }));
