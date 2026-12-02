// Self-test of tools/ci/check-backlog-reach.mjs, and the real file. Run: node tools/ci/test-backlog-reach.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkBacklogReach, fieldsOf, tagsOf, validPath, testFilesOf, tickedIds, loadBaseline } from './check-backlog-reach.mjs';

const exists = new Set(['tools/e2e/specs/a.spec.ts', 'internal/x/x_test.go']);
const opts = { baselineIds: new Set(['OLD-1']), fileExists: (p) => exists.has(p) };
const run = (t, o = opts) => checkBacklogReach(t, o).map((p) => p.id);

// Tags and fields.
assert.deepEqual(tagsOf(' [Must, UI, deferred: needs approval] text'), ['must', 'ui', 'deferred']);
assert.deepEqual(tagsOf(' no tag here'), []);
assert.deepEqual(fieldsOf(' [UI] x. Path: Home > More > Blackbox; Test: tools/e2e/specs/a.spec.ts (done 2026-12-02, rc79)'),
  { Path: 'Home > More > Blackbox', Test: 'tools/e2e/specs/a.spec.ts' });
assert.deepEqual(fieldsOf(' x Group: blackbox-check.'), { Group: 'blackbox-check' });
assert.equal(fieldsOf(' prose about Path: nothing').Path, 'nothing'); // a plain word still parses; validPath rejects it below
assert.equal(validPath('nothing'), false);
assert.equal(validPath('Home > More > Blackbox'), true);
assert.equal(validPath('home>More'), true);
assert.equal(validPath('CLI: unravis capabilities'), true);
assert.equal(validPath('MCP: audit_list_sources'), true);
assert.equal(validPath('Home'), false);
assert.deepEqual(testFilesOf('`a.spec.ts`, b.spec.ts#case'), ['a.spec.ts', 'b.spec.ts']);

// An open item is never asked.
assert.deepEqual(run('- [ ] **NEW-1** [UI] x\n'), []);
// A ticked UI or backend item needs Path and Test.
assert.deepEqual(run('- [x] **NEW-1** [UI] x\n'), ['NEW-1']);
assert.deepEqual(run('- [x] **NEW-1** [Must, backend] x Path: CLI: unravis x\n'), ['NEW-1']);
assert.deepEqual(run('- [x] **NEW-1** [UI] x Path: Home > More > Blackbox; Test: tools/e2e/specs/a.spec.ts\n'), []);
assert.deepEqual(run('- [x] **NEW-1** [backend] x Path: MCP: audit_list_sources; Test: internal/x/x_test.go\n'), []);
// A Path that does not start at home is refused; so is a Test file that does not exist.
assert.deepEqual(run('- [x] **NEW-1** [UI] x Path: the Blackbox panel; Test: tools/e2e/specs/a.spec.ts\n'), ['NEW-1']);
assert.deepEqual(run('- [x] **NEW-1** [UI] x Path: Home > More; Test: tools/e2e/specs/missing.spec.ts\n'), ['NEW-1']);
// "backend only" is never ticked, whatever else it says.
assert.deepEqual(run('- [x] **NEW-1** [Must, backend only] x Path: Home > More; Test: tools/e2e/specs/a.spec.ts\n'), ['NEW-1']);
// Other tags are not asked; a Group makes the item ask.
assert.deepEqual(run('- [x] **NEW-1** [Docs] x\n- [x] **NEW-2** [prototype] y\n- [x] **NEW-3** z\n'), []);
assert.deepEqual(run('- [x] **NEW-1** [Docs] x Group: g\n'), ['NEW-1']);
// Baseline: ticked before the rule.
assert.deepEqual(run('- [x] **OLD-1** [UI] x\n'), []);
// Continuation lines belong to the item; a fenced example is skipped; dropped items are skipped.
assert.deepEqual(run('- [x] **NEW-1** [UI] x\n  Path: Home > More; Test: tools/e2e/specs/a.spec.ts\n'), []);
assert.deepEqual(run('```\n- [x] **NEW-1** [UI] x\n```\n- [~] **NEW-2** [UI] y\n'), []);
// CRLF.
assert.deepEqual(run('- [x] **NEW-1** [UI] x\r\n'), ['NEW-1']);
assert.deepEqual(tickedIds('- [x] **A-1** a\n- [ ] **A-2** b\n  - [X] **A-3** c\n'), ['A-1', 'A-3']);

// The real file against the real baseline and the real test files.
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..', '..');
const real = checkBacklogReach(fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8'), {
  baselineIds: loadBaseline(path.join(here, 'backlog-reach-baseline.txt')),
  fileExists: (p) => fs.existsSync(path.join(root, p)),
});
assert.deepEqual(real, [], 'docs/BACKLOG.md has a newly ticked UI or backend item without a Path and a Test');
console.log('test-backlog-reach ok');
