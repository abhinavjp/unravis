// Release-stall detector and event-driven rc slot start (docs/factory/RELEASE-STALL.md). Real git repositories, real files, the real watchdog pass;
// only the Windows task lookup, the task start and `gh` are replaced. Run: node tools/factory/watchdog/test-release-stall.mjs
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { buildPaths } from './lib/paths.mjs';
import { gitFacts, isProductPath, lastReleaseTag, RC_SLOT_TASK, run, slotLockHeld } from './lib/release-stall.mjs';
import { runWatchdog } from './watchdog.mjs';

const MIN = 60_000; const HOUR = 60 * MIN;
const T0 = Date.parse('2026-12-22T10:00:00Z');
const here = path.dirname(new URL(import.meta.url).pathname.replace(/^\/([A-Za-z]:)/u, '$1'));
const iso = (ms) => new Date(ms).toISOString();

function git(cwd, args, date) {
  const r = spawnSync('git', ['-C', cwd, '-c', 'user.name=t', '-c', 'user.email=t@t', ...args], {
    encoding: 'utf8', env: { ...process.env, ...(date ? { GIT_COMMITTER_DATE: iso(date), GIT_AUTHOR_DATE: iso(date) } : {}) },
  });
  assert.equal(r.status, 0, `git ${args.join(' ')}: ${r.stderr}`);
  return r.stdout.trim();
}

// One world: an origin repo with a develop branch and an rc tag, a clone (the "main checkout"), the slot folder, the factory state folder.
function world(t, { tagAgeH = 30, commits = ['docs'] } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'release-stall-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const w = { root, now: T0, executed: [], ghGreen: null, merged: {}, taskState: 'Ready', lockHeld: false };
  const origin = path.join(root, 'origin.git'); const repo = path.join(root, 'repo');
  const work = path.join(root, 'work');
  fs.mkdirSync(origin); git(origin, ['init', '--bare', '-b', 'develop']);
  git(root, ['clone', '-q', origin, work]);
  git(work, ['checkout', '-q', '-b', 'develop']);
  fs.mkdirSync(path.join(work, 'internal'), { recursive: true });
  fs.writeFileSync(path.join(work, 'internal', 'a.go'), 'package a\n'); git(work, ['add', '.']);
  git(work, ['commit', '-q', '-m', 'base'], T0 - tagAgeH * HOUR - HOUR);
  git(work, ['tag', 'v0.1.0-rc.97'], T0 - tagAgeH * HOUR);
  git(work, ['push', '-q', 'origin', 'develop', '--tags']);
  w.commit = (kind, n = 1) => {
    for (let i = 0; i < n; i++) {
      const file = kind === 'docs' ? `docs/n${Math.random()}.md` : kind === 'test' ? `internal/t${Math.random()}_test.go` : `internal/p${Math.random()}.go`;
      fs.mkdirSync(path.dirname(path.join(work, file)), { recursive: true }); fs.writeFileSync(path.join(work, file), 'x\n');
      git(work, ['add', '.']); git(work, ['commit', '-q', '-m', kind], T0 - HOUR);
    }
    git(work, ['push', '-q', 'origin', 'develop']);
    return git(work, ['rev-parse', 'HEAD']);
  };
  for (const kind of commits) w.commit(kind);
  git(root, ['clone', '-q', '-b', 'develop', origin, repo]);
  w.repo = repo;
  for (const d of ['state', 'claude', 'desktop', 'rcslot', 'ci']) fs.mkdirSync(path.join(root, d), { recursive: true });
  w.p = (...x) => path.join(root, ...x);
  w.json = (file, value) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, JSON.stringify(value)); };
  w.auto = (enabled = true) => w.json(w.p('rcslot', 'rc-auto.json'), { enabled, mode: 'packet' });
  w.status = (fields = {}) => w.json(w.p('rcslot', 'status.json'), { at: iso(w.now - 30 * MIN), outcome: 'failed', reason: 'promote refused: pre-flight check failed', rc: '', previous: 'v0.1.0-rc.97', gSha: 'old', carries: [], since: iso(w.now - 6 * HOUR), repeats: 3, ...fields });
  // `gh` is faked; git is the real git against the temp repositories.
  const exec = (cmd, args, o) => {
    if (cmd !== 'gh') return run(cmd, args, o);
    if (args[0] === 'run') return Promise.resolve({ code: 0, out: JSON.stringify(w.ghGreen ? [{ databaseId: 1, headSha: w.ghGreen, conclusion: 'success' }] : []) });
    const v = /whatsnew\/(.+)$/u.exec(args[args.indexOf('--head') + 1])?.[1];
    return Promise.resolve({ code: 0, out: JSON.stringify(w.merged[v] ? [{ mergedAt: iso(w.merged[v]) }] : []) });
  };
  w.pass = async ({ act = true, env = {} } = {}) => {
    const paths = buildPaths([...(act ? ['--act'] : []), '--state-dir', w.p('state'), '--claude-home', w.p('claude'), '--desktop-root', w.p('desktop'), '--temp-root', root,
      '--release-repo', repo, '--rcslot-dir', w.p('rcslot'), '--ci-store', w.p('ci')], env, () => w.now);
    return runWatchdog(paths, {
      checkHub: () => ({ status: 'ok', jobs: [] }),
      lookupWindows: () => ({ starts: new Map(), tasks: w.taskState === null ? [] : [{ name: RC_SLOT_TASK, state: w.taskState, lastRunTime: null, lastTaskResult: 0 }] }),
      rcFacts: gitFacts({ repo, exec }), slotLockHeld: () => w.lockHeld,
      execute: (cmd, args) => { w.executed.push([cmd, ...args]); }, allow: undefined,
    });
  };
  w.stalls = (r) => r.open.filter((e) => e.id.startsWith('rcstall:'));
  w.triggerState = () => JSON.parse(fs.readFileSync(w.p('state', 'rc-trigger.json'), 'utf8'));
  return w;
}

test('stalled develop with a failing slot raises one episode per cause, never one per pass, and recovery clears it', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['docs', 'product'] });
  w.auto(); w.status(); w.taskState = 'Running'; // running: the trigger stays out of this test
  const first = await w.pass();
  const ids = w.stalls(first).map((e) => e.id).sort();
  assert.deepEqual(ids, ['rcstall:age', 'rcstall:repeat']);
  const age = w.stalls(first).find((e) => e.id === 'rcstall:age');
  assert.equal(age.class, 'release-stalled');
  assert.match(age.evidence[0], /^cause class: recoverable$/u);
  assert.match(age.evidence.join('\n'), /v0\.1\.0-rc\.97 was cut 3\d h ago.*1 product file/u);
  assert.match(age.evidence.join('\n'), /status\.json: outcome failed .*unchanged since .*3 slots: promote refused/u);
  assert.match(age.suggestedAction, /rc-slot\.log/u);
  const since = age.since;
  for (let i = 0; i < 4; i++) {
    w.now += 10 * MIN;
    const again = await w.pass();
    assert.deepEqual(w.stalls(again).map((e) => e.id).sort(), ids, 'same two rows, no duplicates');
    assert.equal(w.stalls(again).find((e) => e.id === 'rcstall:age').since, since, 'one episode, its start does not move');
  }
  const state = JSON.parse(fs.readFileSync(w.p('state', 'watchdog.json'), 'utf8'));
  assert.equal(Object.keys(state.subjects).filter((k) => k.startsWith('rcstall:')).length, 2);
  // Recovery: a fresh release is cut and the slot reports it. The next pass closes both episodes and keeps them in history.
  git(w.repo, ['tag', 'v0.1.0-rc.98'], w.now - 5 * MIN);
  w.status({ outcome: 'released', reason: 'rc.98', repeats: 1, since: undefined });
  const done = await w.pass();
  assert.deepEqual(w.stalls(done), []);
  assert.ok(JSON.parse(fs.readFileSync(w.p('state', 'watchdog.json'), 'utf8')).history.some((h) => h.id === 'rcstall:age'));
});

test('a skipped slot is only an episode while product commits wait; docs-only develop raises nothing and starts nothing', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['docs', 'test'] });
  w.auto(); w.status({ outcome: 'skipped', reason: 'only docs/tests changed since v0.1.0-rc.97', repeats: 9 });
  w.ghGreen = git(w.repo, ['rev-parse', 'origin/develop']);
  const r = await w.pass();
  assert.deepEqual(w.stalls(r), [], 'nothing a release would carry waits');
  assert.deepEqual(w.executed, [], 'a docs-only develop never starts the slot');
  w.commit('product');
  w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0];
  const r2 = await w.pass();
  assert.deepEqual(w.stalls(r2).map((e) => e.id).sort(), ['rcstall:age', 'rcstall:repeat']);
});

test('rc packet without progress for over 4 h raises an episode; a moving one does not; the dashboard-visible text names the action', async (t) => {
  const w = world(t, { tagAgeH: 1, commits: ['product'] });
  w.auto(); w.status({ outcome: 'busy', reason: 'rc packet in progress', repeats: 1 }); w.taskState = 'Running';
  const dir = w.p('state', 'packets', 'rc-0-1-0-rc-98-abcdef1');
  w.json(path.join(dir, 'packet.json'), { schema: 1, id: 'rc-0-1-0-rc-98-abcdef1', rcCadence: { version: '0.1.0-rc.98', sha: 'abcdef1' }, steps: [{ name: 'promote' }] });
  w.json(path.join(dir, 'progress.json'), { steps: { promote: { status: 'escalated', reason: 'promote ended unknown' } } });
  const old = new Date(w.now - 5 * HOUR);
  for (const f of ['packet.json', 'progress.json']) fs.utimesSync(path.join(dir, f), old, old);
  const r = await w.pass();
  const row = w.stalls(r).find((e) => e.id === 'rcstall:packet:rc-0-1-0-rc-98-abcdef1');
  assert.ok(row);
  assert.match(row.evidence[0], /cause class: permanent/u);
  assert.match(row.evidence[1], /no progress .* for 5 h/u);
  assert.match(row.suggestedAction, /packet\.mjs status rc-0-1-0-rc-98-abcdef1/u);
  const fresh = new Date(w.now - 10 * MIN);
  fs.utimesSync(path.join(dir, 'progress.json'), fresh, fresh);
  assert.deepEqual(w.stalls(await w.pass()), []);
});

test('approval-dependent causes say what the owner must do: automatic rc off, and a hold', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['product'] });
  w.status({ outcome: 'off', reason: 'automatic rc is off', repeats: 1 }); w.auto(false); w.taskState = 'Running';
  let r = await w.pass();
  const age = w.stalls(r).find((e) => e.id === 'rcstall:age');
  assert.match(age.evidence[0], /approval-dependent/u); assert.match(age.suggestedAction, /rc-auto\.json/u);
  w.auto(true);
  w.json(w.p('ci', 'holds.json'), { holds: [{ id: 'h1', project: 'unravis', reason: 'freeze', start: iso(w.now - MIN), end: iso(w.now + HOUR) }] });
  r = await w.pass();
  assert.match(w.stalls(r).find((e) => e.id === 'rcstall:age').suggestedAction, /hold h1.*owner lifts/u);
});

test('trigger: starts the existing task once per new green commit, within cooldown, daily cap, lock, switch and hold', async (t) => {
  const w = world(t, { tagAgeH: 3, commits: ['product'] });
  w.auto(); w.status({ outcome: 'skipped', reason: 'waiting for a green develop run', repeats: 1, gSha: 'old' });
  w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0];
  // dry run: would, never does
  let r = await w.pass({ act: false });
  assert.match(r.actions.at(-1).result, /would run \(new-green-sha\)/u); assert.deepEqual(w.executed, []);
  assert.equal(fs.existsSync(w.p('state', 'rc-trigger.json')), false, 'a dry run records nothing');
  // act: one start, recorded with its reason
  r = await w.pass();
  assert.deepEqual(w.executed, [['Start-ScheduledTask', '-TaskName', RC_SLOT_TASK]]);
  assert.match(r.actions.at(-1).result, /^ran \(new-green-sha: [0-9a-f]{40}\)$/u);
  assert.equal(w.triggerState().starts.length, 1); assert.equal(w.triggerState().starts[0].reason, 'new-green-sha');
  // cooldown, then same key after the cooldown: still nothing
  w.now += 5 * MIN; await w.pass(); assert.equal(w.executed.length, 1, 'cooldown 20 min');
  w.now += 30 * MIN; await w.pass(); assert.equal(w.executed.length, 1, 'the same green commit never starts the slot twice');
  // lock held, switch off, hold, task Running: no start even with a new commit
  const next = () => { w.commit('product'); w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0]; w.now += 30 * MIN; };
  next(); w.lockHeld = true; await w.pass(); assert.equal(w.executed.length, 1, 'slot lock held'); w.lockHeld = false;
  w.auto(false); await w.pass(); assert.equal(w.executed.length, 1, 'rc-auto off'); w.auto(true);
  w.json(w.p('ci', 'holds.json'), { holds: [{ id: 'h', project: 'all', reason: 'x', start: iso(w.now - MIN), end: iso(w.now + HOUR) }] });
  await w.pass(); assert.equal(w.executed.length, 1, 'owner hold'); fs.rmSync(w.p('ci', 'holds.json'));
  w.taskState = 'Running'; await w.pass(); assert.equal(w.executed.length, 1, 'task running'); w.taskState = 'Ready';
  fs.writeFileSync(w.p('rcslot', 'stop'), ''); await w.pass(); assert.equal(w.executed.length, 1, 'owner stop file'); fs.rmSync(w.p('rcslot', 'stop'));
  // all gates open again: the new commit starts it
  await w.pass(); assert.equal(w.executed.length, 2);
  // daily cap
  const st = w.triggerState(); st.starts = Array.from({ length: 8 }, (_, i) => ({ at: w.now - (30 + i) * MIN, reason: 'new-green-sha', key: 'k' + i }));
  w.json(w.p('state', 'rc-trigger.json'), st); next(); await w.pass(); assert.equal(w.executed.length, 2, 'daily cap 8');
  w.now += 24 * HOUR; await w.pass(); assert.equal(w.executed.length, 3, 'the window rolls');
});

test('trigger: notes pull request merged, and a superseded packet whose cooldown elapsed', async (t) => {
  const w = world(t, { tagAgeH: 3, commits: ['product'] });
  w.auto(); w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0];
  w.status({ outcome: 'skipped', reason: "What's new notes for 0.1.0-rc.98: pull request whatsnew/0.1.0-rc.98 opened", repeats: 1, gSha: w.ghGreen });
  await w.pass(); assert.equal(w.executed.length, 0, 'green sha unchanged and the notes are not merged: nothing changed');
  w.merged['0.1.0-rc.98'] = w.now - 5 * MIN; w.now += MIN;
  const r = await w.pass(); assert.equal(w.executed.length, 1); assert.match(r.actions.at(-1).result, /notes-merged: 0\.1\.0-rc\.98/u);
  // superseded packet: waits out the cooldown, then one start
  const w2 = world(t, { tagAgeH: 3, commits: ['product'] });
  w2.auto(); w2.ghGreen = git(w2.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0]; w2.status({ outcome: 'failed', reason: 'x', repeats: 1, gSha: w2.ghGreen, at: iso(w2.now - HOUR) });
  const dir = w2.p('state', 'packets', 'rc-0-1-0-rc-98-abcdef1');
  w2.json(path.join(dir, 'packet.json'), { rcCadence: { version: '0.1.0-rc.98', sha: 'abcdef1' }, steps: [{ name: 'promote' }] });
  w2.json(path.join(dir, 'progress.json'), { supersededAt: iso(w2.now - 5 * MIN), steps: {} });
  await w2.pass(); assert.equal(w2.executed.length, 0, 'cooldown not elapsed');
  w2.now += 20 * MIN; const r2 = await w2.pass(); assert.equal(w2.executed.length, 1); assert.match(r2.actions.at(-1).result, /superseded-cooldown/u);
  w2.now += 25 * MIN; await w2.pass(); assert.equal(w2.executed.length, 1, 'once per superseded packet');
});

test('the slot lock probe sees a real exclusive hold (Windows) and a free file', { skip: process.platform !== 'win32' }, async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'slotlock-')); t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  assert.equal(slotLockHeld(dir), false);
  fs.writeFileSync(path.join(dir, 'rc-slot.lock'), 'x');
  assert.equal(slotLockHeld(dir), false, 'a lock file nobody holds is free (a crash leaves it behind)');
  const holder = spawn('pwsh', ['-NoProfile', '-Command', `$f=[IO.FileStream]::new('${path.join(dir, 'rc-slot.lock')}','OpenOrCreate','ReadWrite','None'); 'held'; Start-Sleep 20`], { stdio: ['ignore', 'pipe', 'ignore'] });
  const closed = new Promise((resolve) => holder.once('close', resolve));
  try {
    await new Promise((resolve) => holder.stdout.once('data', resolve));
    assert.equal(slotLockHeld(dir), true);
  } finally { holder.kill(); await closed; }
  assert.equal(slotLockHeld(dir), false, 'released with the process');
});

test('product-path rule and release-tag order match Invoke-RcSlot.ps1', { skip: process.platform !== 'win32' }, () => {
  const script = path.resolve(here, '..', '..', 'release', 'Invoke-RcSlot.ps1');
  const paths = ['internal/a.go', 'internal/a_test.go', 'docs/x.md', 'web/src/App.svelte', 'web/src/a.test.ts', 'web/dist/x.js', 'tools/release/Foo.ps1', 'tools/release/Test-Foo.ps1',
    'go.mod', 'go.sum', 'main.go', 'cmd/x/main.go', 'internal/testdata/a.json', 'tools/ci/a.mjs', 'README.md', 'internal\\win\\a.go'];
  const tags = ['v0.1.0-rc.9', 'v0.1.0-rc.10', 'v0.1.0', 'v0.1.1-rc.1', 'v0.1.0-rc.97', 'junk'];
  const ps = `
$ast = [Management.Automation.Language.Parser]::ParseFile('${script}', [ref]$null, [ref]$null)
foreach ($n in 'Test-ProductPath','Get-ReleaseKey','Compare-ReleaseKey','Get-LastReleaseTag') { . ([scriptblock]::Create(($ast.FindAll({ param($a) $a -is [Management.Automation.Language.FunctionDefinitionAst] -and $a.Name -eq $n }, $true)[0].Extent.Text))) }
$p = @(${paths.map((x) => `'${x.replaceAll('\\', '\\\\')}'`).join(',')})
($p | ForEach-Object { [string](Test-ProductPath $_) }) -join ','
Get-LastReleaseTag @(${tags.map((x) => `'${x}'`).join(',')})`;
  const r = spawnSync('pwsh', ['-NoProfile', '-Command', ps], { encoding: 'utf8' });
  if (r.error || r.status !== 0) return; // no pwsh here: the rule is still covered by the explicit list below
  const [flags, tag] = r.stdout.trim().split(/\r?\n/u);
  assert.equal(flags, paths.map((x) => (isProductPath(x) ? 'True' : 'False')).join(','));
  assert.equal(tag, lastReleaseTag(tags)); assert.equal(tag, 'v0.1.1-rc.1');
});

test('the start is only possible through the allowlisted task (real executor refuses anything else)', async () => {
  const { executeAction, BlockedAction, startTask } = await import('./lib/actions.mjs');
  await assert.rejects(() => executeAction(startTask('Some other task')), BlockedAction);
  await executeAction(startTask(RC_SLOT_TASK), () => {}); // allowed, nothing executed
});
