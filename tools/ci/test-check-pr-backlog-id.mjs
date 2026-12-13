import test from 'node:test';
import assert from 'node:assert/strict';
import { backlogIdProblems, isProductFile } from './check-pr-backlog-id.mjs';

test('product files are Go and web source, not tests, docs or tools', () => {
  assert.equal(isProductFile('internal/bbsql/conn.go'), true);
  assert.equal(isProductFile('web/src/App.svelte'), true);
  assert.equal(isProductFile('internal/bbsql/conn_test.go'), false);
  assert.equal(isProductFile('tools/ci/x.mjs'), false);
  assert.equal(isProductFile('docs/BACKLOG.md'), false);
});
test('docs-only and tool-only changes need no id', () => {
  assert.deepEqual(backlogIdProblems({ files: ['docs/a.md', 'tools/x.mjs'], title: 'x' }), []);
});
test('product code with no id fails; an id in the title or body, or BL-none with a reason, passes', () => {
  const files = ['internal/bbsql/conn.go'];
  assert.equal(backlogIdProblems({ files, title: 'Fix local target' }).length, 1);
  assert.deepEqual(backlogIdProblems({ files, title: 'BL-1089: Windows default' }), []);
  assert.deepEqual(backlogIdProblems({ files, title: 'x', body: 'Delivers BL-AUD-009 and BL-CF-02' }), []);
  assert.deepEqual(backlogIdProblems({ files, title: 'x', body: 'BL-none: factory plumbing found while fixing a flake' }), []);
  assert.equal(backlogIdProblems({ files, title: 'x', body: 'BL-none: short' }).length, 1);
  assert.equal(backlogIdProblems({ files, title: 'x', body: '<!-- BL-1089 -->' }).length, 1);
});
