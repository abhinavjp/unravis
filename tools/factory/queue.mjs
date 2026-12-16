// Ready work in priority order: open work items first, then the backlog items that can be built now.
// Usage: node tools/factory/queue.mjs [--json] [--limit <n>] [--root <dir>] [--section <substring>]
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { parseBacklog } from '../completeness/lib/backlog.mjs';
import { FactoryError, findRoot, parseArgs, requireValid } from './lib/cli-util.mjs';
import { isDone, readClosed } from './lib/derived-done.mjs';
import { readReservations, reservedIds } from './lib/reservations.mjs';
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

// Pure: backlog text and loaded states in, queue out.
export function buildQueue({ backlogText = '', items = [], limit = 15, section, closed, reserved = new Map() } = {}) {
  const parsed = parseBacklog(backlogText ?? '');
  const ticked = new Set(parsed.filter((i) => i.ticked).map((i) => i.id));
  const order = new Map();
  parsed.forEach((i) => { if (!order.has(i.section)) order.set(i.section, order.size); });

  const verify = parsed
    .filter((i) => VERIFY.test(i.body) && !i.verified)
    .map((i) => ({ id: i.id, body: flat(i.body) }));

  const ready = parsed
    .filter((i) => !reserved.has(i.id))
    .filter((i) => !i.ticked && !SECTION_SKIP.test(i.section) && !VERIFY.test(i.body))
    .filter((i) => !section || i.section.toLowerCase().includes(section.toLowerCase()))
    .filter((i) => parseDependencies(i.body).every((dep) => dep === i.id || ticked.has(dep)))
    .map((i, index) => ({ i, index, tag: tagOf(i.body) }))
    .sort((a, b) => sectionRank(a.i.section) - sectionRank(b.i.section)
      || order.get(a.i.section) - order.get(b.i.section)
      || (a.tag ? +a.tag[1] : 4) - (b.tag ? +b.tag[1] : 4)
      || a.index - b.index)
    .map(({ i, tag }) => ({ id: i.id, section: i.section, body: flat(i.body), priority: tag }));

  const rows = workItems(items, closed);
  return {
    generatedAt: new Date().toISOString(),
    workItems: rows,
    ready: ready.slice(0, limit),
    verify: verify.slice(0, VERIFY_CAP),
    counts: { ready: ready.length, workItems: rows.length, verify: verify.length },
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
  lines.push(`Ready backlog (top ${Math.min(limit, queue.counts.ready)} of ${queue.counts.ready})`);
  for (const r of queue.ready) lines.push(`  ${r.id}  [${r.section}]  ${trim(r.body)}`);
  lines.push(`Needs a live check (${queue.counts.verify})`);
  for (const v of queue.verify) lines.push(`  ${v.id}  ${trim(v.body)}`);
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
    const queue = buildQueue({ backlogText, items, limit, section: values.section, closed: readClosed(closedPath), reserved: reservedIds(readReservations(root)) });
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
