// Self-test of tools/ci/scope-audit.mjs and tools/ci/impact-base.mjs. Run from the repo root: node tools/ci/test-scope-audit.mjs
import assert from 'node:assert/strict';
import { parseFailures, audit } from './scope-audit.mjs';
import { pickBase } from './impact-base.mjs';

const pk = ['m/internal/store', 'm/internal/server', 'm/internal/util'];
const specs = ['pulse.spec.ts', 'blackbox.spec.ts'];

// parse: plain `go test` lines inside a gh log prefix, -json lines, build failures, specs, noise
{
  const log = [
    'go-tests (1/4)\tGo - tests\t2026-12-02T10:00:00.1Z --- FAIL: TestX (0.01s)',
    'go-tests (1/4)\tGo - tests\t2026-12-02T10:00:00.2Z FAIL\tm/internal/store\t12.345s',
    'go-tests (2/4)\tGo - tests\t2026-12-02T10:00:00.3Z FAIL\tm/internal/util [build failed]',
    '{"Time":"x","Action":"fail","Package":"m/internal/server"}',
    '{"Time":"x","Action":"fail","Package":"m/internal/server","Test":"TestY"}',
    'e2e\tRun\t  1) [chromium] › pulse.spec.ts:44:3 › shows the pulse failed',
    'ok  \tm/internal/other\t1.2s',
    'FAIL\tnot/our/package\t1s',
  ].join('\n');
  const f = parseFailures(log, pk, specs);
  assert.deepEqual(f.packages, ['m/internal/server', 'm/internal/store', 'm/internal/util']);
  assert.deepEqual(f.specs, ['pulse.spec.ts']);
  assert.deepEqual(parseFailures('all green\nok  \tm/internal/store\t1s', pk, specs), { packages: [], specs: [] });
}

// audit: a failure inside the selection is caught, one outside is wrongly skipped, a widened selection catches everything
{
  const imp = { widen: false, packages: ['m/internal/store'], e2e: { all: false, specs: ['pulse.spec.ts'] } };
  const r = audit({ packages: ['m/internal/store', 'm/internal/util'], specs: ['pulse.spec.ts', 'blackbox.spec.ts'] }, imp);
  assert.deepEqual(r.missed.map((m) => m.name), ['m/internal/util', 'blackbox.spec.ts']);
  assert.equal(r.caught, 2); assert.equal(r.total, 4);
  assert.deepEqual(audit({ packages: ['m/internal/util'], specs: [] }, { ...imp, widen: true }).missed, []);
  assert.deepEqual(audit({ packages: [], specs: ['blackbox.spec.ts'] }, { ...imp, e2e: { all: true, specs: [] } }).missed, []);
}

// base: newest green develop run, fresh, an ancestor; everything else falls back to "run everything" (empty base)
{
  const now = Date.parse('2026-12-02T12:00:00Z');
  const run = (sha, conclusion, at, branch = 'develop', status = 'completed') => ({ head_sha: sha, conclusion, status, created_at: at, head_branch: branch });
  const runs = [
    run('c'.repeat(40), 'failure', '2026-12-02T11:00:00Z'),
    run('b'.repeat(40), 'success', '2026-12-02T10:00:00Z'),
    run('a'.repeat(40), 'success', '2026-12-02T09:00:00Z'),
  ];
  assert.equal(pickBase(runs, now).base, 'b'.repeat(40), 'the newest green run, red ones are passed over');
  assert.equal(pickBase(runs, now, { exclude: 'b'.repeat(40) }).base, 'a'.repeat(40), 'the commit under test is never its own base');
  assert.equal(pickBase(runs, now, { isAncestor: () => false }).base, '', 'a base that is not an ancestor is not used');
  assert.equal(pickBase(runs, Date.parse('2026-12-03T11:00:01Z')).base, '', 'older than 24 h: run everything');
  // The bad limits are tried at the very moment of the newest green run (age 0), where a good limit accepts it, so a
  // limit check that lets NaN or 0 through would return that run. (-1 was already refused by the age test, as 0 > -1 h.)
  const fresh = Date.parse('2026-12-02T10:00:00Z');
  assert.equal(pickBase(runs, fresh).base, 'b'.repeat(40), 'a run of age 0 is fresh');
  for (const bad of [NaN, 0, -1]) assert.equal(pickBase(runs, fresh, { maxAgeHours: bad }).base, '', `age limit ${bad} is a doubt: run everything`);
  assert.equal(pickBase([run('d'.repeat(40), 'success', '2026-12-02T11:00:00Z', 'master')], now).base, '', 'only develop runs count');
  assert.equal(pickBase([run('d'.repeat(40), null, '2026-12-02T11:00:00Z', 'develop', 'in_progress')], now).base, '', 'a run that is still going is not green');
  assert.equal(pickBase([], now).base, '', 'no runs: run everything');
  assert.equal(pickBase([{ ...run('e'.repeat(40), 'success', '2026-12-02T11:00:00Z'), event: 'workflow_dispatch' }], now).base, '', 'a manual run is never a base');
}
console.log('scope-audit and impact-base tests ok');
