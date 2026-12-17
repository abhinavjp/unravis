// Offline test of the evidence report: synthetic inputs in a temp dir, nothing is run or fetched. Prints "test-evidence ok".
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const tmp = mkdtempSync(join(tmpdir(), 'evidence-'));
const put = (rel, content) => {
  const p = join(tmp, rel);
  mkdirSync(dirname(p), { recursive: true });
  writeFileSync(p, typeof content === 'string' || Buffer.isBuffer(content) ? content : JSON.stringify(content));
  return p;
};
const PNG = Buffer.from('89504e470d0a1a0a', 'hex');

// ---- Playwright JSON, two shards ----
const result = (status, duration, extra = {}) => ({ status, duration, errors: [], attachments: [], retry: 0, startTime: '2026-01-01T00:00:00.000Z', ...extra });
const png = (path) => ({ name: 'screenshot', contentType: 'image/png', path });
const test = (status, results, expectedStatus = 'passed') => ({ expectedStatus, status, results });
const spec = (title, line, tests) => ({ title, ok: tests.every((t) => t.status !== 'unexpected'), tests, file: 'login.spec.ts', line });
const longError = '<b>x</b> ' + Array.from({ length: 40 }, (_, i) => `\u001b[31mline ${i + 1}\u001b[39m`).join('\n');
const shard1 = {
  config: {}, errors: [], stats: { startTime: '2026-01-01T00:00:00.000Z', duration: 5000, expected: 2, skipped: 1, unexpected: 1, flaky: 1 },
  suites: [{
    title: 'login.spec.ts', file: 'login.spec.ts',
    specs: [
      spec('logs in', 5, [test('expected', [result('passed', 400, { attachments: [png('login-pass/shot.png')] })])]),
      spec('rejects <script>alert(1)</script>', 20, [test('unexpected', [result('failed', 900, { errors: [{ message: longError }], attachments: [png('login-fail/fail.png'), { name: 'trace', contentType: 'application/zip', path: 'login-fail/trace.zip' }] })], 'passed')])
    ],
    suites: [{ title: 'inner', file: 'login.spec.ts', line: 30, specs: [
      spec('remembers me', 31, [test('flaky', [result('failed', 100, { errors: [{ message: 'first try failed' }] }), result('passed', 120, { retry: 1 })])]),
      spec('shows hint', 40, [test('skipped', [result('skipped', 0)], 'skipped')])
    ] }]
  }]
};
const shard2 = {
  config: {}, errors: [], stats: { startTime: '2026-01-01T00:00:00.000Z', duration: 3000, expected: 1, skipped: 1, unexpected: 0, flaky: 0 },
  suites: [
    { title: 'home.spec.ts', file: 'home.spec.ts', specs: [{ title: 'renders', ok: true, file: 'home.spec.ts', line: 3, tests: [test('expected', [result('passed', 2500, { attachments: [png('home/gone.png')] })])] }] },
    { title: 'skip.spec.ts', file: 'skip.spec.ts', specs: [{ title: 'later', ok: true, file: 'skip.spec.ts', line: 1, tests: [test('skipped', [result('skipped', 0)], 'skipped')] }] }
  ]
};
const e2eDir = join(tmp, 'e2e-out');
put('e2e-out/results-shard1.json', shard1);
put('e2e-out/nested/results-shard2.json', shard2);
put('e2e-root/login-pass/shot.png', PNG);
put('e2e-root/login-fail/fail.png', PNG);
put('e2e-root/login-fail/trace.zip', 'zip');
put('bare/results.json', { config: {}, errors: [], stats: { duration: 10 }, suites: [{ title: 'a.spec.ts', file: 'a.spec.ts', specs: [{ title: 'plain', file: 'a.spec.ts', line: 1, ok: true, tests: [test('expected', [result('passed', 10)])] }] }] });

// ---- uiaudit folder: report/REPORT.md, data/*.json, shots/* ----
const LOOKS = ['desktop-dark', 'desktop-light', 'phone-dark', 'phone-light'];
const ui = join(tmp, 'ui', 'report');
put('ui/report/REPORT.md', 'PASS\n\n# Unravis UI audit report\n');
const uiShot = (id, look) => { put(`ui/report/shots/${id}-${look}.png`, PNG); return `shots/${id}-${look}.png`; };
for (const [id, looks] of [['home', LOOKS], ['login', LOOKS.slice(0, 3)], ['orphan', LOOKS], ['skipped-screen', LOOKS]]) {
  for (const look of looks) {
    const findings = id === 'login' && look === 'desktop-dark' ? [{ severity: 'error', check: 'overlap' }, { severity: 'warn', check: 'small-text' }] : [];
    put(`ui/report/data/${id}-${look}.json`, { id, variant: look, size: look.split('-')[0], scheme: look.split('-')[1], status: 'checked', findings, shot: uiShot(id, look) });
  }
}

// ---- matrix, registry ----
const matrix = put('matrix.json', {
  areas: [], backlog: [], gaps: {},
  specs: [{ spec: 'tools/e2e/specs/home.spec.ts', areas: ['dashboard'], backlog: ['B-1'] }, { spec: 'tools/e2e/specs/login.spec.ts', areas: ['auth'], backlog: ['B-2'] }],
  screens: [
    { id: 'home', areas: ['dashboard'], specs: ['tools/e2e/specs/home.spec.ts'] },
    { id: 'login', areas: ['auth'], specs: ['tools/e2e/specs/login.spec.ts'] },
    { id: 'orphan', areas: ['misc'], specs: [] },
    { id: 'skipped-screen', areas: ['misc'], specs: ['tools/e2e/specs/skip.spec.ts'] }
  ]
});
const root = join(tmp, 'repo');
put('repo/docs/prototypes/registry.json', { screens: [
  { slug: 'with-attest', prototype: 'p.html', contract: 'c.md', builtGlobs: [], attestation: 'docs/prototypes/fidelity/with-attest.attest.json' },
  { slug: 'no-attest', prototype: 'q.html', contract: 'd.md', builtGlobs: [], attestation: 'docs/prototypes/fidelity/no-attest.attest.json' }] });
put('repo/docs/prototypes/fidelity/with-attest.attest.json', { status: 'approved' });

const node = (...args) => spawnSync(process.execPath, [join(here, 'report.mjs'), ...args], { encoding: 'utf8' });
const full = (out, extra = []) => node('--out', out, '--e2e', e2eDir, '--e2e-root', join(tmp, 'e2e-root'), '--uiaudit', join(tmp, 'ui'), '--matrix', matrix,
  '--sha', 'abc123', '--branch', 'feat/x', '--scope', 'login & home', '--root', root, '--generated-at', '2026-01-01T00:00:00.000Z', ...extra);
const load = (out) => ({ ev: JSON.parse(readFileSync(join(out, 'evidence.json'), 'utf8')), html: readFileSync(join(out, 'index.html'), 'utf8') });

// ---- full run with --copy-shots ----
const outA = join(tmp, 'outA');
const r = full(outA, ['--copy-shots']);
assert.equal(r.status, 0, r.stderr);
const { ev, html } = load(outA);
assert.deepEqual([ev.totals.tests, ev.totals.passed, ev.totals.failed, ev.totals.flaky, ev.totals.skipped, ev.totals.shards], [6, 2, 1, 1, 2, 2]);
assert.equal(ev.totals.wallMs, 5000);
assert.equal(ev.totals.summedMs, 8000);
assert.deepEqual(ev.revision, { sha: 'abc123', branch: 'feat/x' });
const flaky = ev.tests.find((t) => t.status === 'flaky');
assert.equal(flaky.retries, 1);
assert.equal(flaky.title, 'inner > remembers me', 'nested suite title is kept, file suite is not');
assert.equal(flaky.error, 'first try failed');
const failed = ev.tests.find((t) => t.status === 'failed');
assert.ok(failed.error.split('\n').length <= 20 && failed.error.includes('more lines') && !failed.error.includes('\u001b'));
assert.deepEqual(failed.attachments.map((a) => a.state).sort(), ['copied', 'copied']);

// failures come first in the page, before the slowest list
const iFail = html.indexOf('id="failures"');
assert.ok(iFail > 0 && html.indexOf('rejects &lt;script&gt;') > iFail && html.indexOf('remembers me') > html.indexOf('rejects &lt;script&gt;'), 'failed before flaky');
assert.ok(html.indexOf('rejects &lt;script&gt;') < html.indexOf('id="slowest"'));
// escaping
assert.ok(!html.includes('<script>'), 'no raw script tag');
assert.ok(html.includes('&lt;script&gt;alert(1)&lt;/script&gt;') && html.includes('&lt;b&gt;x&lt;/b&gt;'));
// screenshots copied, thumbnails lazy
const copied = readdirSync(join(outA, 'shots', 'e2e'));
assert.ok(copied.length === 3, 'two png and one trace copied: ' + copied);
assert.ok(readdirSync(join(outA, 'shots', 'uiaudit')).length === 15);
assert.ok(html.includes('loading="lazy"'));
assert.ok(html.includes('missing screenshot') && html.includes('home/gone.png'));
assert.ok(!html.includes('No screenshots of passing tests'), 'passing screenshots exist in this run');
assert.ok(ev.passingTestScreenshots === 2);
// inventory gaps
const row = Object.fromEntries(ev.inventory.rows.map((x) => [x.id, x]));
assert.deepEqual(row.home.gaps, []);
assert.deepEqual(row.login.gaps, ['only failing or skipped specs', 'no uiaudit capture for phone-light']);
assert.deepEqual(row.orphan.gaps, ['no e2e spec']);
assert.deepEqual(row['skipped-screen'].gaps, ['only failing or skipped specs']);
assert.equal(ev.inventory.gaps, 3);
assert.equal(row.login.looks['desktop-dark'].errors, 1);
assert.deepEqual(ev.specs.find((s) => s.file === 'login.spec.ts').areas, ['auth']);
assert.equal(ev.uiauditVerdict, 'PASS');
assert.ok(html.includes('COVERAGE GAP') && html.includes('3 coverage gap(s)'));
// fidelity
assert.deepEqual(ev.fidelity.screens.map((s) => [s.slug, s.attestation, s.recorded]), [['no-attest', 'missing', null], ['with-attest', 'present', 'status: approved']]);
assert.ok(html.includes('Approved design fidelity') && html.includes('Not verified / unobservable'));

// ---- schema: structural check of required keys ----
const schema = JSON.parse(readFileSync(join(here, 'evidence.schema.json'), 'utf8'));
function check(value, s, path) {
  if (s.$ref) return check(value, schema.$defs[s.$ref.split('/').pop()], path);
  if ('const' in s) assert.equal(value, s.const, path);
  if (s.enum) assert.ok(s.enum.includes(value), `${path}: ${value} not in enum`);
  if (s.type) {
    const kind = value === null ? 'null' : Array.isArray(value) ? 'array' : Number.isInteger(value) ? 'integer' : typeof value;
    const ok = [].concat(s.type).some((t) => t === kind || (t === 'number' && kind === 'integer'));
    assert.ok(ok, `${path}: ${kind} is not ${s.type}`);
  }
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    for (const k of s.required ?? []) assert.ok(k in value, `${path}: missing required key ${k}`);
    for (const [k, sub] of Object.entries(s.properties ?? {})) if (k in value) check(value[k], sub, `${path}.${k}`);
    if (s.additionalProperties) for (const [k, v] of Object.entries(value)) check(v, s.additionalProperties, `${path}.${k}`);
  }
  if (Array.isArray(value) && s.items) value.forEach((v, i) => check(v, s.items, `${path}[${i}]`));
}
check(ev, schema, 'evidence');
assert.equal(schema.$schema, 'https://json-schema.org/draft/2020-12/schema');
assert.ok(!('hasMatrix' in schema.required));

// ---- deterministic ----
const outB = join(tmp, 'outB');
assert.equal(full(outB, ['--copy-shots']).status, 0);
for (const f of ['evidence.json', 'index.html']) assert.equal(readFileSync(join(outB, f), 'utf8'), readFileSync(join(outA, f), 'utf8').replaceAll(outA, outB), f + ' differs between runs');
assert.equal(load(outA).ev.tests.length, load(outB).ev.tests.length);

// ---- no matrix, no uiaudit, no passing screenshots, no --copy-shots ----
const outC = join(tmp, 'outC');
const c = node('--out', outC, '--e2e', join(tmp, 'bare'), '--root', root);
assert.equal(c.status, 0, c.stderr);
const cc = load(outC);
assert.ok(cc.html.includes('No screenshots of passing tests'));
assert.ok(cc.html.includes('No matrix was given') && cc.html.includes('No uiaudit folder was given'));
assert.equal(cc.ev.inventory.rows.length, 0);
assert.equal(cc.ev.scope, null);
assert.ok(!existsSync(join(outC, 'shots')));
// uiaudit only: inventory from uiaudit ids, gaps only for looks
const outD = join(tmp, 'outD');
assert.equal(node('--out', outD, '--uiaudit', ui, '--root', root).status, 0);
assert.deepEqual(load(outD).ev.inventory.rows.map((x) => x.id), ['home', 'login', 'orphan', 'skipped-screen']);
assert.equal(load(outD).ev.inventory.gaps, 1);

// ---- exit codes ----
assert.equal(node().status, 2, 'no arguments');
assert.equal(node('--e2e', e2eDir).status, 2, 'no --out');
assert.equal(node('--out', join(tmp, 'x'), '--bogus').status, 2, 'unknown flag');
assert.equal(node('--out', join(tmp, 'x'), '--e2e').status, 2, 'flag without value');
const corrupt = put('corrupt/results-bad.json', '{ not json');
const bad = node('--out', join(tmp, 'outE'), '--e2e', corrupt);
assert.equal(bad.status, 2);
assert.ok(bad.stderr.includes('results-bad.json'), bad.stderr);
const missing = node('--out', join(tmp, 'outE'), '--e2e', join(tmp, 'nope.json'));
assert.equal(missing.status, 2);
assert.ok(missing.stderr.includes('nope.json'));
assert.equal(node('--out', join(tmp, 'outE'), '--e2e', put('wrong/results.json', { hello: 1 })).status, 2, 'not a playwright report');
assert.equal(node('--out', join(tmp, 'outE'), '--matrix', corrupt).status, 2);

// ---- one shard without stats.duration: wall and summed times are partial, and the report says so ----
const noStats = put('partial/results-nostats.json', { ...shard2, stats: undefined });
const outP = join(tmp, 'outP');
assert.equal(node('--out', outP, '--e2e', put('partial/results-shard1.json', shard1), '--e2e', noStats, '--root', root).status, 0);
const partial = load(outP).ev;
assert.deepEqual([partial.totals.wallMs, partial.totals.summedMs], [5000, 5000]);
assert.ok(partial.notVerified.some((line) => line.includes('no stats.duration')), 'a partial shard duration is reported');

rmSync(tmp, { recursive: true, force: true });
console.log('test-evidence ok');
