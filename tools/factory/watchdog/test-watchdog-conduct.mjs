import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { main as conduct } from '../conduct/conduct.mjs';
import { execute } from '../conduct/executor.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const installer = fs.readFileSync(path.join(here, 'Install-Watchdog.ps1'), 'utf8');
const tasklog = path.join(here, '..', 'tasklog');
const wrapper = path.join(tasklog, 'run-task.mjs');

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'watchdog-conduct-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

// Read the actual argument expression rather than maintaining a second command.
function taskArguments(vars) {
  const expression = installer.match(/\$taskArguments\s*=\s*@\(([^)]*)\)/u)?.[1];
  assert.ok(expression, 'installer must construct task arguments');
  const parts = expression.split(',').map((part) => part.trim());
  return parts.map((part) => {
    if (/^'[^']*'$/u.test(part)) return part.slice(1, -1);
    assert.match(part, /^\$[A-Za-z]+$/u);
    assert.ok(Object.hasOwn(vars, part.slice(1)), `unknown variable ${part}`);
    return vars[part.slice(1)];
  });
}

function argumentsFor(dir) {
  return taskArguments({
    script: path.join(dir, 'watchdog.mjs'), node: process.execPath,
    sweepScript: path.join(dir, 'sweep.mjs'), conductScript: path.join(dir, 'conduct.mjs'), repo: dir,
  });
}

// On Windows exercise the real PowerShell installer and action builder with
// Scheduler mocked and LOCALAPPDATA redirected to the fixture.
function installedAction(t, missing = false) {
  if (process.platform !== 'win32') return null;
  const dir = fixture(t);
  const factory = path.join(dir, 'tools', 'factory');
  const dog = path.join(factory, 'watchdog');
  const hidden = path.join(factory, 'tasklog');
  fs.mkdirSync(dog, { recursive: true });
  fs.cpSync(path.join(here, 'lib'), path.join(dog, 'lib'), { recursive: true });
  for (const file of ['Install-Watchdog.ps1', 'watchdog.mjs', 'README.md']) fs.copyFileSync(path.join(here, file), path.join(dog, file));
  fs.cpSync(tasklog, hidden, { recursive: true, filter: (src) => !missing || path.basename(src) !== 'run-task.mjs' });
  fs.mkdirSync(path.join(factory, 'lib'), { recursive: true });
  for (const file of ['cli-util.mjs', 'ledger.mjs', 'state.mjs']) fs.copyFileSync(path.join(here, '..', 'lib', file), path.join(factory, 'lib', file));
  fs.copyFileSync(path.join(here, '..', 'stages.json'), path.join(factory, 'stages.json'));
  fs.copyFileSync(path.join(here, '..', 'ledger-hub.mjs'), path.join(factory, 'ledger-hub.mjs'));
  fs.cpSync(path.join(here, '..', 'sweep'), path.join(factory, 'sweep'), { recursive: true });
  fs.mkdirSync(path.join(factory, 'conduct'), { recursive: true });
  fs.writeFileSync(path.join(factory, 'conduct', 'conduct.mjs'), '');
  const harness = path.join(dir, 'harness.ps1');
  fs.writeFileSync(harness, `
$ErrorActionPreference = 'Stop'
function git { $global:LASTEXITCODE = 0; Join-Path $env:TEST_REPO '.git' }
function New-ScheduledTaskTrigger { param([switch]$Once, $At, $RepetitionInterval) return @{} }
function New-ScheduledTaskSettingsSet { param($ExecutionTimeLimit, $MultipleInstances, [switch]$Hidden, [switch]$AllowStartIfOnBatteries, [switch]$DontStopIfGoingOnBatteries) return @{} }
function New-ScheduledTaskPrincipal { param($UserId, $LogonType, $RunLevel) return @{} }
function New-ScheduledTaskAction { param($Execute, $Argument) return @{ Execute = $Execute; Arguments = $Argument } }
function Register-ScheduledTask { param($TaskName, $TaskPath, $Action, $Trigger, $Settings, $Principal, [switch]$Force) $global:registered = $Action }
. (Join-Path $env:TEST_REPO 'tools/factory/tasklog/HiddenTask.ps1')
try {
  & (Join-Path $env:TEST_REPO 'tools/factory/watchdog/Install-Watchdog.ps1') -Install
  $result = @{ registered = $null -ne $global:registered; execute = $global:registered.Execute; tokens = @(Split-HiddenArgumentLine $global:registered.Arguments) }
} catch {
  $result = @{ registered = $null -ne $global:registered; error = $_.Exception.Message }
}
Write-Output ('RESULT:' + (ConvertTo-Json -Compress -Depth 5 $result))
`);
  const result = spawnSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-File', harness], {
    windowsHide: true, encoding: 'utf8', env: { ...process.env, LOCALAPPDATA: path.join(dir, 'local'), TEST_REPO: dir },
  });
  assert.equal(result.status, 0, result.stderr);
  const line = result.stdout.split(/\r?\n/u).find((entry) => entry.startsWith('RESULT:'));
  assert.ok(line, result.stdout);
  return { ...JSON.parse(line.slice(7)), dir };
}

function runWrapped(t, codes) {
  const dir = fixture(t);
  const args = argumentsFor(dir);
  for (const [name, code] of Object.entries(codes)) {
    fs.writeFileSync(path.join(dir, `${name}.mjs`), `console.log(${JSON.stringify(name)}); process.exit(${code});\n`);
  }
  const logDir = path.join(dir, 'logs');
  const result = spawnSync(process.execPath, [wrapper, '--task', 'factory-watchdog', '--log-dir', logDir,
    '--', process.execPath, ...args], { windowsHide: true, encoding: 'utf8' });
  const index = JSON.parse(fs.readFileSync(path.join(logDir, 'index.json'), 'utf8'));
  return { result, log: fs.readFileSync(path.join(logDir, 'factory-watchdog.log'), 'utf8'),
    steps: index.tasks['factory-watchdog'].runs[0].steps };
}

test('task-action-includes-conduct', (t) => {
  const dir = fixture(t);
  const args = argumentsFor(dir);
  assert.deepEqual(args, [path.join(dir, 'watchdog.mjs'), '--act', '--then', process.execPath,
    path.join(dir, 'sweep.mjs'), '--root', dir, '--git-ref', 'origin/develop',
    '--then', process.execPath, path.join(dir, 'conduct.mjs'), '--scheduled', '--root', dir]);
  assert.match(installer, /\$conductScript\s*=\s*Join-Path \$repo 'tools\\factory\\conduct\\conduct\.mjs'/u);
  const action = installedAction(t);
  if (action) {
    assert.equal(action.registered, true);
    const rest = action.tokens.slice(action.tokens.indexOf('--') + 1);
    assert.deepEqual(rest.slice(1), taskArguments({
      script: path.join(action.dir, 'local', 'Unravis', 'factory', 'watchdog', 'watchdog', 'watchdog.mjs'),
      node: rest[0], sweepScript: path.join(action.dir, 'local', 'Unravis', 'factory', 'watchdog', 'sweep', 'sweep.mjs'),
      conductScript: path.join(action.dir, 'tools', 'factory', 'conduct', 'conduct.mjs'), repo: action.dir,
    }));
  }
});

test('task-action-uses-launcher', (t) => {
  assert.match(installer, /\$action\s*=\s*New-HiddenTaskAction -Task 'factory-watchdog' -Exe \$node -ArgumentList \$taskArguments -Launcher \$launcher/u);
  const action = installedAction(t);
  if (action) {
    assert.equal(action.execute.toLowerCase(), 'wscript.exe');
    assert.deepEqual(action.tokens.slice(0, 2), ['//B', '//Nologo']);
    assert.match(action.tokens[2], /hidden-launch\.vbs$/iu);
    assert.match(action.tokens[4], /run-task\.mjs$/iu);
    assert.deepEqual(action.tokens.slice(5, 8), ['--task', 'factory-watchdog', '--']);
  }
  const { result, log } = runWrapped(t, { watchdog: 0, sweep: 0, conduct: 0 });
  assert.equal(result.status, 0, result.stderr);
  assert.match(log, /watchdog[\s\S]*sweep[\s\S]*conduct/u);
});

test('exit-code-propagates', (t) => {
  const first = runWrapped(t, { watchdog: 7, sweep: 0, conduct: 0 });
  assert.equal(first.result.status, 7);
  assert.deepEqual(first.steps.map((step) => step.exitCode), [7, 0, 0]);
  const later = runWrapped(t, { watchdog: 0, sweep: 9, conduct: 8 });
  assert.equal(later.result.status, 0);
  assert.deepEqual(later.steps.map((step) => step.exitCode), [0, 9, 8]);
  assert.match(fs.readFileSync(path.join(tasklog, 'hidden-launch.vbs'), 'utf8'), /WScript\.Quit\(code\)/u);
});

test('missing-launcher-fails', (t) => {
  const guard = installer.match(/if \(!\$launcher\.Node[\s\S]*?throw 'The hidden, logged launcher is incomplete\. The task was not registered\.'[\s\S]*?\}/u)?.[0];
  assert.ok(guard);
  for (const field of ['Vbs', 'RunTask', 'Dir']) assert.match(guard, new RegExp(`\\$launcher\\.${field}`, 'u'));
  assert.match(guard, /lib\\tasklog\.mjs/u);
  assert.ok(installer.indexOf(guard) < installer.indexOf('Register-ScheduledTask -TaskName'));
  const action = installedAction(t, true);
  if (action) {
    assert.equal(action.registered, false);
    assert.match(action.error, /launcher is incomplete/iu);
  }
});

test('scheduled-flag-used', (t) => {
  const args = argumentsFor(fixture(t));
  const last = args.slice(args.lastIndexOf('--then') + 1);
  assert.deepEqual(last.slice(2), ['--scheduled', '--root', path.dirname(last[1])]);
  assert.ok(!args.includes('--dry-run'));
});

test('no-reinstall-needed-after-level-change', async (t) => {
  const root = fixture(t);
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const args = argumentsFor(root).slice(-3);
  const hashes = { 'tools/factory/lib': 'a'.repeat(40), 'tools/factory/conduct': 'b'.repeat(40) };
  let level = 0, executions = 0;
  const run = (cmd, argv) => {
    assert.equal(cmd, 'git');
    if (argv[0] === 'show' && argv[1].endsWith('autonomy.json')) return { status: 0, stdout: JSON.stringify({ level }) };
    if (argv[0] === 'show' && argv[1].endsWith('autonomy-l1.json')) return { status: 0, stdout: JSON.stringify({ subject: { treeHash: hashes } }) };
    if (argv[0] === 'status') return { status: 0, stdout: '' };
    if (argv[0] === 'rev-parse') return { status: 0, stdout: hashes[argv[1].slice(5)] ?? '' };
    return { status: 1, stdout: '' };
  };
  const action = { kind: 'auto', item: 'fixture', key: 'fixture', command: { type: 'advance' } };
  const options = { env, run, now: () => Date.parse('2026-12-09T00:00:00Z'),
    getFacts: async () => ({}), getLedger: async () => [], getRequests: async () => [],
    getRounds: async () => [], getStarter: async () => ({}), makePlan: () => [action],
    runActions: async (actions) => { executions++; return actions.map((entry) => ({ action: entry, result: 'written' })); } };
  const shadow = await conduct(args, options);
  assert.deepEqual(shadow.results, []);
  assert.equal(executions, 0);
  level = 1;
  const active = await conduct(args, options);
  assert.equal(executions, 1);
  assert.equal(active.results[0].result, 'written');
  // The real executor still refuses an L2 action at L1 and respects PAUSE.
  options.makePlan = () => [{ id: 'restart', kind: 'auto', item: null, key: 'restart',
    command: { type: 'restart-allowed-task', task: 'Unravis-Housekeeping' } }];
  options.runActions = execute;
  const limited = await conduct(args, options);
  assert.match(limited.results[0].reason, /below level 2/u);
  const pause = path.join(env.LOCALAPPDATA, 'Unravis', 'factory', 'PAUSE');
  fs.writeFileSync(pause, '');
  const paused = await conduct(args, options);
  assert.equal(paused.results[0].reason, 'paused');
  fs.unlinkSync(pause);
  options.runActions = async () => { executions++; return []; };
  level = 0;
  await conduct(args, options);
  assert.equal(executions, 1);
});
