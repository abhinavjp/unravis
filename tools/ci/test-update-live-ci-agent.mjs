// BL-1271: the Home Stretch agent is only drained and swapped when the source it is built from changed.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('./Update-LiveCiAgent.ps1', import.meta.url));
const has = (cmd, args) => spawnSync(cmd, args, { windowsHide: true }).status === 0;
const shell = process.platform === 'win32' ? 'powershell' : 'pwsh';
const skip = has(shell, ['-NoProfile', '-Command', 'exit 0']) && has('go', ['version']) ? false : `needs ${shell} and go`;

test('BL-1271: only a change the agent is built from asks for a swap', { skip }, () => {
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'live-agent-'));
  const git = (...args) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.test', '-c', 'commit.gpgsign=false', '-c', 'core.autocrlf=false', ...args], { cwd: repo, encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'] }).trim();
  const put = (file, text) => { fs.mkdirSync(path.dirname(path.join(repo, file)), { recursive: true }); fs.writeFileSync(path.join(repo, file), text); };
  const commit = () => { git('add', '-A'); git('commit', '-qm', 'x'); return git('rev-parse', 'HEAD'); };
  const plan = (from, to) => { git('checkout', '-q', '--detach', to);
    return execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', script, '-PlanSrc', repo, '-PlanFrom', from, '-PlanTo', to], { encoding: 'utf8', windowsHide: true }).trim(); };
  try {
    git('init', '-q');
    put('go.mod', 'module example.test/m\n\ngo 1.21\n');
    put('cmd/unravis-ci/main.go', 'package main\n\nimport "example.test/m/internal/used"\n\nfunc main() { used.Run() }\n');
    put('internal/used/used.go', 'package used\n\nfunc Run() {}\n');
    put('internal/other/other.go', 'package other\n');
    const base = commit();
    put('internal/other/other.go', 'package other\n\nconst A = 1\n'); put('docs/x.md', 'x\n');
    const unrelated = commit();
    put('internal/used/used.go', 'package used\n\nfunc Run() { println("x") }\n');
    const used = commit();
    put('go.mod', 'module example.test/m\n\ngo 1.20\n');
    const mod = commit();
    assert.equal(plan(base, unrelated), 'same');
    assert.equal(plan(unrelated, used), 'swap', 'a package the agent imports');
    assert.equal(plan(used, mod), 'swap', 'the module file');
    assert.equal(plan(base, mod), 'swap');
    assert.equal(plan('0123456789012345678901234567890123456789', mod), 'swap', 'an unknown earlier commit');
    put('cmd/unravis-ci/main.go', 'package main\n\nimport "example.test/m/internal/gone"\n\nfunc main() { gone.Run() }\n');
    const broken = commit();
    assert.equal(plan(broken, broken), 'swap', 'the package list cannot be read');
  } finally { fs.rmSync(repo, { recursive: true, force: true, maxRetries: 5 }); }
});

test('BL-1370: a test file asks for no swap, and the app\'s updater waits for a quiet moment', { skip }, () => {
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'live-later-'));
  const git = (...args) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.test', '-c', 'commit.gpgsign=false', '-c', 'core.autocrlf=false', ...args], { cwd: repo, encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'] }).trim();
  const put = (file, text) => { fs.mkdirSync(path.dirname(path.join(repo, file)), { recursive: true }); fs.writeFileSync(path.join(repo, file), text); };
  const commit = () => { git('add', '-A'); git('commit', '-qm', 'x'); return git('rev-parse', 'HEAD'); };
  const run = (...args) => execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', script, ...args], { encoding: 'utf8', windowsHide: true }).trim();
  const plan = (from, to) => { git('checkout', '-q', '--detach', to); return run('-PlanSrc', repo, '-PlanFrom', from, '-PlanTo', to); };
  try {
    git('init', '-q');
    put('go.mod', 'module example.test/m\n\ngo 1.21\n');
    put('cmd/unravis-ci/main.go', 'package main\n\nimport (\n\t"example.test/m/internal/localci"\n\t"example.test/m/internal/update"\n)\n\nfunc main() { localci.Run(); update.Run() }\n');
    for (const p of ['localci', 'update']) put(`internal/${p}/a.go`, `package ${p}\n\nfunc Run() {}\n`);
    const base = commit();
    put('internal/localci/a_test.go', 'package localci\n');
    const test1 = commit();
    put('internal/update/a.go', 'package update\n\nfunc Run() { println("x") }\n');
    const updater = commit();
    put('internal/localci/a.go', 'package localci\n\nfunc Run() { println("x") }\n');
    const agent = commit();
    git('mv', 'internal/localci/a_test.go', 'internal/localci/b.go');
    const moved = commit();
    assert.equal(plan(base, test1), 'same', 'a test is not built into the agent');
    assert.equal(plan(test1, updater), 'later');
    assert.equal(plan(updater, agent), 'swap');
    assert.equal(plan(base, agent), 'swap', 'both changed: the agent\'s own source decides');
    assert.equal(plan(agent, moved), 'swap', 'a test file that became source');

    const beat = path.join(repo, 'local.json');
    const waits = (jobs, hours) => { if (jobs === null) fs.rmSync(beat, { force: true }); else fs.writeFileSync(beat, jobs);
      return run('-WaitFile', beat, '-WaitSince', new Date(Date.now() - hours * 3600_000).toISOString()); };
    const one = JSON.stringify({ jobs: [{ id: 'q-1' }] });
    assert.equal(waits(one, 1), 'waits');
    assert.equal(waits(one, 7), 'swaps', 'six hours is the limit');
    for (const idle of ['{"jobs":[]}', '{"jobs":null}', '{}', '{half', null]) assert.equal(waits(idle, 1), 'swaps', String(idle));
  } finally { fs.rmSync(repo, { recursive: true, force: true, maxRetries: 5 }); }
});

test('BL-1661: a running agent with a job is not drained, whichever the swap', { skip }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'live-wait-'));
  const beat = path.join(dir, 'local.json'), since = path.join(dir, 'swap-later.since'), harness = path.join(dir, 'harness.ps1');
  // The script's own wait step, cut out: the rest of its body works on the live agent.
  const text = fs.readFileSync(script, 'utf8').replace(/\r\n/g, '\n');
  const cut = (from, to) => { const a = text.indexOf(from), b = text.indexOf(to, a); assert.ok(a >= 0 && b > a, from); return text.slice(a, b); };
  const step = `${cut('function Test-SwapWaits', '# Held while')}\n${cut("    $laterFile = ", '    Log "develop moved $deployed -> ${sha}: building"')}`;
  const pass = (plan, agent, jobs) => {
    fs.writeFileSync(beat, JSON.stringify({ jobs }));
    fs.writeFileSync(harness, [`$plan = '${plan}'; $agentProc = ${agent ? '1' : '$null'}; $sha = 'b'; $deployed = 'a'`,
      `$dir = '${dir}'; $agents = '${dir}'; $shaFile = "$dir\\deployed.sha"; function Log($m) {}`, step, "'builds'"].join('\n'));
    return execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', harness], { encoding: 'utf8', windowsHide: true }).trim() || 'waits';
  };
  const job = [{ id: 'q-1' }];
  const age = (hours) => fs.utimesSync(since, new Date(Date.now() - hours * 3600_000), new Date(Date.now() - hours * 3600_000));
  try {
    for (const plan of ['swap', 'later']) {
      fs.rmSync(since, { force: true });
      assert.equal(pass(plan, true, job), 'waits', plan);
      age(5);
      const first = fs.statSync(since).mtimeMs;
      assert.equal(pass(plan, true, job), 'waits', plan);
      assert.equal(fs.statSync(since).mtimeMs, first, 'the six hours count from the first change');
      assert.equal(pass(plan, true, []), 'builds', 'no job');
      age(7);
      assert.equal(pass(plan, true, job), 'builds', 'six hours is the limit');
    }
    fs.rmSync(since, { force: true });
    assert.equal(pass('swap', false, job), 'builds', 'no agent: a left-over heartbeat holds nothing');
    assert.equal(fs.existsSync(since), false);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('BL-1370: an agent that is up but silent for 15 minutes is hung, and nothing else is', { skip }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'live-beat-'));
  const file = path.join(dir, 'local.json');
  const ago = (min) => new Date(Date.now() - min * 60_000).toISOString();
  const health = (beat, startedMin) => {
    if (beat === null) fs.rmSync(file, { force: true });
    else fs.writeFileSync(file, beat);
    return execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', script, '-HealthFile', file, '-HealthStarted', ago(startedMin)], { encoding: 'utf8', windowsHide: true }).trim();
  };
  try {
    assert.equal(health(JSON.stringify({ lastSeen: ago(1) }), 600), 'ok');
    assert.equal(health(JSON.stringify({ lastSeen: ago(40) }), 600), 'hung');
    assert.equal(health(JSON.stringify({ lastSeen: ago(40).replace('Z', '+00:00') }), 600), 'hung');
    assert.equal(health(JSON.stringify({ lastSeen: ago(40) }), 5), 'ok', 'just started: the file is the last run\'s');
    assert.equal(health(null, 600), 'ok');
    assert.equal(health('{half', 600), 'ok');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('BL-1370: a redeploy lock left by a killed pass blocks nothing', { skip }, async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'live-lock-'));
  const file = path.join(dir, 'redeploy.lock');
  const state = () => execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', script, '-LockFile', file], { encoding: 'utf8', windowsHide: true }).trim();
  const holder = spawn(shell, ['-NoProfile', '-Command', 'Start-Sleep -Seconds 60'], { windowsHide: true, stdio: 'ignore' });
  try {
    assert.equal(state(), 'free', 'no file');
    fs.writeFileSync(file, `${holder.pid}\n`);
    assert.equal(state(), 'held', 'its pass is running');
    const gone = new Promise((done) => holder.once('exit', done));
    holder.kill();
    await gone;
    assert.equal(state(), 'free', 'its pass was killed');
    fs.writeFileSync(file, '2026-12-25T20:00:00.0000000+04:00\n');
    assert.equal(state(), 'held', 'a time from an older pass is held by age');
    fs.utimesSync(file, new Date(Date.now() - 3 * 3600_000), new Date(Date.now() - 3 * 3600_000));
    assert.equal(state(), 'free', 'two hours is the limit');
  } finally { holder.kill(); fs.rmSync(dir, { recursive: true, force: true }); }
});

test('BL-1370: a command that never answers cannot hold up the redeploy pass', { skip }, () => {
  const probe = (args, seconds) => execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', script, '-ProbeExe', process.execPath, '-ProbeArgs', args, '-ProbeSeconds', String(seconds)], { encoding: 'utf8', windowsHide: true, timeout: 60_000 }).trim();
  assert.equal(probe('-e "process.stdout.write(\'x\'.repeat(100000))"', 30), 'answers', 'long output does not block it');
  assert.equal(probe('-e "process.exit(1)"', 30), 'silent');
  assert.equal(probe('-e "setTimeout(()=>{},600000)"', 2), 'silent', 'killed at the limit');
});

test('BL-1370: a Go installation that lost its tools is repaired from the verified copy', { skip: process.platform === 'win32' ? skip : 'the agent runs on Windows' }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'live-go-'));
  const root = path.join(dir, 'go'), copy = path.join(dir, 'copy'), tools = path.join('pkg', 'tool', 'windows_amd64');
  const put = (base, file, text) => { fs.mkdirSync(path.dirname(path.join(base, file)), { recursive: true }); fs.writeFileSync(path.join(base, file), text); };
  const repair = () => execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', script, '-GoRoot', root, '-GoCopy', copy], { encoding: 'utf8', windowsHide: true, timeout: 60_000 }).trim();
  const files = [...['compile', 'asm', 'link', 'vet'].map((t) => path.join(tools, `${t}.exe`)), path.join('bin', 'go.exe'), path.join('bin', 'gofmt.exe')];
  try {
    for (const base of [root, copy]) { put(base, 'VERSION', 'go1.27.5\ntime x\n'); for (const f of files) put(base, f, 'verified'); }
    put(copy, path.join('src', '_go.mod'), 'cache name'); for (const base of [root, copy]) put(base, path.join('src', 'a.test'), 'data');
    fs.chmodSync(path.join(copy, files[0]), 0o444);
    assert.equal(repair(), 'whole');
    assert.equal(fs.existsSync(path.join(root, 'src', '_go.mod')), false, 'the cache name of go.mod is no gap');
    fs.rmSync(path.join(root, 'src'), { recursive: true });
    fs.rmSync(path.join(root, tools), { recursive: true }); put(root, files[4], 'its own');
    put(root, `${files[0]}.restoring`, 'ver'); // a pass killed half way
    put(root, files[1], ''); // a tool left empty
    assert.equal(repair(), 'restored 5', 'four tools and one file of src');
    assert.equal(fs.existsSync(path.join(root, `${files[0]}.restoring`)), false);
    assert.equal(repair(), 'whole');
    for (const f of files.slice(0, 4)) assert.equal(fs.readFileSync(path.join(root, f), 'utf8'), 'verified', f);
    assert.equal(fs.readFileSync(path.join(root, files[4]), 'utf8'), 'its own', 'an existing file is never replaced');
    assert.equal(fs.existsSync(path.join(root, 'src', 'a.test')), true);
    assert.equal(fs.existsSync(path.join(root, 'src', '_go.mod')), false);
    fs.rmSync(path.join(root, files[0]));
    put(copy, 'VERSION', 'go1.27.6\n');
    assert.match(repair(), /^damaged: 1 files missing, and no copy of the same version/);
    assert.equal(fs.existsSync(path.join(root, files[0])), false, 'another version is never mixed in');
    fs.rmSync(copy, { recursive: true });
    assert.match(repair(), /^damaged: cannot be checked/, 'it reports, it never stops the pass');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('BL-1370: a merged change to the updater installs itself, a broken one does not', { skip: process.platform === 'win32' ? skip : 'the agent runs on Windows' }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'live-self-'));
  const from = path.join(dir, 'merged.ps1'), to = path.join(dir, 'installed.ps1');
  const update = () => execFileSync(shell, ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', script, '-SelfFrom', from, '-SelfTo', to], { encoding: 'utf8', windowsHide: true, timeout: 60_000 }).trim();
  const installed = () => fs.readFileSync(to, 'utf8');
  try {
    assert.match(update(), /^refused: /, 'nothing to install');
    fs.writeFileSync(from, "'one'\r\n"); fs.writeFileSync(to, "'one'\n");
    assert.equal(update(), 'same', 'line endings are no change');
    const two = "function Update-Self { 'two' }\n", three = two.replace('two', 'three');
    fs.writeFileSync(from, "'two'\n");
    assert.match(update(), /^refused: that version cannot update itself/, 'an older one would end the self-update for good');
    fs.writeFileSync(from, two);
    assert.equal(update(), 'updated');
    assert.equal(installed(), two);
    assert.equal(fs.readFileSync(`${to}.previous`, 'utf8'), "'one'\n", 'the one it replaced is kept');
    for (const broken of ['if ($x) {\n', '\n']) {
      fs.writeFileSync(from, broken);
      assert.match(update(), /^refused: the new version does not parse/);
      assert.equal(installed(), two);
    }
    fs.rmSync(to); fs.writeFileSync(from, three);
    assert.equal(update(), 'updated');
    assert.equal(installed(), three);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
