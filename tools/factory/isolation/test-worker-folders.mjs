// The installer's folder steps (Prepare-WorkerFolders.ps1), run for real on temp folders with the entries a hostile worker could leave.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const script = path.join(here, 'Prepare-WorkerFolders.ps1');
const installer = fs.readFileSync(path.join(here, 'Install-WorkerIsolation.ps1'), 'utf8');
const windows = process.platform === 'win32';
const quoted = (s) => `'${s.replaceAll("'", "''")}'`;
const pwsh = (code) => spawnSync('pwsh', ['-NoProfile', '-NonInteractive', '-Command', `$ErrorActionPreference='Stop'; Set-StrictMode -Version 3; . ${quoted(script)}; ${code}`], { encoding: 'utf8', windowsHide: true });
const sddl = (p) => pwsh(`(Get-Acl -LiteralPath ${quoted(p)}).Sddl`).stdout.trim();

function setup(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'worker-folders-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const root = path.join(dir, 'root'), owner = path.join(dir, 'owner');
  for (const d of ['runtime/bin', 'inbox', 'outbox', 'workspace', 'home']) fs.mkdirSync(path.join(root, d), { recursive: true });
  fs.mkdirSync(path.join(owner, 'sub'), { recursive: true });
  fs.writeFileSync(path.join(owner, 'canary.txt'), 'owner');
  fs.writeFileSync(path.join(owner, 'sub', 'deep.txt'), 'deep');
  return { dir, root, owner };
}
const reset = (root) => pwsh(`Reset-WorkerFolders ${quoted(root)}`);
const intact = (owner) => {
  assert.equal(fs.readFileSync(path.join(owner, 'canary.txt'), 'utf8'), 'owner');
  assert.equal(fs.readFileSync(path.join(owner, 'sub', 'deep.txt'), 'utf8'), 'deep');
};

test('planted junctions and hard links are removed and the owner files behind them are untouched', { skip: !windows }, (t) => {
  const { root, owner } = setup(t);
  const before = [sddl(owner), sddl(path.join(owner, 'canary.txt'))];
  assert.ok(before[0] && before[1]);
  fs.rmdirSync(path.join(root, 'outbox'));
  fs.symlinkSync(owner, path.join(root, 'outbox'), 'junction');
  fs.mkdirSync(path.join(root, 'workspace', 'a', 'b'), { recursive: true });
  fs.symlinkSync(owner, path.join(root, 'workspace', 'a', 'b', 'link'), 'junction');
  fs.symlinkSync(path.join(owner, 'gone'), path.join(root, 'workspace', 'dangling'), 'junction');
  fs.linkSync(path.join(owner, 'canary.txt'), path.join(root, 'home', 'claude.env'));
  const readOnly = path.join(root, 'workspace', 'a', 'object');
  fs.writeFileSync(readOnly, 'git object'); fs.chmodSync(readOnly, 0o444);
  const r = reset(root);
  assert.equal(r.status, 0, r.stderr);
  for (const d of ['outbox', 'workspace', 'home']) assert.equal(fs.existsSync(path.join(root, d)), false, d);
  for (const d of ['runtime/bin', 'inbox']) assert.ok(fs.existsSync(path.join(root, d)), d);
  intact(owner);
  assert.deepEqual([sddl(owner), sddl(path.join(owner, 'canary.txt'))], before);
});

test('a root, runtime or inbox that is itself a link stops the install', { skip: !windows }, (t) => {
  const { dir, root, owner } = setup(t);
  const linked = path.join(dir, 'linked-root');
  fs.symlinkSync(owner, linked, 'junction');
  assert.match(reset(linked).stderr, /is a link or a file/);
  fs.rmdirSync(path.join(root, 'inbox'));
  fs.symlinkSync(owner, path.join(root, 'inbox'), 'junction');
  const r = reset(root);
  assert.notEqual(r.status, 0); assert.match(r.stderr, /is a link or a file/);
  intact(owner);
});

test('a folder that cannot be emptied stops the install, and a missing root is a first install', { skip: !windows }, (t) => {
  const { dir, root } = setup(t);
  const held = path.join(root, 'workspace', 'held.txt');
  fs.writeFileSync(held, 'x');
  const r = pwsh(`$h=[IO.File]::Open(${quoted(held)},'Open','Read','None'); try { Reset-WorkerFolders ${quoted(root)} } finally { $h.Dispose() }`);
  assert.notEqual(r.status, 0); assert.match(r.stderr, /could not be removed completely/);
  assert.equal(reset(path.join(dir, 'new')).status, 0);
});

test('the installer stops the worker, empties the folders, writes, and only then gives the worker its rights', () => {
  const body = installer.slice(installer.indexOf('# 0. A worker from an earlier install'));
  const order = ['Stop-Worker (Get-WorkerSid)', 'Reset-WorkerFolders $Root', 'Invoke-Icacls $Root @base', "Join-Path $home_ '.gitconfig'", "Join-Path $home_ 'claude.env'",
    `Invoke-Icacls (Join-Path $Root 'outbox') '/grant:r'`, 'Enable-LocalUser', 'Register-ScheduledTask -TaskPath'].map((s) => [s, body.indexOf(s)]);
  for (const [s, at] of order) assert.ok(at >= 0, `missing: ${s}`);
  assert.deepEqual(order.map(([, at]) => at), order.map(([, at]) => at).toSorted((a, b) => a - b));
  // No line before the last step gives the worker write access outside runtime and inbox, where it only reads.
  const early = body.slice(0, body.indexOf("# The worker's own rights, last."));
  const grants = early.split(/\r?\n/).filter((l) => l.includes('/grant') && /\$\{sid\}:/.test(l));
  assert.ok(grants.length >= 3);
  for (const l of grants) assert.doesNotMatch(l, /\$\{sid\}:(\(OI\)\(CI\))?\(?[MFW]/, l);
});
