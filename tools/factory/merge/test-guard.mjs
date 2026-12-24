import { test } from 'node:test';
import assert from 'node:assert/strict';
import { evaluateGuard } from './guard.mjs';

const head = 'a'.repeat(40);
const old = 'b'.repeat(40);
const baseSha = 'c'.repeat(40);
const gates = ['packets-verified', 'prepush', 'merge-sentinel', 'ci-green'];
const policy = { owner: 'abhinavjp', factory: 'factory-bot[bot]', requiredGates: gates };
const observation = (entries, rev = head) => ({ head: rev, complete: true, entries });
const review = () => ({ verified: true, gate: 'merge-sentinel', state: 'pass', rev: head, baseSha,
  model: 'claude-opus-5-5', modelSource: 'transport', evidence: 'review.json' });

function scenario(path = 'src/app.js') {
  return {
    level: 2,
    pr: { head, baseSha, changedFiles: 1, headBranch: 'claude/task', draft: false, mergeable: true,
      author: 'abhinavjp', headRepo: 'abhinavjp/unravis', baseRepo: 'abhinavjp/unravis', base: 'develop' },
    files: observation([{ filename: path, status: 'modified' }]),
    labels: observation([]),
    blockers: observation([]),
    risk: observation([{ path, risky: false }]),
    statuses: observation(gates.map((gate) => ({ context: `factory/${gate}`, state: 'success', rev: head, baseSha }))),
  };
}

function held(input, reason, rules = policy) {
  const result = evaluateGuard(input, rules);
  assert.equal(result.decision, 'hold');
  assert.ok(result.reasons.some((entry) => entry.includes(reason)), JSON.stringify(result.reasons));
}

function excluded(path) {
  held(scenario(path), `excluded path: ${path}`);
}

function excludedFileList(paths) {
  const input = scenario();
  input.files.entries = [
    { filename: 'src/app.js', status: 'modified' },
    ...paths.map((filename, i) => ({ filename, status: i % 2 ? 'added' : 'modified' })),
  ];
  input.pr.changedFiles = input.files.entries.length;
  input.risk.entries = input.files.entries.map(({ filename }) => ({ path: filename, risky: false }));
  assert.deepEqual(evaluateGuard(input, policy), {
    decision: 'hold', reasons: paths.map((path) => `excluded path: ${path}`),
  });
  for (const path of paths) for (const status of ['renamed', 'copied']) for (const previous of [true, false]) {
    const single = scenario();
    const filename = previous ? 'src/other.js' : path;
    const previous_filename = previous ? path : 'src/other.js';
    single.files.entries.push({ filename, status, previous_filename });
    single.pr.changedFiles = single.files.entries.length;
    single.risk.entries.push({ path: filename, risky: false }, { path: previous_filename, risky: false });
    assert.deepEqual(evaluateGuard(single, policy), { decision: 'hold', reasons: [`excluded path: ${path}`] });
  }
}

test('excl-factory-tools', () => excluded('tools/factory/lib/control.mjs'));
test('excl-github', () => excluded('.github/workflows/ci.yml'));
test('excl-ci', () => excluded('tools/ci/prepush.sh'));
test('excl-routing', () => excluded('routing.json'));
test('excl-fidelity', () => excluded('docs/prototypes/fidelity/screen.json'));
test('excl-prototype-tools', () => excluded('tools/prototypes/gate.mjs'));

test('agent-instructions-and-hook-directories-are-excluded', () => {
  excludedFileList([
    '.claude/settings.json', '.claude/hooks/preflight.mjs', 'sub/.CLAUDE/settings.local.json',
    'CLAUDE.md', 'docs/claude.md', 'nested/AGENTS.md', 'sub/Agents.Md',
    '.githooks/pre-commit', 'sub/.githooks/check.mjs', '.husky/pre-commit', 'sub/.HUSKY/hook.mjs',
  ]);
});

test('all-command-entry-points-are-excluded', () => {
  excludedFileList([
    'cmd/unravis-releases/main.go', 'cmd/unravis-ci/main.go', 'cmd/unravis-setup/main.go',
    'cmd/unravis-keeper/main.go', 'cmd/other-tool/main.go', 'CMD/migrate/main.go',
  ]);
});

test('launchers-and-workflow-yaml-are-excluded', () => {
  excludedFileList([
    'scripts/module.ps1', 'scripts/module.PSM1', 'scripts/module.psd1', 'scripts/run.sh',
    'scripts/run.bash', 'db/query.sql', 'scripts/run.cmd', 'scripts/run.bat', 'scripts/run.vbs',
    '.github/actions/run.js', '.github/actions/run.psm1', 'workflows/build.yml',
    'tools/workflows/check.YAML', 'nested/WORKFLOWS/ci.yml',
  ]);
});

test('secret-substrings-and-file-types-are-excluded', () => {
  excludedFileList([
    'internal/monkey-patch.go', 'src/SECRETstore.go', 'src/tokenizer.go', 'src/passwd.go',
    'src/credentials.go', 'src/cryptography.go', 'src/codesigning.go', 'src/certificate.go',
    'src/author.go', 'src/keeper.go', 'src/aKeYb/logic.go', 'src/MYSECRETvalue/logic.go',
    '.env', '.env.local', 'config/.ENV.production',
    'data/id.pem', 'data/id.PFX', 'data/id.p12', 'data/id.key', 'data/id.crt',
    'data/id.cer', 'data/id.jks', 'data/id.asc', 'data/id.gpg',
  ]);
});

test('nested-manifests-lockfiles-and-tool-configs-are-excluded', () => {
  excludedFileList([
    'app/package.json', 'app/package-lock.json', 'app/pnpm-lock.yaml', 'app/yarn.lock',
    'module/go.mod', 'module/go.sum', 'module/.golangci.yml', 'module/.golangci.yaml',
    'sub/.gitignore', 'sub/.gitattributes', 'sub/.editorconfig', 'sub/.npmrc', 'sub/.nvmrc',
    'sub/Dockerfile.dev', 'ui/vite.config.ts', 'ui/tsconfig.app.json', 'ui/tsconfig.json',
    'ui/.eslintrc', 'ui/.eslintrc.cjs', 'ui/eslint.config.js', 'ui/.eslintignore',
    'ui/PACKAGE.JSON', 'ui/ESLINT.CONFIG.MJS',
  ]);
});

test('risky-needs-opus-at-head', () => {
  const input = scenario('internal/server/handler.go');
  input.risk.entries[0].risky = true;
  held(input, 'need a verified Opus');
  input.opus = { ...review(), rev: old };
  held(input, 'need a verified Opus');
  for (const bad of [
    { verified: false }, { gate: 'goal-recorded' }, { state: 'fail' },
    { model: 'claude-sonnet-5-5' }, { model: 'fake-opus' }, { modelSource: 'result' }, { evidence: '' },
  ]) {
    input.opus = { ...review(), ...bad };
    held(input, 'need a verified Opus');
  }
  input.opus = review();
  assert.deepEqual(evaluateGuard(input, policy), { decision: 'merge', reasons: [] });
});

test('author-not-owner-held', () => {
  const input = scenario();
  input.pr.author = 'dependabot[bot]';
  held(input, 'author');
  input.pr.author = 'factory-bot[bot]';
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
});

test('hold-label-held', () => {
  const input = scenario();
  input.labels.entries.push('HOLD');
  held(input, 'hold label');
});

test('open-blocker-held', () => {
  const input = scenario();
  input.blockers.entries.push({ id: 'B1', resolvedAt: null });
  held(input, 'Open blocker: B1');
  input.blockers.entries[0].resolvedAt = '2026-12-09T12:00:00Z';
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
});

test('gate-not-success-held', () => {
  for (const state of ['failure', 'error', 'pending', 'neutral', null, undefined]) {
    const input = scenario();
    input.statuses.entries[0].state = state;
    held(input, 'packets-verified is not success');
  }
});

test('gate-on-old-sha-held', () => {
  const input = scenario();
  input.statuses.entries[0].rev = old;
  held(input, 'packets-verified is not at head');
  input.statuses = observation(input.statuses.entries, old);
  held(input, 'Gate statuses are unknown or incomplete at head');
});

test('all-clear-merges', () => {
  const input = scenario();
  const before = structuredClone(input);
  assert.deepEqual(evaluateGuard(input, policy), { decision: 'merge', reasons: [] });
  assert.deepEqual(input, before);
  assert.deepEqual(evaluateGuard(input, policy), evaluateGuard(input, policy));
});

test('decisions-tool-excluded', () => excluded('tools/decisions/validate.mjs'));

test('missing-required-gates-held', () => {
  const input = scenario();
  input.statuses.entries.pop();
  held(input, 'Missing required gate: ci-green');
  input.statuses.entries = [];
  held(input, 'Gate statuses are unknown or incomplete at head');
  held(scenario(), 'required gate list', { ...policy, requiredGates: ['ci-green'] });
  held(scenario(), 'Missing required gate: decisions-recorded',
    { ...policy, requiredGates: [...gates, 'decisions-recorded'] });
});

test('exclusions-resist-renames-and-path-tricks', () => {
  for (const path of ['tools/factory/x', '.github/x', 'tools/ci/x', 'routing.json',
    'docs/prototypes/fidelity/x', 'tools/prototypes/x', 'tools/decisions/x']) {
    const input = scenario();
    input.files.entries = [{ filename: 'safe.txt', status: 'renamed', previous_filename: path }];
    input.risk.entries = [{ path: 'safe.txt', risky: false }, { path, risky: false }];
    held(input, `excluded path: ${path}`);
    input.files.entries[0].status = 'copied';
    held(input, `excluded path: ${path}`);
    input.files.entries = [{ filename: path.toUpperCase(), status: 'removed' }];
    held(input, 'excluded path:');
  }
  for (const path of ['tools/ci/../factory/x', './tools/ci/x', '/tools/ci/x', 'tools\\ci\\x',
    'tools//ci/x', 'tools/ci/x\0.txt', 'C:/tools/ci/x', 'tools/ci./x', '.github /x']) {
    held(scenario(path), 'Changed file entry is invalid');
  }
  const renamed = scenario();
  renamed.files.entries[0].status = 'renamed';
  held(renamed, 'Changed file entry is invalid');
  for (const safe of ['tools/factory-extra/x', '.github-extra/x', 'tools/ci-extra/x',
    'docs/prototypes/fidelity-extra/x', 'tools/prototypes-extra/x', 'tools/decisions-extra/x', 'routing.json.txt']) {
    assert.equal(evaluateGuard(scenario(safe), policy).decision, 'merge', safe);
  }
});

test('unknown-inputs-and-partial-observations-hold', () => {
  for (const field of ['files', 'labels', 'blockers', 'risk', 'statuses']) {
    for (const value of [undefined, null, { unknown: true }, observation([], old), { ...observation([]), complete: false }]) {
      const input = scenario();
      input[field] = value;
      assert.equal(evaluateGuard(input, policy).decision, 'hold', `${field}: ${JSON.stringify(value)}`);
    }
  }
  assert.equal(evaluateGuard(null, policy).decision, 'hold');
  assert.equal(evaluateGuard(scenario(), null).decision, 'hold');
  const input = scenario();
  input.pr.head = old;
  held(input, 'incomplete at head');
  input.pr.head = 'x';
  held(input, 'head is unknown or invalid');
});

test('risk-classification-covers-every-changed-path', () => {
  const input = scenario();
  input.files.entries.push({ filename: 'internal/server/new.go', status: 'added' });
  input.pr.changedFiles = 2;
  held(input, 'Risk classification missing: internal/server/new.go');
  input.risk.entries.push({ path: 'internal/server/new.go', risky: true });
  held(input, 'need a verified Opus');
  input.opus = review();
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
  input.risk.entries.push({ path: 'internal/server/new.go', risky: false });
  held(input, 'Risk classification entry is invalid');
  input.risk.entries = [{ path: 'src/app.js', risky: false }, { path: 'internal/server/new.go', risky: 'false' }];
  held(input, 'Risk classification entry is invalid');
});

test('invalid-or-ambiguous-security-facts-hold', () => {
  const tests = [
    [(x) => { x.pr.headRepo = 'someone/fork'; }, 'fork'],
    [(x) => { x.pr.base = 'master'; }, 'develop'],
    [(x) => { x.labels.entries.push(null); }, 'Label is invalid'],
    [(x) => { x.blockers.entries.push({ id: 'B1' }); }, 'Blocker is invalid'],
    [(x) => { x.blockers.entries.push({ id: 'B1', resolvedAt: 'not-a-date' }); }, 'Blocker is invalid'],
    [(x) => { x.statuses.entries.push({ ...x.statuses.entries[0], state: 'failure' }); }, 'Duplicate gate'],
    [(x) => { x.statuses.entries.push({ context: 'factory/other', state: 'pending', rev: head }); }, 'not success'],
    [(x) => { x.statuses.entries[0].context = 'other/prepush'; }, 'Gate status is invalid'],
    [(x) => { delete x.statuses.entries[0].rev; }, 'not at head'],
  ];
  for (const [mutate, reason] of tests) {
    const input = scenario();
    mutate(input);
    held(input, reason);
  }
  held(scenario(), 'author policy', { ...policy, factory: '' });
  const sparse = [...gates];
  sparse.length++;
  held(scenario(), 'required gate list', { ...policy, requiredGates: sparse });
});

test('reports-independent-hold-reasons', () => {
  const input = scenario('tools/factory/guard.mjs');
  input.pr.author = 'stranger';
  input.labels.entries.push('hold');
  input.blockers.entries.push({ id: 'B2', resolvedAt: null });
  input.statuses.entries[0].state = 'pending';
  const result = evaluateGuard(input, policy);
  for (const reason of ['excluded path', 'author', 'hold label', 'Open blocker', 'not success']) {
    assert.ok(result.reasons.some((entry) => entry.includes(reason)), reason);
  }
});

test('authority-paths-excluded-on-both-sides-of-renames-and-copies', () => {
  const paths = [
    'docs/factory/ledger.jsonl', 'docs/factory/vision/plan.md', 'docs/factory/evidence/report.json',
    '.forge/round/answer.json', '.forge/factory-complete', 'docs/ci/policy.md',
    'docs/release', 'docs/release-notes.md', 'docs/releases/version.md',
    'tools/release/run.mjs', 'tools/remote/run.mjs', 'tools/salt/config.json',
    'tools/security/check.mjs', 'tools/maint/job.mjs', 'web/src/app.js', 'web/dist/index.html',
    'package.json', 'package-lock.json', 'go.mod', 'go.sum', 'pnpm-lock.yaml', 'yarn.lock',
    '.gitmodules', '.gitattributes', '.githooks/pre-commit', 'CODEOWNERS', 'docs/CODEOWNERS',
    'Dockerfile', 'sub/Dockerfile.dev', 'sub/script.ps1', 'sub/script.sh', 'sub/query.sql',
    'releases/v1/data.json',
    'internal/auth/handler.go', 'internal/crypto.go', 'internal/secret_store.go',
    'internal/token.test.go', 'internal/password/handler.go', 'internal/credential-file.go',
    'internal/keystore.go', 'internal/signing.go', 'internal/key.go',
    'outside/auth/handler.js', 'internal/apiKey.go', 'internal/authHandler.go', 'internal/secretStore.go',
  ];
  for (const path of paths) for (const variant of [path, path.toUpperCase()]) {
    for (const status of ['renamed', 'copied']) for (const previous of [true, false]) {
      const input = scenario();
      const filename = previous ? 'safe.txt' : variant;
      const previous_filename = previous ? variant : 'safe.txt';
      input.files.entries = [{ filename, status, previous_filename }];
      input.risk.entries = [{ path: filename, risky: false }, { path: previous_filename, risky: false }];
      held(input, `excluded path: ${variant}`);
    }
  }
});

test('unrelated-e2e-and-internal-files-remain-eligible', () => {
  for (const path of [
    'tools/e2e/runner.mjs', 'internal/server/handler.go', 'src/app.js',
    'cmd-extra/main.go', '.claude-extra/settings.json', '.husky-extra/pre-commit',
    'docs/workflows/build.md', 'docs/workflows-extra/build.yaml', 'ui/tsconfig.json.example',
  ]) {
    assert.deepEqual(evaluateGuard(scenario(path), policy), { decision: 'merge', reasons: [] }, path);
  }
  excluded('internal/monkey.go');
  excluded('tools/e2e/runner.sh');
  excluded('internal/server/token.go');
});

test('changed-file-count-is-required-and-capped', () => {
  for (const count of [undefined, null, '1', -1, 0, 2, 1.1, NaN, Infinity]) {
    const input = scenario();
    input.pr.changedFiles = count;
    held(input, 'Changed file count');
  }
  for (const count of [300, 301]) {
    const input = scenario();
    input.files.entries = Array.from({ length: count }, (_, i) => ({ filename: `src/file-${i}.js`, status: 'modified' }));
    input.risk.entries = input.files.entries.map(({ filename }) => ({ path: filename, risky: false }));
    input.pr.changedFiles = count;
    if (count === 300) assert.deepEqual(evaluateGuard(input, policy), { decision: 'merge', reasons: [] });
    else held(input, 'too many files');
  }
  const input = scenario();
  input.pr.changedFiles = 301;
  held(input, 'too many files');
  held(input, 'Changed file count');
  input.pr.changedFiles = 1;
  input.files.entries = Array.from({ length: 301 }, () => ({ filename: 'src/app.js', status: 'modified' }));
  held(input, 'too many files');
  held(input, 'Changed file count');
});

test('duplicate-file-entries-cannot-disguise-a-missing-path', () => {
  for (const filename of ['src/app.js', 'SRC/APP.JS']) {
    const input = scenario();
    input.pr.changedFiles = 2;
    input.files.entries.push({ filename, status: 'modified' });
    if (filename !== 'src/app.js') input.risk.entries.push({ path: filename, risky: false });
    held(input, 'Duplicate changed file');
  }
});

test('base-sha-is-required-on-pr-and-every-gate', () => {
  for (const value of [undefined, null, '', 'c', old, 'C'.repeat(40), 'c'.repeat(39)]) {
    const input = scenario();
    input.pr.baseSha = value;
    held(input, 'base');
  }
  for (let i = 0; i < gates.length; i++) for (const value of [undefined, null, old, 'bad']) {
    const input = scenario();
    input.statuses.entries[i].baseSha = value;
    held(input, 'base');
  }
  const input = scenario();
  input.statuses.baseSha = old;
  held(input, 'base');
  input.statuses.baseSha = baseSha;
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
  input.risk.entries[0].risky = true;
  input.opus = { ...review(), baseSha: old };
  held(input, 'need a verified Opus');
  delete input.opus.baseSha;
  held(input, 'need a verified Opus');
  input.opus = review();
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
  input.risk.entries[0].risky = false;
  input.opus.baseSha = old;
  held(input, 'Opus review is not at base');
  delete input.opus;
  input.pr.baseSha = 'c'.repeat(64);
  for (const status of input.statuses.entries) status.baseSha = input.pr.baseSha;
  input.statuses.baseSha = input.pr.baseSha;
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
});

test('branch-fork-draft-and-mergeability-fail-closed', () => {
  for (const value of [undefined, null, '', 'claude/', 'Claude/task', 'feature/task', 'xclaude/task', 'claude/bl-11-factory', 'claude/x-FACTORY']) {
    const input = scenario();
    input.pr.headBranch = value;
    held(input, 'branch');
  }
  for (const [field, values] of [
    ['headRepo', [undefined, null, '', 'other/repo']],
    ['baseRepo', [undefined, null, '', 'other/repo']],
    ['draft', [undefined, null, true, 0, 'false']],
    ['mergeable', [undefined, null, false, 1, 'true']],
  ]) for (const value of values) {
    const input = scenario();
    input.pr[field] = value;
    held(input, field === 'draft' ? 'draft' : field === 'mergeable' ? 'mergeable' : 'fork');
  }
});

test('autonomy-level-must-be-known-and-at-least-two', () => {
  for (const level of [undefined, null, false, '2', NaN, Infinity, -1, 0, 1, 1.99]) {
    const input = scenario();
    input.level = level;
    held(input, 'level below 2');
  }
  for (const level of [2, 3]) {
    const input = scenario();
    input.level = level;
    assert.deepEqual(evaluateGuard(input, policy), { decision: 'merge', reasons: [] });
  }
});
