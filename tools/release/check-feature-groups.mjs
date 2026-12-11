// Release gate for split features. Run: node tools/release/check-feature-groups.mjs [--backlog docs/BACKLOG.md] [--allow tools/release/partial-groups.txt]
//   [--whatsnew <file>]... [--notes <notes.json> --released <version>] [--ref <git sha>] [--today YYYY-MM-DD]
//   (from the repo root; exit 1 when a group is only partly merged, exit 2 when the check itself could not judge, for example a --ref that cannot be read)
//
// A feature that is built in parts (a backend slice, a prototype, a UI) carries "Group: <slug>" on every part in docs/BACKLOG.md.
// A part counts as MERGED when it is ticked [x] or carries "Merged: <PR or rc>" (a backend part is not ticked until the UI that reaches it is, so it says this instead).
// A group is PARTLY MERGED when at least one SHIPPED part is merged and at least one other part (not dropped [~]) is not.
// A merged [prototype], [Docs] or [guard] part is not shipped product (nothing a person could be told about), so prototype-first work
// (prototype ticked, UI still open) is the normal path and never blocks an rc by itself.
// A partly merged group stops a promotion to master, with two ways out:
//   1. finish the UI: tick the missing parts (each with its Path: and Test:, tools/ci/check-backlog-reach.mjs), or
//   2. put the merged backend behind an off-by-default flag: the merged backend parts carry "Flag: off-by-default <name>",
//      <name> exists in the code (string search), and no What's new text still waiting for a release (--whatsnew fragments, and the --notes releases newer than --released)
//      mentions the group or a part id as a whole word, so nothing is announced that a person cannot reach.
// tools/release/partial-groups.txt is a short allowance for a group that is already half merged: "group | reason | YYYY-MM-DD" or "group | reason | awaiting-owner-live-check".
// A dated line stops covering the group on the expiry day. A line with "awaiting-owner-live-check" never expires (the owner ticks items after a live check; do not tick without live data).
// Called by tools/release/Promote-Develop.ps1 (so also by Invoke-RcSlot.ps1) before a promote pull request is made.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { fieldsOf, tagsOf, isNonShipped } from '../ci/check-backlog-reach.mjs';

const ITEM = /^(\s*)- \[([ xX~])\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)(.*)$/;

/** Items with a Group: field. [{id, group, state: 'merged'|'open'|'dropped', backend, flag, line}] */
export function groupItems(text) {
  const items = [];
  let fenced = false;
  let cur = null;
  text.split(/\r?\n/).forEach((line, i) => {
    if (/^\s*```/.test(line)) { fenced = !fenced; cur = null; return; }
    if (fenced) return;
    const m = ITEM.exec(line);
    if (m) { cur = { id: m[3], mark: m[2].toLowerCase(), line: i + 1, body: m[4] }; items.push(cur); return; }
    if (cur && /^\s+\S/.test(line)) cur.body += ' ' + line.trim(); else cur = null;
  });
  const out = [];
  for (const it of items) {
    const f = fieldsOf(it.body);
    if (!f.Group) continue;
    const tags = tagsOf(it.body);
    out.push({
      id: it.id, line: it.line, group: f.Group.trim(),
      state: it.mark === '~' ? 'dropped' : (it.mark === 'x' || f.Merged ? 'merged' : 'open'),
      backend: tags.includes('backend') || tags.includes('backend only'),
      shipped: !isNonShipped(tags),
      flag: f.Flag || '',
    });
  }
  return out;
}

/** "off-by-default <name>" -> name, or '' when the field is not an off-by-default flag. */
export function flagName(value) {
  const m = /^off-by-default[\s:]+`?([A-Za-z0-9_.\-/]+)`?/i.exec(String(value || '').trim());
  return m ? m[1] : '';
}

/** Allowance lines "group | reason | YYYY-MM-DD" or "group | reason | awaiting-owner-live-check" -> [{group, reason, expires}].
 * A dated line expires on its date; "awaiting-owner-live-check" never expires (owner ticks items after a live check; do not tick without live data).
 * Blank lines and # comments are skipped. */
export function parseAllowances(text) {
  const out = [];
  for (const raw of String(text || '').split(/\r?\n/)) {
    const line = raw.replace(/^\s*#.*$/, '').trim();
    if (!line) continue;
    const parts = line.split('|').map((s) => s.trim());
    out.push({ group: parts[0], reason: parts[1] || '', expires: parts[2] || '' });
  }
  return out;
}

/** True when `text` (lower case) contains `token` as a whole word: "a-1" does not match inside "a-10" or "data-1". */
export function mentionsToken(text, token) {
  const esc = String(token).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return new RegExp(`(?<![a-z0-9-])${esc}(?![a-z0-9-])`).test(text);
}

/** Version "0.1.0-rc.78" -> [0,1,0,78]; a stable "0.1.0" ranks above every rc of it. null when it does not parse. */
export function parseVersion(v) {
  const m = /^v?(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$/.exec(String(v || '').trim());
  if (!m) return null;
  return [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? Infinity : Number(m[4])];
}
export function compareVersions(a, b) {
  const x = parseVersion(a); const y = parseVersion(b);
  if (!x || !y) return 0;
  for (let i = 0; i < 4; i++) { if (x[i] !== y[i]) return x[i] < y[i] ? -1 : 1; }
  return 0;
}

/**
 * The text of the releases in notes.json that are NEWER than `released` (the newest version already on master): those are the notes still waiting for a promote.
 * Older releases are history and say nothing about this promote. A version that does not parse is kept (be strict). Without `released` every release counts.
 */
export function pendingNotesText(notesJson, released) {
  let data;
  // Windows PowerShell 5.1 writes a BOM with Set-Content -Encoding utf8; JSON.parse refuses it.
  try { data = typeof notesJson === 'string' ? JSON.parse(notesJson.replace(/^﻿/, '')) : notesJson; } catch { return String(notesJson || ''); }
  const list = Array.isArray(data && data.releases) ? data.releases : [];
  const base = released ? parseVersion(released) : null;
  return list
    .filter((r) => !base || !parseVersion(r && r.version) || compareVersions(r.version, released) > 0)
    .map((r) => JSON.stringify(r))
    .join('\n');
}

/**
 * Pure check.
 *  backlogText, allowances (array from parseAllowances), whatsNewText (all waiting What's new notes joined), today ('YYYY-MM-DD'),
 *  codeHasFlag(name) -> boolean (is the flag or setting in the code).
 * Returns {ok, errors[], notes[]}.
 */
export function checkFeatureGroups({ backlogText, allowances = [], whatsNewText = '', today, codeHasFlag = () => false }) {
  const errors = [];
  const notes = [];
  const day = today || new Date().toISOString().slice(0, 10);
  const groups = new Map();
  for (const it of groupItems(backlogText)) {
    if (!groups.has(it.group)) groups.set(it.group, []);
    groups.get(it.group).push(it);
  }
  const wn = String(whatsNewText || '').toLowerCase();
  for (const [group, parts] of groups) {
    const live = parts.filter((p) => p.state !== 'dropped');
    const merged = live.filter((p) => p.state === 'merged' && p.shipped);
    const open = live.filter((p) => p.state === 'open');
    if (!merged.length || !open.length) continue; // nothing shipped yet (a prototype or a doc does not count), or all of it is: fine
    const missing = open.map((p) => p.id).join(', ');
    const ways = `Two ways out: finish the UI (tick ${missing} with a Path: and a Test:), or put the merged backend behind an off-by-default flag ("Flag: off-by-default <name>" on ${merged.filter((p) => p.backend).map((p) => p.id).join(', ') || merged.map((p) => p.id).join(', ')}, the flag must exist in the code, and no What's new note may mention the group).`;
    const head = `Feature group "${group}" is only partly merged: merged ${merged.map((p) => p.id).join(', ')}; missing ${missing}.`;

    // Way out 2: every merged backend part is behind an off-by-default flag that exists in the code, and nothing announces the group.
    const mergedBackend = merged.filter((p) => p.backend);
    const flagProblems = [];
    if (!mergedBackend.length) flagProblems.push('no merged backend part carries a flag (the merged part is not tagged backend)');
    for (const p of mergedBackend) {
      const name = flagName(p.flag);
      if (!name) flagProblems.push(`${p.id} has no "Flag: off-by-default <name>"`);
      else if (!codeHasFlag(name)) flagProblems.push(`${p.id} names flag "${name}" but it was not found in the code`);
    }
    const ids = [group, ...parts.map((p) => p.id)].map((s) => s.toLowerCase());
    const mentioned = ids.filter((s) => mentionsToken(wn, s));
    if (!flagProblems.length && !mentioned.length) { notes.push(`group "${group}": partly merged but the backend is behind an off-by-default flag and not announced`); continue; }

    // Allowance (dated or awaiting-owner-live-check).
    const al = allowances.find((a) => a.group === group);
    if (al) {
      if (al.expires === 'awaiting-owner-live-check') {
        notes.push(`group "${group}": partly merged on purpose, awaiting the owner's live check (${al.reason})`);
        continue;
      }
      if (!/^\d{4}-\d{2}-\d{2}$/.test(al.expires)) { errors.push(`${head} The allowance line for "${group}" in tools/release/partial-groups.txt has no expiry date (YYYY-MM-DD).`); continue; }
      if (day <= al.expires) { notes.push(`group "${group}": allowed to stay partly merged until ${al.expires} (${al.reason})`); continue; }
      errors.push(`${head} Its allowance in tools/release/partial-groups.txt expired on ${al.expires}. ${ways}`);
      continue;
    }
    const why = [];
    if (flagProblems.length) why.push(`Not behind a flag: ${flagProblems.join('; ')}.`);
    if (mentioned.length) why.push(`A What's new note mentions it (${mentioned.join(', ')}): a person is told about something they cannot reach.`);
    errors.push(`${head} ${why.join(' ')} ${ways}`);
  }
  return { ok: errors.length === 0, errors, notes };
}

/** Is `name` in the code (at `ref` when given, else the working tree)? Throws when the answer cannot be had: a ref that is not available is "cannot judge", not "flag not found". */
export function codeHasFlagFactory(root, ref) {
  const git = (args) => execFileSync('git', args, { windowsHide: true, cwd: root, stdio: ['ignore', 'pipe', 'pipe'] });
  let ready = false;
  const ensureRef = () => {
    if (ready || !ref) return;
    const has = () => { try { git(['cat-file', '-e', ref + '^{commit}']); return true; } catch { return false; } };
    if (!has()) { try { git(['fetch', '--quiet', 'origin', ref]); } catch { /* checked below */ } }
    if (!has()) throw new Error(`cannot read ref ${ref}: it is not in this clone and could not be fetched from origin`);
    ready = true;
  };
  return (name) => {
    ensureRef();
    const args = ref ? ['grep', '-q', '-F', '-e', name, ref, '--', 'internal', 'cmd', 'web/src', 'tools'] : ['grep', '-q', '-F', '-e', name, '--', 'internal', 'cmd', 'web/src', 'tools'];
    try { git(args); return true; } catch (e) {
      if (e && e.status === 1) return false; // git grep: no match
      throw new Error(`git grep for "${name}" failed (exit ${e && e.status}): ${String((e && e.stderr) || e).trim()}`);
    }
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const here = path.dirname(fileURLToPath(import.meta.url));
  const root = path.resolve(here, '..', '..');
  const a = process.argv.slice(2);
  const opt = (n) => { const i = a.indexOf(n); return i >= 0 ? a[i + 1] : undefined; };
  const many = (n) => a.flatMap((x, i) => (x === n ? [a[i + 1]] : []));
  const backlog = opt('--backlog') || path.join(root, 'docs', 'BACKLOG.md');
  const allowFile = opt('--allow') || path.join(here, 'partial-groups.txt');
  const wnFiles = many('--whatsnew');
  const notesFile = opt('--notes');
  const notesText = notesFile && fs.existsSync(notesFile) ? pendingNotesText(fs.readFileSync(notesFile, 'utf8'), opt('--released')) : '';
  let res;
  try {
    res = checkFeatureGroups({
    backlogText: fs.readFileSync(backlog, 'utf8'),
    allowances: parseAllowances(fs.existsSync(allowFile) ? fs.readFileSync(allowFile, 'utf8') : ''),
    whatsNewText: wnFiles.map((f) => (fs.existsSync(f) ? fs.readFileSync(f, 'utf8') : '')).concat(notesText).join('\n'),
    today: opt('--today'),
    codeHasFlag: codeHasFlagFactory(root, opt('--ref')),
    });
  } catch (e) {
    console.error(`feature groups: could not judge: ${e.message}`);
    process.exit(2);
  }
  for (const n of res.notes) console.log(`feature groups: ${n}`);
  if (!res.ok) {
    for (const e of res.errors) console.error(`feature groups: ${e}`);
    process.exit(1);
  }
  console.log(`feature groups ok: no group in ${backlog} is only partly merged (or each is allowed or behind an off-by-default flag)`);
}
