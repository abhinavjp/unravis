// Who is building which backlog item on this PC, visible from every worktree at once (BL-1251).
// The claim inside .forge/<item>/state.json is only seen by others after a merge. This store sits in the git folder that all
// worktrees share: <git-common-dir>/factory/claims/<ID>.json, one file per backlog id, written only under one short lock so two
// starts cannot both win. It is never committed. A clone on another machine has its own store: a cloud thread claims with an early
// pushed branch or draft pull request that names the BL id, and `factory claim add` records it here.
// A claim ends when its item is ticked in docs/BACKLOG.md on origin/develop, with `factory claim release`, or when it is abandoned: five
// days without a commit and nothing on its branch that develop lacks (releaseAbandoned, BL-1316). Nothing else expires by itself.
// A merge by itself does not end it (an item often takes several pull requests), nor does a deleted branch: git cannot say what a branch that
// is gone still had unmerged, and a renamed or never fetched branch looks the same.
import { spawnSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { parseBacklog } from '../../completeness/lib/backlog.mjs';
import { FactoryError, nonempty, requireAllowed, requireValid } from './cli-util.mjs';
import { names } from './elsewhere.mjs';
import { BACKLOG_ID } from './state.mjs';

const NOT_A_CLAIMANT = new Set(['', 'master', 'main', 'develop']);
const DETACHED = 'HEAD'; // no branch checked out: the folder itself is the owner
const STALE_DAYS = 3;
const ABANDON_LIMIT = 60_000; // for the whole check, so that a slow git never stops the hourly report
const ABANDONED_DAYS = 5; // two days after the hourly report first lists it as quiet

/** The environment without what a hook or `rebase --exec` sets: git would answer for that repository instead of the one asked about. */
export const gitEnv = () => Object.fromEntries(Object.entries(process.env)
  .filter(([k]) => !/^GIT_(DIR|WORK_TREE|COMMON_DIR|INDEX_FILE|PREFIX|OBJECT_DIRECTORY|ALTERNATE_OBJECT_DIRECTORIES|NAMESPACE)$/iu.test(k)));

const GIT_LIMIT = 20_000;
const run = (root, args, timeout = GIT_LIMIT) => spawnSync('git', args, { windowsHide: true, env: { ...gitEnv(), LC_ALL: 'C' }, cwd: root, encoding: 'utf8', timeout, maxBuffer: 64 * 1024 * 1024 });
const git = (root, args) => { const r = run(root, args); return r.status === 0 ? r.stdout : ''; };
// "(or any of the parent directories)" is a plain folder; the same words followed by a path are a broken worktree.
const notGit = (r) => r.status === 128 && /not a git repository \(or any/u.test(r.stderr);
const gitFailed = (root, r) => new FactoryError(`Claims cannot be checked, git failed in ${root}: ${(r.error?.message || r.stderr || `stopped by ${r.signal}`).trim()}`);

const real = (p) => { try { return fs.realpathSync.native(p); } catch { return path.resolve(p); } };
const samePath = (a, b) => (process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b);

/** The shared folder, or null when root is not itself the top of a git checkout (a fixture must never reach the real store). A git that fails throws. */
export function claimsDir(root) {
  const r = run(root, ['rev-parse', '--path-format=absolute', '--show-toplevel', '--git-common-dir']);
  if (notGit(r)) return null;
  const [top, common] = r.status === 0 ? r.stdout.trim().split(/\r?\n/u) : [];
  if (!common) throw gitFailed(root, r);
  return samePath(real(top), real(root)) ? path.join(common, 'factory', 'claims') : null;
}

/** The branch checked out in root, 'HEAD' when detached, '' outside git. */
export function currentBranch(root) {
  const r = run(root, ['symbolic-ref', '--quiet', '--short', 'HEAD']);
  if (r.status === 0) return r.stdout.trim();
  if (r.status === 1) return DETACHED;
  if (notGit(r)) return '';
  throw gitFailed(root, r);
}
export const canClaim = (branch) => !NOT_A_CLAIMANT.has(branch ?? '');

/** The other worktree that has this branch checked out, or null. One whose folder is gone does not count. */
export function checkedOutElsewhere(root, branch) {
  const r = run(root, ['worktree', 'list', '--porcelain']);
  if (r.status !== 0) throw gitFailed(root, r);
  for (const block of r.stdout.split(/\r?\n\r?\n/u)) {
    const dir = /^worktree (.+)$/mu.exec(block)?.[1];
    if (dir && /^branch refs\/heads\/(.+)$/mu.exec(block)?.[1] === branch && fs.existsSync(dir) && !samePath(real(dir), real(root))) return dir;
  }
  return null;
}

const fileOf = (dir, id) => path.join(dir, `${id}.json`);

// Windows refuses a read or a delete while another process has the file open.
const BUSY = new Set(['EPERM', 'EACCES', 'EBUSY']);
const pause = (ms) => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);

function retry(action, tries = 40) {
  for (let left = tries; ; left -= 1) {
    try { return action(); } catch (error) { if (!BUSY.has(error.code) || !left) throw error; }
    pause(25);
  }
}

function readText(dir, id) {
  try { return retry(() => fs.readFileSync(fileOf(dir, id), 'utf8')); } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw new FactoryError(`${fileOf(dir, id)} cannot be read (${error.code}). Try again, or delete it by hand`, 1);
  }
}

function parseClaim(id, text) {
  try {
    const claim = JSON.parse(text);
    if (claim?.id === id && nonempty(claim.branch) && Number.isFinite(Date.parse(claim.at))) return claim;
  } catch { /* falls through: an unreadable claim still holds */ }
  return { id, branch: '(unreadable claim file)', at: null, unreadable: true };
}

// The ids ticked on develop, read like the queue reads them, or null when git cannot say: then every claim holds.
export function tickedIds(root) {
  const r = run(root, ['show', 'origin/develop:docs/BACKLOG.md']);
  return r.status === 0 ? new Set(parseBacklog(r.stdout).filter((i) => i.ticked).map((i) => i.id)) : null;
}

// The last commit time of every branch, local or on origin: one git call however many claims there are.
// `strict`: throw when git cannot say, instead of letting every branch look as old as its claim.
function branchTimes(root, strict = false) {
  const times = new Map();
  const r = run(root, ['for-each-ref', '--format=%(refname) %(committerdate:iso-strict)', 'refs/heads', 'refs/remotes/origin']);
  if (strict && r.status !== 0) throw gitFailed(root, r);
  for (const line of (r.status === 0 ? r.stdout : '').split(/\r?\n/u)) {
    const m = /^refs\/(?:heads|remotes\/origin)\/(\S+) (\S+)$/u.exec(line);
    if (m) times.set(m[1], Math.max(times.get(m[1]) ?? 0, Date.parse(m[2])));
  }
  return times;
}

const lastMove = (claim, times) => Math.max(Date.parse(claim.at), Date.parse(claim.renewedAt) || 0, times.get(claim.branch) ?? 0);

function stateOf(claim, ticked, times, now) {
  if (claim.unreadable) return 'unreadable';
  // Work claimed after the tick (a follow-up on a finished item) is not ended by that old tick.
  if (ticked?.has(claim.id) && !claim.wasTicked) return 'done';
  return now - lastMove(claim, times) > STALE_DAYS * 86_400_000 ? 'stale' : 'active';
}

function claimedIds(dir) {
  let files = [];
  try { if (dir) files = retry(() => fs.readdirSync(dir)); } catch (error) {
    if (error.code !== 'ENOENT') throw new FactoryError(`Claims cannot be read: ${error.message}`);
  }
  return files.filter((f) => f.endsWith('.json')).map((f) => f.slice(0, -5)).filter((id) => BACKLOG_ID.test(id)).sort();
}

// The claims for these ids (default: all) with their state, plus the exact text each was judged on. A file that stays unreadable
// is a claim by somebody unknown.
function judge(root, dir, { ids, now = Date.now(), strict } = {}, ticked = undefined) {
  const found = claimedIds(dir).filter((id) => !ids || ids.includes(id)).flatMap((id) => {
    let text = '';
    try { text = readText(dir, id); } catch { /* parsed as unreadable */ }
    return text === null ? [] : [{ text, claim: parseClaim(id, text) }];
  });
  if (!found.length) return [];
  if (ticked === undefined) ticked = tickedIds(root);
  const times = branchTimes(root, strict);
  return found.map(({ text, claim }) => ({ text, claim: { ...claim, state: stateOf(claim, ticked, times, now),
    ...(claim.unreadable ? {} : { quietDays: Math.max(0, Math.floor((now - lastMove(claim, times)) / 86_400_000)) }),
    ...(claim.unreadable || claim.branch === DETACHED || times.has(claim.branch) ? {} : { branchGone: true }) } }));
}

/** Every claim (or those for ids), sorted by id, each with state: active, stale (no commit for 3 days, still holds), done (ticked on
 * develop, holds nobody) or unreadable (holds), and branchGone when git here does not know the branch. */
export const readClaims = (root, options) => judge(root, claimsDir(root), options).map((x) => x.claim);

// The branch owns a claim, never the folder or the thread: a folder switches branches and a coordinator claims for several. Only
// without a branch does the folder own it. `from` is the branch a work item moves away from (`link --branch`).
const isMine = (claim, { branch, from, folder }) => !claim.unreadable && (claim.branch === DETACHED
  ? Boolean(claim.worktree) && samePath(claim.worktree, folder) : claim.branch === branch || claim.branch === from);

/** Who holds a claim, for a message. */
export const describe = (c) => `${c.branch === DETACHED ? `detached HEAD in ${c.worktree}` : c.branch}${c.pr ? `, pull request ${c.pr}` : ''}${c.thread ? `, thread ${c.thread}` : ''}${c.at ? `, since ${c.at}` : ''}`;

/** The ids that another branch is building, as id -> claim. */
export function claimedByOthers(root, ids, { branch, from } = {}) {
  const who = { branch, from, folder: real(root) };
  return new Map(readClaims(root, { ids }).filter((c) => c.state !== 'done' && !isMine(c, who)).map((c) => [c.id, c]));
}

/** What the ready list must not offer: ids reserved for an outside executor plus every id claimed on this PC. */
export function heldIds(root, reserved) {
  const held = new Map(claimedIds(claimsDir(root)).map((id) => [id, { claimed: true }]));
  for (const [id, r] of reserved) held.set(id, r);
  return held;
}

const HOST = `${os.hostname()}/${process.platform}`;
const leftBehind = new Set(); // locks this process could not delete

// Is this the lock of a process of this machine that no longer runs? Anything unsure (another system, a reused process id) counts as alive.
function ownerDead(text) {
  const [, pid, host] = /^(\d+) \S+ (\S+) [0-9a-f]{16}\n$/u.exec(text) ?? [];
  if (host !== HOST) return false;
  try { process.kill(Number(pid), 0); return false; } catch (error) { return error.code === 'ESRCH'; }
}

// Deletes a lock nobody will ever delete again. Only a lock's owner or the holder of its guard file may delete it. The guard is created
// by one process at a time and named after the lock's own token, and the lock is read again under it: so a slow process that judged
// an old lock dead can never delete the newer lock that replaced it.
function removeDeadLock(lock) {
  let text;
  try { text = fs.readFileSync(lock, 'utf8'); } catch { return; }
  if (!leftBehind.has(text) && !ownerDead(text)) return;
  const guard = `${lock}-${text.trim().split(' ').at(-1)}`;
  try { fs.writeFileSync(guard, '', { flag: 'wx' }); } catch { return; }
  try { if (fs.readFileSync(lock, 'utf8') === text) { fs.rmSync(lock); leftBehind.delete(text); } } catch { /* still busy or gone: the caller tries again */ }
  try { retry(() => fs.rmSync(guard, { force: true })); } catch { /* harmless: it names a lock that will not come back */ }
}

// Every write happens under this lock and takes milliseconds.
function locked(dir, action, waitMs = 10_000) {
  fs.mkdirSync(dir, { recursive: true });
  const lock = path.join(dir, '.lock');
  const mine = `${process.pid} ${new Date().toISOString()} ${HOST} ${randomBytes(8).toString('hex')}\n`;
  const end = Date.now() + waitMs;
  for (;;) {
    try { fs.writeFileSync(lock, mine, { flag: 'wx' }); break; } catch (error) {
      if (error.code !== 'EEXIST' && !BUSY.has(error.code)) throw error;
      if (Date.now() > end) {
        let holder = 'unknown';
        try { holder = fs.readFileSync(lock, 'utf8').trim(); } catch { /* gone or unreadable */ }
        throw new FactoryError(`The claims are locked by process ${holder}. If that process has ended, delete ${lock} and try again`, 1);
      }
    }
    removeDeadLock(lock);
    pause(20);
  }
  try { return action(); } finally {
    // The work under the lock is done, so a lock that cannot be deleted is a warning, not a failure.
    try { retry(() => fs.rmSync(lock, { force: true }), 120); } catch (error) {
      leftBehind.add(mine);
      console.warn(`note: this command did its work, but ${lock} could not be deleted (${error.code}). The next claim removes it once this process has ended; if claims stay locked, delete that file.`);
    }
  }
}

// Readers do not take the lock, so a claim file is always replaced whole.
function write(dir, id, text) {
  const temp = path.join(dir, `.${id}-${process.pid}.tmp`);
  fs.writeFileSync(temp, text);
  try { retry(() => fs.renameSync(temp, fileOf(dir, id))); } finally { fs.rmSync(temp, { force: true }); }
}

function archive(dir, id, text, reason) {
  const done = path.join(dir, 'ended');
  fs.mkdirSync(done, { recursive: true });
  const claim = parseClaim(id, text);
  const file = path.join(done, `${id}-${Date.now()}-${randomBytes(3).toString('hex')}.json`);
  fs.writeFileSync(file, JSON.stringify({ ...claim, ...(claim.unreadable ? { text } : {}), endedAt: new Date().toISOString(), reason }, null, 2) + '\n');
  return file;
}

/**
 * Claims ids for one branch, all or none. Refuses an id another branch holds. Returns { claimed, undo }; claimed is null when
 * there is nothing to claim with (not a git checkout, or a branch such as develop that is nobody's). `from`: a branch whose claims
 * may move to this one. Claiming again what the branch already holds only renews the token, so the undo of an earlier command leaves it.
 */
export function claim(root, ids, { branch, from, item, thread, pr, waitMs, priorityReason } = {}) {
  const none = { claimed: null, undo() {} };
  if (!ids.length) return none;
  const dir = claimsDir(root);
  if (!dir) return none;
  for (const id of ids) requireValid(BACKLOG_ID.test(id), `Not a backlog id: ${id}`);
  // Claiming for another branch, as from a coordinator's checkout, does not tell where the work is.
  const who = { branch, from, folder: real(root), workFolder: currentBranch(root) === branch ? real(root) : null };
  const ticked = tickedIds(root);
  // Judging runs git, so it happens before the lock. Under the lock the files must still be the ones judged, else judge again.
  for (let left = 5; left; left -= 1) {
    const judged = new Map(judge(root, dir, { ids }, ticked).map((x) => [x.claim.id, x]));
    const c = ids.map((id) => judged.get(id)?.claim).find((x) => x && x.state !== 'done' && !isMine(x, who));
    if (c) {
      throw new FactoryError(`${c.id} is already being built: ${describe(c)}${c.state === 'stale' ? ` (no commit for ${STALE_DAYS} days)` : ''}. `
        + `Do not build it. Its holder frees it, or you if that work was given up, with: factory claim release --bl ${c.id} --reason "..."`, 1);
    }
    if (!canClaim(branch)) return none;
    const next = new Map(ids.map((id) => [id, nextClaim(id, judged.get(id)?.claim, { ...who, item, thread, pr, ticked, priorityReason })]));
    const undo = locked(dir, () => (ids.every((id) => readText(dir, id) === (judged.get(id)?.text ?? null))
      ? writeClaims(dir, next, judged, branch) : null), waitMs);
    if (undo) return { claimed: ids, undo: () => locked(dir, undo) };
  }
  throw new FactoryError(`The claims for ${ids.join(', ')} keep changing; try again`, 1);
}

// The claim to write for one id.
function nextClaim(id, old, { branch, folder, workFolder, item, thread, pr, ticked, priorityReason }) {
  const mine = old && old.state !== 'done' ? old : null;
  const same = mine?.branch === branch;
  return { schema: 1, id, branch, item: item ?? mine?.item ?? null, thread: thread ?? mine?.thread ?? null,
    pr: pr ?? (same ? mine.pr : null) ?? null, worktree: branch === DETACHED ? folder : null,
    folders: !workFolder || (mine && !mine.folders) ? null : [...new Set([...(mine?.folders ?? []), workFolder])], // null: not known where the work is
    at: mine?.at ?? new Date().toISOString(), renewedAt: mine ? new Date().toISOString() : null, wasTicked: mine ? Boolean(mine.wasTicked) : ticked?.has(id) ?? true,
    ...(priorityReason ?? mine?.priorityReason ? { priorityReason: priorityReason ?? mine.priorityReason } : {}) }; // unknown: only a release ends it
}

// Runs under the lock. Returns the step that puts back what was there, for each id nobody else has changed since.
function writeClaims(dir, next, judged, branch) {
  const steps = [];
  const undo = () => { for (const step of steps.splice(0).reverse()) step(); };
  try {
    for (const [id, claim] of next) {
      const old = judged.get(id);
      // The token makes every write unique, so an undo can tell its own claim from a later one.
      const text = JSON.stringify({ ...claim, token: randomBytes(8).toString('hex') }, null, 2) + '\n';
      const ended = old?.claim.state === 'done' ? archive(dir, id, old.text, `ticked; claimed again by ${branch}`) : null;
      steps.push(() => {
        if (readText(dir, id) === text) { if (old) write(dir, id, old.text); else retry(() => fs.rmSync(fileOf(dir, id), { force: true })); }
        if (ended) retry(() => fs.rmSync(ended, { force: true }));
      });
      write(dir, id, text);
    }
  } catch (error) { undo(); throw error; }
  return undo;
}

/** Claims first, then runs the action; a failed action gives the new claims back. */
export function withClaims(root, ids, who, action) {
  const { undo } = claim(root, ids, who);
  try { return action(); } catch (error) {
    try { undo(); } catch (failed) { console.error(`note: ${ids.join(', ')} may still be claimed: ${failed.message}`); }
    throw error;
  }
}

/** The ids whose claim for this branch ended before (kept in `ended`) and that nobody holds now. */
export function releasedFrom(root, ids, branch) {
  const dir = claimsDir(root);
  if (!dir || !ids.length) return [];
  let files = [];
  try { files = retry(() => fs.readdirSync(path.join(dir, 'ended'))); } catch (error) { if (error.code !== 'ENOENT') throw error; }
  return ids.filter((id) => readText(dir, id) === null
    && files.some((f) => f.startsWith(`${id}-`) && parseClaim(id, retry(() => fs.readFileSync(path.join(dir, 'ended', f), 'utf8'))).branch === branch));
}

export function releaseClaims(root, ids, reason) {
  requireValid(ids.length && nonempty(reason), 'claim release needs --bl and --reason');
  const dir = claimsDir(root);
  requireValid(dir, 'Not the top folder of a git checkout');
  for (const id of ids) requireValid(BACKLOG_ID.test(id), `Not a backlog id: ${id}`);
  locked(dir, () => {
    const claims = [...new Set(ids)].map((id) => [id, readText(dir, id)]);
    for (const [id, text] of claims) requireAllowed(text !== null, `${id} is not claimed`);
    for (const [id, text] of claims) {
      archive(dir, id, text, reason);
      retry(() => fs.rmSync(fileOf(dir, id)));
    }
  });
}

// Why this folder may hold work that develop lacks, or ''. Whatever it has checked out counts: a rebase or a detached HEAD hides the branch.
function folderWork(ask, dir) {
  if (!fs.existsSync(dir)) return `its folder ${dir} cannot be reached`;
  const top = ask(dir, ['rev-parse', '--show-toplevel']);
  // A folder that lost its .git file is answered by the repository around it.
  if (top.status !== 0 || !samePath(real(top.stdout.trim()), real(dir))) return `git could not read its folder ${dir}`;
  const changes = ask(dir, ['--no-optional-locks', 'status', '--porcelain', '--untracked-files=normal']);
  if (changes.status !== 0) return `git could not read its folder ${dir}`;
  if (changes.stdout.trim()) return `its folder ${dir} has changes that are not committed`;
  return ask(dir, ['merge-base', '--is-ancestor', 'HEAD', 'origin/develop']).status === 0 ? '' : `its folder ${dir} has commits that develop lacks`;
}

// Why this claim may still have work that develop lacks, or '' when none was found. Anything unknown counts as work.
// `remote`: branch name to commit on GitHub, or null when GitHub did not answer. Not seen: ignored files, and clones elsewhere that were
// never pushed, and a detached folder where the holder went on after reserving from another one. Ending a claim deletes no work.
function workLeft(root, { branch, folders, at }, remote, ask) {
  if (branch === DETACHED) return 'it was reserved without a branch';
  if (!Array.isArray(folders) || !folders.length || !folders.every((f) => f && typeof f === 'string')) return 'its work folder was not recorded';
  if (!remote) return 'GitHub could not be asked about its branch';
  const local = ask(root, ['rev-parse', '--verify', '--quiet', `refs/heads/${branch}`]);
  if (local.status !== 0 && local.status !== 1) return 'git could not read its branch';
  const tips = [remote.get(branch), local.stdout.trim()].filter(Boolean);
  if (!tips.length) return 'its branch is gone, so what it held is unknown';
  for (const tip of tips) if (ask(root, ['merge-base', '--is-ancestor', tip, 'origin/develop']).status !== 0) return 'its branch has commits that develop lacks';
  const stashes = ask(root, ['stash', 'list', '--format=%ct %gs']);
  if (stashes.status !== 0) return 'the stashed changes could not be listed';
  for (const line of stashes.stdout.split(/\r?\n/u)) {
    const [, seconds, on] = /^(\d+) (?:WIP on|On) (.+?): /u.exec(line) ?? [];
    if (on === branch) return 'its branch has stashed changes';
    // Stashed with no branch checked out: it can be anybody's, so one made since the reservation counts.
    if (on === '(no branch)' && !(Number(seconds) * 1000 + 1000 < Date.parse(at))) return 'changes were stashed without a branch since it was reserved';
  }
  const trees = ask(root, ['worktree', 'list', '--porcelain']);
  if (trees.status !== 0) return 'the work folders could not be listed';
  const listed = trees.stdout.split(/\r?\n\r?\n/u).map((block) => ({ dir: /^worktree (.+)$/mu.exec(block)?.[1], on: /^branch refs\/heads\/(.+)$/mu.exec(block)?.[1] })).filter((w) => w.dir);
  const same = (x, y) => samePath(path.resolve(x), path.resolve(y));
  const dirs = listed.filter((w) => w.on === branch).map((w) => w.dir);
  // A recorded folder that is gone may have been moved, so it keeps the claim too.
  for (const f of folders) if (!dirs.some((d) => same(d, f))) dirs.push(f);
  for (const dir of dirs) { const why = folderWork(ask, dir); if (why) return why; }
  return '';
}

// Every commit of the last 60 days on develop with when it got there and through which merge, from one `git log` of hash, parents, time, subject.
function landings(text) {
  const all = new Map(text.split(/\r?\n/u).filter(Boolean).map((l) => {
    const [hash, parents, seconds, ...subject] = l.split('\t');
    return [hash, { hash, parents: parents.split(' ').filter(Boolean), at: Number(seconds) * 1000, subject: subject.join('\t') }];
  }));
  const line = []; // develop itself, newest first
  for (let c = all.values().next().value; c; c = all.get(c.parents[0])) line.push(c);
  for (const merge of line.reverse()) {
    for (const todo = [merge]; todo.length;) {
      const c = todo.pop();
      if (!c || c.landed) continue;
      c.landed = merge.at;
      c.through = merge.subject;
      todo.push(...c.parents.map((h) => all.get(h)));
    }
  }
  return [...all.values()].filter((c) => c.landed && c.parents.length < 2);
}

// A subject says it builds an item with the number in front ("BL-1, BL-2: ...") or in brackets ("... (BL-1)"). Elsewhere it only mentions it.
const builds = (subject, id) => names(/^(?:[A-Z]+-[\w-]+[,\s]*)+/u.exec(subject)?.[0], id) || (subject.match(/\([^()]*\)/gu) ?? []).some((group) => names(group, id));

// Days since anything last happened on an item that its own branch built and merged after it was reserved, or null when it still holds.
// A commit that only touches docs/ (a backlog row) builds nothing. A commit that develop lacks keeps the item when it names it or names none.
function daysSinceMerged({ id, branch, at, renewedAt }, { built, left, now }) {
  if (branch === DETACHED) return null;
  const from = (subject) => /^Merge pull request #\d+ from [^/\s]+\/(\S+)$/u.exec(subject)?.[1];
  const merged = built.filter((c) => c.landed > Date.parse(at) && from(c.through) === branch && builds(c.subject, id));
  if (!merged.length) return null;
  const days = (now - Math.max(Date.parse(renewedAt) || 0, ...merged.map((c) => c.landed))) / 86_400_000;
  if (days <= STALE_DAYS) return null;
  const subjects = left(branch);
  return !subjects || subjects.some((subject) => names(subject, id) || !/\b[A-Z]+-\w*\d/u.test(subject)) ? null : days;
}

/**
 * Ends the claims nobody works on any more, so the item can be taken again: five days without a commit or a renewal, no open pull request,
 * and nothing on the branch or in its folders that develop lacks. `openBranches`: the head branches of all open pull requests, or null when
 * they could not be read; then nothing is ended. Returns { released, kept }, kept with why. What was ended stays in `ended`.
 * Also ends a claim whose item its branch built and merged at least three days ago, however busy that branch is with other work.
 * An open pull request that names the item (`openTitles`) keeps it.
 * Throws, with nothing ended, when git cannot say how old the branches are.
 */
export function releaseAbandoned(root, { openBranches, openTitles = [], now = Date.now(), limitMs = ABANDON_LIMIT }) {
  const end = Date.now() + limitMs;
  const dir = claimsDir(root);
  const released = [];
  const kept = [];
  if (!dir || !openBranches) return { released, kept };
  const ask = (cwd, args) => run(cwd, args, Math.max(1, Math.min(GIT_LIMIT, end - Date.now())));
  const reasons = new Map(); // many claims share a branch. Only a reason to keep is reused: "nothing left" is checked again right before ending
  let remote; // asked once, and only when there is something to decide
  const onGitHub = () => {
    const heads = ask(root, ['ls-remote', '--heads', 'origin']);
    return heads.status === 0 ? new Map(heads.stdout.split(/\r?\n/u).filter(Boolean).map((l) => { const [sha, ref] = l.split('\t'); return [ref.slice('refs/heads/'.length), sha]; })) : null;
  };
  const github = () => (remote === undefined ? (remote = onGitHub()) : remote);
  let seen; // asked once
  const history = () => (seen ??= (() => {
    const log = (...args) => { const r = ask(root, ['log', ...args]); return r.status === 0 ? r.stdout : null; };
    const recent = ['--since=60 days ago', 'origin/develop'];
    const all = log('--format=%H%x09%P%x09%ct%x09%s', ...recent);
    const code = log('--no-merges', '--format=%H', ...recent, '--', '.', ':(exclude)docs');
    const hashes = new Set(code?.split(/\r?\n/u));
    const asked = new Map();
    // The subjects on this branch, here and on GitHub, that develop lacks. Without the bookkeeping commits of prepush.sh. null: the branch is gone or something could not be read.
    const left = (branch) => {
      if (asked.has(branch)) return asked.get(branch);
      const local = ask(root, ['rev-parse', '--verify', '--quiet', `refs/heads/${branch}`]);
      const heads = github();
      const tips = [local.stdout?.trim(), heads?.get(branch)].filter(Boolean);
      const known = (local.status === 0 || local.status === 1) && heads && tips.length;
      const subjects = known ? log('--no-merges', '--format=%s', ...tips, '--not', 'origin/develop', '--', '.', ':(exclude).forge/local-heavy-slot')?.split(/\r?\n/u).filter(Boolean) ?? null : null;
      asked.set(branch, subjects);
      return subjects;
    };
    return { now, built: all && code !== null ? landings(all).filter((c) => hashes.has(c.hash)) : [], left };
  })());
  const finish = (claim, text, reason) => {
    try {
      locked(dir, () => {
        if (readText(dir, claim.id) !== text) return; // renewed or released meanwhile
        archive(dir, claim.id, text, reason);
        retry(() => fs.rmSync(fileOf(dir, claim.id)));
        released.push({ id: claim.id, branch: claim.branch });
      });
    } catch (error) { kept.push({ id: claim.id, branch: claim.branch, why: `it could not be ended: ${error.message}` }); }
  };
  for (const { text, claim } of judge(root, dir, { now, strict: true })) {
    if (claim.unreadable || claim.state === 'done') continue;
    const mergedDays = Date.now() < end && !openTitles.some((title) => names(title, claim.id)) ? daysSinceMerged(claim, history()) : null;
    if (mergedDays !== null && Date.now() < end) {
      finish(claim, text, `merged: nothing on ${claim.id} for ${Math.floor(mergedDays)} days (released by the factory)`);
      continue;
    }
    if (claim.state !== 'stale' || claim.quietDays < ABANDONED_DAYS) continue;
    const key = JSON.stringify([claim.branch, claim.folders]);
    let why = reasons.get(key) ?? (openBranches.has(claim.branch) ? 'its pull request is still open' : '');
    if (!why && Date.now() < end) {
      try {
        why = workLeft(root, claim, github(), ask);
      } catch (error) { why = `it could not be checked: ${error.message}`; }
    }
    if (Date.now() >= end) why ||= 'there was no time left to check it';
    if (!why) {
      finish(claim, text, `abandoned: ${claim.quietDays} days without a commit and nothing on ${claim.branch} that develop lacks (released by the factory)`);
      continue;
    }
    reasons.set(key, why);
    kept.push({ id: claim.id, branch: claim.branch, why });
  }
  return { released, kept };
}
