import fs from 'node:fs';
import path from 'node:path';
import { resolveLogDir } from '../tasklog/lib/tasklog.mjs';

export const BUDGET_SECONDS = 120;
export const BUDGET_MEMORY_BYTES = 100 * 1024 * 1024;
const maxIndexBytes = 4 * 1024 * 1024;

// maxRSS is a process-wide high-water mark in KiB, not a delta for this pass.
export function measurePass(started, { clock = () => performance.now(), resourceUsage = () => process.resourceUsage() } = {}) {
  const durationMs = clock() - started;
  const peakMemoryBytes = resourceUsage().maxRSS * 1024;
  if (!Number.isFinite(durationMs) || durationMs < 0 || !Number.isFinite(peakMemoryBytes) || peakMemoryBytes < 0) {
    throw new Error('measurement unavailable');
  }
  return { durationMs, seconds: durationMs / 1000, peakMemoryBytes,
    overBudget: durationMs > BUDGET_SECONDS * 1000 || peakMemoryBytes > BUDGET_MEMORY_BYTES };
}

// The hidden launcher appends the completed whole-task run to this index only
// after all steps exit, so a conductor pass observes the preceding run.
export function readScheduledTaskBudget({ env = process.env, now = Date.now, logDir = resolveLogDir(env) } = {}) {
  const file = path.resolve(logDir, 'index.json');
  const since = new Date(now()).toISOString();
  try {
    const stat = fs.statSync(file);
    if (!stat.isFile() || stat.size > maxIndexBytes) throw new Error('invalid index');
    const index = JSON.parse(fs.readFileSync(file, 'utf8'));
    const runs = index?.tasks?.['factory-watchdog']?.runs;
    if (!Array.isArray(runs) || !runs.length) throw new Error('missing run');
    const run = runs.at(-1);
    const start = Date.parse(run?.start), end = Date.parse(run?.end);
    if (!Number.isFinite(start) || !Number.isFinite(end) || end < start ||
        !Number.isSafeInteger(run.durationMs) || run.durationMs !== end - start) throw new Error('invalid run');
    const timeOverBudget = run.durationMs > BUDGET_SECONDS * 1000;
    return { source: file, start: run.start, end: run.end, durationMs: run.durationMs,
      seconds: run.durationMs / 1000, peakMemoryBytes: null, timeOverBudget, overBudget: timeOverBudget ? true : null,
      memoryUnknown: 'scheduled task log does not record peak memory' };
  } catch {
    return { unknown: true, reason: 'scheduled task run log unavailable', since, source: file };
  }
}

// These health rows are consumed by the planner's daily board summary.
export function scheduledTaskFindings(report) {
  if (report.unknown) return [{ kind: 'task-resource-unknown', reason: report.reason, since: report.since, evidence: [] }];
  const findings = [{ kind: 'task-memory-unknown', reason: report.memoryUnknown, since: report.end, evidence: [report.source] }];
  if (report.timeOverBudget) findings.push({
    kind: 'task-resource-budget', reason: `scheduled task run exceeded ${BUDGET_SECONDS} seconds (${report.seconds} seconds)`,
    since: report.end, evidence: [report.source],
  });
  return findings;
}

// Adapt an injected observer for conduct/main without changing its authority or
// action behaviour. The default entry point must opt into this adapter.
export function withResourceMeasurement(options) {
  if (typeof options?.getFacts !== 'function') throw new Error('getFacts is required');
  const { getFacts, env, now } = options;
  return { ...options, measure: measurePass, getFacts: async (...args) => {
    const facts = await getFacts(...args);
    const report = readScheduledTaskBudget({ env, now });
    return { ...facts, health: [...(Array.isArray(facts.health) ? facts.health : []), ...scheduledTaskFindings(report)] };
  } };
}
