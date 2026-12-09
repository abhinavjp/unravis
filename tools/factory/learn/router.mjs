import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { findRoot } from '../lib/cli-util.mjs';
import { readMergedLedger } from '../lib/ledger.mjs';

const TASK_TYPES = ['implement', 'review', 'analysis', 'probe', 'other'];

// This report is advisory only; it never updates routing policy.
export function reportRouter(entries) {
  return TASK_TYPES.map((taskType) => {
    const rows = entries.filter((row) => row.taskType === taskType);
    const known = rows.filter((row) => typeof row.firstPassAccepted === 'boolean').length;
    const groups = new Map();
    for (const row of rows) {
      const lane = row.lane || 'unknown';
      const effort = row.effort || 'unknown';
      const key = JSON.stringify([lane, effort]);
      if (!groups.has(key)) groups.set(key, { lane, effort, rows: [] });
      groups.get(key).rows.push(row);
    }
    const candidates = [...groups.values()].map(({ lane, effort, rows: group }) => {
      const observed = group.filter((row) => typeof row.firstPassAccepted === 'boolean');
      const costs = group.filter((row) => row.outcome === 'accepted' && typeof row.costUsd === 'number' && Number.isFinite(row.costUsd));
      return {
        lane, effort, n: group.length, firstPassObserved: observed.length,
        unknownOutcome: group.length - observed.length,
        firstPassRate: observed.length ? observed.filter((row) => row.firstPassAccepted).length / observed.length : null,
        costUsd: costs.length ? costs.reduce((sum, row) => sum + row.costUsd / costs.length, 0) : null,
      };
    });
    candidates.sort((a, b) => (b.firstPassRate ?? -1) - (a.firstPassRate ?? -1)
      || (a.costUsd ?? Infinity) - (b.costUsd ?? Infinity)
      || a.lane.localeCompare(b.lane) || a.effort.localeCompare(b.effort));
    return { taskType, n: rows.length, known, unknownOutcome: rows.length - known, candidates,
      recommendation: rows.length >= 5 ? candidates.find((candidate) => candidate.firstPassObserved >= 3) ?? null : null };
  });
}

export function formatRouter(report) {
  return report.map(({ taskType, n, known, unknownOutcome, candidates, recommendation }) => {
    let line;
    if (n < 5) line = `${taskType}: insufficient data (n=${n}); known=${known}; unknown outcome=${unknownOutcome}`;
    else if (!recommendation) line = `${taskType}: no candidate has 3 known outcomes (rows=${n}, known=${known}, unknown outcome=${unknownOutcome})`;
    else line = `${taskType}: ${recommendation.lane} / ${recommendation.effort} (n=${recommendation.n}; type n=${n}; first-pass rate=${recommendation.firstPassRate}; known=${recommendation.firstPassObserved}; unknown outcome=${recommendation.unknownOutcome}; mean cost of accepted rows USD=${recommendation.costUsd ?? 'unknown'}; type unknown outcome=${unknownOutcome})`;
    const low = candidates.filter((candidate) => candidate.firstPassObserved < 3)
      .map((candidate) => `  ${candidate.lane} / ${candidate.effort}: low n (n=${candidate.n}; known=${candidate.firstPassObserved}; unknown outcome=${candidate.unknownOutcome})`);
    return [line, ...low].join('\n');
  }).join('\n');
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const root = findRoot();
    fs.accessSync(path.join(root, 'docs', 'factory', 'ledger.jsonl'), fs.constants.R_OK);
    const dataDir = process.env.UNRAVIS_FACTORY_DIR ?? path.join(process.env.LOCALAPPDATA || path.join(os.homedir(), '.local', 'share'), 'Unravis', 'factory');
    const entries = readMergedLedger(root, path.join(dataDir, 'ledger-auto.jsonl'));
    if (entries.skipped) process.stderr.write(`Skipped ${entries.skipped} invalid auto-ledger row(s).\n`);
    process.stdout.write(formatRouter(reportRouter(entries)) + '\n');
  } catch (error) {
    process.stderr.write(`Router error: ${error.message}\n`);
    process.exitCode = 1;
  }
}
