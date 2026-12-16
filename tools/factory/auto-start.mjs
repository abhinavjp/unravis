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

const GIT_TIMEOUT = 10_000;
const MAX_NAME = 48;
const NO_ITEM_BRANCHES = ['', 'HEAD', 'master', 'main', 'develop'];
const PREFIXES = ['claude', 'feat', 'fix', 'chore', 'bbx'];

function git(cwd, args) {
  const r = spawnSync('git', args, { windowsHide: true, cwd, encoding: 'utf8', timeout: GIT_TIMEOUT });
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

/** Returns { kind: 'skipped'|'created'|'dry-run', item, reason }. */
export function autoStart(options = {}) {
  const root = path.resolve(options.root ?? '.');
  const head = options.head ?? 'HEAD';
  const branch = options.branch ?? git(root, ['rev-parse', '--abbrev-ref', 'HEAD']).out.trim();
  const pr = options.pr === undefined || options.pr === null ? undefined : String(options.pr);
  const skip = (reason, item = null) => ({ kind: 'skipped', item, reason });

  if (NO_ITEM_BRANCHES.includes(branch)) return skip(branch ? `branch ${branch} does not get a work item` : 'no branch name');
  const base = resolveBase(root, options.base);
  const files = gitOk(root, ['diff', '--name-only', `${base}...${head}`]).split('\n').map((f) => f.trim()).filter(Boolean);
  if (!files.some(isProductFile)) return skip('no product code changed');
  const subjects = gitOk(root, ['log', '--reverse', '--format=%s', `${base}..${head}`]).split('\n').filter((s) => s.trim());
  if (subjects.length === 0) return skip('no commits between base and head');

  const picked = pickItemName(root, branch, pr);
  if (picked.existing) return skip(`already linked to work item ${picked.existing}`, picked.existing);

  const item = picked.name;
  // Ids reserved for an external executor are linked only from its own branches.
  const held = branch.startsWith('external/') ? new Map() : reservedIds(readReservations(root));
  const title = subjects[0].trim() || branch.replace(/[-/]+/gu, ' ');
  const messages = gitOk(root, ['log', '--format=%B', `${base}..${head}`]);
  const backlogFile = path.join(root, 'docs', 'BACKLOG.md');
  const backlogText = existsSync(backlogFile) ? readFileSync(backlogFile, 'utf8') : null;
  const found = findBacklogIds([branch, messages], backlogText);
  for (const id of found.filter((i) => held.has(i))) console.warn(`auto-start: ${id} is reserved for ${held.get(id).executor}; not linked. Do not build it here.`);
  const bl = found.filter((id) => !held.has(id));
  const links = parseLinks({ branch, pr, bl: bl.length ? bl.join(',') : undefined });
  const summary = ['branch', ...(pr ? ['pr'] : []), ...bl].join(', ');
  const reason = `${item} at implement (links: ${summary})`;

  if (options.dryRun) return { kind: 'dry-run', item, reason };
  init(root, item, title, { links, stage: 'implement' });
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
