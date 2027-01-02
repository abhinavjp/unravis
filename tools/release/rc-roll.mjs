// BL-1234. Rolling rc scope (owner standing policy, 20 Dec 2026, cmsg_01VVUHoHEyyvssnDwyqE3iAcXGq5JjWTvBHaZh9UN3JqNT): at the freeze of rc.N every
// unfinished item tagged rc.M (M <= N) that is not a designated blocker is carried forward to rc.(N+1). No AI: the edits are fixed text.
//
//   node tools/release/rc-roll.mjs plan   --target <N> [--backlog f] [--scope f] [--base-backlog f] [--date YYYY-MM-DD] [--json]
//   node tools/release/rc-roll.mjs apply  --target <N> [--backlog f] [--scope f] [--date YYYY-MM-DD]          writes both files in place
//   node tools/release/rc-roll.mjs ensure --target <N> [--repo o/n] [--base develop] [--wait-minutes M] [--date d]
//        From a git checkout (the factory runtime): plans the roll on the tip of origin/<base> and gets it into <base> through ONE pull
//        request that the branch's own required checks judge. Prints one JSON line { state, ... }:
//          clean    nothing to roll on the tip of <base>
//          opened   a roll pull request was opened (and, with --wait-minutes, merged once its required checks passed: state merged)
//          waiting  a roll pull request is open and its required checks are still running
//          merged   the roll pull request was merged (its required checks passed)
//        The one open roll pull request of this rc that conflicts with <base>, has no failed check and holds only what this tool wrote is
//        replaced (its branch is deleted), at most MAX_REPLACED times per rc.
//          failed   a required check failed, a push or pull request could not be made, or a roll pull request is open over 3 hours
//          refused  a person closed a roll pull request for this rc without merging it: a person decides (delete its branch to allow again)
//          blocked  the roll cannot reach every promised item (a designated blocker, an item whose rc tag cannot be edited)
//   node tools/release/rc-roll.mjs merge-green --head <branch> [--repo o/n] [--base develop] [--wait-minutes M]
//        Merges the open pull request of <branch> (only whatsnew/<version> or auto-roll/rc.<N>-<sha7>) once its required checks pass:
//        { state: merged | waiting | failed | none }. The release notes pull request of Prepare-WhatsNew.ps1 goes in this way.
//
// What a move writes (docs/releases/SCHEDULING-AUTHORITY.md): the item's rc tag changes, and "; Moved: rc.M -> rc.K; <reason>" plus the
// delegation id (when the item has none) are appended. Priority tags, text, Owner-ack, Depends and every earlier Moved: stay as they were,
// so the original rc and the number of moves stay readable (REPEAT-DEFER, the starvation rank in tools/factory/queue.mjs).
// Never moved: Blocker: true in the backlog, blocker: true in rc-scope.json. Never written: a drop, an Owner-ack, an approvedRef.
// rc-scope.json: an absent rc.N entry is declared (items only from approvals already recorded for the same id), each move is recorded as a
// deferral citing the policy message, and an approved rc.N item that moves takes its approval record to rc.K.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { ITEM_RE, parseRawBacklogItems, parseScopeItems } from './backlog-parser.mjs';
import { checkReleaseScope, ROLLING_POLICY_ID, OWNER_DELEGATION_ID, DELEGATION_IDS } from './check-release-scope.mjs';

export { ROLLING_POLICY_ID };
export const BRANCH_PREFIX = 'auto-roll/rc.';
export const STUCK_HOURS = 3;
const BACKLOG = 'docs/BACKLOG.md';
const SCOPE = 'docs/requirements/rc-scope.json';
const self = fileURLToPath(import.meta.url);

export class Usage extends Error {}

const scopeBlockerIds = (scope) => new Set(Object.values(scope ?? {}).flatMap((v) => (v && typeof v === 'object' ? [...(v.items ?? []), ...(v.deferrals ?? [])] : []))
  .filter((x) => x?.blocker === true).map((x) => x.id));

// Short on purpose (one per item per freeze): the policy is cited by the Owner-Delegation field and by the rc-scope deferral.
export const reasonText = (target, date) => `rolled at the rc.${target} freeze on ${date}, not merged then`;
// A merged item still unticked is unfinished (its "Done also needs" proof is missing). The requirements chain (S1) accepts an rc.N item only
// ticked, in scope or deferred, so it is carried forward too, with its own true reason.
export const unprovenReason = (target, date) => `rolled at the rc.${target} freeze on ${date}, merged but not ticked: proof outstanding`;

/** Index of the last line of the item that starts at 0-based line i (continuation lines are indented and are not items). */
function endOf(lines, i) {
  let j = i;
  while (j + 1 < lines.length && /^\s+\S/.test(lines[j + 1]) && !ITEM_RE.test(lines[j + 1]) && !/^\s*```/.test(lines[j + 1])) j++;
  return j;
}

/** Replaces the rc tag inside the leading [...] of the item's first line. null when the tag is not there (a person edits it). */
export function retag(line, id, from, to) {
  const esc = id.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const m = new RegExp(`^(\\s*- \\[[ xX~]\\] \\*{0,2}${esc}\\*{0,2}[:.)]?\\s*\\[)([^\\]]*)(\\])`).exec(line);
  if (!m) return null;
  const re = new RegExp(`(^|[\\s(,])rc\\.${from}(?!\\d)`);
  if (!re.test(m[2])) return null;
  return m[1] + m[2].replace(re, `$1rc.${to}`) + m[3] + line.slice(m[0].length);
}

/**
 * Pure. backlogText/scope in, rolled backlogText/scope out. Moves every unfinished, non-blocker item tagged rc.M (M <= target) to rc.(target+1).
 * Returns { backlogText, scope, moves, blockers, uneditable, declared, changed, self }. self is check-release-scope on the result.
 */
export function planRoll({ backlogText, scope, target, date, baseText = null }) {
  if (!Number.isInteger(target) || target < 1) throw new Usage('--target must be a positive whole number');
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date ?? '')) throw new Usage('--date must be YYYY-MM-DD');
  const next = target + 1;
  const eol = backlogText.includes('\r\n') ? '\r\n' : '\n';
  const lines = backlogText.split(/\r?\n/);
  const blockersInScope = scopeBlockerIds(scope);
  const parsed = parseScopeItems(backlogText);
  const raw = parseRawBacklogItems(backlogText);
  const moves = [], blockers = [], uneditable = [];
  const recorded = new Set([...(scope?.[`rc.${target}`]?.items ?? []), ...(scope?.[`rc.${target}`]?.deferrals ?? [])].map((x) => x.id));
  raw.forEach((r, k) => {
    const it = parsed[k];
    if (it.rc === null || it.rc > target || it.dropped) return;
    const i = r.line - 1;
    const blocker = it.blocker || blockersInScope.has(it.id);
    const unproven = it.merged && it.rc === target && /^\s*- \[ \]/.test(lines[i]) && !recorded.has(it.id) && !blocker;
    if (it.merged && !unproven) return;
    if (blocker) { blockers.push({ id: it.id, rc: it.rc }); return; }
    const reason = (unproven ? unprovenReason : reasonText)(target, date);
    const tagged = retag(lines[i], it.id, it.rc, next);
    if (tagged === null) { uneditable.push({ id: it.id, rc: it.rc, line: r.line }); return; }
    lines[i] = tagged;
    const end = endOf(lines, i);
    const hasDelegation = DELEGATION_IDS.has(it.ownerDelegation);
    const add = `; Moved: rc.${it.rc} -> rc.${next}; ${reason}${hasDelegation || it.ownerDelegation ? '' : `; Owner-Delegation: ${ROLLING_POLICY_ID}`}`;
    lines[end] = lines[end].replace(/\s+$/, '') + add;
    moves.push({ id: it.id, from: it.rc, to: next, reason, line: r.line, times: it.movedCount + 1, must: it.must, ownerAsk: it.ownerAsk,
      originalRc: originalRc(it), delegation: it.ownerDelegation || ROLLING_POLICY_ID });
  });
  const out = structuredClone(scope ?? {});
  const key = `rc.${target}`, nextKey = `rc.${next}`;
  let declared = false;
  if (!out[key]) {
    // The policy covers an rc entry only when no owner-approved item is in it: the declared entry lists none, and no approval is ever copied
    // from another rc. A ticked item tagged rc.N without its own record stays a finding of the requirements chain (S7) for a person.
    out[key] = { declaredBy: { policy: ROLLING_POLICY_ID, at: date, note: `Declared at the rc.${target} freeze by tools/release/rc-roll.mjs: no owner-approved item; unfinished items were carried forward (deferrals).` }, items: [], deferrals: [] };
    declared = true;
  }
  out[key].items ??= []; out[key].deferrals ??= [];
  for (const m of moves) {
    const at = out[key].items.findIndex((x) => x.id === m.id);
    if (at >= 0) {
      const [rec] = out[key].items.splice(at, 1);
      out[nextKey] ??= { items: [], deferrals: [] };
      out[nextKey].items ??= [];
      if (!out[nextKey].items.some((x) => x.id === m.id)) out[nextKey].items.push(rec);
    }
    if (!out[key].deferrals.some((d) => d.id === m.id)) out[key].deferrals.push({ id: m.id, ref: ROLLING_POLICY_ID, to: nextKey, reason: `from rc.${m.from}: ${m.reason}` });
  }
  const text = lines.join(eol);
  const changed = text !== backlogText || JSON.stringify(out) !== JSON.stringify(scope ?? {});
  const check = checkReleaseScope({ backlogText: text, baseText, target, scopeData: out });
  return { backlogText: text, scope: out, moves, blockers, uneditable, declared, changed, self: { ok: check.ok, errors: check.errors, warnings: check.warnings } };
}

/** The rc an item was first promised to: the "from" of its first Moved:, else its tag. */
export function originalRc(it) {
  const m = /rc\.(\d+)\s*->/.exec(it.movedList?.[0] ?? '');
  return m ? Number(m[1]) : it.rc;
}

export const scopeJson = (scope) => `${JSON.stringify(scope, null, 1)}\n`;

export function summaryLines(plan, target) {
  const lines = [`rc.${target}: ${plan.moves.length} item(s) carried forward to rc.${target + 1}${plan.declared ? `, rc.${target} scope declared` : ''}`];
  const repeat = plan.moves.filter((m) => m.times >= 2).sort((a, b) => b.times - a.times || a.originalRc - b.originalRc || (a.id < b.id ? -1 : 1));
  if (repeat.length) lines.push(`Moved again (REPEAT-DEFER, first in the next cycle): ${repeat.map((m) => `${m.id} x${m.times} (since rc.${m.originalRc})`).join(', ')}`);
  if (plan.blockers.length) lines.push(`Designated blockers (not moved; they hold the release): ${plan.blockers.map((b) => `${b.id} (rc.${b.rc})`).join(', ')}`);
  if (plan.uneditable.length) lines.push(`Could not edit the rc tag (a person fixes the line): ${plan.uneditable.map((b) => `${b.id} (line ${b.line})`).join(', ')}`);
  return lines;
}

// ---- ensure: the pull request path --------------------------------------------------------------------------------------------

export function realDeps({ cwd = process.cwd(), env = process.env } = {}) {
  const base = { cwd, encoding: 'utf8', windowsHide: true, timeout: 180_000, maxBuffer: 64 << 20, env: { ...env, GIT_TERMINAL_PROMPT: '0', GH_PROMPT_DISABLED: '1' } };
  const run = (exe, args, extra = {}) => {
    // hidden-windows: allow every options object passed here sets windowsHide: true (base above)
    const r = spawnSync(exe, args, { ...base, ...extra, env: { ...base.env, ...(extra.env ?? {}) } });
    return { code: r.status ?? (r.error ? 127 : 1), out: `${r.stdout ?? ''}`, err: `${r.stderr ?? ''}`.trim() };
  };
  return {
    git: (args, extra) => run('git', ['--no-optional-locks', ...args], extra),
    gh: (args) => run('gh', args),
    now: () => new Date(),
    sleep: (ms) => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms),
    tmp: () => fs.mkdtempSync(path.join(os.tmpdir(), 'rc-roll-')),
  };
}

const ghJson = (r) => { if (r.code !== 0) return null; try { return JSON.parse(r.out); } catch { return null; } };

/** Required checks of a pull request: pass, fail or pending (gh pr checks --required). */
function checksOf(deps, repo, number) {
  const r = deps.gh(['pr', 'checks', String(number), '--repo', repo, '--required', '--json', 'name,bucket']);
  // gh exits 8 while checks run and 1 when one failed; the JSON list is what counts.
  const list = (() => { try { return JSON.parse(r.out); } catch { return null; } })();
  if (!Array.isArray(list)) return { state: 'pending', detail: 'required checks not readable yet' };
  if (!list.length) return { state: 'pending', detail: 'no required check reported yet' };
  const failed = list.filter((c) => ['fail', 'cancel'].includes(c.bucket));
  if (failed.length) return { state: 'fail', detail: failed.map((c) => c.name).join(', ') };
  if (list.every((c) => ['pass', 'skipping'].includes(c.bucket))) return { state: 'pass', detail: list.map((c) => c.name).join(', ') };
  return { state: 'pending', detail: list.filter((c) => c.bucket === 'pending').map((c) => c.name).join(', ') };
}

// The only paths each automatic pull request may change: naming a branch auto-roll/ or whatsnew/ is not enough to get anything merged.
export const OWNED = {
  roll: (f) => f === BACKLOG || f === SCOPE,
  notes: (f) => f.startsWith('docs/whatsnew/fragments/') || f === 'web/public/releases/notes.json' || f.startsWith('web/public/whatsnew/'),
};
const ownerOf = (head) => (String(head).startsWith(BRANCH_PREFIX) ? OWNED.roll : OWNED.notes);

/** Waits (bounded) for the required checks of an open roll pull request, merges it when they pass and it changes only its own paths. */
const git1 = (deps, args) => { const r = deps.git(args); return r.code === 0 ? r.out : null; };
const showAt = (deps, rev, file) => git1(deps, ['show', `${rev}:${file}`]);

/**
 * The pull request's head commit is exactly what this automation would write: one commit on a commit of origin/<base>, changing only its
 * own paths, and (roll) equal to planRoll of its parent, or (notes) the Prepare-WhatsNew.ps1 shape: fragments only deleted, pictures only
 * added or changed, notes.json changed only in the entry of its version. Returns null when it is, else why not (a person looks).
 */
export function verifyContent(deps, { head, oid, base }) {
  if (!/^[0-9a-f]{40}$/.test(oid ?? '')) return 'the head commit of the pull request cannot be read';
  if (deps.git(['fetch', '--quiet', 'origin', `+refs/heads/${head}:refs/remotes/origin/${head}`, `+refs/heads/${base}:refs/remotes/origin/${base}`]).code !== 0) return `git fetch of ${head} failed`;
  if ((git1(deps, ['rev-parse', `refs/remotes/origin/${head}`]) ?? '').trim() !== oid) return `branch ${head} is not at the head commit GitHub reported`;
  const parents = (git1(deps, ['rev-list', '--parents', '-n', '1', oid]) ?? '').trim().split(/\s+/).slice(1);
  if (parents.length !== 1) return 'the pull request is not one commit on develop';
  const [p] = parents;
  if (deps.git(['merge-base', '--is-ancestor', p, `refs/remotes/origin/${base}`]).code !== 0) return `its parent ${p.slice(0, 7)} is not on ${base}`;
  const status = (git1(deps, ['-c', 'core.quotepath=off', 'diff', '--name-status', '--no-renames', p, oid]) ?? '').trim().split('\n').filter(Boolean).map((l) => l.split('\t'));
  if (!status.length) return 'it changes nothing';
  const message = git1(deps, ['log', '-1', '--format=%B', oid]) ?? '';
  const roll = /^auto-roll\/rc\.(\d+)-([0-9a-f]{7})$/.exec(head);
  if (roll) {
    if (!p.startsWith(roll[2])) return 'its parent is not the develop commit its branch names';
    const date = /^Roll-Date: (\d{4}-\d{2}-\d{2})$/m.exec(message)?.[1];
    if (!date) return 'its commit has no Roll-Date';
    if (status.some(([, f]) => !OWNED.roll(f))) return 'it changes files a roll does not own';
    const b = showAt(deps, p, BACKLOG), sc = showAt(deps, p, SCOPE);
    let scope; try { scope = JSON.parse(sc); } catch { return `${SCOPE} at its parent is not JSON`; }
    const plan = planRoll({ backlogText: b ?? '', scope, target: Number(roll[1]), date });
    if (showAt(deps, oid, BACKLOG) !== plan.backlogText || showAt(deps, oid, SCOPE) !== scopeJson(plan.scope)) return 'its content is not what the roll of its parent writes';
    return null;
  }
  const notes = /^whatsnew\/(\d+\.\d+\.\d+(?:-rc\.\d+)?)$/.exec(head);
  if (!notes) return 'not a branch this automation owns';
  if (message.split('\n')[0] !== `What's new: notes and pictures for ${notes[1]}`) return 'its commit is not the one Prepare-WhatsNew.ps1 makes';
  for (const [st, f] of status) {
    if (f.startsWith('docs/whatsnew/fragments/') ? st !== 'D' : f.startsWith('web/public/whatsnew/') ? !['A', 'M'].includes(st) : f !== 'web/public/releases/notes.json' || st !== 'M') return `it changes ${f} (${st}) in a way Prepare-WhatsNew.ps1 does not`;
  }
  let before, after;
  try { before = JSON.parse(showAt(deps, p, 'web/public/releases/notes.json')); after = JSON.parse(showAt(deps, oid, 'web/public/releases/notes.json')); } catch { return 'notes.json cannot be read'; }
  const others = (n) => JSON.stringify({ ...n, releases: (n?.releases ?? []).filter((r) => r?.version !== notes[1]) });
  if (others(before) !== others(after) || !(after?.releases ?? []).some((r) => r?.version === notes[1])) return `notes.json changes more than the entry of ${notes[1]}`;
  return null;
}

/**
 * A roll pull request that conflicts with <base> can never merge, and its content is recomputed from the tip anyway: delete its branch
 * (GitHub then closes it) so the caller opens a fresh one. Only when verifyContent says the head is exactly what this automation wrote; the
 * lease deletes that commit and no other. Anything else is left to settle, which says why a person looks: a closed pull request, a failed
 * check, or an rc whose roll was already closed unmerged MAX_REPLACED times (the red-check and stuck alarms must not be reset for ever).
 */
const MAX_REPLACED = 3;
function dropConflicting(deps, { repo, pr, base, prefix }) {
  if (!String(pr.headRefName).startsWith(prefix)) return false;
  const view = ghJson(deps.gh(['pr', 'view', String(pr.number), '--repo', repo, '--json', 'state,mergeable,headRefName,headRefOid']));
  if (view?.state !== 'OPEN' || view.mergeable !== 'CONFLICTING') return false;
  if (checksOf(deps, repo, pr.number).state === 'fail') return false;
  const closed = ghJson(deps.gh(['pr', 'list', '--repo', repo, '--state', 'closed', '--base', base, '--limit', '100', '--json', 'headRefName,mergedAt']));
  if (!Array.isArray(closed) || closed.filter((p) => String(p.headRefName).startsWith(prefix) && !p.mergedAt).length >= MAX_REPLACED) return false;
  const head = String(view.headRefName), oid = String(view.headRefOid ?? '');
  if (verifyContent(deps, { head, oid, base })) return false;
  return deps.git(['push', '--quiet', `--force-with-lease=refs/heads/${head}:${oid}`, 'origin', `:refs/heads/${head}`]).code === 0;
}

function settle(deps, { repo, pr, waitMs, now0, base = 'develop' }) {
  const view = ghJson(deps.gh(['pr', 'view', String(pr.number), '--repo', repo, '--json', 'files,headRefName,headRefOid']));
  const files = Array.isArray(view?.files) ? view.files.map((f) => String(f.path)) : null;
  if (!files) return { state: 'failed', pr: pr.number, url: pr.url, reason: 'the changed files of the pull request cannot be read' };
  const own = ownerOf(view.headRefName ?? pr.headRefName);
  const stray = files.filter((f) => !own(f));
  if (!files.length || stray.length) return { state: 'failed', pr: pr.number, url: pr.url, reason: `pull request #${pr.number} changes ${stray.length ? `files it does not own (${stray.slice(0, 3).join(', ')})` : 'nothing'}: a person looks; never merged automatically` };
  const oid = String(view.headRefOid ?? '');
  const wrong = verifyContent(deps, { head: view.headRefName ?? pr.headRefName, oid, base });
  if (wrong) return { state: 'failed', pr: pr.number, url: pr.url, reason: `pull request #${pr.number}: ${wrong}; a person looks, never merged automatically` };
  let moved = 0;
  for (;;) {
    const c = checksOf(deps, repo, pr.number);
    if (c.state === 'fail') return { state: 'failed', pr: pr.number, url: pr.url, reason: `required check failed on the roll pull request: ${c.detail}` };
    if (c.state === 'pass') {
      // Only the commit verified above: a push to the branch after the check makes GitHub refuse the merge.
      const m = deps.gh(['pr', 'merge', String(pr.number), '--repo', repo, '--merge', '--delete-branch', '--match-head-commit', oid]);
      // Another pull request reached develop between the check and the merge: GitHub asks to try again. The head stays pinned.
      if (m.code !== 0 && /Base branch was modified/i.test(m.err || m.out) && (moved += 1) < 3) { deps.sleep(10_000); continue; }
      if (m.code !== 0) return { state: 'failed', pr: pr.number, url: pr.url, reason: `merge of the roll pull request failed: ${(m.err || m.out).slice(0, 200)}` };
      return { state: 'merged', pr: pr.number, url: pr.url, checks: c.detail };
    }
    const age = (deps.now() - new Date(pr.createdAt)) / 3_600_000;
    if (Number.isFinite(age) && age > STUCK_HOURS) return { state: 'failed', pr: pr.number, url: pr.url, reason: `roll pull request open for over ${STUCK_HOURS} hours (${c.detail})` };
    if (deps.now() - now0 >= waitMs) return { state: 'waiting', pr: pr.number, url: pr.url, reason: c.detail };
    deps.sleep(Math.min(60_000, Math.max(1_000, waitMs - (deps.now() - now0))));
  }
}

export function ensure(opts, deps) {
  const { target, repo, base, date } = opts;
  const waitMs = Math.max(0, opts.waitMinutes ?? 0) * 60_000;
  const now0 = deps.now();
  const prefix = `${BRANCH_PREFIX}${target}-`;
  // 1. One roll pull request at a time: an open one is settled (bounded wait, merge on green), never duplicated.
  const open = ghJson(deps.gh(['pr', 'list', '--repo', repo, '--state', 'open', '--base', base, '--limit', '100', '--json', 'number,headRefName,createdAt,url']));
  if (!Array.isArray(open)) return { state: 'failed', reason: 'gh pr list failed' };
  const mine = open.filter((p) => String(p.headRefName).startsWith(BRANCH_PREFIX)).sort((a, b) => a.number - b.number);
  if (mine.length && !(mine.length === 1 && dropConflicting(deps, { repo, pr: mine[0], base, prefix }))) return settle(deps, { repo, pr: mine[0], waitMs, now0, base });
  // 2. A person closed one for this rc without merging: respected until its branch is deleted.
  const closed = ghJson(deps.gh(['pr', 'list', '--repo', repo, '--state', 'closed', '--base', base, '--limit', '100', '--json', 'number,headRefName,mergedAt,url']));
  if (!Array.isArray(closed)) return { state: 'failed', reason: 'gh pr list (closed) failed' };
  // 3. Plan on the tip of origin/<base>.
  if (deps.git(['fetch', '--quiet', 'origin', `+refs/heads/${base}:refs/remotes/origin/${base}`]).code !== 0) return { state: 'failed', reason: `git fetch origin ${base} failed` };
  const tipR = deps.git(['rev-parse', `refs/remotes/origin/${base}`]);
  const tip = tipR.out.trim();
  if (tipR.code !== 0 || !/^[0-9a-f]{40}$/.test(tip)) return { state: 'failed', reason: `cannot read origin/${base}` };
  const show = (p) => deps.git(['show', `${tip}:${p}`]);
  const b = show(BACKLOG), s = show(SCOPE);
  if (b.code !== 0 || s.code !== 0) return { state: 'failed', reason: `cannot read ${BACKLOG} or ${SCOPE} at ${tip.slice(0, 7)}` };
  let scope; try { scope = JSON.parse(s.out); } catch { return { state: 'failed', reason: `${SCOPE} at ${tip.slice(0, 7)} is not JSON` }; }
  const plan = planRoll({ backlogText: b.out, scope, target, date });
  const info = { tip, moves: plan.moves.length, repeat: plan.moves.filter((m) => m.times >= 2).map((m) => `${m.id}x${m.times}`), blockers: plan.blockers.map((x) => x.id), uneditable: plan.uneditable.map((x) => x.id), summary: summaryLines(plan, target) };
  // Nothing to move and something that may not or cannot move: no pull request (declaring the rc entry alone would not let it through).
  if ((plan.uneditable.length || plan.blockers.length) && !plan.moves.length) return { state: 'blocked', ...info, reason: summaryLines(plan, target).slice(1).join(' ') };
  if (!plan.changed) return { state: 'clean', ...info };
  const refusedBy = closed.filter((p) => String(p.headRefName).startsWith(prefix) && !p.mergedAt)
    .find((p) => deps.git(['ls-remote', '--exit-code', '--heads', 'origin', p.headRefName]).code === 0);
  if (refusedBy) return { state: 'refused', ...info, pr: refusedBy.number, url: refusedBy.url, reason: `roll pull request #${refusedBy.number} for rc.${target} was closed without merging; delete branch ${refusedBy.headRefName} to allow a new one` };
  // 4. Commit without a work tree (the checkout is not touched): blobs, a private index, commit-tree, push. Same tip, same branch name, so a
  //    run cut off after the push finds its branch and only opens the pull request.
  const branch = `${prefix}${tip.slice(0, 7)}`;
  const exists = deps.git(['ls-remote', '--exit-code', '--heads', 'origin', branch]);
  if (exists.code !== 0 && exists.code !== 2) return { state: 'failed', ...info, reason: 'git ls-remote failed' };
  if (exists.code === 2) {
    const dir = deps.tmp();
    try {
      const write = (name, text) => { const f = path.join(dir, name); fs.writeFileSync(f, text); const r = deps.git(['hash-object', '-w', '--', f]); return r.code === 0 ? r.out.trim() : null; };
      const bb = write('backlog', plan.backlogText), sb = write('scope', scopeJson(plan.scope));
      if (!bb || !sb) return { state: 'failed', ...info, reason: 'git hash-object failed' };
      const env = { GIT_INDEX_FILE: path.join(dir, 'index') };
      if (deps.git(['read-tree', tip], { env }).code !== 0) return { state: 'failed', ...info, reason: 'git read-tree failed' };
      if (deps.git(['update-index', '--cacheinfo', `100644,${bb},${BACKLOG}`, '--cacheinfo', `100644,${sb},${SCOPE}`], { env }).code !== 0) return { state: 'failed', ...info, reason: 'git update-index failed' };
      const tree = deps.git(['write-tree'], { env });
      if (tree.code !== 0) return { state: 'failed', ...info, reason: 'git write-tree failed' };
      const msg = [`Roll rc.${target} scope forward: ${plan.moves.length} unfinished item(s) to rc.${target + 1}`, '', ...summaryLines(plan, target), '',
        `Roll-Date: ${date}`, '', `Made by tools/release/rc-roll.mjs under the rolling rc policy ${ROLLING_POLICY_ID} (no AI). Nothing is dropped; priorities, history and requirements are unchanged.`].join('\n');
      const commit = deps.git(['commit-tree', tree.out.trim(), '-p', tip, '-m', msg]);
      if (commit.code !== 0) return { state: 'failed', ...info, reason: 'git commit-tree failed' };
      const push = deps.git(['push', 'origin', `${commit.out.trim()}:refs/heads/${branch}`]);
      if (push.code !== 0) return { state: 'failed', ...info, reason: `git push of ${branch} failed: ${push.err.slice(0, 200)}` };
    } finally { fs.rmSync(dir, { recursive: true, force: true }); }
  }
  const body = [`## What and why`, `The rc.${target} freeze carries unfinished items forward to rc.${target + 1} (owner standing policy ${ROLLING_POLICY_ID}, 20 Dec 2026).`,
    'Only `docs/BACKLOG.md` (rc tag, `Moved:` and the delegation id) and `docs/requirements/rc-scope.json` (rc entry, deferrals) change. Nothing is dropped.', '',
    ...summaryLines(plan, target).map((l) => `- ${l}`), '', 'Made by `tools/release/rc-roll.mjs ensure` (no AI). The required checks of develop decide; the rc slot merges it when they pass.'].join('\n');
  const pr = deps.gh(['pr', 'create', '--repo', repo, '--base', base, '--head', branch, '--title', `Release scope: carry unfinished rc.${target} items forward to rc.${target + 1}`, '--body', body]);
  if (pr.code !== 0) return { state: 'failed', ...info, branch, reason: `branch ${branch} pushed but the pull request could not be opened: ${(pr.err || pr.out).slice(0, 200)}` };
  const url = pr.out.trim().split('\n').at(-1);
  const number = Number(/\/pull\/(\d+)/.exec(url)?.[1]);
  if (!waitMs || !number) return { state: 'opened', ...info, branch, url, pr: number || null };
  const settled = settle(deps, { repo, pr: { number, url, headRefName: branch, createdAt: deps.now().toISOString() }, waitMs, now0, base });
  return { ...info, branch, ...settled, state: settled.state === 'waiting' ? 'opened' : settled.state };
}

export function mergeGreen(opts, deps) {
  const open = ghJson(deps.gh(['pr', 'list', '--repo', opts.repo, '--state', 'open', '--base', opts.base, '--head', opts.head, '--json', 'number,headRefName,createdAt,url']));
  if (!Array.isArray(open)) return { state: 'failed', reason: 'gh pr list failed' };
  const pr = open.find((p) => p.headRefName === opts.head);
  if (!pr) return { state: 'none', head: opts.head };
  return { head: opts.head, ...settle(deps, { repo: opts.repo, pr, waitMs: Math.max(0, opts.waitMinutes ?? 0) * 60_000, now0: deps.now(), base: opts.base }) };
}

// ---- command line -------------------------------------------------------------------------------------------------------------

const FLAGS = {
  plan: ['--target', '--backlog', '--scope', '--base-backlog', '--date'],
  apply: ['--target', '--backlog', '--scope', '--date'],
  ensure: ['--target', '--repo', '--base', '--wait-minutes', '--date'],
  'merge-green': ['--head', '--repo', '--base', '--wait-minutes'],
};
const HEAD_OK = /^(?:whatsnew\/\d+\.\d+\.\d+(?:-rc\.\d+)?|auto-roll\/rc\.\d+-[0-9a-f]{7})$/;
export function parseArgs(argv) {
  const [verb, ...rest] = argv;
  if (!FLAGS[verb]) throw new Usage(`unknown command ${JSON.stringify(verb ?? '')}; one of ${Object.keys(FLAGS).join(', ')}`);
  const o = { verb };
  for (let i = 0; i < rest.length; i++) {
    const f = rest[i];
    if (f === '--json' && verb === 'plan') { o.json = true; continue; }
    if (!FLAGS[verb].includes(f)) throw new Usage(`${verb}: ${JSON.stringify(f)} is not accepted`);
    if (Object.hasOwn(o, f)) throw new Usage(`${f} given twice`);
    const v = rest[++i];
    if (v === undefined || v.startsWith('--')) throw new Usage(`${f} needs a value`);
    o[f] = v;
  }
  const target = /^\d{1,5}$/.test(o['--target'] ?? '') ? Number(o['--target']) : NaN;
  if (verb === 'merge-green') { if (!HEAD_OK.test(o['--head'] ?? '')) throw new Usage('--head must be whatsnew/<version> or auto-roll/rc.<N>-<sha7>'); }
  else if (!(target > 0)) throw new Usage('--target <N> is required (the rc being frozen)');
  const repo = o['--repo'] ?? 'abhinavjp/unravis';
  if (!/^[A-Za-z0-9-]{1,39}\/[A-Za-z0-9._-]{1,100}$/.test(repo)) throw new Usage('--repo must be owner/name');
  const base = o['--base'] ?? 'develop';
  if (!/^[A-Za-z0-9._/-]{1,100}$/.test(base) || base.includes('..')) throw new Usage('--base must be a branch name');
  const wait = o['--wait-minutes'] === undefined ? 0 : Number(o['--wait-minutes']);
  if (!Number.isInteger(wait) || wait < 0 || wait > 120) throw new Usage('--wait-minutes must be 0 to 120');
  const date = o['--date'] ?? new Date().toISOString().slice(0, 10);
  return { verb, target, head: o['--head'], repo, base, waitMinutes: wait, date, json: Boolean(o.json), backlog: o['--backlog'] ?? BACKLOG, scope: o['--scope'] ?? SCOPE, baseBacklog: o['--base-backlog'] };
}

export function main(argv = process.argv.slice(2), deps = null, log = (l) => process.stdout.write(`${l}\n`)) {
  let o;
  try { o = parseArgs(argv); } catch (e) { if (e instanceof Usage) { process.stderr.write(`rc-roll: ${e.message}\n`); return 2; } throw e; }
  try {
    if (o.verb === 'merge-green') {
      const r = mergeGreen(o, deps ?? realDeps());
      log(JSON.stringify(r));
      return ['merged', 'waiting', 'none'].includes(r.state) ? 0 : 1;
    }
    if (o.verb === 'ensure') {
      const r = ensure(o, deps ?? realDeps());
      log(JSON.stringify(r));
      return ['clean', 'opened', 'waiting', 'merged'].includes(r.state) ? 0 : 1;
    }
    const backlogText = fs.readFileSync(o.backlog, 'utf8');
    const scope = JSON.parse(fs.readFileSync(o.scope, 'utf8'));
    const baseText = o.baseBacklog ? fs.readFileSync(o.baseBacklog, 'utf8') : null;
    const plan = planRoll({ backlogText, scope, target: o.target, date: o.date, baseText });
    if (o.verb === 'apply' && plan.changed) { fs.writeFileSync(o.backlog, plan.backlogText); fs.writeFileSync(o.scope, scopeJson(plan.scope)); }
    if (o.json) log(JSON.stringify({ changed: plan.changed, declared: plan.declared, moves: plan.moves, blockers: plan.blockers, uneditable: plan.uneditable, self: plan.self }, null, 1));
    else for (const l of [...summaryLines(plan, o.target), ...(plan.self.ok ? ['release scope after the roll: ok'] : plan.self.errors.map((e) => `after the roll: ${e}`))]) log(l);
    return plan.uneditable.length || plan.blockers.length ? 1 : 0;
  } catch (e) { process.stderr.write(`rc-roll: ${e.message}\n`); return 2; }
}

if (process.argv[1] && path.resolve(process.argv[1]) === self) process.exitCode = main();
