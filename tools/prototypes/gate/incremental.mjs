// Incremental built-side reuse. The rule that governs every function here: a state is reused only when it is PROVEN unchanged.
// Anything unknown (a changed file the gate cannot place, a baseline that is not clean, a hash that differs) means a full capture.
import { execFileSync } from 'node:child_process';
import { copyFile, mkdir, readdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { digest, forEachConcurrent, parallelism, root, sha256, verdictKey } from './runtime.mjs';

const here = new URL('../', import.meta.url);

// Everything that can change a built-side result: all shared gate code, the entry, and this gate's own folder (including deps.mjs,
// because a changed classification changes what is reused).
export async function gateCodeHash(slug, gate, base = here) {
  const parts = [];
  for (const folder of ['gate', 'gates/' + slug]) {
    let names = [];
    try { names = (await readdir(new URL(folder + '/', base))).filter((name) => name.endsWith('.mjs')).sort(); } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
    for (const name of names) parts.push(folder + '/' + name + ':' + sha256(await readFile(new URL(folder + '/' + name, base))));
  }
  parts.push('fidelity-gate.mjs:' + sha256(await readFile(new URL('fidelity-gate.mjs', base))));
  // A gate supplied as an object has no folder, so its hook source stands in for it.
  parts.push('hooks:' + sha256(JSON.stringify(gate?.hooks ?? null, (_, value) => typeof value === 'function' ? String(value) : value)));
  return sha256(parts.join('\n'));
}

const no = (reason) => ({ ok: false, reason });

// The checks both questions share: a complete, clean comparison of this gate, made with this prototype. null means all of them hold.
function baselineProblem({ report, verdicts, slug, protoSha256 }) {
  if (!report || typeof report !== 'object') return 'baseline report.json is missing';
  if (!verdicts || typeof verdicts !== 'object' || Array.isArray(verdicts)) return 'baseline verdicts.json is missing';
  if (report.gate !== slug || report.mode !== 'compare') return 'baseline is not a comparison of this gate';
  if (report.incomplete || !report.states?.length || report.expectedCaptures !== report.states.length || report.summary?.states !== report.states.length) {
    return 'baseline is incomplete';
  }
  if (report.protoSha256 !== protoSha256) return 'prototype changed since the baseline';
  return null;
}

function cleanProblem(report) {
  const counts = report.summary;
  if (counts.fail || counts.missing || counts.unreproducible || counts['tooling-error'] || report.toolingErrors?.length ||
      report.states.some((state) => state.status !== 'PASS' || !Array.isArray(state.diffs) || state.diffs.some(({ severity }) => severity === 'FAIL'))) {
    return 'baseline has FAIL, MISSING, UNREPRODUCIBLE or tooling-error states';
  }
  if (report.uncoveredControls?.length !== 0) return 'baseline has uncovered controls';
  if (report.capsHit?.length !== 0) return 'baseline hit enumeration caps';
  return null;
}

// May a recapture be SKIPPED? Only when every fact that could change a built-side result is proven the same.
export function evaluateBaseline({ report, verdicts, slug, protoSha256, gateCodeHash: codeHash }) {
  const problem = baselineProblem({ report, verdicts, slug, protoSha256 });
  if (problem) return no(problem);
  if (report.gateCodeHash !== codeHash) return no('gate code changed since the baseline');
  const unclean = cleanProblem(report);
  if (unclean) return no(unclean);
  // A build from uncommitted files cannot be named by a commit, so no later git diff can say what changed since it.
  if (report.builtDirty !== false) return no('baseline was built from a dirty working tree (or does not say)');
  return { ok: true, reason: '' };
}

// May a reviewed verdict be CARRIED onto a freshly captured pair? A carry never skips a recapture, so the gate code and the build
// state do not matter here: the new run's own structural result and the pair comparison in carryVerdicts guard each state. A changed
// prototype changes one side of every pair, so it is never carried.
export function evaluateCarryBaseline(input) {
  const problem = baselineProblem(input) ?? cleanProblem(input.report);
  return problem ? no(problem) : { ok: true, reason: '' };
}

const git = (...args) => execFileSync('git', args, { windowsHide: true, cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
const lines = (text) => text.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);

export function gitState(ignored = []) {
  try {
    const commit = git('rev-parse', 'HEAD').trim();
    // The gate's own output folders may sit inside the repo; they are not part of the build.
    const outside = ignored.map((directory) => path.relative(root, path.resolve(directory)).replaceAll('\\', '/')).filter((rel) => rel && !rel.startsWith('..'));
    const dirty = [...lines(git('diff', '--name-only', 'HEAD')), ...lines(git('ls-files', '--others', '--exclude-standard'))]
      .filter((file) => !outside.some((rel) => file === rel || file.startsWith(rel + '/')));
    return { commit, dirty: [...new Set(dirty)] };
  } catch {
    return { commit: null, dirty: null };
  }
}

// Files changed since the baseline. A list given by the caller is used as is; otherwise the diff from the baseline commit plus
// anything uncommitted, because the built app is made from the working tree. null means "cannot tell", which the caller treats as all.
export async function changedSince({ baselineCommit, changedFilesFile, current }) {
  if (changedFilesFile) return lines(await readFile(changedFilesFile, 'utf8'));
  if (!baselineCommit || !current.commit || !current.dirty) return null;
  try { return [...new Set([...lines(git('diff', '--name-only', baselineCommit + '..HEAD')), ...current.dirty])]; } catch { return null; }
}

const screenList = (value) => Array.isArray(value) && value.length > 0 && value.every((prefix) => typeof prefix === 'string' && prefix);

// classify is the gate's deps.mjs export. A missing classifier, a throw or an answer in any other shape counts as 'all'.
export function affectedScreens(changed, classify) {
  const prefixes = new Set();
  const reasons = [];
  if (changed === null) return { full: true, prefixes: [], reasons: ['cannot tell which files changed'] };
  if (typeof classify !== 'function') return { full: true, prefixes: [], reasons: ['gate has no deps.mjs classify'] };
  for (const raw of changed) {
    const file = raw.replaceAll('\\', '/').replace(/^\.\//, '');
    let screens;
    try { screens = classify(file)?.screens; } catch { screens = 'all'; }
    if (screens === 'none') continue;
    if (screenList(screens)) { for (const prefix of screens) prefixes.add(prefix); continue; }
    reasons.push(file); // 'all', or any shape we do not recognise
  }
  return { full: reasons.length > 0, prefixes: [...prefixes], reasons: reasons.slice(0, 10) };
}

export const screenAffected = (plan, screenId) => plan.full || plan.prefixes.some((prefix) => screenId.startsWith(prefix));

const stateDigest = (state) => digest([state.screenId, state.kind, state.fixture, state.path]);
export const diffShape = (state) => (state.diffs ?? []).map(({ kind, severity, deviation, deviations }) =>
  [kind, severity, ...(deviations ?? (deviation ? [deviation] : [])).sort()].join('|')).sort();
const sameShape = (a, b) => JSON.stringify(diffShape(a)) === JSON.stringify(diffShape(b));

// Maps each wanted job to its baseline state if (and only if) the screen is untouched and the same state exists there.
export function reusePlan({ baselineReport, plan, jobs }) {
  const prior = new Map(baselineReport.states.map((state) => [verdictKey(state), state]));
  return jobs.map(({ state, theme, viewport }) => {
    const old = prior.get(verdictKey({ id: state.id, theme, viewport }));
    const wanted = { screenId: state.signature.screenId, kind: state.kind, fixture: { ...state.fixture, theme }, path: state.path };
    return old && !screenAffected(plan, wanted.screenId) && stateDigest(old) === stateDigest(wanted) ? old : null;
  });
}

// Copies a reused state's pictures into the new run, checking each against the hash the baseline recorded. false means "capture it".
export async function takeReused(old, baselineDirectory, directory) {
  try {
    const copies = [];
    for (const side of ['proto', 'built', 'pair']) {
      const shot = old.shots?.[side];
      if (typeof shot !== 'string' || !shot.startsWith('shots/') || shot.split('/').includes('..') || !old[side + 'Hash']) return null;
      const bytes = await readFile(path.join(baselineDirectory, shot));
      if (sha256(bytes) !== old[side + 'Hash']) return null;
      copies.push([shot, bytes]);
    }
    for (const [shot, bytes] of copies) await writeFile(path.join(directory, shot), bytes);
    return { ...structuredClone(old), reused: true };
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
}

// A reused state may only carry the baseline verdict if that verdict still names the pictures the state has now.
export function reusedVerdicts(states, baselineVerdicts) {
  const seeded = {};
  for (const state of states.filter(({ reused }) => reused)) {
    const old = baselineVerdicts[verdictKey(state)];
    if (old?.verdict && old.pairHash === state.pairHash && old.builtHash === state.builtHash) seeded[verdictKey(state)] = old;
  }
  return seeded;
}

// ---- noise-tolerant carry-over ----------------------------------------------------------------------------------------------
export const noiseLimits = { delta: 24, fraction: 0.0002 };

// Decoded RGBA images ({ width, height, data }), as the gate's own PNG decoder returns them. Pixel difference is the summed RGB delta.
export function pixelDifference(a, b, { delta = noiseLimits.delta } = {}) {
  if (a.width !== b.width || a.height !== b.height) return { comparable: false, changed: Infinity, total: a.width * a.height, fraction: 1 };
  let changed = 0;
  for (let at = 0; at < a.data.length; at += 4) {
    if (Math.abs(a.data[at] - b.data[at]) + Math.abs(a.data[at + 1] - b.data[at + 1]) + Math.abs(a.data[at + 2] - b.data[at + 2]) > delta) changed++;
  }
  const total = a.width * a.height;
  return { comparable: true, changed, total, fraction: total ? changed / total : 0 };
}

export function pairsEquivalent(imageA, imageB, limits = noiseLimits) {
  const { comparable, fraction } = pixelDifference(imageA, imageB, limits);
  return comparable && fraction <= limits.fraction;
}

// Same structural result as the baseline, a PASS on both sides, and either the same pictures or a pair image that differs only by noise.
// gateCodeChanged marks each carried verdict as having crossed a gate-code change, so the report can say so.
export async function carryVerdicts({ states, baselineStates, baselineVerdicts, baselineDirectory, directory, decode, gateCodeChanged = false }) {
  const acrossCode = gateCodeChanged ? { carriedAcrossGateCode: true } : {};
  const prior = new Map(baselineStates.map((state) => [verdictKey(state), state]));
  const carried = {};
  const stats = { exact: 0, noise: 0 };
  await forEachConcurrent(states.filter(({ reused }) => !reused), parallelism, async (state) => {
    const key = verdictKey(state);
    const old = prior.get(key);
    const verdict = baselineVerdicts[key];
    if (!old || !verdict?.verdict || state.status !== 'PASS' || old.status !== 'PASS' || !state.pairHash || !state.shots?.pair ||
        !old.shots?.pair || !sameShape(state, old)) return;
    // The verdict must name the very pictures the baseline state has: a verdict that was written for another pair is not carried.
    if (verdict.pairHash !== old.pairHash || verdict.builtHash !== old.builtHash) return;
    if (state.pairHash === old.pairHash && state.builtHash === old.builtHash) {
      carried[key] = { ...verdict, pairHash: state.pairHash, builtHash: state.builtHash, ...acrossCode };
      stats.exact++;
      return;
    }
    // A noise carry is one step from a picture a person read: a verdict that was itself carried by noise is never carried by noise
    // again, or the drift from the pair that was read would have no limit.
    if (verdict.carried === 'noise') return;
    // The baseline picture must be inside the baseline folder and must be the file the verdict was written for.
    const shot = old.shots.pair;
    if (typeof shot !== 'string' || !shot.startsWith('shots/') || shot.split('/').includes('..') || !old.pairHash) return;
    let before;
    let after;
    try {
      [before, after] = await Promise.all([readFile(path.join(baselineDirectory, old.shots.pair)), readFile(path.join(directory, state.shots.pair))]);
    } catch (error) {
      if (error.code === 'ENOENT') return;
      throw error;
    }
    if (sha256(before) !== old.pairHash || sha256(after) !== state.pairHash) return;
    const left = decode(before);
    const right = decode(after);
    if (!pairsEquivalent(left, right)) return;
    const { fraction } = pixelDifference(left, right);
    carried[key] = { ...verdict, pairHash: state.pairHash, builtHash: state.builtHash, carried: 'noise', noiseFraction: fraction, ...acrossCode };
    stats.noise++;
  });
  return { carried, stats };
}

// Existing entries win when they already name the current pictures; carried and reused entries only fill the gaps.
export function seedVerdicts(existing, ...seeds) {
  const merged = { ...existing };
  for (const seed of seeds) {
    for (const [key, verdict] of Object.entries(seed)) {
      const current = merged[key];
      if (!current?.verdict || current.pairHash !== verdict.pairHash || current.builtHash !== verdict.builtHash) merged[key] = verdict;
    }
  }
  return merged;
}

// ---- delta -----------------------------------------------------------------------------------------------------------------
// Carried noise with at least this share of the limit changed still gets a figure: noise is invisible, a moved glyph is not.
export const visibleFraction = noiseLimits.fraction / 4;

export function changedMask(a, b, { delta = noiseLimits.delta } = {}) {
  const data = Buffer.alloc(a.width * a.height * 4);
  let changed = 0;
  for (let at = 0; at < data.length; at += 4) {
    const hit = Math.abs(a.data[at] - b.data[at]) + Math.abs(a.data[at + 1] - b.data[at + 1]) + Math.abs(a.data[at + 2] - b.data[at + 2]) > delta;
    if (hit) changed++;
    // Changed pixels solid red; the rest the new pair, washed out so the red reads at a glance.
    data.set(hit ? [220, 20, 40, 255] : [b.data[at] * 0.25 + 191, b.data[at + 1] * 0.25 + 191, b.data[at + 2] * 0.25 + 191, 255], at);
  }
  return { width: a.width, height: a.height, data, changed };
}

export function deltaStates(report, verdicts, baselineStates) {
  const prior = new Map(baselineStates.map((state) => [verdictKey(state), state]));
  return report.states.filter((state) => {
    const verdict = verdicts[verdictKey(state)];
    const current = verdict?.verdict && verdict.pairHash === state.pairHash && verdict.builtHash === state.builtHash;
    if (!current) return true;
    return verdict.carried === 'noise' && prior.has(verdictKey(state)) && verdict.noiseFraction > visibleFraction;
  });
}

export async function copyInto(source, target) {
  await mkdir(path.dirname(target), { recursive: true });
  await copyFile(source, target);
}
