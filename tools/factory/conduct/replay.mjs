import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { deriveItem } from './derive.mjs';
import { closeOnMerge, init, validateState } from '../lib/state.mjs';
import { runCommand } from '../lib/control.mjs';
import { findRoot, parseArgs } from '../lib/cli-util.mjs';

const sha = (value) => /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value ?? '');
const statePath = /^\.forge\/[a-z0-9][a-z0-9-]*\/state\.json$/u;

function output(run, root, args) {
  const result = run('git', args, root);
  if (result.error || result.status !== 0 || typeof result.stdout !== 'string') throw new Error(`Cannot read git ${args[0]}`);
  return result.stdout;
}

function snapshot(run, root, ref) {
  const names = output(run, root, ['ls-tree', '-r', '-z', '--name-only', ref, '--', '.forge'])
    .split('\0').filter((name) => statePath.test(name));
  const states = [];
  for (const name of names) {
    const state = JSON.parse(output(run, root, ['show', `${ref}:${name}`]));
    if (state.item !== name.split('/')[1]) throw new Error('state path mismatch');
    validateState(state);
    states.push(state);
  }
  return states;
}

// Exercise the actual closed-by-merge mutator in a disposable state directory.
// The historical graph, not the current develop tip, supplies merge verification.
function close(state, pr, merge, merged) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-replay-'));
  try {
    const dir = path.join(root, '.forge', state.item);
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'state.json'), JSON.stringify(state));
    return closeOnMerge(root, state.item, { pr, mergeSha: merge }, { verifyMerge: () => ({ merged }) });
  } finally { fs.rmSync(root, { recursive: true, force: true }); }
}

function syntheticState(pr) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-replay-'));
  try { return init(root, 'replay-synthetic', 'Replay synthetic item', { links: { pr } }); } finally { fs.rmSync(root, { recursive: true, force: true }); }
}

function checkMerge(run, root, line) {
  const [merge, parentsText, title, ...extra] = line.split('\0');
  const parents = parentsText?.split(' ') ?? [];
  const match = /^Merge pull request #([1-9]\d*)\b/u.exec(title ?? '');
  if (extra.length || !sha(merge) || parents.length !== 2 || !parents.every(sha) || !match ||
      !Number.isSafeInteger(Number(match[1]))) return { merge, result: 'unverifiable', reason: 'PR or merge parents are not provable from git' };
  const pr = Number(match[1]);
  try {
    const [base, head] = parents;
    const headStates = snapshot(run, root, head).filter((state) => state.links?.pr === pr);
    const baseStates = snapshot(run, root, base).filter((state) => state.links?.pr === pr);
    // A PR with no factory work item is replayed against a synthetic item linked to it, so the real closed-by-merge
    // and derive rules are still exercised on the real merge. Such a match is marked synthetic and counted separately.
    const synthetic = headStates.length === 0 && baseStates.length === 0;
    if (!synthetic && (headStates.length !== 1 || baseStates.length > 1 || baseStates.some((state) => state.item !== headStates[0].item))) {
      throw new Error('linked work item is missing or ambiguous');
    }
    const state = synthetic ? syntheticState(pr) : headStates[0];
    const derive = (item, merged) => deriveItem({ state: item, head,
      pr: { number: pr, state: merged ? 'closed' : 'open', head: { sha: head }, ...(merged ? { merged_at: 'merged' } : {}) } });
    const file = `.forge/${state.item}/state.json`;
    const changes = synthetic ? [] : output(run, root, ['log', '--full-history', '--format=%H', base, head, '--', file])
      .split('\n').filter(Boolean);
    if (changes.some((commit) => !sha(commit))) throw new Error('work item history is unreadable');
    const history = changes.map((commit) => {
      const item = JSON.parse(output(run, root, ['show', `${commit}:${file}`]));
      if (item.item !== state.item) throw new Error('work item history is ambiguous');
      validateState(item);
      return item;
    });
    const before = [state, ...baseStates, ...history.filter((item) => item.links?.pr === pr)].map((item) => derive(item, false));
    // A confirmed false advance is a mismatch, not an unknown.
    if (before.some((value) => value.stage === 'done' || value.merged === true)) {
      return { merge, pr, item: state.item, result: 'mismatched', reason: 'derived done before merge' };
    }
    let refused = false;
    try { close(state, pr, merge, false); } catch { refused = true; }
    if (!refused) return { merge, pr, item: state.item, result: 'mismatched', reason: 'closure accepted before merge' };
    const closed = close(state, pr, merge, true);
    const after = derive(state, true);
    if (closed.stage !== 'done' || closed.stages.merge.closedBy?.pr !== pr ||
        closed.stages.merge.closedBy?.mergeSha !== merge || after.stage !== 'done' || after.merged !== true) {
      throw new Error('delivery after merge could not be established');
    }
    return { merge, pr, item: state.item, result: 'matched', ...(synthetic ? { synthetic: true } : {}) };
  } catch (error) {
    return { merge, pr, result: 'unverifiable', reason: error.message };
  }
}

export function replay({ count = 60, out = 'docs/factory/vision/evidence' } = {},
  { root = process.cwd(), run = runCommand } = {}) {
  if (!Number.isSafeInteger(count) || count < 1 || count > 10000) throw new Error('Count must be an integer from 1 to 10000');
  let base;
  try { base = output(run, root, ['rev-parse', 'origin/develop']).trim(); }
  catch { throw new Error('Cannot resolve origin/develop; its merge history is unavailable'); }
  if (!sha(base)) throw new Error('Cannot resolve origin/develop');
  const shallow = output(run, root, ['rev-parse', '--is-shallow-repository']).trim();
  if (shallow !== 'false' && shallow !== 'true') throw new Error('Cannot determine whether history is shallow');
  const lines = output(run, root, ['log', '--first-parent', '--merges', `-n${count}`,
    '--format=%H%x00%P%x00%s', base]).split('\n').filter(Boolean);
  if (lines.length > count) throw new Error('Git returned too many merge commits');
  const results = lines.map((line) => shallow === 'true'
    ? { merge: line.split('\0')[0], result: 'unverifiable', reason: 'shallow history' }
    : checkMerge(run, root, line));
  if (shallow === 'true') {
    while (results.length < count) results.push({ merge: null, result: 'unverifiable', reason: 'shallow history' });
  }
  const report = { base, requested: count, reviewed: results.length, matched: 0, mismatched: 0, unverifiable: 0, synthetic: 0, results };
  for (const entry of results) { report[entry.result]++; if (entry.synthetic) report.synthetic++; }
  const dest = path.resolve(root, out);
  fs.mkdirSync(dest, { recursive: true });
  fs.writeFileSync(path.join(dest, 'replay-report.json'), `${JSON.stringify(report, null, 2)}\n`);
  const linesMd = ['# Merge replay', '', `Base: ${base}`, `Requested: ${count}`, `Reviewed: ${report.reviewed}`, `Matched: ${report.matched}`,
    `Mismatched (false advances): ${report.mismatched}`, `Unverifiable: ${report.unverifiable}`, `Of the matched, replayed on a synthetic item because no factory work item was linked: ${report.synthetic}`, '',
    ...results.map((entry) => `- ${entry.merge ?? 'Missing merge'}${entry.pr ? ` (PR #${entry.pr})` : ''}: ${entry.result}${entry.reason ? `, ${entry.reason.replace(/[\r\n]/gu, ' ')}` : ''}`)];
  fs.writeFileSync(path.join(dest, 'replay-report.md'), `${linesMd.join('\n')}\n`);
  return report;
}

export function main(args) {
  const { values } = parseArgs(args, { count: 'value', out: 'value' }, [0]);
  if (values.count !== undefined && !/^[1-9]\d*$/u.test(values.count)) throw new Error('Count must be a positive integer');
  return replay({ count: values.count === undefined ? 60 : Number(values.count), out: values.out },
    { root: findRoot(values.root) });
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try {
    const result = main(process.argv.slice(2));
    console.log(`Replay: ${result.matched} matched, ${result.mismatched} false advances, ${result.unverifiable} unverifiable, ${result.synthetic} on synthetic items`);
    if (result.mismatched || result.unverifiable) process.exitCode = 1;
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
