// Offline test for the hub sweep: a local http server plays the hub; temp dirs for data and repo.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { configureGitIdentity, installGitIdentity } from '../git-test-helper.mjs';
import { readMergedLedger } from '../lib/ledger.mjs';
import { init, block } from '../lib/state.mjs';
import { closedFile, writeClosed } from '../lib/derived-done.mjs';
import { detectBusy, main, shouldSkip } from './sweep.mjs';
import { fetchUsage, loadLocalHub, parseUsage } from './hub-jobs.mjs';
import { buildStatus } from './status.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const restoreGitIdentity = installGitIdentity();
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'sweep-test-'));
let counter = 0;
const fresh = (name) => { const d = path.join(tmp, `${name}-${++counter}`); fs.mkdirSync(d, { recursive: true }); return d; };
const NOW = 1_800_000_000; // epoch seconds
const nowMs = NOW * 1000;

const job = (id, extra = {}) => ({
  id, runner: 'codex', model: 'gpt-x-medium', status: 'done', created: NOW - 400, started: NOW - 300, finished: NOW - 100,
  tokens_in: 1000, tokens_out: 250, tokens_cached: 400, lane: 'impl', owner: 'claude-code', title: `title ${id}`,
  remote_id: null, retry_count: 0, error: null, exit_code: 0, timed_out: false, ...extra,
});

// Fake hub: routes is { '/api/jobs': (req)=>[status, body] , '/api/usage': ... }.
async function hub(routes) {
  const seen = [];
  const server = http.createServer((req, res) => {
    const route = req.url.split('?')[0];
    seen.push({ url: req.url, auth: req.headers.authorization, ua: req.headers['user-agent'] });
    const handler = routes[route];
    const [status, body] = handler ? handler(req) : [404, { error: 'nf' }];
    res.writeHead(status, { 'content-type': 'application/json' });
    res.end(JSON.stringify(body));
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  return { server, seen, url: `http://127.0.0.1:${server.address().port}`, close: () => new Promise((r) => { server.closeAllConnections?.(); server.close(r); }) };
}

// Repo with .forge items; env pointing at the fake hubs.
function setup({ remote, local } = {}) {
  const root = fresh('repo');
  fs.mkdirSync(path.join(root, '.forge'), { recursive: true });
  fs.mkdirSync(path.join(root, 'docs', 'factory'), { recursive: true });
  const dataDir = fresh('data');
  const env = {
    HUB_ENV: path.join(dataDir, 'nonexistent.env'), HUB_TOKEN_FILE: path.join(dataDir, 'nonexistent-token'),
    UNRAVIS_HUB_RETRY_MS: '10', LOCALAPPDATA: dataDir,
  };
  if (remote) {
    env.HUB_ENV = path.join(dataDir, 'cloud_hub.env');
    fs.writeFileSync(env.HUB_ENV, `CLOUD_HUB_URL=${remote}\nCLOUD_HUB_TOKEN=secret-token\n`);
  }
  if (local) {
    env.HUB_TOKEN_FILE = path.join(dataDir, 'hub_token');
    fs.writeFileSync(env.HUB_TOKEN_FILE, 'local-token\n');
    env.HUB_LOCAL_URL = local;
  }
  return { root, dataDir, env };
}
const lines = (file) => (fs.existsSync(file) ? fs.readFileSync(file, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)) : []);
async function sweep(s, extra = []) {
  const out = [];
  const code = await main(['--root', s.root, '--data-dir', s.dataDir, ...extra], { env: s.env, now: nowMs, out: (l) => out.push(l), detectBusy: () => ({}) });
  return { code, out: out.join('\n') };
}
const ledgerRepo = (s) => path.join(s.root, 'docs', 'factory', 'ledger.jsonl');

// 0. Without an address no local hub is asked, and the owner's token stays here.
{
  const s = setup({ local: 'http://127.0.0.1:1' });
  assert.equal(loadLocalHub(s.env).url, 'http://127.0.0.1:1');
  assert.equal(loadLocalHub({ ...s.env, HUB_LOCAL_URL: '' }), null);
  const { HUB_LOCAL_URL: _, ...unset } = s.env;
  assert.equal(loadLocalHub(unset), null);
}

// 1. Mapping: done, failed, running, foreign owner.
{
  const jobs = [
    job('a1'),
    job('f1', { status: 'failed', error: 'boom line one\nsecond line', tokens_in: null, tokens_out: null, tokens_cached: null, exit_code: 1 }),
    job('r1', { status: 'running', finished: null }),
    job('q1', { status: 'queued', finished: null }),
    job('x1', { owner: 'other-project' }),
    job('long', { status: 'failed', error: 'e'.repeat(300), title: null }),
  ];
  const h = await hub({ '/api/jobs': () => [200, jobs], '/api/usage': () => [200, { runners: { 'claude-opus': { five_hour: 12, seven_day: 40, fetched_at: Date.now() / 1000 } } }] });
  const s = setup({ remote: h.url });
  const r = await sweep(s);
  assert.equal(r.code, 0);
  assert.match(r.out, /^sweep: \+3 ledger entries, items 0 \(blocked 0, stale 0\), usage 12\/40%$/);
  const entries = lines(path.join(s.dataDir, 'ledger-auto.jsonl'));
  assert.deepEqual(entries.map((e) => e.id).sort(), ['hub-remote-a1', 'hub-remote-f1', 'hub-remote-long']);
  const a = entries.find((e) => e.id === 'hub-remote-a1');
  assert.equal(a.outcome, 'unreviewed'); assert.equal(a.harness, 'hub'); assert.equal(a.firstPassAccepted, null);
  assert.equal(a.at, new Date((NOW - 100) * 1000).toISOString()); assert.equal(a.task, 'title a1');
  assert.equal(a.lane, 'impl'); assert.equal(a.model, 'gpt-x'); assert.equal(a.elapsedSeconds, 200);
  assert.equal(a.tokensIn, 1000); assert.equal(a.tokensOut, 250); assert.equal(a.tokensCached, 400);
  assert.equal(a.tokensTotal, null); // same as ledger-hub: the total is derived from in+out when read
  assert.equal(a.retries, 0); assert.equal(a.scopeViolations, null); // the hub reports retries, never scope checks
  assert.match(a.notes, /hub:remote:a1/);
  const f = entries.find((e) => e.id === 'hub-remote-f1');
  assert.match(f.notes, /failed: boom line one$/); assert.equal(f.tokensIn, null); assert.equal(f.tokensOut, null); assert.equal(f.tokensCached, null);
  const long = entries.find((e) => e.id === 'hub-remote-long');
  assert.equal(long.task, 'hub job long'); assert.equal(long.notes.split('failed: ')[1].length, 120);
  assert.equal(h.seen[0].auth, 'Bearer secret-token'); assert.equal(h.seen[0].ua, 'ClaudeCodeHubClient/1.0');
  assert.match(h.seen[0].url, /limit=60/);
  const status = JSON.parse(fs.readFileSync(path.join(s.dataDir, 'status.json'), 'utf8'));
  assert.equal(status.ledger.unreviewed, 3); assert.equal(status.ledger.accepted, 0);
  assert.equal(status.ledger.tokensTotal, 2500);
  assert.equal(status.hubSweep.addedLastRun, 3); assert.equal(status.hubSweep.sweptUntil, NOW - 100);
  assert.ok(!JSON.stringify(status).includes('secret-token'));
  assert.equal(fs.existsSync(ledgerRepo(s)), false); // repo ledger untouched

  // 2. Idempotence and repo-wins merge.
  const r2 = await sweep(s);
  assert.match(r2.out, /^sweep: \+0 ledger entries/);
  assert.equal(lines(path.join(s.dataDir, 'ledger-auto.jsonl')).length, 3);
  const upgraded = { ...a, id: 'hub-remote-a1', outcome: 'accepted', notes: 'checked' };
  fs.writeFileSync(ledgerRepo(s), JSON.stringify(upgraded) + '\n');
  fs.appendFileSync(path.join(s.dataDir, 'ledger-auto.jsonl'), 'not json\n{"id":"bad"}\n');
  const merged = readMergedLedger(s.root, path.join(s.dataDir, 'ledger-auto.jsonl'));
  assert.equal(merged.length, 3); assert.equal(merged.skipped, 2);
  assert.equal(merged.find((e) => e.id === 'hub-remote-a1').outcome, 'accepted');
  // A ledger-hub style entry (id <date>-hub-<job>, "Hub job <id>.") also suppresses.
  fs.writeFileSync(ledgerRepo(s), JSON.stringify({ ...upgraded, id: '2026-01-01-hub-newjob', notes: 'Hub job newjob. x' }) + '\n');
  fs.writeFileSync(path.join(s.dataDir, 'ledger-auto.jsonl'), '');
  jobs.push(job('newjob'));
  const r3 = await sweep(s);
  assert.match(r3.out, /^sweep: \+3 ledger entries/); // a1, f1, long again; newjob suppressed
  assert.ok(!lines(path.join(s.dataDir, 'ledger-auto.jsonl')).some((e) => e.id === 'hub-remote-newjob'));

  // 3. Cutoff: sweptUntil is honoured and never moves backwards.
  const s2 = setup({ remote: h.url });
  fs.writeFileSync(path.join(s2.dataDir, 'sweep.json'), JSON.stringify({ sweptUntil: NOW - 50 }));
  const r4 = await sweep(s2);
  assert.match(r4.out, /^sweep: \+0 ledger entries/); // all jobs finished at NOW-100
  assert.equal(JSON.parse(fs.readFileSync(path.join(s2.dataDir, 'sweep.json'), 'utf8')).sweptUntil, NOW - 50);
  // First run without state: only the last 24 h.
  jobs.push(job('old', { finished: NOW - 90000, started: NOW - 90100 }));
  const s3 = setup({ remote: h.url });
  await sweep(s3);
  assert.ok(!lines(path.join(s3.dataDir, 'ledger-auto.jsonl')).some((e) => e.id === 'hub-remote-old'));
  // Dry run writes nothing.
  const s4 = setup({ remote: h.url });
  const r5 = await sweep(s4, ['--dry-run']);
  assert.match(r5.out, /\+4 ledger entries/); assert.deepEqual(fs.readdirSync(s4.dataDir).sort(), ['cloud_hub.env']);
  // --no-hub touches no hub.
  const before = h.seen.length;
  const s5 = setup({ remote: h.url });
  const r6 = await sweep(s5, ['--no-hub']);
  assert.equal(h.seen.length, before); assert.match(r6.out, /\+0 ledger entries/);
  await h.close();
}

// Local hub uses the same owner filter (it also holds probe jobs); failing local connection is silent; remote bad creds is unknown.
{
  const lh = await hub({ '/api/jobs': () => [200, { items: [job('l1', { owner: 'claude-code' }), job('p1', { owner: 'probe' })], total: 2 }] });
  const s = setup({ local: lh.url });
  const r = await sweep(s);
  assert.match(r.out, /\+1 ledger entries/); // remote creds missing is unknown but local worked
  assert.equal(lines(path.join(s.dataDir, 'ledger-auto.jsonl'))[0].id, 'hub-local-l1');
  await lh.close();
  const s2 = setup({ local: lh.url }); // closed server: refused, skipped silently
  const r2 = await sweep(s2, ['--json']);
  assert.equal(JSON.parse(r2.out).hubs.some((x) => x.name === 'local'), false);
}

// 4. Hub down: closed server, and 503 twice.
{
  const h = await hub({});
  const url = h.url;
  await h.close();
  const s = setup({ remote: url });
  fs.writeFileSync(path.join(s.dataDir, 'sweep.json'), JSON.stringify({ sweptUntil: 123, lastRunAt: 'x', lastResult: 'ok' }));
  const r = await sweep(s);
  assert.equal(r.code, 0); assert.match(r.out, /hub unknown/); assert.match(r.out, /usage \?\/\?%/);
  assert.equal(JSON.parse(fs.readFileSync(path.join(s.dataDir, 'sweep.json'), 'utf8')).sweptUntil, 123);
  assert.equal(fs.existsSync(path.join(s.dataDir, 'ledger-auto.jsonl')), false);
  let calls = 0;
  const h2 = await hub({ '/api/jobs': () => { calls++; return [503, {}]; } });
  const s2 = setup({ remote: h2.url });
  const r2 = await sweep(s2);
  assert.equal(r2.code, 0); assert.match(r2.out, /hub unknown/); assert.equal(calls, 2);
  assert.equal(JSON.parse(fs.readFileSync(path.join(s2.dataDir, 'status.json'), 'utf8')).hubSweep.lastResult, 'unknown');
  await h2.close();
}

// 5. Status shape and usage.
{
  const s = setup();
  init(s.root, 'blocked-one', 'b'); block(s.root, 'blocked-one', 'waiting');
  init(s.root, 'stale-one', 's');
  init(s.root, 'fresh-one', 'f');
  const stalePath = path.join(s.root, '.forge', 'stale-one', 'state.json');
  const st = JSON.parse(fs.readFileSync(stalePath, 'utf8'));
  st.stages.discover.updatedAt = new Date(Date.now() - 10 * 86400000).toISOString();
  fs.writeFileSync(stalePath, JSON.stringify(st));
  const donePath = path.join(s.root, '.forge', 'fresh-one', 'state.json');
  const ds = JSON.parse(fs.readFileSync(donePath, 'utf8'));
  ds.stage = 'done'; for (const stage of Object.values(ds.stages)) stage.status = 'skipped'; ds.stages.discover.updatedAt = new Date(Date.now() - 30 * 86400000).toISOString();
  fs.writeFileSync(donePath, JSON.stringify(ds));
  const status = buildStatus({ root: s.root, now: new Date(), ledgerEntries: [], usage: { limitFlag: true, fiveHourPct: 95, sevenDayPct: 10 }, sweep: null,
    closedPath: closedFile(s.env) });
  assert.equal(status.items.total, 3);
  assert.equal(status.items.byStage.discover, 2); assert.equal(status.items.byStage.done, 1);
  assert.deepEqual(status.items.blocked, [{ item: 'blocked-one', blockers: 1 }]);
  assert.deepEqual(status.items.stale, [{ item: 'stale-one', stage: 'discover', days: 10 }]);
  assert.deepEqual(Object.keys(status), ['generatedAt', 'items', 'ledger', 'hubSweep', 'usage']);
  assert.equal(status.hubSweep.lastRunAt, null);
  // Tokens nobody recorded are unknown, not zero; recorded ones still add up.
  assert.equal(status.ledger.tokensTotal, null);
  const closedPath = closedFile(s.env);
  const at = new Date().toISOString();
  const merge = { pr: 42, mergeSha: 'a'.repeat(40), mergedAt: at, verifiedAt: at };
  writeClosed(closedPath, { schema: 1, items: { 'blocked-one': merge, 'stale-one': { ...merge, pr: 43 } } });
  const derived = buildStatus({ root: s.root, now: at, closedPath });
  assert.equal(derived.items.total, 3);
  assert.equal(derived.items.byStage.done, 3);
  assert.equal(derived.items.byStage.discover, 0);
  assert.deepEqual(derived.items.blocked, []);
  assert.deepEqual(derived.items.stale, []);
  const unrecorded = { tokensTotal: null, tokensIn: null, tokensOut: null };
  assert.equal(buildStatus({ root: s.root, ledgerEntries: [unrecorded, unrecorded] }).ledger.tokensTotal, null);
  assert.equal(buildStatus({ root: s.root, ledgerEntries: [unrecorded, { tokensTotal: 7 }, { tokensIn: 5, tokensOut: null }] }).ledger.tokensTotal, 12);

  const nowS = Date.now() / 1000;
  const usage = { runners: [{ runner: 'claude-opus', five_hour: { percent: 95 }, seven_day: { percent: 30 }, fetched_at: nowS }, { runner: 'codex', five_hour: 99, seven_day: 99, fetched_at: nowS }] };
  const pick = ({ fiveHourPct, sevenDayPct, limitFlag, freshness }) => ({ fiveHourPct, sevenDayPct, limitFlag, freshness });
  const is = (data, fiveHourPct, sevenDayPct, limitFlag, freshness = 'current') =>
    assert.deepEqual(pick(parseUsage(data)), { fiveHourPct, sevenDayPct, limitFlag, freshness });
  is(usage, 95, 30, true);
  is({ claude: { five_hour: 10, seven_day: 20, fetched_at: nowS } }, 10, 20, false);
  is({}, null, null, null, 'unknown');
  // Real hub shape: one full claude lane is not a limit while another lane has headroom; non-claude runners are ignored.
  const lane = (id, five, seven, extra = {}) => ({ id, usage: { five_hour: five, seven_day: seven, fetched_at: nowS, ...extra } });
  const real = { runners: [lane('claude@a', 96, 40), lane('claude@b', 10, 20), { id: 'cline', usage: { five_hour: null, seven_day: null } }] };
  is(real, 96, 40, false);
  real.runners[1].usage.seven_day = 95;
  is(real, 96, 95, true);
  // Readings the hub marks stale, that are old, undated or past their reset never count and never raise the flag.
  for (const extra of [{ stale: true }, { fetched_at: nowS - 19 * 86400 }, { fetched_at: null }]) {
    is({ runners: [lane('claude@old', 76, 96, extra)] }, null, null, null, 'stale');
    is({ runners: [lane('claude@old', 76, 96, extra), lane('claude@b', 2, 19)] }, 2, 19, false);
    is({ runners: [lane('claude@old', 1, 1, extra), lane('claude@b', 95, 95)] }, 95, 95, null);
  }
  is({ runners: [lane('claude@a', 5, 96, { seven_day_resets_at: nowS - 60 })] }, 5, null, false);
  // Live shape on 16 Dec 2026: not marked stale, but read 3 hours ago. Shown as a last reading, not acted on.
  const older = parseUsage({ runners: [lane('claude@a', 2, 19, { stale: false, fetched_at: nowS - 3 * 3600 }), lane('claude@b', 76, 96, { stale: true })] });
  assert.equal(older.sevenDayPct, null);
  assert.equal(older.limitFlag, null);
  assert.equal(older.freshness, 'stale');
  assert.deepEqual([older.lastReading.fiveHourPct, older.lastReading.sevenDayPct], [2, 19]);
  // Usage only rises within a window: 90% or more holds until that window resets, however old or flagged.
  for (const extra of [{ stale: true }, { fetched_at: nowS - 19 * 86400 }, { fetched_at: null }]) {
    is({ runners: [lane('claude@old', 76, 96, { ...extra, seven_day_resets_at: nowS + 3600 })] }, null, 96, true);
    is({ runners: [lane('claude@old', 76, 96, { ...extra, seven_day_resets_at: (nowS + 3600) * 1000 })] }, null, 96, true);
    is({ runners: [lane('claude@old', 76, 89, { ...extra, seven_day_resets_at: nowS + 3600 })] }, null, null, null, 'stale');
  }
  is({ runners: [lane('claude@a', 2, 19, { fetched_at: nowS * 1000, seven_day_resets_at: (nowS + 3600) * 1000 })] }, 2, 19, false);
  is({ runners: [lane('claude@a', 2, 96, { seven_day_resets_at: (nowS - 60) * 1000 })] }, 2, null, false);
  const named = parseUsage({ runners: [lane('claude@someone@example.com', 1, 2)] });
  assert.equal(named.sevenDayLane, 'claude@<account>');
  assert.equal(named.observedAt, new Date(nowS * 1000).toISOString());
  const h = await hub({ '/api/usage': () => [200, usage] });
  const s2 = setup({ remote: h.url });
  assert.equal((await fetchUsage({ env: s2.env })).limitFlag, true);
  await h.close();
  const bad = await hub({ '/api/usage': () => [500, {}] });
  const s3 = setup({ remote: bad.url });
  is({}, null, null, null, 'unknown');
  assert.equal((await fetchUsage({ env: s3.env })).limitFlag, null);
  await bad.close();
  assert.equal((await fetchUsage({ env: setup().env })).freshness, 'unknown');
}

// 6. Busy skip.
{
  assert.equal(shouldSkip({ taskRunning: false, releaseRunning: false }), null);
  assert.ok(shouldSkip({ taskRunning: true }));
  assert.ok(shouldSkip({ releaseRunning: true }));
  const calls = [];
  const running = (cmd, args) => { calls.push([cmd, args]); return cmd === 'schtasks' ? { status: 0, stdout: '"Unravis rc slot","12/6/2026","Running"\n' } : { status: 0, stdout: '' }; };
  assert.deepEqual(detectBusy({ run: running, platform: 'win32' }), { taskRunning: true, releaseRunning: false });
  assert.deepEqual(calls[0], ['schtasks', ['/Query', '/TN', 'Unravis rc slot', '/FO', 'CSV', '/NH']]);
  const missing = (cmd) => (cmd === 'schtasks' ? { status: 1, stdout: '', stderr: 'ERROR: The system cannot find the file specified.' } : { status: 0, stdout: '' });
  assert.deepEqual(detectBusy({ run: missing, platform: 'win32' }), { taskRunning: false, releaseRunning: false });
  assert.deepEqual(detectBusy({ run: () => { throw new Error('x'); }, platform: 'win32' }), { taskRunning: false, releaseRunning: false });
  assert.deepEqual(detectBusy({ run: running, platform: 'linux' }), { taskRunning: false, releaseRunning: false });
  const release = (cmd) => (cmd === 'powershell' ? { status: 0, stdout: '4242\r\n' } : { status: 1, stdout: '' });
  assert.equal(detectBusy({ run: release, platform: 'win32' }).releaseRunning, true);

  const s = setup();
  const out = [];
  const code = await main(['--root', s.root, '--data-dir', s.dataDir], { env: s.env, out: (l) => out.push(l), detectBusy: () => detectBusy({ run: running, platform: 'win32' }) });
  assert.equal(code, 0); assert.match(out[0], /^sweep: skipped \(/);
  assert.deepEqual(fs.readdirSync(s.dataDir), []);
  const forced = await main(['--root', s.root, '--data-dir', s.dataDir, '--force', '--no-hub'], { env: s.env, out: () => {}, detectBusy: () => ({ taskRunning: true }) });
  assert.equal(forced, 0); assert.ok(fs.existsSync(path.join(s.dataDir, 'status.json')));
}

// 7. CLI: bad arguments exit 2; a real run exits 0 even with no hub.
{
  const s = setup();
  const env = { ...process.env, ...s.env };
  let r = spawnSync('node', [path.join(here, 'sweep.mjs'), '--bogus'], { encoding: 'utf8', env });
  assert.equal(r.status, 2);
  r = spawnSync('node', [path.join(here, 'sweep.mjs'), '--root', s.root, '--data-dir', s.dataDir, '--force'], { encoding: 'utf8', env, timeout: 300000 });
  assert.equal(r.status, 0, r.stderr); assert.match(r.stdout, /^sweep: \+0 ledger entries, items 0/);
}

// Default evidence reads a develop trailer, its integration diff, and the Hub patch over GET.
{
  const jobs = [job(44), job(43), job(42), job(42)];
  const patch = 'diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-old\n+hub proposal\n';
  const calls = [];
  const server = http.createServer((req, res) => {
    calls.push({ method: req.method, url: req.url, auth: req.headers.authorization });
    if (req.url.startsWith('/api/jobs?')) res.end(JSON.stringify(jobs));
    else if (/^\/api\/jobs\/(?:43|44)\/patch$/u.test(req.url)) res.end(patch);
    else if (req.url === '/api/usage') res.end('{}');
    else { res.statusCode = 404; res.end(); }
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  try {
    const s = setup({ remote: `http://127.0.0.1:${server.address().port}` });
    const evidenceCalls = [];
    const run = (cmd, args) => {
      assert.equal(cmd, 'git');
      assert.deepEqual(args.slice(0, 2), ['-C', s.root]);
      const [, , action, ...options] = args;
      evidenceCalls.push(args);
      if (action === 'log' && options.includes('origin/develop')) {
        return { status: 0, stdout: ['feature44', 'Subject\n\nHub-Job: 44\n', '44', 'squash43', 'Subject\n\nHub-Job: 43\n', '43', ''].join('\0') };
      }
      if (action === 'rev-list') {
        return { status: 0, stdout: options.includes('--ancestry-path') ? 'merge44\n' : 'merge44\nsquash43\n' };
      }
      if (action === 'show') {
        return { status: 0, stdout: options.includes('merge44') ? patch.replace('+hub proposal', '+human edit') : patch };
      }
      if (action === 'log') return { status: 0, stdout: 'abc\0missing trailer\0' };
      throw new Error(`Unexpected git command: ${args.join(' ')}`);
    };
    const out = [];
    const code = await main(['--root', s.root, '--data-dir', s.dataDir, '--force', '--dry-run', '--json'], {
      env: s.env, now: nowMs, out: (line) => out.push(line), run,
    });
    const result = JSON.parse(out[0]);
    assert.equal(code, 0);
    assert.equal(result.hubs[0].jobs, 3);
    assert.deepEqual(result.outcomes, { checked: 3, known: 2, unknown: 1, byOutcome: { reworked: 1, accepted: 1, unreviewed: 1 } });
    assert.deepEqual(result.unlinkedJobs, ['hub-remote-42']);
    assert.deepEqual(result.unlinked, ['abc']);
    assert.equal(evidenceCalls.filter((args) => args.includes('--topo-order')).length, 1);
    assert.ok(evidenceCalls.some((args) => args.includes('feature44..origin/develop')));
    assert.deepEqual(calls.filter((call) => call.url.endsWith('/patch')), [
      { method: 'GET', url: '/api/jobs/44/patch', auth: 'Bearer secret-token' },
      { method: 'GET', url: '/api/jobs/43/patch', auth: 'Bearer secret-token' },
    ]);
    assert.deepEqual(fs.readdirSync(s.dataDir), ['cloud_hub.env']);
  } finally {
    await new Promise((resolve) => { server.closeAllConnections?.(); server.close(resolve); });
  }
}

// Revisiting an older outcome appends a new row, preserving a writer that appended during the evidence read.
{
  const s = setup();
  const { jobToEntry } = await import('./hub-jobs.mjs');
  const { appendAutoEntries } = await import('../lib/ledger.mjs');
  const file = path.join(s.dataDir, 'ledger-auto.jsonl');
  const initial = jobToEntry('remote', job(42, { finished: NOW - 10 * 86400 }));
  const concurrent = jobToEntry('remote', job(43));
  fs.writeFileSync(file, JSON.stringify(initial) + '\n');
  const run = async (outcomeEvidence) => {
    const out = [];
    assert.equal(await main(['--root', s.root, '--data-dir', s.dataDir, '--force', '--json'], {
      env: s.env, now: nowMs, out: (line) => out.push(line), outcomeEvidence,
    }), 0);
    return JSON.parse(out[0]);
  };
  const patch = 'diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-old\n+new\n';
  const result = await run((candidate) => {
    assert.equal(String(candidate.id), '42');
    fs.appendFileSync(file, JSON.stringify(concurrent) + '\n');
    return { pr: { merged: true }, patch, mergeDiff: patch };
  });
  assert.equal(result.added, 0);
  assert.equal(result.updated, 1);
  assert.deepEqual(lines(file).map(({ id, outcome }) => [id, outcome]), [
    [initial.id, 'unreviewed'], [concurrent.id, 'unreviewed'], [initial.id, 'accepted'],
  ]);
  assert.deepEqual(readMergedLedger(s.root, file).map(({ id, outcome }) => [id, outcome]), [
    [initial.id, 'accepted'], [concurrent.id, 'unreviewed'],
  ]);
  const second = await run((candidate) => candidate.id === '42' ? { branchExists: false } : undefined);
  assert.equal(second.updated, 0);
  assert.equal(lines(file).length, 3);

  const verified = { ...initial, outcome: 'rejected', basis: 'claude-verified' };
  const latest = readMergedLedger(s.root, file).find(({ id }) => id === initial.id);
  const third = await run((candidate) => {
    if (candidate.id !== '42') return undefined;
    assert.deepEqual(appendAutoEntries(file, [verified], new Map([[initial.id, latest]])), [verified]);
    return { pr: { merged: true }, patch, mergeDiff: patch.replace('+new', '+changed') };
  });
  assert.equal(third.updated, 0);
  assert.equal(lines(file).length, 4);
  assert.equal(readMergedLedger(s.root, file).find(({ id }) => id === initial.id).basis, 'claude-verified');
}

// Truncation reports new jobs and preserves an older page for the next pass.
{
  const s = setup({ remote: 'http://127.0.0.1:1' });
  const jobs = Array.from({ length: 1050 }, (_, i) => job(1050 - i, { finished: NOW - 10 - i }));
  const routes = [];
  const run = async () => {
    const out = [];
    assert.equal(await main(['--root', s.root, '--data-dir', s.dataDir, '--force', '--json'], {
      env: s.env, now: nowMs, out: (line) => out.push(line), outcomeEvidence: () => undefined,
      hubGet: async (_, route) => {
        routes.push(route);
        const offset = Number(/offset=(\d+)/u.exec(route)?.[1] ?? 0);
        return { ok: true, data: { items: jobs.slice(offset, offset + 60), total: jobs.length } };
      },
    }), 0);
    return JSON.parse(out[0]);
  };
  const first = await run();
  assert.equal(first.lastResult, 'partial');
  assert.deepEqual(first.hubs[0], { name: 'remote', ok: true, reason: 'truncated', jobs: 1020, truncated: true });
  assert.equal(first.status.hubSweep.sweptUntil, null);
  const second = await run();
  assert.match(routes.at(-1), /offset=1020/u);
  assert.equal(second.hubs[0].jobs, 30);
  assert.equal(second.lastResult, 'ok');
  assert.equal(second.status.hubSweep.sweptUntil, NOW - 10);
  const third = await run();
  assert.equal(third.hubs[0].jobs, 0);
  assert.equal(readMergedLedger(s.root, path.join(s.dataDir, 'ledger-auto.jsonl')).length, 1050);
}

// Existing suites still pass.
for (const file of ['test-factory.mjs', 'test-ledger-hub.mjs']) {
  const r = spawnSync('node', [path.join(here, '..', file)], { encoding: 'utf8', timeout: 600000 });
  assert.equal(r.status, 0, `${file}: ${r.stdout}${r.stderr}`);
}

fs.rmSync(tmp, { recursive: true, force: true });
console.log('test-sweep ok');

// materialize: .forge and the ledger come from a git ref, not the working tree.
{
  const { materialize } = await import('./sweep.mjs');
  const { spawnSync } = await import('node:child_process');
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'mat-'));
  const git = (...args) => assert.equal(spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...args], { cwd: repo, encoding: 'utf8' }).status, 0, args.join(' '));
  git('init', '-q', '-b', 'main');
  configureGitIdentity(repo);
  fs.mkdirSync(path.join(repo, '.forge', 'one'), { recursive: true });
  fs.mkdirSync(path.join(repo, 'docs', 'factory'), { recursive: true });
  fs.writeFileSync(path.join(repo, '.forge', 'one', 'state.json'), '{"x":1}');
  fs.writeFileSync(path.join(repo, 'docs', 'factory', 'ledger.jsonl'), '');
  git('add', '-A'); git('commit', '-q', '-m', 'base');
  fs.writeFileSync(path.join(repo, '.forge', 'one', 'state.json'), '{"x":2}'); // working tree differs from the ref
  const m = materialize(repo, 'main');
  assert.equal(fs.readFileSync(path.join(m.dir, '.forge', 'one', 'state.json'), 'utf8'), '{"x":1}');
  assert.equal(m.fetched, false); // "main" has no remote part
  assert.ok(!fs.existsSync(path.join(m.dir, 'x.tar')));
  assert.throws(() => materialize(repo, 'nope'), /git archive/);
  fs.rmSync(m.dir, { recursive: true, force: true }); fs.rmSync(repo, { recursive: true, force: true });
  console.log('ok materialize');
}
restoreGitIdentity();
