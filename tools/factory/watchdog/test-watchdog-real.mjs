import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { setTimeout } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { HOUSEKEEPING, powershell, psLiteral, startTask } from './lib/actions.mjs';
import { buildPaths } from './lib/paths.mjs';
import { liveness, lookupWindows, MINUTE } from './lib/signals.mjs';
import { runWatchdog } from './watchdog.mjs';

async function testWindows() {
  const name = 'Unravis-FactoryWatchdog-Test';
  const task = psLiteral(name);
  const lookup = `Get-ScheduledTask -TaskName ${task} -TaskPath '\\' -ErrorAction SilentlyContinue`;
  assert.equal((await powershell(`if (${lookup}) { 'exists' }`)).trim(), '', `${name} already exists`);
  const root = fs.mkdtempSync(path.join(path.dirname(fileURLToPath(import.meta.url)), '.watchdog-real-'));
  const owner = psLiteral(path.basename(root));
  const marker = path.join(root, 'marker.txt');
  let registrationStarted = false;
  try {
    registrationStarted = true;
    await powershell(`
$ErrorActionPreference = 'Stop'
$action = New-ScheduledTaskAction -Execute 'cmd.exe' -Argument ${psLiteral(`/d /c echo ran > "${marker}"`)}
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddYears(1)
$user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName ${task} -TaskPath '\\' -Description ${owner} -Action $action -Trigger $trigger -Principal $principal -Settings $settings | Out-Null`);
    let now = Date.now() + 4 * 60 * MINUTE;
    const paths = buildPaths([
      '--act', '--state-dir', path.join(root, 'state'), '--claude-home', path.join(root, 'claude'),
      '--desktop-root', path.join(root, 'desktop'), '--temp-root', root, '--hub-token-file', path.join(root, 'unused'),
    ], {}, () => now);
    // The production executor only knows Unravis-Housekeeping; this test task goes through allow and its own execute.
    const execute = (cmd, args) => {
      assert.deepEqual([cmd, args], startTask(name));
      return powershell(`Start-ScheduledTask -TaskName ${task} -ErrorAction Stop`, 30_000);
    };
    const options = { housekeeping: name, allow: [startTask(name)], execute, dockerStatus: () => 'missing' };
    assert.deepEqual((await runWatchdog(paths, options)).open, []);
    now += 10 * MINUTE;
    const run = await runWatchdog(paths, options);
    assert.equal(run.actions[0]?.result, 'ran');
    for (let tries = 0; tries < 50 && !fs.existsSync(marker); tries++) await setTimeout(200);
    assert.equal(fs.readFileSync(marker, 'utf8').trim(), 'ran');

    const found = await lookupWindows([process.pid], [HOUSEKEEPING]);
    const { starts, tasks } = found;
    assert(starts instanceof Map && Array.isArray(tasks));
    const record = { pid: process.pid, pidDomain: paths.hostDomain, procStart: starts.get(process.pid) };
    assert.match(record.procStart, /^\d+$/u);
    assert.equal(liveness(record, starts, paths.hostDomain), null);
    assert.equal(liveness({ ...record, procStart: '1' }, starts, paths.hostDomain), 'process start mismatch');
    if (tasks.length) {
      assert(tasks.every((row) => row.name === HOUSEKEEPING && typeof row.state === 'string'));
    } else {
      console.log(`${HOUSEKEEPING} is missing`);
    }
    console.log('test-watchdog-real ok');
  } finally {
    try {
      if (registrationStarted) await powershell(`$existing = ${lookup}; if ($existing.Description -eq ${owner}) { Unregister-ScheduledTask -TaskName ${task} -TaskPath '\\' -Confirm:$false -ErrorAction Stop }`);
    } finally {
      fs.rmSync(root, { recursive: true, force: true });
    }
  }
}

if (process.platform === 'win32') await testWindows();
else console.log('test-watchdog-real skipped (Windows only)');
