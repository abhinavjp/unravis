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
const ps = process.env.PWSH || (process.platform === 'win32' ? 'powershell.exe' : null);

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "watchdog conduct's-"));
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
    script: path.join(dir, 'watchdog.mjs'), node: process.execPath, depsList: 'docker,homestretch-agent,homestretch-app,factory-dashboard',
    sweepScript: path.join(dir, 'sweep.mjs'), conductScript: path.join(dir, 'conduct.mjs'),
    reportScript: path.join(dir, 'report.mjs'), repo: dir, runtime: dir, refreshCommand: 'exit 0', rcslotDir: path.join(dir, 'rcslot'),
  });
}

// Exercise the real installer and action builder, with Scheduler and git mocked.
function installedAction(t, options = {}) {
  if (!ps) return null;
  const dir = fixture(t);
  const factory = path.join(dir, 'tools', 'factory');
  const dog = path.join(factory, 'watchdog');
  const hidden = path.join(factory, 'tasklog');
  fs.mkdirSync(dog, { recursive: true });
  fs.cpSync(path.join(here, 'lib'), path.join(dog, 'lib'), { recursive: true });
  for (const file of ['Install-Watchdog.ps1', 'watchdog.mjs', 'resume-release.mjs', 'README.md', 'job.mjs', 'packet.mjs']) fs.copyFileSync(path.join(here, file), path.join(dog, file));
  // WindowsIdentity is the only platform-specific operation in the mocked installer.
  if (process.platform !== 'win32') {
    const file = path.join(dog, 'Install-Watchdog.ps1');
    fs.writeFileSync(file, fs.readFileSync(file, 'utf8').replace('[Security.Principal.WindowsIdentity]::GetCurrent().Name', "'test-user'"));
  }
  fs.cpSync(tasklog, hidden, { recursive: true, filter: (src) => !options.missingLauncher || path.basename(src) !== 'run-task.mjs' });
  fs.appendFileSync(path.join(hidden, 'HiddenTask.ps1'), `
function Start-HiddenProcess {
  param($FilePath, [string[]]$ArgumentList)
  $global:gitCalls += ,@($ArgumentList)
  $script:HiddenProcessOutput = ''
  $runtime = Join-Path $env:LOCALAPPDATA 'Unravis/factory/runtime'
  if ($ArgumentList[2] -eq 'rev-parse') {
    if ($ArgumentList[1] -ne $runtime -and $global:noRepo) { return 1 }
    if ($ArgumentList[1] -eq $runtime -and $ArgumentList[-1] -eq $env:TEST_FAIL_PROBE) { return 1 }
    if ($ArgumentList[-1] -eq '--show-toplevel') { $script:HiddenProcessOutput = $runtime; return 0 }
    $common = Join-Path $env:TEST_REPO '.git'
    if ($ArgumentList[1] -eq $runtime -and $env:TEST_FOREIGN -eq '1') { $common = Join-Path $env:TEST_REPO 'foreign/.git' }
    if ($ArgumentList[-1] -eq '--git-dir') { $script:HiddenProcessOutput = Join-Path $common 'worktrees/runtime' }
    else { $script:HiddenProcessOutput = $common }
    return 0
  }
  if ($ArgumentList[2] -eq 'worktree' -and $ArgumentList[3] -eq 'list') {
    if ($env:TEST_FAIL_PROBE -eq 'list') { return 1 }
    if ($env:TEST_UNLISTED -ne '1') { $script:HiddenProcessOutput = "worktree $runtime" + [char]0 + 'HEAD mock' + [char]0 }
    return 0
  }
  if ($ArgumentList[2] -eq $env:TEST_FAIL_GIT) { $script:HiddenProcessOutput = 'mock failure'; return 1 }
  if ($ArgumentList[2] -eq 'worktree') {
    New-Item -ItemType Directory -Path $runtime -Force | Out-Null
    Set-Content -LiteralPath (Join-Path $runtime '.git') -Value 'gitdir: mock'
  }
  if ($ArgumentList[2] -eq 'checkout' -and $env:TEST_MISSING_CONDUCT -ne '1') {
    $conduct = Join-Path $runtime 'tools/factory/conduct/conduct.mjs'
    New-Item -ItemType Directory -Path (Split-Path -Parent $conduct) -Force | Out-Null
    Set-Content -LiteralPath $conduct -Value ''
  }
  return 0
}
function Invoke-WatchdogGit {
  param($FilePath, [string[]]$ArgumentList)
  return (Start-HiddenProcess -FilePath $FilePath -ArgumentList $ArgumentList)
}
`);
  fs.mkdirSync(path.join(factory, 'lib'), { recursive: true });
  for (const file of ['cli-util.mjs', 'derived-done.mjs', 'ledger.mjs', 'state.mjs']) fs.copyFileSync(path.join(here, '..', 'lib', file), path.join(factory, 'lib', file));
  for (const file of ['stages.json', 'evidence-cutover.json']) fs.copyFileSync(path.join(here, '..', file), path.join(factory, file));
  fs.copyFileSync(path.join(here, '..', 'ledger-hub.mjs'), path.join(factory, 'ledger-hub.mjs'));
  fs.cpSync(path.join(here, '..', 'sweep'), path.join(factory, 'sweep'), { recursive: true });
  fs.cpSync(path.join(here, '..', 'dashboard', 'peer.mjs'), path.join(factory, 'dashboard', 'peer.mjs'));
  fs.mkdirSync(path.join(dir, 'tools', 'ci'), { recursive: true });
  fs.copyFileSync(path.join(here, '..', '..', 'ci', 'check-hub-trailer.mjs'), path.join(dir, 'tools', 'ci', 'check-hub-trailer.mjs'));
  const runtime = path.join(dir, 'local', 'Unravis', 'factory', 'runtime');
  if (options.existing) {
    fs.mkdirSync(runtime, { recursive: true });
    if (options.existing !== 'invalid') fs.writeFileSync(path.join(runtime, '.git'), 'gitdir: mock');
    if (!options.missingConduct) {
      fs.mkdirSync(path.join(runtime, 'tools', 'factory', 'conduct'), { recursive: true });
      fs.writeFileSync(path.join(runtime, 'tools', 'factory', 'conduct', 'conduct.mjs'), '');
    }
  }
  const bin = path.join(dir, 'bin');
  fs.mkdirSync(bin);
  if (process.platform !== 'win32') {
    fs.symlinkSync(process.execPath, path.join(bin, 'node.exe'));
    fs.symlinkSync(process.execPath, path.join(bin, 'git.exe'));
  } else {
    fs.copyFileSync(process.execPath, path.join(bin, 'node.exe'));
    fs.copyFileSync(process.execPath, path.join(bin, 'git.exe'));
  }
  const harness = path.join(dir, 'harness.ps1');
  fs.writeFileSync(harness, `
$ErrorActionPreference = 'Stop'
$global:gitCalls = @()
$global:noRepo = $env:TEST_NO_REPO -eq '1'
function New-ScheduledTaskTrigger { param([switch]$Once, [switch]$AtLogOn, $User, $At, $RepetitionInterval, $RepetitionDuration) return @{ AtLogOn = [bool]$AtLogOn } }
function New-ScheduledTaskSettingsSet { param($ExecutionTimeLimit, $MultipleInstances, [switch]$Hidden, [switch]$AllowStartIfOnBatteries, [switch]$DontStopIfGoingOnBatteries, [switch]$StartWhenAvailable) return @{ StartWhenAvailable = [bool]$StartWhenAvailable; Hours = $ExecutionTimeLimit.TotalHours } }
function New-ScheduledTaskPrincipal { param($UserId, $LogonType, $RunLevel) return @{} }
function New-ScheduledTaskAction { param($Execute, $Argument) return @{ Execute = $Execute; Arguments = $Argument } }
function Register-ScheduledTask { param($TaskName, $TaskPath, $Action, $Trigger, $Settings, $Principal, [switch]$Force) if ($TaskName -eq 'Unravis-ReleaseResume') { $global:resumeRegistered = @{ Action = $Action; Trigger = $Trigger; Settings = $Settings } } elseif ($TaskName -eq 'Unravis-FactoryPulse') { $global:pulseRegistered = @{ Action = $Action; Trigger = $Trigger; Settings = $Settings } } elseif ($TaskName -eq 'Unravis-WatchdogRefresh') { $global:refreshRegistered = @{ Action = $Action; Trigger = $Trigger; Settings = $Settings } } else { $global:registered = $Action; $global:triggers = @($Trigger); $global:settings = $Settings } }
. (Join-Path $env:TEST_REPO 'tools/factory/tasklog/HiddenTask.ps1')
try {
  & (Join-Path $env:TEST_REPO 'tools/factory/watchdog/Install-Watchdog.ps1') -Install -WhatIf:($env:TEST_WHATIF -eq '1')
  if ($env:TEST_REINSTALL -eq '1') {
    $global:noRepo = $true
    & (Join-Path $env:LOCALAPPDATA 'Unravis/factory/watchdog/watchdog/Install-Watchdog.ps1') -Install
  }
  $result = @{ registered = $null -ne $global:registered; execute = $global:registered.Execute; arguments = $global:registered.Arguments; tokens = @(Split-HiddenArgumentLine $global:registered.Arguments); calls = @($global:gitCalls); triggers = @($global:triggers | ForEach-Object { $_.AtLogOn }); startWhenAvailable = $global:settings.StartWhenAvailable; resume = if ($global:resumeRegistered) { @{ tokens = @(Split-HiddenArgumentLine $global:resumeRegistered.Action.Arguments); triggers = @($global:resumeRegistered.Trigger).Where({ $_ }).Count; hours = $global:resumeRegistered.Settings.Hours } } else { $null }; refresh = if ($global:refreshRegistered) { @{ tokens = @(Split-HiddenArgumentLine $global:refreshRegistered.Action.Arguments); triggers = @($global:refreshRegistered.Trigger).Where({ $_ }).Count } } else { $null } }
} catch {
  $result = @{ registered = $null -ne $global:registered; error = $_.Exception.Message; calls = @($global:gitCalls) }
}
Write-Output ('RESULT:' + (ConvertTo-Json -Compress -Depth 5 $result))
`);
  const result = spawnSync(ps, ['-NoProfile', '-NonInteractive', '-File', harness], {
    windowsHide: true, encoding: 'utf8', env: { ...process.env, PATH: `${bin}${path.delimiter}${process.env.PATH}`,
      LOCALAPPDATA: path.join(dir, 'local'), TEST_REPO: dir, TEST_FAIL_GIT: options.failGit ?? '',
      TEST_NO_REPO: options.noRepo ? '1' : '', TEST_FOREIGN: options.existing === 'foreign' ? '1' : '',
      TEST_UNLISTED: options.existing === 'unlisted' ? '1' : '',
      TEST_FAIL_PROBE: options.failProbe ?? '',
      TEST_MISSING_CONDUCT: options.missingConduct ? '1' : '', TEST_WHATIF: options.whatIf ? '1' : '',
      TEST_REINSTALL: options.reinstall ? '1' : '' },
  });
  assert.equal(result.status, 0, result.stderr);
  const line = result.stdout.split(/\r?\n/u).find((entry) => entry.startsWith('RESULT:'));
  assert.ok(line, result.stdout);
  return { ...JSON.parse(line.slice(7)), dir, runtime };
}

function runWrapped(t, codes) {
  const dir = fixture(t);
  const args = argumentsFor(dir);
  const refresh = args.indexOf('powershell.exe');
  args.splice(refresh, 5, process.execPath, path.join(dir, 'refresh.mjs'));
  codes = { refresh: 0, report: 0, ...codes };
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
  assert.deepEqual(args, [path.join(dir, 'watchdog.mjs'), '--act', '--deps', 'docker,homestretch-agent,homestretch-app,factory-dashboard', '--release-repo', dir, '--rcslot-dir', path.join(dir, 'rcslot'), '--then', process.execPath,
    path.join(dir, 'sweep.mjs'), '--root', dir, '--git-ref', 'origin/develop',
    '--then', 'powershell.exe', '-NoProfile', '-NonInteractive', '-Command', 'exit 0',
    '--then', process.execPath, path.join(dir, 'conduct.mjs'), '--scheduled', '--root', dir,
    '--then', process.execPath, path.join(dir, 'report.mjs'), '--write', '--root', dir]);
  assert.match(installer, /\$conductScript\s*=\s*Join-Path \$runtime 'tools\\factory\\conduct\\conduct\.mjs'/u);
  const action = installedAction(t);
  if (action) {
    assert.equal(action.registered, true, action.error);
    const rest = action.tokens.slice(action.tokens.indexOf('--') + 1);
    const refreshCommand = rest[rest.indexOf('-Command') + 1];
    const runtimeLiteral = action.runtime.replaceAll("'", "''");
    assert.match(refreshCommand, new RegExp(`-C '${runtimeLiteral.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')}' fetch --quiet origin develop; if \\(\\$LASTEXITCODE -eq 0\\) \\{ & .* -C '${runtimeLiteral.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')}' checkout --quiet --detach refs/remotes/origin/develop \\}; exit \\$LASTEXITCODE`, 'u'));
    assert.deepEqual(rest.slice(1), taskArguments({
      script: path.join(action.dir, 'local', 'Unravis', 'factory', 'watchdog', 'watchdog', 'watchdog.mjs'),
      node: rest[0], depsList: 'docker,homestretch-agent,homestretch-app,factory-dashboard', sweepScript: path.join(action.dir, 'local', 'Unravis', 'factory', 'watchdog', 'sweep', 'sweep.mjs'),
      conductScript: path.join(action.runtime, 'tools', 'factory', 'conduct', 'conduct.mjs'),
      reportScript: path.join(action.runtime, 'tools', 'factory', 'conduct', 'hourly-report.mjs'), repo: action.dir,
      runtime: action.runtime, refreshCommand, rcslotDir: path.join(action.dir, 'local', 'Unravis', 'rcslot'),
    }));
    // A restart or a log-in must not wait for the next ten-minute mark, and a cut-off release has a task of its own with no trigger.
    assert.deepEqual(action.triggers, [false, true]);
    assert.equal(action.startWhenAvailable, true);
    assert.equal(action.resume.triggers, 0);
    assert.equal(action.resume.hours, 6);
    assert.deepEqual(action.resume.tokens.slice(action.resume.tokens.indexOf('--task') + 1).slice(0, 2), ['release-resume', '--']);
    // The hash-drift repair job: on demand (no trigger), the runtime's installer, never this copy.
    assert.equal(action.refresh.triggers, 0);
    assert.deepEqual(action.refresh.tokens.slice(action.refresh.tokens.indexOf('--task') + 1).slice(0, 2), ['watchdog-refresh', '--']);
    assert.ok(action.refresh.tokens.includes(path.join(action.runtime, 'tools', 'factory', 'watchdog', 'Install-Watchdog.ps1')), action.refresh.tokens.join(' '));
    assert.equal(action.refresh.tokens.at(-1), '-Install');
    assert.ok(action.resume.tokens.includes(path.join(action.dir, 'local', 'Unravis', 'factory', 'watchdog', 'watchdog', 'resume-release.mjs')));
    assert.deepEqual(action.resume.tokens.slice(-2), ['--release-repo', action.dir]);
    assert.ok(action.arguments.includes(`"${path.join(action.runtime, 'tools', 'factory', 'conduct', 'conduct.mjs')}"`));
    assert.ok(action.arguments.includes(`"${action.runtime}"`));
    assert.deepEqual(action.calls.slice(1), [
      ['-C', action.dir, 'worktree', 'add', '--detach', '--no-checkout', action.runtime, 'origin/develop'],
      ['-C', action.runtime, 'sparse-checkout', 'set', '--cone', 'tools', '.forge', 'docs'],
      ['-C', action.runtime, 'checkout', '--detach', 'origin/develop'],
    ]);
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
  assert.match(log, /watchdog[\s\S]*sweep[\s\S]*refresh[\s\S]*conduct/u);
});

test('exit-code-propagates', (t) => {
  const first = runWrapped(t, { watchdog: 7, sweep: 0, conduct: 0 });
  assert.equal(first.result.status, 7);
  assert.deepEqual(first.steps.map((step) => step.exitCode), [7, 0, 0, 0, 0]);
  const later = runWrapped(t, { watchdog: 0, sweep: 9, refresh: 4, conduct: 8 });
  assert.equal(later.result.status, 0);
  assert.deepEqual(later.steps.map((step) => step.exitCode), [0, 9, 4, 8, 0]);
  assert.match(later.log, /refresh[\s\S]*conduct/u);
  assert.match(fs.readFileSync(path.join(tasklog, 'hidden-launch.vbs'), 'utf8'), /WScript\.Quit\(code\)/u);
});

test('missing-launcher-fails', (t) => {
  const guard = installer.match(/if \(!\$launcher\.Node[\s\S]*?throw 'The hidden, logged launcher is incomplete\. The task was not registered\.'[\s\S]*?\}/u)?.[0];
  assert.ok(guard);
  for (const field of ['Vbs', 'RunTask', 'Dir']) assert.match(guard, new RegExp(`\\$launcher\\.${field}`, 'u'));
  assert.match(guard, /lib\\tasklog\.mjs/u);
  assert.ok(installer.indexOf(guard) < installer.indexOf('Register-ScheduledTask -TaskName'));
  const action = installedAction(t, { missingLauncher: true });
  if (action) {
    assert.equal(action.registered, false);
    assert.match(action.error, /launcher is incomplete/iu);
  }
});

test('runtime creation failures do not register', (t) => {
  if (!ps) return t.skip('PowerShell unavailable');
  for (const failGit of ['worktree', 'sparse-checkout', 'checkout']) {
    const action = installedAction(t, { failGit });
    assert.equal(action.registered, false);
    assert.match(action.error, /Cannot create the runtime worktree/u);
    assert.ok(!fs.existsSync(path.join(action.dir, 'local', 'Unravis', 'factory', 'watchdog')));
  }
  const missing = installedAction(t, { missingConduct: true });
  assert.equal(missing.registered, false);
  assert.match(missing.error, /conductor is missing from the runtime/iu);
  assert.ok(!fs.existsSync(path.join(missing.dir, 'local', 'Unravis', 'factory', 'watchdog')));
});

test('existing runtime must be a matching worktree', (t) => {
  if (!ps) return t.skip('PowerShell unavailable');
  for (const existing of ['invalid', 'foreign', 'unlisted']) {
    const action = installedAction(t, { existing });
    assert.equal(action.registered, false);
    assert.match(action.error, /runtime is not a .*worktree/iu);
    assert.ok(!action.calls.some((call) => call[2] === 'worktree' && call[3] === 'add'));
  }
  const action = installedAction(t, { existing: 'valid' });
  assert.equal(action.registered, true, action.error);
  assert.ok(!action.calls.some((call) => (call[2] === 'worktree' && call[3] === 'add') || ['checkout', 'sparse-checkout'].includes(call[2])));
  for (const failProbe of ['--show-toplevel', '--git-common-dir', '--git-dir', 'list']) {
    const failed = installedAction(t, { existing: 'valid', failProbe });
    assert.equal(failed.registered, false);
    assert.match(failed.error, /runtime is not a worktree/iu);
  }
  const missing = installedAction(t, { existing: 'valid', missingConduct: true });
  assert.equal(missing.registered, false);
  assert.match(missing.error, /conductor is missing from the runtime/iu);
});

test('installed copy reuses runtime without a checkout', (t) => {
  if (!ps) return t.skip('PowerShell unavailable');
  const action = installedAction(t, { reinstall: true });
  assert.equal(action.registered, true, action.error);
  assert.equal(action.calls.filter((call) => call[2] === 'worktree' && call[3] === 'add').length, 1);
  const rest = action.tokens.slice(action.tokens.indexOf('--') + 1);
  assert.equal(rest[rest.indexOf('--root') + 1], action.dir);
  assert.equal(rest.at(-1), action.runtime);
  const missing = installedAction(t, { noRepo: true });
  assert.equal(missing.registered, false);
  assert.match(missing.error, /Cannot find the main checkout or an existing runtime/u);
});

test('whatif does not create or register anything', (t) => {
  if (!ps) return t.skip('PowerShell unavailable');
  const action = installedAction(t, { whatIf: true });
  assert.equal(action.registered, false);
  assert.deepEqual(action.calls, []);
  assert.ok(!fs.existsSync(path.join(action.dir, 'local')));
});

test('hidden git process preserves arguments and exit codes', (t) => {
  if (!ps) return t.skip('PowerShell unavailable');
  const dir = fixture(t);
  const fn = installer.match(/function Invoke-WatchdogGit \{[\s\S]*?\n\}\n/u)?.[0];
  assert.ok(fn);
  const harness = path.join(dir, 'legacy.ps1');
  for (const legacy of [false, true]) {
    fs.writeFileSync(harness, `
. $env:TEST_HIDDEN
${legacy ? fn.replace('$PSVersionTable.PSVersion.Major -ge 6', '$false') : fn}
$rc = Invoke-WatchdogGit -FilePath $env:TEST_NODE -ArgumentList @('-e', 'console.log(process.argv[1]); console.error("error text"); process.exit(7)', 'a b "quoted"')
Write-Output ('RESULT:' + (ConvertTo-Json -Compress @{ rc = $rc; output = $script:HiddenProcessOutput }))
`);
    const result = spawnSync(ps, ['-NoProfile', '-NonInteractive', '-File', harness], {
      windowsHide: true, encoding: 'utf8', env: { ...process.env, TEST_NODE: process.execPath, TEST_HIDDEN: path.join(tasklog, 'HiddenTask.ps1') },
    });
    assert.equal(result.status, 0, result.stderr);
    const line = result.stdout.split(/\r?\n/u).find((entry) => entry.startsWith('RESULT:'));
    assert.ok(line, result.stdout);
    const value = JSON.parse(line.slice(7));
    assert.equal(value.rc, 7);
    assert.match(value.output, /a b "quoted"/u);
    assert.match(value.output, /error text/u);
  }
});

test('refresh checks out only the fetched develop, never FETCH_HEAD or a failed fetch', (t) => {
  if (!ps) return t.skip('PowerShell unavailable');
  const action = installedAction(t);
  assert.equal(action.registered, true, action.error);
  const command = action.tokens[action.tokens.indexOf('-Command') + 1];
  const git = command.match(/^& '((?:[^']|'')*)'/u)?.[1];
  assert.ok(git);
  const fake = path.join(action.dir, process.platform === 'win32' ? 'fake git.cmd' : 'fake git');
  const calls = path.join(action.dir, 'refresh calls');
  if (process.platform === 'win32') {
    fs.writeFileSync(fake, '@echo off\r\necho %~3>>"%TEST_REFRESH_CALLS%"\r\nif "%~3"=="fetch" exit /b %TEST_FETCH_EXIT%\r\nexit /b 0\r\n');
  } else {
    fs.writeFileSync(fake, `#!${process.execPath}\nrequire('fs').appendFileSync(process.env.TEST_REFRESH_CALLS, process.argv[4] + '\\n'); process.exit(process.argv[4] === 'fetch' ? Number(process.env.TEST_FETCH_EXIT) : 0);\n`, { mode: 0o755 });
  }
  const mocked = command.replaceAll(`'${git}'`, `'${fake.replaceAll("'", "''")}'`);
  for (const [fetchExit, expected] of [[1, ['fetch']], [0, ['fetch', 'checkout']]]) {
    fs.writeFileSync(calls, '');
    const result = spawnSync(ps, ['-NoProfile', '-NonInteractive', '-Command', mocked], {
      windowsHide: true, encoding: 'utf8', env: { ...process.env, TEST_REFRESH_CALLS: calls, TEST_FETCH_EXIT: String(fetchExit) },
    });
    assert.equal(result.status, fetchExit, result.stderr);
    assert.deepEqual(fs.readFileSync(calls, 'utf8').trim().split(/\r?\n/u), expected);
  }
  // Feed the generated action through the real launcher, keeping only git and the task programs mocked.
  const rest = action.tokens.slice(action.tokens.indexOf('--') + 1);
  rest[rest.indexOf('powershell.exe')] = ps;
  rest[rest.indexOf('-Command') + 1] = mocked;
  fs.writeFileSync(rest[1], 'console.log("watchdog"); process.exit(7);\n');
  fs.writeFileSync(rest[rest.indexOf('--then') + 2], 'console.log("sweep");\n');
  fs.writeFileSync(path.join(action.runtime, 'tools', 'factory', 'conduct', 'conduct.mjs'), 'console.log("previous-runtime"); process.exit(8);\n');
  fs.writeFileSync(path.join(action.runtime, 'tools', 'factory', 'conduct', 'hourly-report.mjs'), 'console.log("report");\n');
  fs.writeFileSync(calls, '');
  const logDir = path.join(action.dir, 'task logs');
  const wrapped = spawnSync(process.execPath, [wrapper, '--task', 'factory-watchdog', '--log-dir', logDir, '--', ...rest], {
    windowsHide: true, encoding: 'utf8', env: { ...process.env, TEST_REFRESH_CALLS: calls, TEST_FETCH_EXIT: '1' },
  });
  assert.equal(wrapped.status, 7, wrapped.stderr);
  assert.deepEqual(fs.readFileSync(calls, 'utf8').trim().split(/\r?\n/u), ['fetch']);
  const run = JSON.parse(fs.readFileSync(path.join(logDir, 'index.json'), 'utf8')).tasks['factory-watchdog'].runs[0];
  assert.deepEqual(run.steps.map((step) => step.exitCode), [7, 0, 1, 8, 0]);
  assert.match(fs.readFileSync(path.join(logDir, 'factory-watchdog.log'), 'utf8'), /watchdog[\s\S]*sweep[\s\S]*previous-runtime/u);
});

test('scheduled-flag-used', (t) => {
  const args = argumentsFor(fixture(t));
  const last = args.slice(args.lastIndexOf('--then', args.lastIndexOf('--then') - 1) + 1, args.lastIndexOf('--then'));
  assert.deepEqual(last.slice(2), ['--scheduled', '--root', path.dirname(last[1])]);
  assert.ok(!args.includes('--dry-run'));
});

test('no-reinstall-needed-after-level-change', async (t) => {
  const root = fixture(t);
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const all = argumentsFor(root);
  const args = all.slice(0, all.lastIndexOf('--then')).slice(-3);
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
