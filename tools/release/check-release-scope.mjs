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
import { fieldsOf, tagsOf } from '../ci/check-backlog-reach.mjs';

const ITEM = /^(\s*)- \[([ xX~])\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)(.*)$/;
const NEXT_FIELD = '(?:Merged|Moved|Dropped|Owner-ack|Group|Path|Test|Flag)';

/** Value of a field that may contain ";" (a Moved reason): up to the next known field or the end of the item. */
function longField(body, name) {
  const re = new RegExp(`(?:^|[\\s;(])${name}:[ \\t]+(.*?)(?=;\\s*${NEXT_FIELD}:|$)`);
  const m = re.exec(body);
  return m ? m[1].trim().replace(/[.\s]+$/, '') : '';
}

export function scopeItems(text) {
  const raw = [];
  let fenced = false;
  let cur = null;
  String(text).split(/\r?\n/).forEach((line, i) => {
    if (/^\s*```/.test(line)) { fenced = !fenced; cur = null; return; }
    if (fenced) return;
    const m = ITEM.exec(line);
    if (m) { cur = { id: m[3], mark: m[2].toLowerCase(), line: i + 1, body: m[4] }; raw.push(cur); return; }
    if (cur && /^\s+\S/.test(line)) cur.body += ' ' + line.trim(); else cur = null;
  });
  return raw.map((it) => {
    const tags = tagsOf(it.body);
    const f = fieldsOf(it.body);
    const rcTag = tags.map((t) => /(?:^|[\s(])rc\.(\d+)(?!\d)/.exec(t)).find(Boolean);
    return {
      id: it.id, line: it.line, mark: it.mark,
      merged: it.mark === 'x' || Boolean(f.Merged),
      dropped: it.mark === '~',
      rc: rcTag ? Number(rcTag[1]) : null,
      must: tags.includes('must'),
      ownerAsk: tags.some((t) => t.startsWith('owner ask')),
      moved: longField(it.body, 'Moved'),
      dropReason: longField(it.body, 'Dropped'),
      ownerAck: longField(it.body, 'Owner-ack'),
    };
  });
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

export function checkReleaseScope({ backlogText, baseText = null, target }) {
  const errors = [];
  const notes = [];
  const items = scopeItems(backlogText);
  const now = new Map();
  for (const it of items) if (!now.has(it.id)) now.set(it.id, it);

  // Rule A
  const ruleA = [];
  for (const it of items) {
    if (it.rc === null || it.rc > target || it.merged || it.dropped) continue;
    ruleA.push([it.id, `${it.id} is promised to rc.${it.rc} and is not merged. Merge it (tick it or add "Merged: <PR>"), or move it: change its tag to a later rc.K (K > ${target}) and add "Moved: rc.${it.rc} -> rc.K; <reason>"`]);
  }
  ruleA.sort((a, b) => byId(a[0], b[0]));
  for (const [, msg] of ruleA) errors.push(msg);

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
        if (viaMoved && !new RegExp(`rc\\.${b.rc}(?!\\d)`).test(text)) probs.push(`has a Moved: field that does not name the promised rc.${b.rc}`);
        if (!reasonOf(text, !viaMoved)) probs.push('has no reason of at least 10 characters (after ";" or "->")');
      }
      if ((c.must || c.ownerAsk || b.must || b.ownerAsk) && !/\d{4}-\d{2}-\d{2}/.test(c.ownerAck)) probs.push('needs Owner-ack: <date> (descoping a Must or an owner ask is the owner\'s call)');
      if (probs.length) ruleB.push([b.id, `${b.id} was promised to rc.${b.rc} and ${c.dropped ? 'dropped' : 'moved'} silently: ${probs.join('; ')}`]);
      else movedOk++;
    }
    ruleB.sort((a, b) => byId(a[0], b[0]));
    for (const [, msg] of ruleB) errors.push(msg);
  } else {
    movedOk = items.filter((it) => !it.merged && it.moved && (it.rc === null || it.rc > target)).length;
  }

  const mergedN = items.filter((it) => it.rc !== null && it.rc <= target && it.merged).length;
  notes.push(`scope rc.${target}: ${mergedN} promised items merged, ${movedOk} moved with reasons`);
  return { ok: errors.length === 0, errors, notes };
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
  let backlogText; let baseText = null;
  try {
    const ref = opt('--ref');
    backlogText = ref ? gitShow(ref, rel) : fs.readFileSync(opt('--backlog') || path.join(root, rel), 'utf8');
    if (opt('--base-backlog') !== undefined) baseText = fs.readFileSync(opt('--base-backlog'), 'utf8');
    else if (opt('--base-ref') !== undefined) baseText = gitShow(opt('--base-ref'), rel);
  } catch (e) {
    usage(`cannot judge: ${String((e && e.stderr) || e.message || e).trim()}`);
  }
  const res = checkReleaseScope({ backlogText, baseText, target });
  for (const n of res.notes) console.log(`note: ${n}`);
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
