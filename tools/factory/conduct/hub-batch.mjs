import { createHash } from 'node:crypto';
import { action } from './actions.mjs';
import { validateEntry } from '../lib/ledger.mjs';
import { knownIndex } from '../sweep/hub-jobs.mjs';

const dayMs = 24 * 60 * 60 * 1000;
const resolved = new Set(['accepted', 'rejected', 'reworked', 'abandoned']);

// facts.hub contains observer envelopes keyed by hub name; ledger is the
// complete merged ledger, or null if it could not be read. Job times are
// Unix seconds, while generatedAt is the planner's observation clock.
// This only proposes an action. Wiring and dispatch guards belong to the planner.
export function hubBatchActions(facts, ledger) {
  const at = facts?.generatedAt;
  const now = typeof at === 'string' ? Date.parse(at) : NaN;
  if (!Number.isFinite(now) || (at !== new Date(now).toISOString() &&
      at !== new Date(now).toISOString().replace(/\.000Z$/u, 'Z')) ||
      !Array.isArray(ledger) || !facts?.hub || facts.hub.unknown ||
      typeof facts.hub !== 'object' || Array.isArray(facts.hub)) return [];
  try {
    for (const entry of ledger) validateEntry(entry);
  } catch {
    return [];
  }
  const sources = Object.entries(facts.hub);
  if (!sources.length || sources.some(([name, source]) =>
    !['remote', 'local'].includes(name) || source?.unknown ||
    source?.value?.truncated !== false || source.value.duplicates !== 0 ||
    !Array.isArray(source.value.jobs))) return [];

  // Any matching resolved record wins over an unresolved duplicate.
  const known = knownIndex(ledger.filter((entry) => resolved.has(entry.outcome)));
  const jobs = new Map();
  for (const [name, source] of sources) {
    for (const job of source.value.jobs) {
      if (!job || !['done', 'failed'].includes(job.status) ||
          !(typeof job.id === 'string' && /^[A-Za-z0-9_-]+$/u.test(job.id) ||
            Number.isSafeInteger(job.id) && job.id >= 0) ||
          !Number.isFinite(job.created) || !Number.isFinite(job.finished) ||
          job.created < 0 || job.finished < job.created || job.finished * 1000 > now ||
          now - job.created * 1000 <= dayMs || known.has(name, String(job.id))) continue;
      const id = `hub-${name}-${job.id}`;
      // A duplicate with conflicting data is not evidence of another job.
      if (jobs.has(id)) return [];
      jobs.set(id, job.created * 1000);
    }
  }
  if (jobs.size < 5) return [];
  const ids = [...jobs.keys()].sort();
  const key = `hub-batch-${createHash('sha256').update(JSON.stringify(ids)).digest('hex')}`;
  return [action({
    key, kind: 'claude', item: null,
    why: `${ids.length} hub jobs older than 24 hours have no outcome`,
    since: new Date(Math.min(...jobs.values())).toISOString(),
    requestTemplate: { kind: 'judge', promptRef: 'hub-outcomes',
      context: { item: 'hub-batch', gate: 'hub-outcomes', jobs: ids } },
    guard: { level: 2 }, evidence: [],
  })];
}
