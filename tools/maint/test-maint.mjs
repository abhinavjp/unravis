// Runs the PowerShell tests of the disk cleanup (BL-1650): until now no gate did. They need Windows and PowerShell 7; elsewhere they are
// reported as skipped, never as passed. Run: node --test tools/maint/test-maint.mjs
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const dir = path.dirname(fileURLToPath(import.meta.url));
const scripts = fs.readdirSync(dir).filter((f) => /^Test-.*\.ps1$/u.test(f));

test('the test scripts are found', () => assert.ok(scripts.length >= 4, scripts.join()));

const skip = process.platform === 'win32' ? false : 'needs Windows and PowerShell 7';
test('disk cleanup scripts', { skip, concurrency: true }, async (t) => {
  await Promise.all(scripts.map((script) => t.test(script, async () => {
    let out = '';
    const code = await new Promise((resolve, reject) => {
      const child = spawn('pwsh', ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', path.join(dir, script)], { windowsHide: true });
      child.stdout.on('data', (d) => { out += d; });
      child.stderr.on('data', (d) => { out += d; });
      child.on('error', reject);
      child.on('close', resolve);
    });
    assert.equal(code, 0, out.split(/\r?\n/u).filter((l) => !l.startsWith('ok ')).slice(-40).join('\n'));
  })));
});
