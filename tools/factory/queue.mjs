// Ready work in priority order: open work items first, then the backlog items that can be built now.
// Usage: node tools/factory/queue.mjs [--json] [--limit <n>] [--root <dir>] [--section <substring>]
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { parseBacklog } from '../completeness/lib/backlog.mjs';
import { rcOf } from '../release/backlog-parser.mjs';
import { classify, isDeferred } from './lib/priority.mjs';
import { FactoryError, findRoot, parseArgs, requireValid } from './lib/cli-util.mjs';
import { isDone, readClosed } from './lib/derived-done.mjs';
import { readReservations, reservedIds } from './lib/reservations.mjs';
import { heldIds } from './lib/claims.mjs';
import { handRecordedGates, listItems, readState, unmetGates } from './lib/state.mjs';

const ID = '[A-Z][A-Z0-9]*-\\d+[a-z]?';
const DEPS = new RegExp(
  `\\b(?:depends\\s+on|after|blocked\\s+by|needs|requires)\\b[\\s:]*(${ID}(?:\\s*(?:,|\\band\\b|&)\\s*(?:and\\s+)?${ID})*)`, 'gi');
const SECTION_SKIP = /deferred|awaiting|waits for the owner|owner[’']s go/i;
const VERIFY = /awaiting (the )?(live check|owner)|demo-only-verified|\(built [^)]*(live|owner)|built in rc\d+|\bbuilt \d{4}-\d\d-\d\d/i;
const VERIFY_CAP = 10;

const flat = (text) => text.replace(/\s+/g, ' ').trim();
const trim = (text, max = 100) => { const t = flat(text); return t.length > max ? t.slice(0, max - 3) + '...' : t; };

// Ids named after "depends on", "after", "blocked by", "needs", "requires".
export function parseDependencies(body = '') {
  const found = [];
  for (const match of body.matchAll(DEPS)) {
    for (const id of match[1].match(new RegExp(ID, 'gi')) ?? []) {
      const upper = id.toUpperCase();
      if (!found.includes(upper)) found.push(upper);
    }
  }
  return found;
}

function sectionRank(section) {
  if (/planned now/i.test(section)) return 0;
  if (/owner ask|owner wants/i.test(section)) return 1;
  return 2;
}

function tagOf(body) {
  const match = /\[(P[0-3])\]|(?<![\w-])(P[0-3]):/.exec(body);
  return match ? (match[1] ?? match[2]) : null;
}

function workItems(states, closed) {
  const rows = [];
  for (const state of states) {
    if (isDone(state, closed)) continue;
    const blockers = state.blockers.filter((b) => b.resolvedAt === null).map(({ id, text }) => ({ id, text }));
    const unmet = unmetGates(state);
    rows.push({
      item: state.item, stage: state.stage, state: blockers.length ? 'blocked' : 'active',
      next: unmet[0] ?? null, blockers, at: state.stages[state.stage].updatedAt,
      handRecorded: handRecordedGates(state),
    });
  }
  // Blocked first, then stale first.
  rows.sort((a, b) => (a.state === b.state ? 0 : a.state === 'blocked' ? -1 : 1) || (a.at < b.at ? -1 : a.at > b.at ? 1 : 0));
  return rows.map(({ at, ...row }) => row);
}

// Backlog starvation (owner, 20 Dec 2026: rolling rc must speed up Must-have completion, not hide its postponement). Every Moved: on an
// item is one deferral; the rc it was first promised to is its age, and neither is ever reset by a move (tools/release/rc-roll.mjs appends).
export function deferralOf(body = '') {
  const moves = [...String(body).matchAll(/\bMoved:\s*rc\.(\d+)\s*->\s*rc\.(\d+)/gi)];
  const tags = /^\s*\[([^\]]*)\]/.exec(String(body))?.[1] ?? '';
  return { must: /(?:^|[\s,])Must\b/.test(tags), moved: moves.length, originalRc: moves.length ? Number(moves[0][1]) : rcOf(body), rc: rcOf(body) };
}

// Order of the ready list (owner, 23 Dec 2026): the product tier from lib/priority.mjs first, then the order of the backlog file. How often
// an item was postponed only settles a tie, so it can no longer pass a more valuable item. An item that a more urgent one waits for has
// already taken that tier there. An item its own text defers is not ready: it waits for the owner.
const starveKey = (d) => [-d.moved, d.originalRc ?? Infinity];

// Pure: backlog text and loaded states in, queue out.
export function buildQueue({ backlogText = '', items = [], limit = 15, section, closed, reserved = new Map(), map } = {}) {
  const parsed = parseBacklog(backlogText ?? '');
  const tiers = classify(parsed, { text: backlogText ?? '', dependsOn: parseDependencies, ...(map ? { map } : {}) });
  const ticked = new Set(parsed.filter((i) => i.ticked).map((i) => i.id));
  const order = new Map();
  parsed.forEach((i) => { if (!order.has(i.section)) order.set(i.section, order.size); });

  const verify = parsed
    .filter((i) => VERIFY.test(i.body) && !i.verified)
    .map((i) => ({ id: i.id, tier: tiers.get(i.id).tier, body: flat(i.body) }))
    .sort((a, b) => a.tier - b.tier);

  const known = new Set(parsed.map((i) => i.id));
  // Every open Must that was deferred at least once, eligible or not, with what it waits for.
  const starving = parsed
    .filter((i) => !i.ticked && !SECTION_SKIP.test(i.section))
    .map((i) => ({ i, d: deferralOf(i.body) }))
    .filter(({ d }) => d.must && d.moved >= 1)
    .map(({ i, d }) => ({ id: i.id, moved: d.moved, originalRc: d.originalRc, rc: d.rc, reserved: reserved.has(i.id) && !reserved.get(i.id)?.claimed, claimed: Boolean(reserved.get(i.id)?.claimed),
      waitsFor: parseDependencies(i.body).filter((dep) => dep !== i.id && !ticked.has(dep)) }))
    .sort((a, b) => starveKey(a)[0] - starveKey(b)[0] || starveKey(a)[1] - starveKey(b)[1] || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  const starvingIds = new Map(starving.map((s) => [s.id, s]));
  const ready = parsed
    .filter((i) => !reserved.has(i.id))
    .filter((i) => !i.ticked && !SECTION_SKIP.test(i.section) && !VERIFY.test(i.body) && !isDeferred(i.body))
    .filter((i) => !section || i.section.toLowerCase().includes(section.toLowerCase()))
    .filter((i) => parseDependencies(i.body).every((dep) => dep === i.id || ticked.has(dep)))
    .map((i, index) => ({ i, index, tag: tagOf(i.body), ...tiers.get(i.id), key: starveKey(starvingIds.get(i.id) ?? { moved: 0 }) }))
    .sort((a, b) => a.tier - b.tier
      || sectionRank(a.i.section) - sectionRank(b.i.section)
      || order.get(a.i.section) - order.get(b.i.section)
      || (a.tag ? +a.tag[1] : 4) - (b.tag ? +b.tag[1] : 4)
      || a.key[0] - b.key[0] || (a.key[1] === b.key[1] ? 0 : a.key[1] - b.key[1])
      || a.index - b.index)
    .map(({ i, tag, tier, why }) => ({ id: i.id, tier, section: i.section, body: flat(i.body), priority: tag, ...(why ? { why } : {}) }));

  const rows = workItems(items, closed);
  return {
    generatedAt: new Date().toISOString(),
    workItems: rows,
    ready: ready.slice(0, limit),
    verify: verify.slice(0, VERIFY_CAP),
    starving,
    counts: { ready: ready.length, workItems: rows.length, verify: verify.length, starving: starving.length,
      tiers: Object.fromEntries([1, 2, 3].map((t) => [t, ready.filter((r) => r.tier === t).length])) },
  };
}

export function formatText(queue, { limit = 15, note = '' } = {}) {
  const lines = [`Work items (${queue.workItems.length} open)`];
  for (const w of queue.workItems) {
    const detail = w.state === 'blocked'
      ? `stage ${w.stage}: ` + w.blockers.map((b) => `open blocker ${b.id}: ${trim(b.text, 80)}`).join('; ')
      : `stage ${w.stage}, next gate: ${w.next ?? 'advance'}`;
    const manual = (w.handRecorded ?? []).map(({ name }) => `${name} (hand-recorded)`).join(', ');
    lines.push(`  ${w.state.padEnd(9)} ${w.item}  ${detail}${manual ? `; ${manual}` : ''}`);
  }
  if (note) lines.push(note);
  lines.push(`Ready backlog (top ${Math.min(limit, queue.counts.ready)} of ${queue.counts.ready}; tier 1: ${queue.counts.tiers[1]}, tier 2: ${queue.counts.tiers[2]}, tier 3: ${queue.counts.tiers[3]})`);
  for (const r of queue.ready) lines.push(`  ${r.tier}  ${r.id}  [${r.section}]  ${r.why ? `(${r.why}) ` : ''}${trim(r.body)}`);
  const held = (queue.starving ?? []).filter((s) => s.waitsFor.length || s.reserved || s.claimed);
  if (held.length) {
    lines.push(`Must-haves moved before that cannot start yet (${held.length})`);
    for (const s of held.slice(0, 10)) lines.push(`  ${s.id}  moved ${s.moved}x since rc.${s.originalRc}; ${s.reserved ? 'reserved by another workstream' : s.claimed ? 'claimed: see factory claim list' : `waits for ${s.waitsFor.join(', ')}`}`);
  }
  lines.push(`Needs a live check (${queue.counts.verify})`);
  for (const v of queue.verify) lines.push(`  ${v.tier}  ${v.id}  ${trim(v.body)}`);
  return lines.join('\n') + '\n';
}

function resolveRoot(explicit) {
  if (explicit !== undefined || process.env.FACTORY_ROOT !== undefined) return findRoot(explicit);
  try { return findRoot(); } catch { return process.cwd(); }
}

export function main(argv = process.argv.slice(2), out = (s) => process.stdout.write(s), { closedPath } = {}) {
  try {
    const { values } = parseArgs(argv, { json: 'flag', limit: 'value', section: 'value' }, [0]);
    const limit = values.limit === undefined ? 15 : Number(values.limit);
    requireValid(Number.isInteger(limit) && limit >= 1, `Invalid --limit: ${values.limit}`);
    const root = resolveRoot(values.root);
    const file = path.join(root, 'docs', 'BACKLOG.md');
    const hasBacklog = fs.existsSync(file);
    const backlogText = hasBacklog ? fs.readFileSync(file, 'utf8') : '';
    const items = [];
    for (const name of listItems(root)) {
      try { items.push(readState(root, name)); } catch (error) { process.stderr.write(`skipped ${name}: ${error.message}\n`); }
    }
    const queue = buildQueue({ backlogText, items, limit, section: values.section, closed: readClosed(closedPath), reserved: heldIds(root, reservedIds(readReservations(root))) });
    out(values.json ? JSON.stringify(queue, null, 2) + '\n'
      : formatText(queue, { limit, note: hasBacklog ? '' : 'Backlog: docs/BACKLOG.md not found' }));
    return 0;
  } catch (error) {
    if (!(error instanceof FactoryError)) throw error;
    process.stderr.write(error.message + '\n');
    return 2;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exitCode = main();
