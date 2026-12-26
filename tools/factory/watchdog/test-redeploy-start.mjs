// BL-1370: the watchdog can restart the Home Stretch agent when the redeploy task is disabled or gone.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync, spawnSync } from 'node:child_process';
import { executeAllowed, redeployStart } from './lib/actions.mjs';
import { REDEPLOY_TASK } from './lib/deps.mjs';

const shell = process.platform === 'win32' ? 'powershell' : 'pwsh';
const skip = spawnSync(shell, ['-NoProfile', '-Command', 'exit 0'], { windowsHide: true }).status === 0 ? false : `needs ${shell}`;

test('the redeploy task is started when it is on; its installed script is run when it is off or gone', { skip }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'redeploy-start-'));
  const installed = path.join(dir, 'auto-redeploy.ps1');
  fs.writeFileSync(installed, '');
  // The real cmdlets are replaced, so nothing is started on the machine that runs this.
  const run = (task, script) => {
    const stubs = [`function Get-ScheduledTask { ${task ? `[pscustomobject]@{ State = '${task}' }` : ''} }`,
      "function Start-ScheduledTask { 'task' }", "function Start-Process { 'script ' + (($args | ForEach-Object { $_ -join ' ' }) -join ' ') }"].join('\n');
    const r = spawnSync(shell, ['-NoProfile', '-NonInteractive', '-Command', `${stubs}\n${redeployStart(script)}`], { encoding: 'utf8', windowsHide: true });
    return r.status === 0 ? r.stdout.trim() : 'failed';
  };
  try {
    assert.equal(run('Ready', installed), 'task');
    assert.equal(run('Running', installed), 'task');
    for (const off of ['Disabled', null]) {
      const out = run(off, installed);
      assert.match(out, /^script /u, String(off));
      assert.ok(out.includes('auto-redeploy.ps1'), out);
    }
    assert.equal(run('Disabled', path.join(dir, 'none.ps1')), 'failed');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('the executor sends that script for the redeploy task only', async () => {
  const sent = [];
  const record = async (cmd, args) => { sent.push(args.at(-1)); return ''; };
  await executeAllowed('Start-ScheduledTask', ['-TaskName', REDEPLOY_TASK], record);
  await executeAllowed('Start-ScheduledTask', ['-TaskName', 'Unravis-Housekeeping'], record);
  assert.equal(sent[0], redeployStart());
  assert.equal(sent[1], "Start-ScheduledTask -TaskName 'Unravis-Housekeeping' -ErrorAction Stop");
});
