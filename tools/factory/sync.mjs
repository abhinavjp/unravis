// Records deterministic check results as factory gates (never an AI).
// Usage: node tools/factory/sync.mjs [<item>] [--prepush pass|fail] [--completeness] [--fidelity] [--ci]
//   [--base <ref>] [--head <ref>] [--branch <name>] [--pr <n>] [--commit] [--dry-run] [--root <dir>]
// Exit: 0 ok (also when a gate result is "fail"), 1 unexpected error, 2 bad arguments.
import fs from 'node:fs';
import { spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import path from 'node:path';
import { FactoryError, findRoot, parseArgs, requireValid } from './lib/cli-util.mjs';
import { gate, listItems, readState } from './lib/state.mjs';

const { requiredGates } = JSON.parse(fs.readFileSync(new URL('./stages.json', import.meta.url), 'utf8'));
const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO_TOOLS = path.resolve(HERE, '..');
const OPTIONS = {
  prepush: 'value', completeness: 'flag', fidelity: 'flag', ci: 'flag', base: 'value', head: 'value',
  branch: 'value', pr: 'value', commit: 'flag', 'dry-run': 'flag',
};
const BAD_CONCLUSIONS = new Set(['failure', 'cancelled', 'timed_out', 'action_required']);
const JQ = '.check_runs[] | {name: .name, status: .status, conclusion: .conclusion}';

const firstLine = (text) => String(text ?? '').trim().split(/\r?\n/u)[0] ?? '';

function git(root, args, timeout = 10000) {
  return spawnSync('git', args, { cwd: root, encoding: 'utf8', timeout, windowsHide: true });
}

// Which stage requires this gate (null when none).
export const stageOfGate = (name) => Object.keys(requiredGates).find((stage) => requiredGates[stage].includes(name)) ?? null;

// Interpret check-run JSON: a response object, an array, or one JSON value per line.
// `required`: check names that decide the result (develop requires only fast-build; other jobs may be advisory). Empty = all checks.
export function interpretChecks(jsonText, required = []) {
  let values;
  const text = String(jsonText ?? '').trim();
  try {
    values = [JSON.parse(text === '' ? '[]' : text)];
  } catch {
    try {
      values = text.split(/\r?\n/u).filter((line) => line.trim()).map((line) => JSON.parse(line));
    } catch {
      return { result: 'error', count: 0, note: 'unreadable check-run JSON' };
    }
  }
  const runs = [];
  for (const value of values.flat()) {
    if (Array.isArray(value?.check_runs)) runs.push(...value.check_runs);
    else if (value && typeof value === 'object') runs.push(value);
  }
  const all = runs.length;
  if (required.length) {
    const wanted = runs.filter((run) => required.includes(run.name));
    runs.length = 0;
    runs.push(...wanted);
  }
  const count = runs.length;
  if (count === 0 && all > 0) return { result: 'uncertain', count, note: `required check not found: ${required.join(', ')}` };
  if (count === 0) return { result: 'uncertain', count, note: 'no check runs found' };
  const bad = runs.filter((run) => BAD_CONCLUSIONS.has(run.conclusion));
  if (bad.length) return { result: 'fail', count, note: `${bad.length} of ${count} check runs failed` };
  const open = runs.filter((run) => run.status !== 'completed');
  if (open.length) return { result: 'uncertain', count, note: `${open.length} of ${count} check runs not completed` };
  return { result: 'pass', count, note: `${count} check runs passed` };
}

// Decide which wanted gates apply to the item's current stage.
export function plan(state, wanted) {
  const run = [];
  const skipped = [];
  for (const name of wanted) {
    const stage = stageOfGate(name);
    if (stage === state.stage) run.push(name);
    else skipped.push(`sync: ${name} not recorded: item is at ${state.stage}, gate belongs to ${stage}`);
  }
  return { run, skipped };
}

// True when the latest entry for this gate on the current stage has the same result and rev.
export function isUnchanged(state, name, result, rev) {
  if (state.stage === 'done') return false;
  const last = state.stages[state.stage].gates.filter((entry) => entry.name === name).at(-1);
  return Boolean(last) && last.result === result && last.rev === rev;
}

// tools/factory/routing.json may list requiredChecks (the check names that gate a merge).
function readRequiredChecks(root) {
  try {
    const value = JSON.parse(fs.readFileSync(path.join(root, 'tools', 'factory', 'routing.json'), 'utf8')).requiredChecks;
    return Array.isArray(value) ? value.filter((name) => typeof name === 'string') : [];
  } catch {
    return [];
  }
}

function runScript(root, script, args, timeout) {
  const r = spawnSync(process.execPath, [script, ...args], { cwd: root, encoding: 'utf8', timeout, windowsHide: true });
  return r;
}

function exitResult(r) {
  if (r.error || r.status === null) return 'error';
  return r.status === 0 ? 'pass' : r.status === 1 ? 'fail' : 'error';
}

function checkCompleteness(ctx) {
  const script = ctx.completenessScript;
  const r = runScript(ctx.root, script, ['--mode', 'pr', '--base', ctx.base, '--head', ctx.head], 120000);
  const result = exitResult(r);
  const note = result === 'error' ? `completeness check could not run: ${r.error ? r.error.message : firstLine(r.stderr) || `exit ${r.status}`}`
    : 'recorded by tools/factory/sync.mjs from tools/completeness/check.mjs';
  return { gate: 'packets-verified', result, evidence: [`completeness:${ctx.sha7}`], note };
}

// check-fidelity-attest.mjs takes --base and --head (and an optional --pr-body-file); it reads
// docs/prototypes/registry.json from the cwd, so it runs from the root.
function checkFidelity(ctx) {
  const r = runScript(ctx.root, ctx.fidelityScript, ['--base', ctx.base, '--head', ctx.head], 60000);
  let result = exitResult(r);
  if (result === 'pass' && /no approved-prototype screen touched/u.test(r.stdout ?? '')) result = 'skipped';
  const note = result === 'error' ? `fidelity check could not run: ${r.error ? r.error.message : firstLine(r.stderr) || `exit ${r.status}`}`
    : 'recorded by tools/factory/sync.mjs from tools/ci/check-fidelity-attest.mjs';
  return { gate: 'fidelity-gate', result, evidence: [`fidelity:${ctx.sha7}`], note };
}

function checkCi(ctx) {
  const gh = ctx.gh;
  const args = ['api', `repos/{owner}/{repo}/commits/${ctx.head}/check-runs`, '--paginate', '-q', JQ];
  const viaNode = /\.(mjs|js|cjs)$/iu.test(gh);
  const r = spawnSync(viaNode ? process.execPath : gh, viaNode ? [gh, ...args] : args,
    { cwd: ctx.root, encoding: 'utf8', timeout: ctx.ghTimeout, windowsHide: true });
  const fail = (why) => ({ gate: 'ci-green', result: 'error', evidence: [], note: `gh failed: ${why}` });
  if (r.error) return fail(r.error.message);
  if (r.status !== 0) return fail(firstLine(r.stderr) || `exit ${r.status}`);
  const out = interpretChecks(r.stdout, ctx.requiredChecks);
  if (out.result === 'error') return fail(out.note);
  return { gate: 'ci-green', result: out.result, evidence: [`ci:${ctx.sha7}:${out.count} checks`], note: out.note };
}

function commitState(root, item, log) {
  const file = `.forge/${item}/state.json`;
  const status = git(root, ['status', '--porcelain', '--', file]);
  if (status.status !== 0 || !status.stdout.trim()) return;
  const add = git(root, ['add', '--', file]);
  if (add.status !== 0) throw new Error(`git add failed: ${firstLine(add.stderr)}`);
  const commit = git(root, ['commit', '--only', '-q', '-m', `factory: sync gates for ${item}`, '--', file], 30000);
  if (commit.status !== 0) throw new Error(`git commit failed: ${firstLine(commit.stderr || commit.stdout)}`);
  log(`sync: ${item} committed ${file}`);
}

function findItem(root, { branch, pr }) {
  for (const name of listItems(root)) {
    let state;
    try { state = readState(root, name); } catch { continue; }
    const links = state.links;
    if (!links) continue;
    if ((branch && links.branch === branch) || (pr !== undefined && links.pr === pr)) return name;
  }
  return null;
}

export function sync(options = {}) {
  const log = options.log ?? ((line) => console.log(line));
  const root = options.root;
  let item = options.item;
  if (!item) {
    let branch = options.branch;
    if (!branch && options.pr === undefined) {
      const r = git(root, ['rev-parse', '--abbrev-ref', 'HEAD']);
      branch = r.status === 0 ? r.stdout.trim() : '';
    }
    item = findItem(root, { branch, pr: options.pr === undefined ? undefined : Number(options.pr) });
    if (!item) {
      log('sync: no work item linked to this branch');
      return { item: null, recorded: [] };
    }
  }
  const state = readState(root, item);
  const wanted = [];
  if (options.prepush !== undefined) wanted.push('prepush');
  if (options.completeness) wanted.push('packets-verified');
  if (options.fidelity) wanted.push('fidelity-gate');
  if (options.ci) wanted.push('ci-green');
  if (!wanted.length) {
    log(`sync: ${item} nothing to check`);
    return { item, recorded: [] };
  }
  const { run, skipped } = plan(state, wanted);
  for (const line of skipped) log(line);
  const headRef = options.head ?? 'HEAD';
  let ctx = null;
  if (run.length) {
    const r = git(root, ['rev-parse', '--verify', `${headRef}^{commit}`]);
    requireValid(r.status === 0, `Cannot resolve --head ${headRef}`);
    const head = r.stdout.trim();
    ctx = {
      root, head, sha7: head.slice(0, 7), base: options.base ?? 'main',
      completenessScript: options.completenessScript ?? process.env.FACTORY_COMPLETENESS_SCRIPT ?? path.join(REPO_TOOLS, 'completeness', 'check.mjs'),
      fidelityScript: options.fidelityScript ?? path.join(REPO_TOOLS, 'ci', 'check-fidelity-attest.mjs'),
      requiredChecks: options.requiredChecks ?? readRequiredChecks(root),
      gh: options.gh ?? process.env.FACTORY_GH ?? 'gh',
      ghTimeout: options.ghTimeout ?? 20000,
    };
  }
  const recorded = [];
  for (const name of run) {
    let entry;
    if (name === 'prepush') {
      entry = { gate: 'prepush', result: options.prepush, evidence: [`prepush:${ctx.sha7}`], note: 'recorded by tools/ci/prepush.sh' };
    } else if (name === 'packets-verified') entry = checkCompleteness(ctx);
    else if (name === 'fidelity-gate') entry = checkFidelity(ctx);
    else entry = checkCi(ctx);
    const shown = `sync: ${item} ${entry.gate} ${entry.result} (${entry.evidence.join(', ') || entry.note})`;
    if (isUnchanged(state, entry.gate, entry.result, ctx.head)) {
      log(`sync: ${entry.gate} unchanged`);
      continue;
    }
    log(shown);
    if (options.dryRun) continue;
    gate(root, item, entry.gate, entry.result, { evidence: entry.evidence, rev: ctx.head, note: entry.note });
    recorded.push(entry.gate);
  }
  if (options.commit && !options.dryRun && recorded.length) commitState(root, item, log);
  return { item, recorded };
}

export function main(args) {
  const { positionals, values } = parseArgs(args, OPTIONS, [0, 1]);
  if (values.prepush !== undefined) requireValid(['pass', 'fail'].includes(values.prepush), '--prepush must be pass or fail');
  if (values.pr !== undefined) requireValid(/^[1-9][0-9]*$/u.test(values.pr), `Invalid --pr: ${values.pr}`);
  let root;
  try {
    root = findRoot(values.root);
  } catch (error) {
    if (positionals[0] || values.root !== undefined) throw error;
    console.log('sync: no work item linked to this branch');
    return 0;
  }
  sync({
    root, item: positionals[0], prepush: values.prepush, completeness: values.completeness, fidelity: values.fidelity,
    ci: values.ci, base: values.base, head: values.head, branch: values.branch, pr: values.pr,
    commit: values.commit, dryRun: values['dry-run'],
  });
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    process.exitCode = main(process.argv.slice(2));
  } catch (error) {
    console.error(`sync: ${error.message}`);
    process.exitCode = error instanceof FactoryError ? error.code : 1;
  }
}
