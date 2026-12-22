// R4 and build constraints: a spec file excluded on this GOOS/GOARCH proves nothing here and is not a failure;
// an item with no applicable spec, or an applicable spec that runs zero or failing tests, still fails closed.
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { parseBacklog } from './lib/backlog.mjs';
import { runNamedSpecDetailed, specEvidence } from './lib/specs.mjs';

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

// Applicable spec passes alone.
assert.equal(scenario('a_here_test.go', { 'a_here_test.go': head('') + pass }).verdict, 'passed');
console.log('test-build-tags ok');
