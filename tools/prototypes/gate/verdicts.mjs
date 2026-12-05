import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { readJson, sha256 } from './runtime.mjs';

export const verdictKey = (state) => [state.id, state.theme, state.viewport].join('|');

export function mergeVerdicts(existing, states) {
  const merged = { ...existing };
  for (const state of states) {
    const key = verdictKey(state);
    const previous = existing[key];
    const hashes = { pairHash: state.pairHash ?? null, builtHash: state.builtHash ?? null };
    const unchanged = previous && previous.pairHash === hashes.pairHash && previous.builtHash === hashes.builtHash;
    merged[key] = unchanged ? previous : { verdict: '', note: previous?.note ?? '', ...hashes };
  }
  return merged;
}

export function readiness(report, verdicts, gate) {
  const issues = [];
  const summary = report.summary;
  if (report.gate !== gate.slug || report.mode !== 'compare' || report.incomplete) issues.push('Skipped or incomplete comparison');
  if (!summary || !report.states?.length) return [...issues, 'No compared states'];
  if (summary.states !== report.states.length || report.expectedCaptures !== report.states.length) issues.push('Missing state captures');
  if (summary.fail !== 0 || summary.missing !== 0 || summary.unreproducible !== 0 ||
      report.states.some((state) => state.status !== 'PASS' || !Array.isArray(state.diffs) || state.diffs.some((diff) => diff.severity === 'FAIL'))) {
    issues.push('Structural failures, missing paths or unreproducible fixtures');
  }
  if (report.uncoveredControls?.length !== 0) issues.push('Uncovered controls');
  if (report.capsHit?.length !== 0) issues.push('Enumeration caps hit');
  const skips = gate.hooks.skipControls ?? {};
  const exceptions = summary.notExercised;
  if (!Array.isArray(exceptions) || Object.keys(skips).length !== new Set(exceptions.map(({ name }) => name)).size ||
      exceptions.some(({ name, reason }) => !reason?.trim() || !Object.hasOwn(skips, name) || skips[name] !== reason)) {
    issues.push('Unexplained controls excluded from the crawl');
  }
  let outstanding = 0;
  for (const state of report.states) {
    const verdict = verdicts[verdictKey(state)];
    if (verdict?.verdict !== 'matches' || !state.pairHash || !state.builtHash ||
        verdict.pairHash !== state.pairHash || verdict.builtHash !== state.builtHash) outstanding++;
  }
  if (outstanding) issues.push(outstanding + ' state verdicts missing, stale or different');
  return issues;
}

export async function loadVerdicts(file) {
  let verdicts;
  try { verdicts = await readJson(file); } catch (error) {
    if (error.code === 'ENOENT') return {};
    throw error;
  }
  if (!verdicts || typeof verdicts !== 'object' || Array.isArray(verdicts)) throw new Error('Invalid verdicts.json object');
  return verdicts;
}

export async function verifyImages(report, directory) {
  let invalid = 0;
  for (const state of report.states) {
    for (const side of ['proto', 'built', 'pair']) {
      const shot = state.shots?.[side];
      const expectedHash = state[side + 'Hash'];
      if (typeof shot !== 'string' || !shot.startsWith('shots/') || shot.split('/').some((part) => part === '..')) {
        invalid++;
        continue;
      }
      try {
        const image = await readFile(path.join(directory, shot));
        if (!expectedHash || sha256(image) !== expectedHash) invalid++;
      } catch (error) {
        if (error.code !== 'ENOENT') throw error;
        invalid++;
      }
    }
  }
  return invalid;
}
