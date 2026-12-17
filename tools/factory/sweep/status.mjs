// Factory status snapshot: pure builder plus an atomic writer.
import fs from 'node:fs';
import path from 'node:path';
import { randomUUID } from 'node:crypto';
import { listItems, readState } from '../lib/state.mjs';
import { isDone, readClosed } from '../lib/derived-done.mjs';

const { order } = JSON.parse(fs.readFileSync(new URL('../stages.json', import.meta.url), 'utf8'));
const STALE_DAYS = 7;
const DAY_MS = 86400000;

function readItems(root) {
  const out = [];
  let names = [];
  try {
    names = listItems(root);
  } catch {
    return out;
  }
  for (const name of names) {
    try {
      out.push(readState(root, name));
    } catch {
      // Unreadable state: left out of the snapshot.
    }
  }
  return out;
}

// Recorded tokens of one entry, or null when it recorded none (an unknown count is not zero).
function tokensOf(entry) {
  if (Number.isInteger(entry.tokensTotal)) return entry.tokensTotal;
  if (!Number.isInteger(entry.tokensIn) && !Number.isInteger(entry.tokensOut)) return null;
  return (entry.tokensIn ?? 0) + (entry.tokensOut ?? 0);
}

function recordedTokens(entries) {
  const known = entries.map(tokensOf).filter((value) => value !== null);
  return known.length ? known.reduce((sum, value) => sum + value, 0) : null;
}

export function buildStatus({ root, now = new Date(), ledgerEntries = [], usage = null, sweep = null, closedPath }) {
  const at = new Date(now);
  const byStage = Object.fromEntries([...order, 'done'].map((name) => [name, 0]));
  const blocked = [];
  const stale = [];
  const states = readItems(root);
  const closed = readClosed(closedPath);
  for (const state of states) {
    if (isDone(state, closed)) {
      byStage.done++;
      continue;
    }
    byStage[state.stage] = (byStage[state.stage] ?? 0) + 1;
    const open = state.blockers.filter((b) => b.resolvedAt === null).length;
    if (open > 0) blocked.push({ item: state.item, blockers: open });
    const updated = Date.parse(state.stages[state.stage]?.updatedAt);
    if (Number.isFinite(updated) && at - updated > STALE_DAYS * DAY_MS) {
      stale.push({ item: state.item, stage: state.stage, days: Math.floor((at - updated) / DAY_MS) });
    }
  }
  const count = (outcome) => ledgerEntries.filter((e) => e.outcome === outcome).length;
  return {
    generatedAt: at.toISOString(),
    items: { total: states.length, byStage, blocked, stale },
    ledger: {
      entries: ledgerEntries.length,
      unreviewed: count('unreviewed'),
      accepted: count('accepted'),
      rejected: count('rejected'),
      reworked: count('reworked'),
      abandoned: count('abandoned'),
      pending: count('pending'),
      tokensTotal: recordedTokens(ledgerEntries),
    },
    hubSweep: {
      lastRunAt: sweep?.lastRunAt ?? null,
      lastResult: sweep?.lastResult ?? null,
      sweptUntil: sweep?.sweptUntil ?? null,
      addedLastRun: sweep?.addedLastRun ?? 0,
    },
    usage: {
      limitFlag: usage?.limitFlag ?? null,
      fiveHourPct: usage?.fiveHourPct ?? null,
      sevenDayPct: usage?.sevenDayPct ?? null,
      freshness: usage?.freshness ?? 'unknown',
      observedAt: usage?.observedAt ?? null,
      source: usage?.source ?? null,
      scope: usage?.scope ?? null,
      fiveHourLane: usage?.fiveHourLane ?? null,
      sevenDayLane: usage?.sevenDayLane ?? null,
      lanes: usage?.lanes ?? null,
      lastReading: usage?.lastReading ?? null,
    },
  };
}

// Write JSON to a temp file in the same directory, then rename.
export function writeJsonAtomic(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temp = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temp, JSON.stringify(value, null, 2) + '\n', 'utf8');
    fs.renameSync(temp, file);
  } finally {
    fs.rmSync(temp, { force: true });
  }
}

export function writeStatus(file, status) {
  writeJsonAtomic(file, status);
}
