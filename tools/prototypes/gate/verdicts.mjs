import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { forEachConcurrent, parallelism, readJson, sha256, verdictKey } from './runtime.mjs';
import { validCoverage } from './coverage.mjs';

export { verdictKey };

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
  if (report.toolingErrors?.length || summary['tooling-error']) issues.push('State tooling errors');
  if (report.uncoveredControls?.length !== 0) issues.push('Uncovered controls');
  if (report.capsHit?.length !== 0) issues.push('Enumeration caps hit');
  const skipKey = (name, screen) => (screen ? screen + "|" : "") + name;
  const skips = { ...(gate.hooks.skipControls ?? {}) };
  for (const [screen, names] of Object.entries(gate.hooks.skipControlsOnScreen ?? {})) for (const [name, reason] of Object.entries(names)) skips[skipKey(name, screen)] = reason;
  if (!validCoverage(report)) issues.push('Missing captures without an identical dark/1440 covering state');
  const exceptions = summary.controlExclusions;
  if (!Array.isArray(exceptions) || Object.keys(skips).length !== new Set(exceptions.map(({ name, screen }) => skipKey(name, screen))).size ||
      exceptions.some(({ name, screen, reason }) => !reason?.trim() || !Object.hasOwn(skips, skipKey(name, screen)) || skips[skipKey(name, screen)] !== reason)) {
    issues.push('Unexplained controls excluded from the crawl');
  }
  for (const deviation of report.deviations ?? []) {
    if (deviation.approved !== true) issues.push('Deviation ' + deviation.id + ' awaits owner approval (' + deviation.states + ' states)');
  }
  let outstanding = 0;
  let structural = 0;
  for (const state of report.states) {
    const verdict = verdicts[verdictKey(state)];
    if (verdict?.verdict === 'structural') structural++;
    if (!['matches', 'structural'].includes(verdict?.verdict) || !state.pairHash || !state.builtHash ||
        verdict.pairHash !== state.pairHash || verdict.builtHash !== state.builtHash) outstanding++;
  }
  if (outstanding) issues.push(outstanding + ' state verdicts missing, stale or different');
  if (structural && gate.reviewScopeApproved !== true) issues.push('Review scope awaits owner approval (' + structural + ' of ' + report.states.length + ' states were compared structurally only; ' + (report.states.length - structural) + ' states match a pair that was opened and read)');
  return issues;
}

export function sheetCandidates(report, screenId) {
  if (!Object.hasOwn(report.sheets ?? {}, screenId)) return [];
  const sheet = report.sheets[screenId];
  const captured = new Map(report.states.map((state) => [verdictKey(state), state]));
  const entries = new Map(sheet.entries.flatMap((entry) => {
    const state = captured.get(verdictKey(entry));
    return state?.screenId === screenId && state.pairHash && state.pairHash === entry.pairHash && state.shots?.pair === entry.shot
      ? [[entry.theme + '|' + entry.viewport, state]] : [];
  }));
  return report.states.filter((state) => {
    const representative = entries.get(state.theme + '|' + state.viewport);
    return state.screenId === screenId && state.status === 'PASS' && Array.isArray(state.diffs) &&
      state.diffs.every(({ severity }) => severity === 'INFO') &&
      state.pairHash && state.builtHash && representative?.pairHash === state.pairHash;
  }).map((state) => ({ state, representative: entries.get(state.theme + '|' + state.viewport) }));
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
  await forEachConcurrent(report.states, parallelism, async (state) => {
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
  });
  return invalid;
}
