// R4 and build constraints: a spec file excluded on this GOOS/GOARCH proves nothing here and is not a failure;
// an item with no applicable spec, or an applicable spec that runs zero or failing tests, still fails closed.
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { BACKLOG, parseBacklog } from './lib/backlog.mjs';
import { parseArgs, scan } from './lib/cli.mjs';
import { git } from './lib/repository.mjs';
import { runNamedSpecDetailed, specEvidence, testKey } from './lib/specs.mjs';

const here = process.platform === 'win32' ? 'windows' : 'linux';
const elsewhere = here === 'windows' ? '!windows' : 'windows';
const pass = 'func TestBL7Ok(t *testing.T) {}\n';
const fail = 'func TestBL7Bad(t *testing.T) { t.Fatal("no") }\n';
// Names the ID but no test runs: applicable, matches the name pattern, yet the targeted run executes nothing.
const skipped = 'func TestBL7Skips(t *testing.T) { t.Skip("x") }\n';
const head = (tag) => (tag ? '//go:build ' + tag + '\n\n' : '') + 'package p\n\nimport "testing"\n\n// BL-7\n';

function scenario(spec, entries) {
  const root = mkdtempSync(join(tmpdir(), 'unravis-buildtag-'));
  try {
    const files = { 'go.mod': 'module example.com/p\n\ngo 1.21\n' };
    for (const [name, body] of Object.entries(entries)) files['p/' + name] = body;
    for (const [name, body] of Object.entries(files)) {
      mkdirSync(dirname(join(root, name)), { recursive: true });
      writeFileSync(join(root, name), body);
    }
    const item = parseBacklog('- [x] **BL-7** Test: p/' + spec)[0];
    const plan = specEvidence(item, (f) => files[f], Object.keys(files));
    assert.equal(plan.problem, undefined);
    return runNamedSpecDetailed(plan, root);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
}

// Sibling proves the ID through its doc comment alone (its test name does not carry the ID).
assert.equal(scenario('a_other_test.go', {
  'a_other_test.go': head(elsewhere) + pass.replace('BL7Ok', 'BL7Other'),
  'a_here_test.go': head(here).replace('// BL-7\n', '') + '// BL-7: documented here.\nfunc TestSomethingElse(t *testing.T) {}\n',
}).verdict, 'passed');

// Named file is excluded here; a sibling for the same ID is applicable and passes: proven.
assert.equal(scenario('a_other_test.go', {
  'a_other_test.go': head(elsewhere) + pass.replace('BL7Ok', 'BL7Other'),
  'a_here_test.go': head(here) + pass,
}).verdict, 'passed');

// Every spec naming the ID is excluded here: fails closed.
const none = scenario('a_other_test.go', { 'a_other_test.go': head(elsewhere) + pass });
assert.match(none.verdict, /^no applicable spec on /);

// Applicable spec whose targeted run executes no passing named test: still fails.
assert.equal(scenario('a_here_test.go', { 'a_here_test.go': head(here) + skipped }).verdict, 'did not pass every named test');

// Both applicable, one failing: fails.
assert.equal(scenario('a_here_test.go', {
  'a_here_test.go': head('') + pass,
  'b_test.go': head('') + fail,
}).verdict, 'failed');

// A sibling whose tests all skip is ignored next to a passing spec, and proves nothing on its own.
assert.equal(scenario('a_here_test.go', {
  'a_here_test.go': head('') + pass,
  'b_test.go': head('') + skipped,
}).verdict, 'passed');
assert.equal(scenario('a_other_test.go', {
  'a_other_test.go': head(elsewhere) + pass.replace('BL7Ok', 'BL7Other'),
  'b_test.go': head('') + skipped,
}).verdict, 'did not pass every named test');

// Applicable spec passes alone.
assert.equal(scenario('a_here_test.go', { 'a_here_test.go': head('') + pass }).verdict, 'passed');
// The real scan, not only specEvidence: the file list it builds must include sibling test files (rc.98, SWP-1213-5).
const repo = mkdtempSync(join(tmpdir(), 'unravis-buildtag-repo-'));
try {
  const put = (name, body) => {
    mkdirSync(dirname(join(repo, name)), { recursive: true });
    writeFileSync(join(repo, name), body);
  };
  put(BACKLOG, '- [x] **BL-7** Test: internal/p/a_other_test.go\n');
  put('internal/p/a_other_test.go', head(elsewhere) + pass.replace('BL7Ok', 'BL7Other'));
  put('internal/p/a_here_test.go', head(here) + pass);
  git(repo, ['init', '--quiet']);
  git(repo, ['add', '.']);
  git(repo, ['-c', 'user.name=t', '-c', 'user.email=t@example.invalid', '-c', 'commit.gpgSign=false', '-c', 'core.hooksPath=none', 'commit', '--quiet', '-m', 'x']);
  const plans = [];
  await scan(parseArgs(['--root', repo, '--mode', 'release', '--head', 'HEAD', '--today', '2026-12-02']),
    { file: join(repo, 'cache.json'), runner: (plan) => { plans.push(plan); return 'passed'; } });
  assert.deepEqual(plans.map((plan) => plan.siblings?.map((s) => s.file)), [['internal/p/a_here_test.go']]);
} finally {
  rmSync(repo, { recursive: true, force: true });
}
// An edited sibling changes the cache key.
const keyOf = (body) => testKey(specEvidence(parseBacklog('- [x] **BL-7** Test: p/a_test.go')[0],
  (f) => ({ 'p/a_test.go': '// BL-7\n' + pass, 'p/b_test.go': body })[f], ['p/a_test.go', 'p/b_test.go']), pass, 'd');
assert.notEqual(keyOf('// BL-7\n' + fail), keyOf('// BL-7\n' + fail.replace('"no"', '"other"')));
console.log('test-build-tags ok');
