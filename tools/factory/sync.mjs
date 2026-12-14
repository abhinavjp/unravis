// Records deterministic check results as factory gates (never an AI).
// Usage: node tools/factory/sync.mjs [<item>] [--prepush <gate-result.json>] [--completeness] [--fidelity] [--ci]
//   [--base <ref>] [--head <ref>] [--branch <name>] [--pr <n>] [--commit] [--dry-run] [--root <dir>]
// Exit: 0 ok (also when a gate result is "fail"), 1 unexpected error, 2 bad arguments.
import fs from 'node:fs';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { fileURLToPath, pathToFileURL } from 'node:url';
import path from 'node:path';
import { FactoryError, findRoot, parseArgs, requireValid } from './lib/cli-util.mjs';
import { classify, requiredSteps, resultPath, validate } from './lib/gate-result.mjs';
import { evidenceEnforced, gate, listItems, readState, SYNC_EVIDENCE_DIR } from './lib/state.mjs';

const { requiredGates } = JSON.parse(fs.readFileSync(new URL('./stages.json', import.meta.url), 'utf8'));
const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO_TOOLS = path.resolve(HERE, '..');
const OPTIONS = {
  prepush: 'value', completeness: 'flag', fidelity: 'flag', ci: 'flag', base: 'value', head: 'value',
  branch: 'value', pr: 'value', commit: 'flag', 'dry-run': 'flag',
};
const BAD_CONCLUSIONS = new Set(['failure', 'cancelled', 'timed_out', 'action_required', 'startup_failure']);
// A completed run passes only with one of these; any other conclusion (stale, null, a new value) proves nothing.
const GOOD_CONCLUSIONS = new Set(['success', 'neutral', 'skipped']);
const JQ = '.check_runs[] | {name: .name, status: .status, conclusion: .conclusion}';
const COMMIT_ID = /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/u;
const STATE_FILE = /^\.forge\/[^/]+\/state\.json$/u;

const firstLine = (text) => String(text ?? '').trim().split(/\r?\n/u)[0] ?? '';
const legacyPrepush = (value) => value === 'pass' || value === 'fail';

function git(root, args, timeout = 10000) {
  return spawnSync('git', args, { cwd: root, encoding: 'utf8', timeout, windowsHide: true, maxBuffer: 64 << 20 });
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
  // Every required name must have run: one passing required check does not stand in for another that never started.
  const absent = [...new Set(required)].filter((name) => !runs.some((run) => run.name === name));
  if (absent.length) return { result: 'uncertain', count, note: `required check not found: ${absent.join(', ')}` };
  const open = runs.filter((run) => run.status !== 'completed');
  if (open.length) return { result: 'uncertain', count, note: `${open.length} of ${count} check runs not completed` };
  const unproven = runs.filter((run) => !GOOD_CONCLUSIONS.has(run.conclusion));
  if (unproven.length) return { result: 'uncertain', count, note: `${unproven.length} of ${count} check runs completed without a passing conclusion` };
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

function resolveCommit(root, ref) {
  const r = git(root, ['rev-parse', '--verify', '--end-of-options', `${ref}^{commit}`]);
  return r.status === 0 ? r.stdout.trim() : null;
}

function changedFiles(root, from, to) {
  const r = git(root, ['diff', '--no-renames', '--name-only', '-z', from, to, '--']);
  return r.status === 0 ? r.stdout.split('\0').filter(Boolean) : null;
}

function requiredAtHead(root, base, head) {
  const files = COMMIT_ID.test(base) && changedFiles(root, base, head);
  if (!files) return null;
  const hooks = git(root, ['ls-tree', '-z', head, '--', 'tools/ci/prepush-post/']);
  if (hooks.status !== 0) return null;
  const required = requiredSteps(files);
  for (const entry of hooks.stdout.split('\0')) {
    const hook = /^\d+ blob [\da-f]+\ttools\/ci\/prepush-post\/([^/]+\.sh)$/u.exec(entry);
    if (hook) required.push(`post/${hook[1]}`);
  }
  return required;
}

function checkPrepush(ctx, selection, branch, file) {
  const uncertain = (note, observation) => ({ gate: 'prepush', result: 'uncertain', note, observation });
  const selected = selection === true ? file : path.resolve(ctx.root, selection);
  if (path.relative(file, selected)) return uncertain('prepush evidence must be the latest worktree gate result');
  let result;
  try {
    result = JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch (error) {
    return uncertain(error.code === 'ENOENT' ? 'gate-result.json is missing' : 'gate-result.json is unreadable or truncated');
  }
  const errors = validate(result);
  if (errors.length) return uncertain(`invalid gate-result.json: ${errors.join(', ')}`);
  const current = resolveCommit(ctx.root, 'HEAD');
  if (result.head !== current || result.head !== ctx.head ||
      (branch && resolveCommit(ctx.root, `refs/heads/${branch}`) !== current)) {
    return uncertain('gate result head does not match the item branch and current HEAD', result);
  }
  if (result.testedHead !== result.head) {
    const moved = COMMIT_ID.test(result.testedHead) ? changedFiles(ctx.root, result.testedHead, result.head) : null;
    if (!moved?.length || moved.some((name) => !STATE_FILE.test(name)) ||
        git(ctx.root, ['merge-base', '--is-ancestor', result.testedHead, result.head]).status !== 0) {
      return uncertain('tested head changed beyond factory state files', result);
    }
  }
  if (result.verdict === 'running') return uncertain('prepush is still running', result);
  if (result.scope !== 'full') return uncertain('prepush result is scoped', result);
  if (result.reason === 'ended-early') return uncertain('prepush ended early', result);
  const failed = result.steps.find((step) => step.status === 'failed');
  if (failed) {
    const failure = result.failing?.step === failed.id ? result.failing : null;
    const tail = failure?.tail.length ? failure.tail.join('\n').split(/\r\n|\r|\n/u).slice(-3) : [];
    const note = [`prepush step ${failed.id} failed (${failure?.class ?? classify(tail)})`, ...tail].join('\n');
    return { gate: 'prepush', result: 'fail', note, observation: result };
  }
  if (result.dirty) return uncertain('prepush ran with a dirty tree', result);
  const required = requiredAtHead(ctx.root, result.base, result.head);
  if (!required || required.length !== result.required.length || required.some((id) => !result.required.includes(id))) {
    return uncertain('prepush required steps do not match the branch diff', result);
  }
  const statuses = new Map(result.steps.map(({ id, status }) => [id, status]));
  const incomplete = required.filter((id) => statuses.get(id) !== 'ok');
  if (incomplete.length) {
    const steps = incomplete.map((id) => `${id} (${statuses.get(id) ?? 'missing'})`);
    return uncertain(`incomplete prepush steps: ${steps.join(', ')}`, result);
  }
  if (result.verdict !== 'pass' || result.failing !== null || result.steps.some(({ status }) => !['ok', 'na'].includes(status))) {
    return uncertain(`prepush did not finish with every applicable step ok (${result.verdict})`, result);
  }
  return { gate: 'prepush', result: 'pass', note: 'recorded from gate-result.json', observation: result };
}

// Keep the observed result after the next run replaces gate-result.json.
function saveEvidence(resultFile, content, dryRun) {
  const digest = createHash('sha256').update(content).digest('hex');
  const ref = `gate-result:sha256:${digest}`;
  const dir = path.join(path.dirname(resultFile), SYNC_EVIDENCE_DIR);
  const file = path.join(dir, `${digest}.json`);
  if (dryRun || fs.existsSync(file)) return ref;
  fs.mkdirSync(dir, { recursive: true });
  const temp = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temp, content, { flag: 'wx' });
    fs.renameSync(temp, file);
  } finally {
    fs.rmSync(temp, { force: true });
  }
  return ref;
}

function checkCompleteness(ctx) {
  const script = ctx.completenessScript;
  const r = runScript(ctx.root, script, ['--mode', 'pr', '--base', ctx.base, '--head', ctx.head], 120000);
  const result = exitResult(r);
  const note = result === 'error' ? `completeness check could not run: ${r.error ? r.error.message : firstLine(r.stderr) || `exit ${r.status}`}`
    : 'recorded by tools/factory/sync.mjs from tools/completeness/check.mjs';
  return { gate: 'packets-verified', result, note, evidence: [`completeness:${ctx.sha7}`], observation: { exitCode: r.status } };
}

// check-fidelity-attest.mjs takes --base and --head (and an optional --pr-body-file); it reads
// docs/prototypes/registry.json from the cwd, so it runs from the root.
function checkFidelity(ctx) {
  const r = runScript(ctx.root, ctx.fidelityScript, ['--base', ctx.base, '--head', ctx.head], 60000);
  let result = exitResult(r);
  if (result === 'pass' && /no approved-prototype screen touched/u.test(r.stdout ?? '')) result = 'skipped';
  const note = result === 'error' ? `fidelity check could not run: ${r.error ? r.error.message : firstLine(r.stderr) || `exit ${r.status}`}`
    : 'recorded by tools/factory/sync.mjs from tools/ci/check-fidelity-attest.mjs';
  return { gate: 'fidelity-gate', result, note, evidence: [`fidelity:${ctx.sha7}`], observation: { exitCode: r.status } };
}

function checkCi(ctx) {
  const gh = ctx.gh;
  const args = ['api', `repos/{owner}/{repo}/commits/${ctx.head}/check-runs`, '--paginate', '-q', JQ];
  const viaNode = /\.(mjs|js|cjs)$/iu.test(gh);
  const r = spawnSync(viaNode ? process.execPath : gh, viaNode ? [gh, ...args] : args,
    { cwd: ctx.root, encoding: 'utf8', timeout: ctx.ghTimeout, windowsHide: true });
  const fail = (why) => ({ gate: 'ci-green', result: 'error', note: `gh failed: ${why}` });
  if (r.error) return fail(r.error.message);
  if (r.status !== 0) return fail(firstLine(r.stderr) || `exit ${r.status}`);
  const out = interpretChecks(r.stdout, ctx.requiredChecks);
  if (out.result === 'error') return fail(out.note);
  return { gate: 'ci-green', result: out.result, note: out.note, evidence: [`ci:${ctx.sha7}:${out.count} checks`], observation: { checks: r.stdout } };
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
  const enforced = evidenceEnforced();
  checkPrepushArgument(options.prepush, enforced);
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
    const head = resolveCommit(root, headRef);
    requireValid(head, `Cannot resolve --head ${headRef}`);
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
  const archives = (name) => name === 'prepush' ? !legacyPrepush(options.prepush) : enforced;
  const latestResultFile = run.some(archives) ? resultPath({ cwd: root, runner: (command, args, opts) =>
    execFileSync(command, args, { ...opts, timeout: 10000, windowsHide: true }) }) : null;
  for (const name of run) {
    const archive = archives(name);
    let checked;
    if (name === 'prepush') {
      checked = archive ? checkPrepush(ctx, options.prepush, state.links?.branch, latestResultFile) :
        { gate: name, result: options.prepush, evidence: [`prepush:${ctx.sha7}`], note: 'recorded by tools/ci/prepush.sh' };
    } else if (name === 'packets-verified') checked = checkCompleteness(ctx);
    else if (name === 'fidelity-gate') checked = checkFidelity(ctx);
    else checked = checkCi(ctx);
    const { evidence: legacyEvidence = [], ...entry } = checked;
    const unchanged = isUnchanged(state, name, entry.result, ctx.head);
    if (unchanged && !(name === 'prepush' && archive)) {
      log(`sync: ${name} unchanged`);
      continue;
    }
    let evidence = legacyEvidence;
    let detail = evidence.join(', ') || entry.note;
    if (archive) {
      const content = JSON.stringify({ head: ctx.head, base: ctx.base, ...entry }, null, 2) + '\n';
      const ref = saveEvidence(latestResultFile, content, options.dryRun);
      const latest = state.stages[state.stage].gates.filter((record) => record.name === name).at(-1);
      if (unchanged && latest.evidence.includes(ref)) {
        log(`sync: ${name} unchanged`);
        continue;
      }
      evidence = [ref];
      detail = firstLine(entry.note);
    }
    log(`sync: ${item} ${entry.gate} ${entry.result} (${detail})`);
    if (options.dryRun) continue;
    gate(root, item, entry.gate, entry.result, { evidence, rev: ctx.head, note: entry.note });
    recorded.push(entry.gate);
  }
  if (options.commit && !options.dryRun && recorded.length) commitState(root, item, log);
  return { item, recorded };
}

function checkPrepushArgument(value, enforced = evidenceEnforced()) {
  if (value === undefined || value === true) return;
  if (legacyPrepush(value)) {
    requireValid(!enforced, '--prepush requires gate-result.json after the evidence cutover. Use --prepush <path-to-gate-result.json>.');
  } else {
    requireValid(typeof value === 'string' && path.basename(value) === 'gate-result.json', '--prepush requires a path to gate-result.json');
  }
}

export function main(args) {
  const { positionals, values } = parseArgs(args, OPTIONS, [0, 1]);
  checkPrepushArgument(values.prepush);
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
