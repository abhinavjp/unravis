#!/usr/bin/env node
// A backlog number that this branch adds must not already be in use for a different item (BL-1308). Two branches both took BL-1304
// on 23 Dec 2026, and only a person noticed: each branch's own BACKLOG.md was fine, so check-backlog-ids.mjs could not see it.
// Looked at: every branch pushed in the last RECENT_DAYS days, and the Factory's claims on this PC.
//
//   node tools/ci/check-new-ids.mjs --base <ref> [--no-fetch]     exit 0 ok, 1 taken (one per line), 2 could not run
import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { definedId } from './check-backlog-ids.mjs';
import { claimedByOthers, currentBranch, describe, gitEnv, readClaims } from '../factory/lib/claims.mjs';

const FILE = 'docs/BACKLOG.md';
const RECENT_DAYS = 14;
const REFS_PER_CALL = 100;
const FETCH_MS = 90_000;

/** id -> its line, for every id that the text defines. */
export function definitions(text) {
  const found = new Map();
  let fenced = false;
  for (const line of text.split(/\r?\n/u)) {
    if (/^\s*```/u.test(line)) { fenced = !fenced; continue; }
    const id = fenced ? null : definedId(line);
    if (id && !found.has(id)) found.set(id, line);
  }
  return found;
}

// The words of the title: without the id, the bracket of labels and the "Path: ..." tail, which change while an item is built.
const words = (line) => new Set(line.replace(/^\s*(?:- \[[ xX]\]|#+)\s*\*{0,2}[\w-]+\*{0,2}/u, '').replace(/^\s*\[[^\]]*\]/u, '')
  .split(/\bPath: /u)[0].toLowerCase().match(/[a-z0-9]{3,}/gu) ?? []);

/** Two texts for one id are the same item when most words of the shorter one are in the other: items are reworded while they are built. */
export function sameItem(a, b) {
  const [short, long] = [words(a), words(b)].sort((x, y) => x.size - y.size);
  return short.size > 0 && [...short].filter((w) => long.has(w)).length / short.size >= 0.6;
}

export function nextFree(used) {
  const numbers = [...used].map((id) => Number(/^BL-(\d+)/u.exec(id)?.[1] ?? 0));
  return `BL-${Math.max(0, ...numbers) + 1}`;
}

export function takenIds({ root = process.cwd(), base, fetch = true, now = Date.now(), log = () => {} }) {
  const git = (args, more = {}) => execFileSync('git', args, { ...more, cwd: root, env: gitEnv(), encoding: 'utf8', maxBuffer: 1 << 28, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
  const known = definitions(git(['show', `${base}:${FILE}`]));
  const mine = [...definitions(git(['show', `HEAD:${FILE}`]))].filter(([id]) => !known.has(id));
  if (!mine.length) return [];
  // Never the base: the steps after this one judge against the same commit as the steps before it.
  let live = null;
  if (fetch) try {
    const limit = { timeout: FETCH_MS };
    const not = base.startsWith('origin/') ? [`^refs/heads/${base.slice('origin/'.length)}`] : [];
    git(['fetch', '--no-tags', '--quiet', 'origin', '+refs/heads/*:refs/remotes/origin/*', ...not], limit);
    // A branch deleted on GitHub stays in this copy; it no longer holds a number.
    live = new Set(git(['ls-remote', '--heads', 'origin'], limit).split(/\r?\n/u).map((l) => l.split('\t')[1]?.replace('refs/heads/', 'refs/remotes/origin/')));
  } catch { log('could not fetch the other branches; judging against the copy you have'); }

  const branch = currentBranch(root);
  const refs = git(['for-each-ref', '--format=%(committerdate:unix) %(refname)', `--no-merged=${base}`, 'refs/remotes/origin']).split(/\r?\n/u)
    .map((l) => l.split(' ')).filter(([at, ref]) => ref && now - Number(at) * 1000 < RECENT_DAYS * 86_400_000 && ref !== `refs/remotes/origin/${branch}`)
    .map(([, ref]) => ref).filter((ref) => !live || live.has(ref));
  const theirs = new Map();
  for (let i = 0; i < refs.length; i += REFS_PER_CALL) {
    let out = '';
    // Every definition line, so that the number offered instead is free on those branches too. Exit 1: no match.
    try { out = git(['grep', '--no-line-number', '--no-column', '--no-color', '-E', '^[[:space:]]*(- \\[[ xX]\\]|#+) \\*{0,2}(BL|SWP)-', ...refs.slice(i, i + REFS_PER_CALL), '--', FILE]); } catch (error) { if (error.status !== 1) throw error; }
    for (const row of out.split(/\r?\n/u)) {
      const at = row.indexOf(`:${FILE}:`);
      const line = row.slice(at + FILE.length + 2);
      const id = at > 0 && definedId(line);
      if (!id) continue;
      if (!theirs.has(id)) theirs.set(id, []);
      theirs.get(id).push({ branch: row.slice('refs/remotes/origin/'.length, at), line });
    }
  }
  const asked = mine.map(([id]) => id).filter((id) => /^BL-/u.test(id));
  const claims = claimedByOthers(root, asked, { branch });
  // Whoever holds the claim keeps the number; the other branch is refused in its own run.
  const held = new Set(readClaims(root, { ids: asked }).filter((c) => c.state !== 'done' && c.branch === branch && !claims.has(c.id)).map((c) => c.id));
  // The claiming branch may hold the very item that this branch carries on, pushed or only on this PC.
  const carriesOn = (claim, id, line) => [`refs/remotes/origin/${claim.branch}`, `refs/heads/${claim.branch}`].some((ref) => {
    try { const own = definitions(git(['show', `${ref}:${FILE}`])).get(id); return Boolean(own) && sameItem(own, line); } catch { return false; }
  });
  const used = new Set([...known.keys(), ...mine.map(([id]) => id), ...theirs.keys(), ...readClaims(root).map((c) => c.id)]);
  return mine.flatMap(([id, line]) => {
    const other = (theirs.get(id) ?? []).find((o) => !sameItem(o.line, line));
    const keeps = () => { if (other) log(`${id} stays yours; branch ${other.branch} uses it for another item and has to take a new number`); return []; };
    if (held.has(id)) return keeps();
    const holder = claims.get(id);
    // The holder's own item, carried on here: a third branch that clashes with it is refused in its own run.
    if (holder && carriesOn(holder, id, line)) return keeps();
    const claim = holder ?? null;
    if (!other && !claim) return [];
    const free = nextFree(used);
    used.add(free);
    return [`${id} is already used ${other ? `for another item on branch ${other.branch}` : `by a claim of ${describe(claim)}`}; ${free} is free`];
  });
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const at = process.argv.indexOf('--base');
  if (at < 0 || !process.argv[at + 1]) { console.error('usage: check-new-ids.mjs --base <ref> [--no-fetch]'); process.exit(2); }
  try {
    const taken = takenIds({ base: process.argv[at + 1], fetch: !process.argv.includes('--no-fetch'), log: (l) => console.error(l) });
    if (taken.length) { console.log(taken.join('\n')); process.exitCode = 1; } else console.log('ok: no new backlog number is used elsewhere');
  } catch (error) { console.error(error.message); process.exitCode = 2; }
}
