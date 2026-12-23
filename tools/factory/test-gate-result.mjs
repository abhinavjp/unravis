import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { validate, summarise, classify, requiredSteps, writeHistory, logPath, resultPath } from './lib/gate-result.mjs';

function sample() {
  return { schema: '1', head: 'abcdef1234567890', base: 'base', testedHead: 'abcdef1234567890', startedAt: '2026-12-09T00:00:00Z', secs: 3, steps: [{ id: '1', status: 'ok', secs: 2, logFile: 'a.log' }], failing: null, verdict: 'pass', required: ['1'], dirty: false, scope: 'full', runId: 'run-1' };
}
test('valid-ok', () => assert.deepEqual(validate(sample()), []));
test('valid-failed', () => { const r = sample(); r.steps[0].status = 'failed'; r.failing = { step: '1', tail: ['bad'], class: 'other' }; r.verdict = 'fail'; assert.deepEqual(validate(r), []); });
test('skipped-step', () => { const r = sample(); r.steps[0].status = 'skipped'; assert.deepEqual(validate(r), []); });
test('ended-early', () => { const r = sample(); r.steps[0].status = 'ended-early'; assert.deepEqual(validate(r), []); });
test('truncated-json-rejected', () => { const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gate-')); try { const f = path.join(dir, 'bad.json'); fs.writeFileSync(f, '{"head":'); const p = spawnSync(process.execPath, ['tools/factory/lib/gate-result.mjs', 'summary', f]); assert.notEqual(p.status, 0); } finally { fs.rmSync(dir, { recursive: true, force: true }); } });
test('class-flaky', () => assert.equal(classify('flaky test'), 'flaky'));
test('class-stale-branch', () => assert.equal(classify('branch is 2 commits behind develop'), 'stale-branch'));
test('class-windows-lock', () => assert.equal(classify('EPERM: file is locked'), 'windows-lock'));
test('class-timeout', () => assert.equal(classify('test timed out'), 'timeout'));
test('class-ignores-test-names', () => {
  // Real tail, 23 Dec 2026: the only "behind" was in the name of a test that passed.
  assert.equal(classify(['    ok 9 - scoped-behind-base-exits-nonzero', '    # Subtest: scoped-timeout-writes-ended-early-result', 'Failed commands:']), 'other');
  assert.equal(classify(['    not ok 9 - scoped-behind-base-exits-nonzero', "      error: 'expected 1'"]), 'other');
  assert.equal(classify(['    not ok 6 - leaked-post-hook-output', "      error: 'The operation was aborted'", "      name: 'AbortError'"]), 'timeout');
});
test('class-other', () => { assert.equal(classify('unrecognised failure'), 'other'); assert.equal(classify('flaky timeout'), 'flaky'); assert.equal(classify('assertion failed'), 'assertion'); assert.equal(classify('golangci-lint failed'), 'lint'); });
test('summary-seconds', () => { assert.deepEqual(summarise(sample()), { steps: [{ id: '1', secs: 2 }], total: 3 }); assert.throws(() => summarise({})); });
test('not-applicable-step', () => { const r = sample(); r.steps[0].status = 'na'; assert.deepEqual(validate(r), []); });
test('running-marker-validates', () => { const r = sample(); r.verdict = 'running'; assert.deepEqual(validate(r), []); });
test('dirty-flag-validates', () => { const r = sample(); r.dirty = true; assert.deepEqual(validate(r), []); r.dirty = 'true'; assert.ok(validate(r).length); });
test('scoped-and-full-validate', () => { const r = sample(); for (const scope of ['scoped', 'full']) { r.scope = scope; assert.deepEqual(validate(r), []); } r.scope = 'partial'; assert.ok(validate(r).length); });
test('history-copy-written', () => { const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gate-')); try { const env = { LOCALAPPDATA: dir }; const r = sample(); const file = writeHistory(r, { env, now: new Date('2026-12-09T00:00:00Z') }); assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), r); assert.equal(path.basename(file), '2026-12-09T00-00-00.000Z-abcdef123456.json'); assert.equal(path.basename(logPath(r.runId, '1', env)), 'run-1-1.log'); assert.throws(() => logPath('../x', '1', env)); assert.equal(resultPath({ cwd: dir, runner: () => '.git/factory/gate-result.json\n' }), path.resolve(dir, '.git/factory/gate-result.json')); r.verdict = 'running'; assert.throws(() => writeHistory(r, { env })); } finally { fs.rmSync(dir, { recursive: true, force: true }); } });
test('impact-section-optional', () => { const r = sample(); assert.deepEqual(validate(r), []); r.impact = {}; r.regression = {}; assert.deepEqual(validate(r), []); r.impact = null; assert.ok(validate(r).length); });
test('required-steps-from-diff', () => { const docs = requiredSteps(['docs/notes.md']); assert.deepEqual(docs, ['1', '2', '3', '4', '13']); const go = requiredSteps(['internal/foo.go']); for (const id of ['5', '6', '7', '8', '9', '11']) assert.ok(go.includes(id)); assert.ok(requiredSteps(['go.mod']).includes('10')); assert.ok(requiredSteps(['web/src/app.js']).includes('12')); assert.ok(requiredSteps(['unknown.xyz']).includes('7')); });
