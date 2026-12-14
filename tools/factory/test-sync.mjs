// Offline test for sync.mjs: temp git repos, stub scripts for completeness and gh.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { configureGitIdentity, installGitIdentity } from './git-test-helper.mjs';
import { init, parseLinks, readState } from './lib/state.mjs';
import { interpretChecks, plan, sync } from './sync.mjs';

const script = resolve(dirname(fileURLToPath(import.meta.url)), 'sync.mjs');
const dirs = [];
const restoreGitIdentity = installGitIdentity();
const previousConfig = { GIT_CONFIG_GLOBAL: process.env.GIT_CONFIG_GLOBAL, GIT_CONFIG_SYSTEM: process.env.GIT_CONFIG_SYSTEM };
Object.assign(process.env, {
  GIT_CONFIG_GLOBAL: process.platform === 'win32' ? 'NUL' : '/dev/null', GIT_CONFIG_SYSTEM: process.platform === 'win32' ? 'NUL' : '/dev/null',
});

const git = (cwd, ...args) => {
  const r = spawnSync('git', ['-c', 'commit.gpgsign=false', ...args], { cwd, encoding: 'utf8' });
  assert.equal(r.status, 0, `git ${args.join(' ')}: ${r.stderr}`);
  return r.stdout.trim();
};
function repo(stage = 'implement') {
  const root = mkdtempSync(join(tmpdir(), 'sync-'));
  dirs.push(root);
  git(root, 'init', '-q', '-b', 'main');
  configureGitIdentity(root);
  writeFileSync(join(root, 'README.md'), 'x\n');
  git(root, 'add', '-A'); git(root, 'commit', '-q', '-m', 'base');
  git(root, 'checkout', '-q', '-b', 'feat/x');
  init(root, 'x', 't', { links: parseLinks({ branch: 'feat/x' }), stage });
  return root;
}
const stub = (root, name, body) => { const f = join(root, name); writeFileSync(f, body); return f; };
const gates = (root, stage = 'implement') => readState(root, 'x').stages[stage].gates;
const capture = () => { const lines = []; return { lines, log: (l) => lines.push(l) }; };
const cli = (root, ...args) => {
  const r = spawnSync(process.execPath, [script, '--root', root, ...args], { cwd: root, encoding: 'utf8', env: process.env });
  return { code: r.status, out: r.stdout + r.stderr };
};

try {
  // interpretChecks.
  const run = (status, conclusion) => ({ status, conclusion });
  assert.equal(interpretChecks(JSON.stringify({ check_runs: [run('completed', 'success'), run('completed', 'skipped'), run('completed', 'neutral')] })).result, 'pass');
  assert.equal(interpretChecks(JSON.stringify([run('completed', 'success'), run('completed', 'timed_out')])).result, 'fail');
  assert.equal(interpretChecks(JSON.stringify(run('completed', 'success')) + '\n' + JSON.stringify(run('completed', 'action_required'))).result, 'fail');
  assert.equal(interpretChecks(JSON.stringify([run('completed', 'success'), run('in_progress', null)])).result, 'uncertain');
  assert.equal(interpretChecks('').result, 'uncertain');
  assert.equal(interpretChecks('{"check_runs":[]}').count, 0);
  assert.equal(interpretChecks('not json').result, 'error');

  // plan.
  const p = plan({ stage: 'implement' }, ['prepush', 'ci-green']);
  assert.deepEqual(p.run, ['prepush']);
  assert.match(p.skipped[0], /^sync: ci-green not recorded: item is at implement, gate belongs to merge$/);

  // prepush: recorded with rev = head sha, idempotent.
  let root = repo();
  let head = git(root, 'rev-parse', 'HEAD');
  let c = capture();
  sync({ root, prepush: 'pass', log: c.log });
  let g = gates(root);
  assert.equal(g.length, 1);
  assert.equal(g[0].name, 'prepush'); assert.equal(g[0].result, 'pass'); assert.equal(g[0].rev, head);
  assert.deepEqual(g[0].evidence, [`prepush:${head.slice(0, 7)}`]);
  assert.equal(g[0].note, 'recorded by tools/ci/prepush.sh');
  assert.match(c.lines[0], new RegExp(`^sync: x prepush pass \\(prepush:${head.slice(0, 7)}\\)$`));
  c = capture();
  sync({ root, prepush: 'pass', log: c.log });
  assert.equal(gates(root).length, 1);
  assert.deepEqual(c.lines, ['sync: prepush unchanged']);
  sync({ root, prepush: 'fail', log: capture().log });
  assert.equal(gates(root).length, 2);
  // Via the CLI, found by branch; a failure result still exits 0.
  {
    const res = cli(root, '--prepush', 'fail', '--branch', 'feat/x');
    assert.equal(res.code, 0, res.out);
    assert.match(res.out, /unchanged/);
  }

  // Completeness stub: pass / fail / crash.
  root = repo(); head = git(root, 'rev-parse', 'HEAD');
  for (const [code, want] of [[0, 'pass'], [1, 'fail'], [3, 'error']]) {
    const completenessScript = stub(root, `c${code}.mjs`, `process.exit(${code});\n`);
    sync({ root, completeness: true, completenessScript, log: capture().log });
    const last = gates(root).at(-1);
    assert.equal(last.name, 'packets-verified'); assert.equal(last.result, want);
    assert.deepEqual(last.evidence, [`completeness:${head.slice(0, 7)}`]);
  }
  const argsScript = stub(root, 'args.mjs', `process.exit(process.argv.slice(2).join(' ') === '--mode pr --base main --head ${head}' ? 0 : 1);\n`);
  c = capture();
  sync({ root, completeness: true, completenessScript: argsScript, log: c.log });
  assert.match(c.lines[0], /packets-verified (pass|unchanged)|unchanged/);

  // Fidelity stub: skipped / pass / fail.
  root = repo();
  c = capture();
  sync({ root, fidelity: true, log: c.log });
  assert.match(c.lines[0], /fidelity-gate not recorded: item is at implement, gate belongs to prototype/);
  assert.equal(gates(root).length, 0);

  // CI via stub gh (a node script, run through process.execPath). Item must be at merge.
  const ghCase = (body) => {
    const r2 = repo('implement');
    return { r2, gh: stub(r2, 'gh.mjs', body) };
  };
  const outJson = (runs) => `console.log(${JSON.stringify(runs.map((x) => JSON.stringify(x)).join('\n'))});\n`;
  const cases = [
    ['pass', outJson([run('completed', 'success'), run('completed', 'skipped')]), 'pass', 2],
    ['fail', outJson([run('completed', 'success'), run('completed', 'failure')]), 'fail', 2],
    ['pending', outJson([run('completed', 'success'), run('queued', null)]), 'uncertain', 2],
    ['empty', 'process.stdout.write("");\n', 'uncertain', 0],
    ['crash', 'console.error("gh: not logged in\\nmore"); process.exit(4);\n', 'error', 0],
  ];
  for (const [label, body, want, n] of cases) {
    const { r2, gh } = ghCase(body);
    // Not at merge yet: not recorded and gh is not needed.
    c = capture();
    sync({ root: r2, ci: true, gh, log: c.log });
    assert.match(c.lines[0], /ci-green not recorded: item is at implement, gate belongs to merge/, label);
    assert.equal(gates(r2, 'merge').length, 0);
    // Put the item at merge by writing a state whose earlier stages pass.
    advanceToMerge(r2);
    c = capture();
    sync({ root: r2, ci: true, gh, log: c.log });
    const e = gates(r2, 'merge').at(-1);
    assert.equal(e.name, 'ci-green', label); assert.equal(e.result, want, label);
    const sha = git(r2, 'rev-parse', 'HEAD');
    if (want !== 'error') assert.deepEqual(e.evidence, [`ci:${sha.slice(0, 7)}:${n} checks`], label);
    else { assert.deepEqual(e.evidence, []); assert.match(e.note, /gh failed: gh: not logged in$/); }
    assert.equal(e.rev, sha);
  }
  // gh missing: error result, no throw.
  {
    const r2 = repo(); advanceToMerge(r2);
    sync({ root: r2, ci: true, gh: join(r2, 'nope-gh'), log: capture().log });
    assert.equal(gates(r2, 'merge').at(-1).result, 'error');
  }
  // FACTORY_GH through the CLI.
  {
    const { r2, gh } = ghCase(outJson([run('completed', 'success')]));
    advanceToMerge(r2);
    process.env.FACTORY_GH = gh;
    const res = cli(r2, '--ci');
    delete process.env.FACTORY_GH;
    assert.equal(res.code, 0, res.out);
    assert.equal(gates(r2, 'merge').at(-1).result, 'pass');
  }

  // No linked item: exit 0.
  root = repo();
  git(root, 'checkout', '-q', '-b', 'other');
  let res = cli(root, '--prepush', 'pass');
  assert.equal(res.code, 0); assert.match(res.out, /sync: no work item linked to this branch/);
  assert.equal(gates(root).length, 0);
  // Bad arguments: exit 2.
  assert.equal(cli(root, '--prepush', 'maybe').code, 2);
  assert.equal(cli(root, '--nope').code, 2);

  // --dry-run writes nothing.
  root = repo();
  res = cli(root, '--prepush', 'pass', '--dry-run');
  assert.equal(res.code, 0); assert.match(res.out, /sync: x prepush pass/);
  assert.equal(gates(root).length, 0);

  // --commit touches only the state file.
  root = repo();
  writeFileSync(join(root, 'other.txt'), 'o\n');
  writeFileSync(join(root, 'staged.txt'), 's\n');
  git(root, 'add', 'staged.txt');
  const before = git(root, 'rev-parse', 'HEAD');
  res = cli(root, '--prepush', 'pass', '--commit');
  assert.equal(res.code, 0, res.out);
  assert.notEqual(git(root, 'rev-parse', 'HEAD'), before);
  assert.equal(git(root, 'show', '--name-only', '--format=%s', 'HEAD'), 'factory: sync gates for x\n\n.forge/x/state.json');
  assert.equal(git(root, 'diff', '--cached', '--name-only'), 'staged.txt');
  // The recorded rev is the pre-commit head; a second run is unchanged only when head is unchanged,
  // so no new commit is made when nothing changes.
  const afterFirst = git(root, 'rev-parse', 'HEAD');
  res = cli(root, '--prepush', 'pass', '--commit', '--head', before);
  assert.equal(res.code, 0, res.out);
  assert.equal(git(root, 'rev-parse', 'HEAD'), afterFirst);
  assert.match(res.out, /unchanged/);

  console.log('ok');
} finally {
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
  restoreGitIdentity();
  for (const [key, value] of Object.entries(previousConfig)) {
    if (value === undefined) delete process.env[key];
    else process.env[key] = value;
  }
}

// Walk an implement-stage item to merge by recording the required passing gates and advancing.
function advanceToMerge(r2) {
  const lib = advanceLib;
  for (const [stage, names] of [['implement', ['packets-verified', 'prepush']], ['review', ['merge-sentinel']]]) {
    assert.equal(readState(r2, 'x').stage, stage);
    for (const n of names) lib.gate(r2, 'x', n, 'pass', { evidence: ['test'], manual: n === 'merge-sentinel' });
    lib.advance(r2, 'x');
  }
  assert.equal(readState(r2, 'x').stage, 'merge');
}
import * as advanceLib from './lib/state.mjs';

// Required checks: only the named checks decide; advisory failures do not.
{
  const runs = JSON.stringify([{ name: 'fast-build', status: 'completed', conclusion: 'success' }, { name: 'go-tests (2/4)', status: 'completed', conclusion: 'failure' }]);
  assert.equal(interpretChecks(runs).result, 'fail');
  assert.equal(interpretChecks(runs, ['fast-build']).result, 'pass');
  assert.equal(interpretChecks(runs, ['missing']).result, 'uncertain');
  // Each required name must be present: one passing required check does not cover another that never ran.
  const both = interpretChecks(runs, ['fast-build', 'missing']);
  assert.equal(both.result, 'uncertain');
  assert.match(both.note, /required check not found: missing$/u);
  console.log('ok required checks');
}

// A completed run passes only with success, neutral or skipped.
{
  const one = (conclusion) => interpretChecks(JSON.stringify([{ name: 'fast-build', status: 'completed', conclusion }]), ['fast-build']).result;
  assert.equal(one('startup_failure'), 'fail');
  for (const conclusion of ['stale', null, 'something-new']) assert.equal(one(conclusion), 'uncertain', String(conclusion));
  for (const conclusion of ['success', 'neutral', 'skipped']) assert.equal(one(conclusion), 'pass', conclusion);
  console.log('ok check conclusions');
}
