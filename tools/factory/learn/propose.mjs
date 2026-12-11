import { createHash } from 'node:crypto';
import { action, actionKey } from '../conduct/actions.mjs';
import { evaluateGuard } from '../dispatch/guard.mjs';
import { validate } from '../lib/gate-result.mjs';

const windowMs = 14 * 24 * 60 * 60 * 1000;
const active = new Set(['Waiting for usage', 'Queued', 'Working', 'Needs you']);
const statuses = new Set([...active, 'Done', 'Failed']);
const text = (value) => typeof value === 'string' && value.trim().length > 0;
const compare = (a, b) => a < b ? -1 : a > b ? 1 : 0;

// The caller supplies history as { result, evidence } entries and explicitly
// confirms it is complete, not the report's rows (which have no run ids).
// Request, start, running and usage data have the planner's guard format.
// This module only plans; the conductor wires it in separately.
export function proposeChecks({ history, historyComplete, item, now, requests, starts, running, usage, usageResetAt } = {}) {
  const findings = [];
  const unknown = (reason) => ({ actions: [], findings: [{ kind: 'preventive-check-unknown', reason }] });
  if (historyComplete !== true || !Array.isArray(history) || !Array.isArray(requests) || !Array.isArray(starts) || !Array.isArray(running) ||
      typeof item !== 'string' || !/^[a-z0-9][a-z0-9-]*$/u.test(item) || !Number.isSafeInteger(now) ||
      !Number.isFinite(new Date(now).getTime())) return unknown('History, item, clock or request state is unknown');
  if (requests.some((request) => !text(request?.actionKey) || !statuses.has(request.status))) {
    return unknown('Request state is unknown');
  }
  const classes = new Map(), ids = new Map();
  for (const entry of history) {
    const result = entry?.result;
    if (validate(result).length || !Number.isFinite(Date.parse(result?.startedAt)) ||
        (result?.verdict === 'fail' && !result.failing) || !text(entry?.evidence)) {
      return unknown('Failure history is malformed or lacks evidence');
    }
    const at = Date.parse(result.startedAt);
    if (at < now - windowMs || at > now || result.verdict !== 'fail') continue;
    // A repeated copy of one run is not a second failure. A conflicting id
    // cannot establish either the count or the idempotency key.
    const identity = JSON.stringify(result);
    if (ids.has(result.runId)) {
      if (ids.get(result.runId) !== identity) return unknown('Conflicting failure run id');
      continue;
    }
    ids.set(result.runId, identity);
    const rows = classes.get(result.failing.class) ?? [];
    rows.push({ id: result.runId, at, evidence: entry.evidence });
    classes.set(result.failing.class, rows);
  }
  const planned = [], projected = [];
  // Queued requests reserve daily capacity just as they do in the planner.
  const reserved = [...starts];
  for (const request of requests.filter((entry) => active.has(entry.status) && entry.status !== 'Needs you')) {
    if (!reserved.some((start) => start?.actionKey === request.actionKey)) {
      reserved.push({ actionKey: request.actionKey, kind: request.kind, context: request.context,
        startedAt: Date.parse(request.createdAt) });
    }
  }
  for (const [failureClass, rows] of [...classes].sort(([a], [b]) => compare(a, b))) {
    if (rows.length < 3) continue;
    const ids = rows.map((row) => row.id).sort(compare);
    const digest = createHash('sha256').update(JSON.stringify(ids)).digest('hex');
    const key = actionKey('preventive-check', failureClass, digest);
    if (requests.some((request) => request.actionKey === key) || starts.some((start) => start?.actionKey === key)) continue;
    const context = { item, gate: 'prepush', class: failureClass, failureIds: ids };
    const template = { kind: 'judge', promptRef: 'propose-preventive-check', context };
    const candidate = { actionKey: key, kind: 'judge', context };
    const decision = evaluateGuard({ request: candidate, usage, running: [...running, ...projected],
      starts: [...reserved, ...projected], now, usageResetAt });
    const evidence = [...new Set(rows.map((row) => row.evidence))].sort(compare);
    const since = new Date(rows.reduce((first, row) => Math.min(first, row.at), now)).toISOString();
    if (decision.decision !== 'start') {
      const date = new Date(decision.recheckAt);
      const at = decision.recheckAt != null && Number.isFinite(date.getTime()) ? date.toISOString() : null;
      planned.push(action({ key, kind: 'wait', item, why: decision.reason, since,
        command: { type: 'recheck', at }, guard: { reason: decision.reason, recheckAt: at }, evidence }));
      continue;
    }
    planned.push(action({ key, kind: 'claude', item, why: 'Propose a preventive check', since,
      requestTemplate: template, guard: { level: 2, gate: 'prepush', class: failureClass }, evidence }));
    projected.push({ ...candidate, startedAt: now });
  }
  return { actions: planned, findings };
}
