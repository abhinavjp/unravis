// Release gate: an rc may not silently drop what it was promised. Run:
//   node tools/release/check-release-scope.mjs --target <N|0.1.0-rc.91|v0.1.0-rc.91> [--backlog docs/BACKLOG.md]
//     [--base-backlog <file> | --base-ref <git ref>] [--ref <git ref for the current backlog>] [--git-evidence [--evidence-ref <ref>]]
//   (exit 0 ok, 1 errors, 2 usage or cannot judge, for example a ref that cannot be read)
//
// A backlog item tagged rc.M is promised to rc.M. At promotion to rc.N every item with M <= N is either merged
// ([x] or "Merged: <PR>") or visibly moved to a later rc (new rc.K tag, K > N, plus "Moved: rc.M -> rc.K; <reason>").
// Rule B (with a base backlog, the one of the previous release): an item that was promised and open there may not vanish,
// be retagged later or be dropped [~] without a reason; a Must or owner ask also needs "Owner-ack: YYYY-MM-DD".
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseScopeItems } from './backlog-parser.mjs';

export const OWNER_DELEGATION_ID = 'cmsg_0154i2a1DFEjyop1DCimMhQM1odxLWgC1WBjGmf9zjNvP1';
// Owner standing policy, 20 Dec 2026: at each freeze unfinished non-blocker items roll forward by themselves (tools/release/rc-roll.mjs).
// Same authority as the delegation above and the same limits: never a designated blocker, never a drop.
export const ROLLING_POLICY_ID = 'cmsg_01VVUHoHEyyvssnDwyqE3iAcXGq5JjWTvBHaZh9UN3JqNT';
export const DELEGATION_IDS = new Set([OWNER_DELEGATION_ID, ROLLING_POLICY_ID]);

export function scopeItems(text) {
  return parseScopeItems(text);
}

/** The reason of a move: text after ";" or after "->", at least 10 characters. */
function reasonOf(text, allowWhole) {
  const t = String(text || '').trim();
  const semi = t.indexOf(';');
  if (semi >= 0) return t.slice(semi + 1).trim().length >= 10;
  const arrow = t.indexOf('->');
  // Without ";" the reason follows the target ("rc.91 -> rc.92 blocked on the vendor"): the target itself is not a reason.
  if (arrow >= 0) return t.slice(arrow + 2).replace(/^\s*(?:rc\.\d+|none)[\s:,.-]*/i, '').trim().length >= 10;
  return allowWhole && t.length >= 10;
}

const byId = (a, b) => (a < b ? -1 : a > b ? 1 : 0);

function collectBlockerIds(scopeData) {
  const ids = new Set();
  if (!scopeData || typeof scopeData !== 'object') return ids;
  for (const entry of Object.values(scopeData)) {
    if (!entry || typeof entry !== 'object') continue;
    for (const list of [entry.items, entry.deferrals]) {
      if (!Array.isArray(list)) continue;
      for (const item of list) {
        if (item?.blocker === true && item.id) ids.add(item.id);
      }
    }
  }
  return ids;
}

const hasAckDate = (it) => /\d{4}-\d{2}-\d{2}/.test(it?.ownerAck ?? '');
const hasAckCmsg = (it) => /\bcmsg_[A-Za-z0-9]+\b/.test(it?.ownerAck ?? '');

export function checkReleaseScope({ backlogText, baseText = null, target, scopeData = null }) {
  const errors = [];
  const warnings = [];
  const notes = [];
  const items = scopeItems(backlogText);
  const now = new Map();
  for (const it of items) if (!now.has(it.id)) now.set(it.id, it);
  const scopeBlockers = collectBlockerIds(scopeData);
  const isBlocker = (it, baseIt = null) => Boolean(it?.blocker || baseIt?.blocker || scopeBlockers.has(it?.id ?? baseIt?.id));

  // Rule A
  const ruleA = [];
  for (const it of items) {
    if (it.rc === null || it.rc > target || it.merged || it.dropped) continue;
    ruleA.push([it.id, `${it.id} is promised to rc.${it.rc} and is not merged. Merge it (tick it or add "Merged: <PR>"), or move it: change its tag to a later rc.K (K > ${target}) and add "Moved: rc.${it.rc} -> rc.K; <reason>"`]);
  }
  ruleA.sort((a, b) => byId(a[0], b[0]));
  for (const [, msg] of ruleA) errors.push(msg);

  // Validate Owner-Delegation, blocker move authority, and repeat-move limits.
  const delegationFailed = new Set();
  for (const it of items) {
    if (it.ownerDelegation && !DELEGATION_IDS.has(it.ownerDelegation)) {
      delegationFailed.add(it.id);
      errors.push(`${it.id} has invalid Owner-Delegation "${it.ownerDelegation}" (expected ${[...DELEGATION_IDS].join(' or ')})`);
      continue;
    }
    const blocker = isBlocker(it);
    if (blocker && it.moved && !hasAckCmsg(it)) {
      delegationFailed.add(it.id);
      if (it.ownerDelegation) {
        errors.push(`${it.id} is a release blocker and cannot be moved with Owner-Delegation alone; only nachi can move it (requires Owner-ack with a cmsg_ id)`);
      } else if (baseText === null || baseText === undefined) {
        errors.push(`${it.id} is a release blocker and was moved without Owner-ack containing a cmsg_ id; only nachi can move it`);
      }
      continue;
    }
    if (DELEGATION_IDS.has(it.ownerDelegation) && !hasAckDate(it)) {
      if (it.movedCount >= 3) {
        warnings.push(`REPEAT-DEFER ${it.id}: moved ${it.movedCount} times under Owner-Delegation (goes first in the next cycle)`);
      } else if (it.movedCount === 2) {
        warnings.push(`REPEAT-DEFER ${it.id}: moved twice under Owner-Delegation (goes first in the next cycle)`);
      }
    }
  }

  // Rule B
  let movedOk = 0;
  const ruleB = [];
  if (baseText !== null && baseText !== undefined) {
    const seen = new Set();
    for (const b of scopeItems(baseText)) {
      if (seen.has(b.id)) continue;
      seen.add(b.id);
      if (b.rc === null || b.rc > target || b.merged) continue;
      const c = now.get(b.id);
      if (!c) { ruleB.push([b.id, `${b.id} was promised to rc.${b.rc} and has been removed from the backlog. Keep it, tag it with a later rc and say why ("Moved: rc.${b.rc} -> rc.K; <reason>")`]); continue; }
      if (c.merged) continue;
      const leaves = c.rc === null || c.rc > target || c.dropped;
      if (!leaves) continue; // still promised and open: rule A speaks
      const probs = [];
      const viaMoved = c.moved !== '';
      const text = viaMoved ? c.moved : c.dropReason;
      if (!text) probs.push(c.dropped ? 'is dropped without "Dropped: <reason>" (or "Moved: rc.M -> rc.K; <reason>")' : `was moved without "Moved: rc.${b.rc} -> rc.K; <reason>"`);
      else {
        const rcRe = new RegExp(`rc\\.${b.rc}(?!\\d)`);
        if (viaMoved && !c.movedList.some((m) => rcRe.test(m))) probs.push(`has a Moved: field that does not name the promised rc.${b.rc}`);
        if (viaMoved ? !c.movedList.some((m) => reasonOf(m, false)) : !reasonOf(text, true)) probs.push('has no reason of at least 10 characters (after ";" or "->")');
      }
      const blocker = isBlocker(c, b);
      if (blocker) {
        if (!(hasAckDate(c) && hasAckCmsg(c)) && !delegationFailed.has(b.id)) {
          probs.push('is a release blocker; only nachi can move it (needs Owner-ack: YYYY-MM-DD (cmsg_...))');
        }
      } else if (c.must || c.ownerAsk || b.must || b.ownerAsk) {
        const ackOk = hasAckDate(c);
        const delOk = viaMoved && DELEGATION_IDS.has(c.ownerDelegation) && !delegationFailed.has(b.id);
        if (!ackOk && !delOk && !delegationFailed.has(b.id)) {
          probs.push('needs Owner-ack: <date> (descoping a Must or an owner ask is the owner\'s call)');
        }
      }
      if (probs.length) ruleB.push([b.id, `${b.id} was promised to rc.${b.rc} and ${c.dropped ? 'dropped' : 'moved'} silently: ${probs.join('; ')}`]);
      else if (!delegationFailed.has(b.id)) movedOk++;
    }
    ruleB.sort((a, b) => byId(a[0], b[0]));
    for (const [, msg] of ruleB) errors.push(msg);
  } else {
    movedOk = items.filter((it) => !it.merged && it.moved && (it.rc === null || it.rc > target)).length;
  }

  const mergedN = items.filter((it) => it.rc !== null && it.rc <= target && it.merged).length;
  notes.push(`scope rc.${target}: ${mergedN} promised items merged, ${movedOk} moved with reasons`);
  return { ok: errors.length === 0, errors, warnings, notes };
}

/** "91", "0.1.0-rc.91", "v0.1.0-rc.91" -> 91; null for a stable version or anything else. */
export function parseTarget(v) {
  const s = String(v ?? '').trim();
  const m = /^\d+$/.exec(s) || /^v?\d+\.\d+\.\d+-rc\.(\d+)$/.exec(s);
  if (!m) return null;
  const n = Number(m[1] ?? m[0]);
  return Number.isInteger(n) && n > 0 ? n : null;
}

function gitShow(ref, file) {
  return execFileSync('git', ['show', `${ref}:${file}`], { windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'], maxBuffer: 64 * 1024 * 1024 });
}

function main() {
  const here = path.dirname(fileURLToPath(import.meta.url));
  const root = path.resolve(here, '..', '..');
  const a = process.argv.slice(2);
  const opt = (n) => { const i = a.indexOf(n); return i >= 0 ? a[i + 1] : undefined; };
  const usage = (msg) => { console.error(`release scope: ${msg}`); process.exit(2); };
  if (a.indexOf('--target') < 0) usage('--target <N|0.1.0-rc.N> is required');
  const target = parseTarget(opt('--target'));
  if (target === null) usage(`--target "${opt('--target')}" is not a release candidate (use N, 0.1.0-rc.N or v0.1.0-rc.N)`);
  if (opt('--base-backlog') !== undefined && opt('--base-ref') !== undefined) usage('use --base-backlog or --base-ref, not both');
  const rel = 'docs/BACKLOG.md';
  let backlogText; let baseText = null; let scopeData = null;
  try {
    const ref = opt('--ref');
    backlogText = ref ? gitShow(ref, rel) : fs.readFileSync(opt('--backlog') || path.join(root, rel), 'utf8');
    if (opt('--base-backlog') !== undefined) baseText = fs.readFileSync(opt('--base-backlog'), 'utf8');
    else if (opt('--base-ref') !== undefined) baseText = gitShow(opt('--base-ref'), rel);
    const scopeArg = opt('--scope');
    const defaultScope = path.join(root, 'docs', 'requirements', 'rc-scope.json');
    if (scopeArg !== undefined) scopeData = JSON.parse(fs.readFileSync(scopeArg, 'utf8'));
    else if (fs.existsSync(defaultScope)) scopeData = JSON.parse(fs.readFileSync(defaultScope, 'utf8'));
  } catch (e) {
    usage(`cannot judge: ${String((e && e.stderr) || e.message || e).trim()}`);
  }
  const res = checkReleaseScope({ backlogText, baseText, target, scopeData });
  for (const n of res.notes) console.log(`note: ${n}`);
  for (const w of res.warnings) console.warn(`WARNING: ${w}`);
  // --git-evidence: say how many non-merge commits on HEAD (or --evidence-ref) mention each item, to help sort "built, waiting for a live check" from "never started".
  const evRef = opt('--evidence-ref') || 'HEAD';
  const commits = (id) => {
    try { return execFileSync('git', ['log', evRef, '--oneline', '-i', '--no-merges', `--grep=${id}\\b`], { windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).split('\n').filter(Boolean).length; } catch { return null; }
  };
  for (const e of res.errors) {
    const id = /^([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+)/.exec(e)?.[1];
    const n = a.includes('--git-evidence') && id ? commits(id) : null;
    console.error(`ERROR: ${e}${n === null ? '' : ` [${n} commit(s) mention ${id}]`}`);
  }
  process.exit(res.ok ? 0 : 1);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
