import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { renderReport } from './report.mjs';
import { git } from './lib/repository.mjs';

const report = fileURLToPath(new URL('./report.mjs', import.meta.url));
const root = mkdtempSync(join(tmpdir(), 'unravis-completeness-report-test-'));
const reportPath = join(root, 'docs/completeness/REPORT.md');
function put(path, text) {
  const target = join(root, path);
  mkdirSync(dirname(target), { recursive: true });
  writeFileSync(target, text);
}

function generate() {
  const run = spawnSync(process.execPath, [report, '--root', root, '--today', '2026-12-02'], {
    encoding: 'utf8', windowsHide: true,
  });
  assert.ifError(run.error);
  assert.equal(run.stderr, '', run.stderr);
  assert.equal(run.status, 0);
  return readFileSync(reportPath);
}

try {
  git(root, ['init', '--quiet']);
  git(root, ['config', 'user.name', 'Completeness report test']);
  git(root, ['config', 'user.email', 'completeness@example.invalid']);
  git(root, ['config', 'commit.gpgSign', 'false']);
  git(root, ['config', 'core.autocrlf', 'false']);
  put('docs/BACKLOG.md', [
    '# Backlog', '## Released work',
    '- [ ] **BBCHK-1** [Must, backend] POST /api/blackbox/check-connection',
    '- [x] **BBCHK-2** Prototype',
    '## Follow-ups',
    ...Array.from({ length: 23 }, (_, index) => '- [x] **BL-' + (100 + index) + '** Done'),
  ].join('\r\n'));
  put('internal/server/blackbox_check.go', 'bbRoute("/api/blackbox/check-connection", match, bbM(http.MethodPost, run))\r\n');
  git(root, ['add', '.']);
  git(root, ['-c', 'core.hooksPath=nonexistent-hooks', 'commit', '--quiet', '-m', 'test fixture']);
  const first = generate();
  assert.deepEqual(generate(), first, 'report bytes are identical on a second run');
  const text = first.toString();
  assert(text.includes('| Released work | 2 | 1 | 1 | 0 | 1 | 1 | 0 | 0 |'));
  assert(text.includes('| Follow-ups | 23 | 23 | 23 | 0 | 0 | 23 | 0 | 0 |'));
  assert(text.includes('## Gaps by feature\n\n### BBCHK-1'));
  assert(text.includes('Where is the button? POST /api/blackbox/check-connection'));
  assert(text.includes('## What the gate would have said about rc.78'));
  assert(text.includes('Commit objects for `4b6f76b2^1..4b6f76b2` are missing locally.'));
  assert(text.includes('factory: stub, module not landed'));
  assert.equal(text.split('## Gaps by feature')[0].match(/^\d+\. /gm).length, 20);
  assert(!text.includes(root), 'report must not include machine paths');
  const stub = 'factory: stub, module not landed';
  const historical = { questions: [
    { question: 'Where is the button?', id: 'R3:/api/flow', note: 'No consumer.', close: 'Add a caller.', factory: stub },
  ] };
  assert(renderReport({ items: [], findings: [], factory: { reach: stub, group: stub, entrypoints: stub, allowances: stub } }, historical)
    .includes('1. Where is the button? [R3:/api/flow]'));
} finally {
  assert.equal(resolve(root, '..'), resolve(tmpdir()));
  rmSync(root, { recursive: true, force: true });
}
console.log('test-completeness-report ok');
