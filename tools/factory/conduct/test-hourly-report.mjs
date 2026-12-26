import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { block, init } from '../lib/state.mjs';
import { buildReport, latestRc, main, reportDir, reportNotice, uaeHour, writeReport } from './hourly-report.mjs';

const HOUR = 3600000;
const now = Date.parse('2026-12-16T18:05:00Z');

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hourly-report-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const root = path.join(dir, 'repo');
  const env = { LOCALAPPDATA: path.join(dir, 'local') };
  const factory = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  fs.mkdirSync(root, { recursive: true });
  fs.mkdirSync(factory, { recursive: true });
  const write = (name, value) => fs.writeFileSync(path.join(factory, name), JSON.stringify(value));
  return { root, env, write };
}
const TIP = 'a'.repeat(40);
const run = async (command, args) => {
  if (/near-limits\.mjs$/u.test(args[0])) return '- ci: go-tests came within 0.4 min of its limit\n';
  if (/ci-lessons\.mjs$/u.test(args[0])) return 'Merge gate, 7 days: 4 of 9 runs failed.\n- the same test: 3 runs\n';
  if (args[0] === 'rev-parse') return `${TIP}\n`;
  if (args.includes('refs/heads/develop')) return `${TIP}\trefs/heads/develop\n`;
  if (command === 'git') return 'a\trefs/tags/v0.1.0-rc.9\nb\trefs/tags/v0.1.0-rc.93\n';
  if (args.includes('open')) return JSON.stringify([{ number: 7, title: 'Promote', baseRefName: 'master', headRefName: 'promote/x' },
    { number: 8, title: 'Feature', baseRefName: 'develop', headRefName: 'feature' }]);
  return '[]';
};

test('UAE date rolls over at 20:00 UTC', () => {
  assert.equal(uaeHour(Date.parse('2026-12-16T19:59:59Z')), '2026-12-16T23');
  assert.equal(uaeHour(Date.parse('2026-12-16T20:00:00Z')), '2026-12-17T00');
});

test('latest release candidate is picked numerically', () => {
  assert.equal(latestRc('x refs/tags/v0.1.0-rc.93\ny refs/tags/v0.1.0-rc.100\nz refs/tags/v0.1.0-rc.9\n'), 'v0.1.0-rc.100');
  assert.equal(latestRc(''), null);
});

test('one report per hour, with changes since the previous one', async (t) => {
  const { root, env, write } = fixture(t);
  write('conductor.json', { passTime: new Date(now + HOUR).toISOString(), health: [] });
  init(root, 'alpha', 'Alpha');
  assert.equal((await writeReport({ root, env, now, run })).written, true);
  assert.deepEqual((await writeReport({ root, env, now: now + 10 * 60000, run })).reason, 'exists');
  init(root, 'beta', 'Beta');
  block(root, 'alpha', 'waits for a live test');
  const second = await writeReport({ root, env, now: now + HOUR, run });
  const text = fs.readFileSync(second.file, 'utf8');
  assert.match(text, /23:05 UAE \(UTC\+4\)/u);
  assert.match(text, /Changes since the report of 2026-12-16 22:00 UAE/u);
  assert.match(text, /\[verified\] Started: beta/u);
  assert.match(text, /Newly blocked: alpha: waits for a live test/u);
  assert.match(text, /Latest release candidate tag: v0\.1\.0-rc\.93/u);
  assert.match(text, /Open release PR: #7/u);
  assert.doesNotMatch(text, /#8 /u);
  assert.equal(fs.readFileSync(path.join(reportDir(env), 'latest.md'), 'utf8'), text);
});

test('unreadable and old sources are never shown as verified', async (t) => {
  const { root, env, write } = fixture(t);
  write('status.json', { generatedAt: new Date(now - 3 * HOUR).toISOString(), usage: { fiveHourPct: 76, sevenDayPct: 96 } });
  const failing = async () => { throw new Error('offline'); };
  const { markdown } = await buildReport({ root, env, now, run: failing });
  assert.match(markdown, /\[stale\] Hub sweep last wrote/u);
  assert.match(markdown, /\[unknown\] Runner Hub lane usage: status\.json was written by an older sweep/u);
  assert.doesNotMatch(markdown, /96%/u);
  assert.match(markdown, /\[unknown\] Work items could not be read/u);
  assert.match(markdown, /\[unknown\] The latest release candidate tag/u);
  assert.match(markdown, /\[unknown\] Merged pull requests/u);
  assert.match(markdown, /\[unknown\] Owner's own Claude account usage/u);
});

test('current hub usage is labelled as hub lanes and stale usage carries no number', async (t) => {
  const { root, env, write } = fixture(t);
  const at = new Date(now).toISOString();
  write('status.json', { generatedAt: at, usage: { freshness: 'current', observedAt: at, fiveHourPct: 2, sevenDayPct: 19,
    fiveHourLane: 'claude@a', sevenDayLane: 'claude@a', lanes: { reported: 3, current: 1 } } });
  assert.match((await buildReport({ root, env, now, run })).markdown, /\[verified\] Runner Hub lanes \(not the owner's account\).*7 d 19%/u);
  write('status.json', { generatedAt: at, usage: { freshness: 'stale', fiveHourPct: null, sevenDayPct: null,
    lastReading: { fiveHourPct: 2, sevenDayPct: 19, observedAt: new Date(now - 3 * HOUR).toISOString() } } });
  assert.match((await buildReport({ root, env, now, run })).markdown, /\[stale\] Runner Hub lanes, last reading from .*7 d 19%/u);
  assert.match((await buildReport({ root, env, now, run })).markdown, /\[stale\] Runner Hub lane usage: no current reading/u);
});

test('verified needs a fresh conductor pass and a refreshed checkout', async (t) => {
  const { root, env, write } = fixture(t);
  init(root, 'alpha', 'Alpha');
  const at = (ms) => new Date(ms).toISOString();
  const items = async (runner = run) => (await buildReport({ root, env, now, run: runner })).markdown
    .split('\n').find((line) => line.includes('Work items:'));
  write('conductor.json', { passTime: at(now - 60000), health: [] });
  assert.match(await items(), /\[verified\]/u);
  const behind = async (command, args) => args[0] === 'rev-parse' ? 'b'.repeat(40) : run(command, args);
  assert.match(await items(behind), /\[stale\]/u);
  const unreadable = async (command, args) => { if (args[0] === 'rev-parse') throw new Error('no git'); return run(command, args); };
  assert.match(await items(unreadable), /\[unknown\]/u);
  write('conductor.json', { passTime: at(now - 3 * HOUR), health: [] });
  assert.match(await items(), /\[stale\]/u);
  write('conductor.json', {});
  assert.match(await items(), /\[unknown\]/u);
});

test('hub job errors lose their addresses and the summary date is compared in UTC', async (t) => {
  const { root, env, write } = fixture(t);
  const late = Date.parse('2026-12-16T22:00:00Z'); // already 17 Dec in the UAE
  const factory = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  fs.writeFileSync(path.join(factory, 'ledger-auto.jsonl'), `${JSON.stringify({ id: 'hub-remote-1', lane: 'codex',
    at: new Date(late - 60000).toISOString(), notes: 'hub:remote:1 failed: GET https://user:key@host.example/x?t=1 refused' })}\n`);
  fs.mkdirSync(path.join(factory, 'board'));
  write('conductor.json', { passTime: new Date(late - 60000).toISOString(), health: [] });
  write(path.join('board', 'summary-2026-12-16.json'), { date: '2026-12-16', decisions: [{ item: 'alpha', why: 'pick one' }] });
  const { markdown } = await buildReport({ root, env, now: late, run });
  assert.match(markdown, /hub-remote-1 \(codex\): GET <url> refused/u);
  assert.doesNotMatch(markdown, /host\.example/u);
  assert.match(markdown, /\[verified\] Your decision is needed: alpha/u);
});

test('work items are only compared between two refreshed checkouts', async (t) => {
  const { root, env, write } = fixture(t);
  write('conductor.json', { passTime: new Date(now + 2 * HOUR).toISOString(), health: [] });
  init(root, 'alpha', 'Alpha');
  await writeReport({ root, env, now, run });
  init(root, 'beta', 'Beta');
  const behind = async (command, args) => args[0] === 'rev-parse' ? 'b'.repeat(40) : run(command, args);
  const text = async (hours, runner) => fs.readFileSync((await writeReport({ root, env, now: now + hours * HOUR, run: runner })).file, 'utf8');
  const second = await text(1, behind);
  assert.doesNotMatch(second, /Started: beta/u);
  assert.match(second, /\[unknown\] Work item changes are not compared/u);
  // The change is not lost: the next good reading is compared with the last good one, and says from when.
  const third = await text(2, run);
  assert.match(third, /Changes since the report of 2026-12-16 22:00 UAE/u);
  assert.match(third, /Started: beta/u);
});

test('a stopped merge packet of a merged pull request is not listed', async (t) => {
  const { root, env, write } = fixture(t);
  const entry = (id) => ({ id, class: 'packet-escalated', evidence: ['stopped'], suggestedAction: 'look at it' });
  write('merged-pulls.json', [{ number: 1345 }]);
  const more = Array.from({ length: 6 }, (_, i) => entry(`packet:other-${i}:run`));
  write('escalation.json', { generatedAt: new Date(now).toISOString(), open: [entry('packet:merge-pr-1345-abc:green'), entry('packet:merge-pr-13-abc:green'), ...more] });
  const { markdown } = await buildReport({ root, env, now, run });
  assert.doesNotMatch(markdown, /merge-pr-1345/u);
  assert.match(markdown, /packet:other-5:run/u, 'no stopped job is cut from the list');
  assert.match(markdown, /merge-pr-13-abc:green \(packet-escalated\): stopped Next: look at it/u);
});

test('the owner is notified once when develop breaks, never for a routine bottleneck, and it is withdrawn when develop is green', async (t) => {
  const record = (develop, key = 'queue') => ({ develop, bottleneck: { key, text: 'because' } });
  assert.deepEqual(reportNotice(record('broken', 'develop'), record('green')), { id: 'develop-broken', title: 'Unravis: develop is broken', text: 'because', url: null });
  for (const key of ['queue', 'pc', 'none', 'unknown', 'release', 'red']) assert.equal(reportNotice(record('green', key), record('green', 'none')), null, key);
  const tell = (states) => {
    let before = null, told = 0;
    for (const state of states) {
      const next = record(state);
      if (reportNotice(next, before)) told += 1;
      before = JSON.parse(JSON.stringify(next));
    }
    return told;
  };
  assert.equal(tell(['broken', 'unknown', 'broken', 'unknown', 'broken']), 1, 'an unreadable hour does not repeat a notice');
  assert.equal(tell(['broken', 'green', 'broken']), 2, 'a develop that broke again is told again');
  assert.equal(reportNotice(record('broken'), { develop: 'broken' }), null, 'a report from before develop was remembered');
  for (const [state, expected] of [['success', [[], ['develop-broken']]], ['failure', [['develop-broken'], []]]]) {
    const { root, env, write } = fixture(t);
    write('conductor.json', {});
    const shown = []; const gone = [];
    const asked = async (command, args) => (args[0] === 'run' && args[1] === 'list'
      ? JSON.stringify(['CI', 'Fast gate'].map((workflowName) => ({ workflowName, event: 'push', status: 'completed', conclusion: state, headSha: TIP, createdAt: new Date(now - HOUR).toISOString(), url: 'https://example.test/run' })))
      : run(command, args));
    await main(['--write', '--root', root], { env, run: asked, out: () => {}, notify: async (item) => { shown.push(item.id); return 'shown'; }, withdraw: async (id) => { gone.push(id); return 'withdrawn'; } });
    assert.deepEqual([shown, gone], expected, state);
    const kept = (e) => { const [file] = fs.readdirSync(reportDir(e), { recursive: true }).map(String).filter((n) => n.endsWith('.json')); return JSON.parse(fs.readFileSync(path.join(reportDir(e), file), 'utf8')); };
    assert.equal(kept(env).lastDevelop, state === 'success' ? 'green' : 'broken');
    if (state === 'success') continue;
    const other = fixture(t); other.write('conductor.json', {});
    await main(['--write', '--root', other.root], { env: other.env, run: asked, out: () => {}, notify: async () => 'not shown (off)', withdraw: async () => 'withdrawn' });
    assert.ok(reportNotice(record('broken', 'develop'), kept(other.env)), 'one that Windows did not show is told by the next report');
  }
});

test('what was told is kept in the written report, so the next hour knows it', async (t) => {
  const { root, env } = fixture(t);
  const broken = async (command, args) => (args[0] === 'run' && args[1] === 'list'
    ? JSON.stringify([{ workflowName: 'CI', event: 'push', status: 'completed', conclusion: 'failure', headSha: TIP, createdAt: new Date(now - HOUR).toISOString(), url: 'https://example.test/run' }])
    : run(command, args));
  const first = await writeReport({ root, env, now, run: broken });
  assert.equal(first.notice.title, 'Unravis: develop is broken');
  const saved = JSON.parse(fs.readFileSync(first.file.replace(/md$/u, 'json'), 'utf8'));
  assert.equal(saved.lastDevelop, 'broken');
  assert.equal((await writeReport({ root, env, now: now + HOUR, run: broken })).notice, null);
});

test('checks close to their time limit are listed, and unknown when GitHub cannot be read', async (t) => {
  const { root, env } = fixture(t);
  assert.match((await buildReport({ root, env, now, run })).markdown, /## Close to a time limit\n- \[verified\] ci: go-tests came within 0\.4 min of its limit\n/u);
  const down = await buildReport({ root, env, now, run: async (...a) => { if (/near-limits/u.test(a[1][0])) throw new Error('exit 2'); return run(...a); } });
  assert.match(down.markdown, /\[unknown\] Check times could not be read from GitHub\./u);
});

test('what keeps going wrong comes from ci-lessons, and is unknown when GitHub cannot be read', async (t) => {
  const { root, env } = fixture(t);
  const calls = [];
  const good = await buildReport({ root, env, now, run: async (...a) => { calls.push(a); return run(...a); } });
  assert.match(good.markdown, /## What keeps going wrong\n- \[verified\] Merge gate, 7 days: 4 of 9 runs failed\.\n- \[verified\] the same test: 3 runs\n/u);
  const [command, args, cwd, timeout] = calls.find(([, a]) => /ci-lessons/u.test(a[0]));
  assert.deepEqual([command, args.slice(1), cwd], [process.execPath, ['--summary'], root]);
  assert.ok(fs.existsSync(args[0]) && timeout > 60_000, 'the script exists, and its first call may take minutes');
  const down = await buildReport({ root, env, now, run: async (...a) => { if (/ci-lessons/u.test(a[1][0])) throw new Error('exit 2'); return run(...a); } });
  assert.match(down.markdown, /\[unknown\] Repeating failures could not be read from GitHub\./u);
});

test('the written report ends an abandoned reservation once, and a dry run ends none', async (t) => {
  const { root, env } = fixture(t);
  const git = (...args) => { const r = spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...args], { cwd: root, encoding: 'utf8', windowsHide: true }); assert.equal(r.status, 0, r.stderr); };
  git('init', '-b', 'develop');
  git('commit', '--allow-empty', '-m', 'one');
  git('branch', 'feat/old');
  git('update-ref', 'refs/remotes/origin/develop', 'develop');
  git('remote', 'add', 'origin', root);
  const claims = path.join(root, '.git', 'factory', 'claims');
  fs.mkdirSync(claims, { recursive: true });
  const { claim, readClaims } = await import('../lib/claims.mjs');
  // A claim remembers its folder only when that folder is on the claimed branch, and only a remembered folder can be found empty of work.
  git('checkout', 'feat/old');
  claim(root, ['BL-1'], { branch: 'feat/old' });
  git('checkout', 'develop');
  const soon = Date.now() + 6 * 24 * HOUR;
  await buildReport({ root, env, now: soon, run });
  assert.equal(readClaims(root).length, 1);
  const down = await writeReport({ root, env, now: soon, run: async (c, a, ...r) => { if (a.includes('headRefName,title')) throw new Error('gh is down'); return run(c, a, ...r); } });
  assert.match(fs.readFileSync(down.file, 'utf8'), /could not be checked: gh is down/u);
  assert.equal(readClaims(root).length, 1);
  const done = await writeReport({ root, env, now: soon + HOUR, run });
  assert.match(fs.readFileSync(done.file, 'utf8'), /Reservations ended.*BL-1/u);
  assert.equal(readClaims(root).length, 0);
});

test('an open pull request whose title names a merged item keeps its reservation', async (t) => {
  const { root, env } = fixture(t);
  const dates = { GIT_AUTHOR_DATE: new Date(Date.now() + HOUR).toISOString(), GIT_COMMITTER_DATE: new Date(Date.now() + HOUR).toISOString() };
  const git = (...args) => { const r = spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...args], { cwd: root, encoding: 'utf8', env: { ...process.env, ...dates }, windowsHide: true }); assert.equal(r.status, 0, r.stderr); };
  git('init', '-b', 'develop');
  git('commit', '--allow-empty', '-m', 'one');
  git('checkout', '-b', 'feat/old');
  const { claim, readClaims } = await import('../lib/claims.mjs');
  fs.mkdirSync(path.join(root, '.git', 'factory', 'claims'), { recursive: true });
  claim(root, ['BL-1'], { branch: 'feat/old' });
  fs.writeFileSync(path.join(root, 'built.txt'), 'x');
  git('add', 'built.txt');
  git('commit', '-m', 'Built it (BL-1)');
  git('checkout', 'develop');
  git('merge', '--no-ff', '-m', 'Merge pull request #1 from owner/feat/old', 'feat/old');
  git('update-ref', 'refs/remotes/origin/develop', 'develop');
  git('remote', 'add', 'origin', root);
  const soon = Date.now() + 4 * 24 * HOUR;
  const pulls = (list) => async (c, a, ...r) => (a.includes('headRefName,title') ? JSON.stringify(list) : run(c, a, ...r));
  await writeReport({ root, env, now: soon, run: pulls([{ headRefName: 'feat/next', title: 'More of BL-1' }]) });
  assert.equal(readClaims(root).length, 1);
  const done = await writeReport({ root, env, now: soon + HOUR, run: pulls([]) });
  assert.match(fs.readFileSync(done.file, 'utf8'), /Reservations ended.*BL-1/u);
  assert.equal(readClaims(root).length, 0);
});
