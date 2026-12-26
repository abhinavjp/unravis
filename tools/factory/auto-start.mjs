// Auto-start: a branch that changes product code gets a routed work item (stage implement) with no human step.
// Run (repo root):  node tools/factory/auto-start.mjs [--base <ref>] [--head <ref>] [--branch <name>] [--pr <number>] [--commit] [--dry-run] [--root <dir>]
// Exit 0 = created or skipped, 1 = failure (for example the commit failed), 2 = could not run.
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { isProductFile } from './check-routing.mjs';
import { FactoryError, itemName, parseArgs, requireAllowed, requireValid } from './lib/cli-util.mjs';
import { init, parseLinks } from './lib/state.mjs';
import { readReservations, reservedIds } from './lib/reservations.mjs';
import { heldElsewhere, onGitHub, readElsewhere } from './lib/elsewhere.mjs';
import { claim, claimedByOthers, currentBranch, gitEnv, readClaims, releasedFrom } from './lib/claims.mjs';

const GIT_TIMEOUT = 10_000;
const MAX_NAME = 48;
const NO_ITEM_BRANCHES = ['', 'HEAD', 'master', 'main', 'develop'];
const PREFIXES = ['claude', 'feat', 'fix', 'chore', 'bbx'];

function git(cwd, args) {
  const r = spawnSync('git', args, { windowsHide: true, env: gitEnv(), cwd, encoding: 'utf8', timeout: GIT_TIMEOUT });
  return { status: r.status ?? 1, out: r.stdout ?? '', err: (r.stderr || r.error?.message || '').trim() };
}

function gitOk(cwd, args) {
  const r = git(cwd, args);
  requireValid(r.status === 0, `git ${args[0]} failed: ${r.err}`);
  return r.out;
}

const slug = (text) => text.replace(/[^a-z0-9]+/gu, '-').replace(/^-+|-+$/gu, '');

/** Item name for a branch. `taken` is a Set or array of names already in use. */
export function branchToItem(branch, taken = []) {
  const used = new Set(taken);
  let lower = String(branch ?? '').toLowerCase();
  const parts = lower.split('/');
  if (parts.length > 1 && PREFIXES.includes(parts[0]) && slug(parts.slice(1).join('/'))) lower = parts.slice(1).join('/');
  let name = slug(lower).slice(0, MAX_NAME).replace(/-+$/u, '');
  if (!name) name = `branch-${createHash('sha1').update(String(branch)).digest('hex').slice(0, 8)}`;
  requireValid(itemName(name), `Cannot build an item name from branch: ${branch}`);
  if (!used.has(name)) return name;
  for (let n = 2; ; n++) {
    const suffix = `-${n}`;
    const candidate = name.slice(0, MAX_NAME - suffix.length).replace(/-+$/u, '') + suffix;
    if (!used.has(candidate)) return candidate;
  }
}

/** BL ids found in the texts, upper-case, unique, sorted; filtered by the backlog text when it is given (not null). */
export function findBacklogIds(texts, backlogText = null) {
  const found = new Set();
  for (const text of texts) for (const m of String(text ?? '').matchAll(/\bBL-\d+\b/giu)) found.add(m[0].toUpperCase());
  const known = backlogText === null ? null : new Set(String(backlogText).toUpperCase().match(/\bBL-\d+\b/gu) ?? []);
  return [...found].filter((id) => known === null || known.has(id)).sort();
}

// The part of a commit subject that says what it builds: the ids it opens with, or a closing bracket that is a list starting with ids
// ("BL-1: x", "x (BL-1, BL-2)", "x (BL-1, review R-2)"); in that list only the entries that are ids count.
// An id in the middle of a sentence is only mentioned, and claiming it would lock out whoever builds it.
function builtBy(subject) {
  const opening = /^\W*(?:BL-\d+\b(?:[\s,&+/]|and\b)*)+/iu.exec(subject)?.[0] ?? '';
  const entries = (/\(([^()]*)\)\s*$/u.exec(subject)?.[1] ?? '').split(/[,;]/u);
  const isIds = (entry) => /^\s*BL-\d+(?:\.\.\d+)?(?:[\s&+/]+BL-\d+(?:\.\.\d+)?)*\s*$/iu.test(entry);
  return `${opening} ${isIds(entries[0]) ? entries.filter(isIds).join(' ') : ''}`;
}

/** Existing item name for `.forge` (Set of names) plus the item linked to the branch or pr, if any. */
function scanForge(root, branch, pr) {
  const dir = path.join(root, '.forge');
  const taken = new Set();
  let linked = null;
  if (!existsSync(dir)) return { taken, linked };
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    taken.add(entry.name);
    let data;
    try { data = JSON.parse(readFileSync(path.join(dir, entry.name, 'state.json'), 'utf8')); } catch { continue; }
    const links = data && typeof data === 'object' ? data.links : null;
    if (!links || typeof links !== 'object') continue;
    const byBranch = branch && links.branch === branch;
    const byPr = pr != null && links.pr != null && String(links.pr) === String(pr);
    if (!linked && (byBranch || byPr)) linked = entry.name;
  }
  return { taken, linked };
}

export function pickItemName(root, branch, pr) {
  const { taken, linked } = scanForge(root, branch, pr);
  return linked ? { existing: linked } : { name: branchToItem(branch, taken) };
}

function resolveBase(root, explicit) {
  const candidates = explicit ? [explicit] : ['origin/develop', 'origin/master', 'develop', 'master'];
  for (const ref of candidates) {
    if (git(root, ['rev-parse', '--verify', '--quiet', `${ref}^{commit}`]).status === 0) return ref;
  }
  throw new FactoryError(explicit ? `Cannot resolve --base ${explicit}` : 'Cannot find a base ref (origin/develop, origin/master, develop, master)');
}

function commitState(root, item) {
  const file = `.forge/${item}/state.json`;
  const added = git(root, ['add', '--', file]);
  requireAllowed(added.status === 0, `git add failed: ${added.err}`);
  const identity = [];
  for (const key of ['user.name', 'user.email']) {
    if (!git(root, ['config', key]).out.trim()) identity.push('-c', `${key}=${key === 'user.name' ? 'factory' : 'factory@localhost'}`);
  }
  const done = git(root, [...identity, 'commit', '--only', '-m', `factory: start ${item}`, '--', file]);
  requireAllowed(done.status === 0, `git commit failed: ${done.err || done.out.trim()}`);
}

// A push is too late to refuse (the work is there), so work on the same item in another pull request is a warning (BL-1397).
function builtElsewhere(root, ids, branch) {
  if (!ids.length || !onGitHub(root)) return [];
  const seen = readElsewhere(root);
  if (!seen) return [`GitHub could not be read, so nobody knows whether ${ids.join(', ')} is also being built elsewhere.`];
  return ids.flatMap((id) => heldElsewhere(seen, id, branch).holders.map((h) => `${id} is also in ${h.text}. Compare the two before you go on.`));
}

// Claims the ids this branch names for every worktree of this PC, and returns the ids that may be linked (not reserved, not held by
// another branch). It runs on every push, so a claim missed once is made by the next run. A problem here never stops the work item,
// because the push gate needs that: warn and go on. The second try sees an id that was lost to another start.
function claimIds(root, ids, named, { branch, item, pr, dryRun }) {
  let bl = [], notes = [], undo = () => {};
  for (let left = 2; left; left -= 1) {
    bl = [];
    notes = [];
    try {
      // Ids reserved for an external executor are linked only from its own branches: `<executor>/...`, where `external2/` is external-2.
      const plain = (name) => name.toLowerCase().replaceAll('-', '');
      const owner = branch.includes('/') ? plain(branch.split('/')[0]) : null;
      const held = new Map([...reservedIds(readReservations(root))].filter(([, r]) => plain(r.executor) !== owner));
      for (const id of ids.filter((i) => held.has(i))) notes.push(`${id} is reserved for ${held.get(id).executor}; not linked. Do not build it here.`);
      const free = ids.filter((id) => !held.has(id));
      const taken = claimedByOthers(root, free, { branch });
      for (const [id, c] of taken) notes.push(`${id} is claimed by ${c.branch}; not linked. Agree who builds it (factory claim list).`);
      bl = free.filter((id) => !taken.has(id));
      if (dryRun) break;
      // This branch's own claim that ended with the tick stays ended, however often the branch is pushed again.
      const ended = new Set(readClaims(root, { ids: bl }).filter((c) => c.state === 'done' && c.branch === branch).map((c) => c.id));
      // Nor is one that was released from this branch: that was somebody's decision, and an old commit still names the id.
      const dropped = releasedFrom(root, named.filter((id) => bl.includes(id)), branch);
      for (const id of dropped) notes.push(`${id} was released from ${branch}, so it is not claimed again. To claim: factory link <item> --bl ${id} --branch ${branch}`);
      const wanted = named.filter((id) => bl.includes(id) && !ended.has(id) && !dropped.includes(id));
      const mine = new Set(readClaims(root, { ids: wanted }).filter((c) => c.branch === branch).map((c) => c.id));
      ({ undo } = claim(root, wanted, { branch, item, pr, waitMs: 1_500 }));
      notes.push(...builtElsewhere(root, wanted.filter((id) => !mine.has(id)), branch));
      break;
    } catch (error) {
      if (left > 1) continue;
      notes.push(`${named.join(', ') || 'backlog ids'} not claimed: ${error.message}. The next run tries again.`);
      if (item && ids.length && !bl.length) notes.push(`no backlog id linked. When claims work again: factory link ${item} --bl ${ids.join(',')}`);
    }
  }
  for (const note of notes) console.warn(`auto-start: ${note}`);
  return { bl, undo };
}

/** Returns { kind: 'skipped'|'created'|'dry-run', item, reason }. */
export function autoStart(options = {}) {
  const root = path.resolve(options.root ?? '.');
  const head = options.head ?? 'HEAD';
  const branch = options.branch ?? currentBranch(root);
  const pr = options.pr === undefined || options.pr === null ? undefined : String(options.pr);
  const skip = (reason, item = null) => ({ kind: 'skipped', item, reason });

  if (NO_ITEM_BRANCHES.includes(branch)) return skip(branch ? `branch ${branch} does not get a work item` : 'no branch name');
  const base = resolveBase(root, options.base);
  const files = gitOk(root, ['diff', '--name-only', `${base}...${head}`]).split('\n').map((f) => f.trim()).filter(Boolean);
  const product = files.some(isProductFile);
  // Writing about an item (filing or planning it) is not building it.
  if (files.every((f) => /^(?:docs|\.forge)\/|\.md$/u.test(f))) return skip('no product code changed');
  const subjects = gitOk(root, ['log', '--reverse', '--format=%s', `${base}..${head}`]).split('\n').filter((s) => s.trim());
  if (subjects.length === 0) return skip('no commits between base and head');

  const backlogFile = path.join(root, 'docs', 'BACKLOG.md');
  const backlogText = existsSync(backlogFile) ? readFileSync(backlogFile, 'utf8') : null;
  // A commit body often only mentions another item, so only the branch name and what the subjects build claim one.
  const named = findBacklogIds([branch, ...subjects.map(builtBy)], backlogText);
  const who = { branch, pr: pr ? Number(pr) : undefined, dryRun: options.dryRun };
  const picked = pickItemName(root, branch, pr);
  if (!product || picked.existing) {
    claimIds(root, named, named, { ...who, item: picked.existing });
    return product ? skip(`already linked to work item ${picked.existing}`, picked.existing) : skip('no product code changed');
  }

  const item = picked.name;
  const title = subjects[0].trim() || branch.replace(/[-/]+/gu, ' ');
  const messages = gitOk(root, ['log', '--format=%B', `${base}..${head}`]);
  const { bl, undo } = claimIds(root, findBacklogIds([branch, messages], backlogText), named, { ...who, item });
  const only = bl.filter((id) => !named.includes(id));
  if (only.length) console.warn(`auto-start: ${only.join(', ')} linked but not claimed: only mentioned in the commits. If this branch builds it: factory claim add --bl ${only.join(',')} --branch ${branch}`);
  const links = parseLinks({ branch, pr, bl: bl.length ? bl.join(',') : undefined });
  const summary = ['branch', ...(pr ? ['pr'] : []), ...bl].join(', ');
  const reason = `${item} at implement (links: ${summary})`;

  if (options.dryRun) return { kind: 'dry-run', item, reason };
  try { init(root, item, title, { links, stage: 'implement' }); } catch (error) {
    try { undo(); } catch (failed) { console.warn(`auto-start: a claim may remain: ${failed.message}`); }
    throw error;
  }
  if (options.commit) commitState(root, item);
  return { kind: 'created', item, reason };
}

function main(argv) {
  try {
    const { values } = parseArgs(argv, {
      base: 'value', head: 'value', branch: 'value', pr: 'value', commit: 'flag', 'dry-run': 'flag',
    }, [0]);
    const result = autoStart({
      root: values.root, base: values.base, head: values.head, branch: values.branch, pr: values.pr,
      commit: values.commit === true, dryRun: values['dry-run'] === true,
    });
    if (result.kind === 'skipped') console.log(`auto-start: skipped${result.item ? ` ${result.item}` : ''} (${result.reason})`);
    else if (result.kind === 'dry-run') console.log(`auto-start: dry-run, would create ${result.reason}`);
    else console.log(`auto-start: created ${result.reason}`);
    return 0;
  } catch (error) {
    console.error(`auto-start: ${error.message}`);
    return error instanceof FactoryError ? error.code : 2;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exitCode = main(process.argv.slice(2));
