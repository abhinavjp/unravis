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
  const order = ['Test-SafeToRemove $old', 'Reset-WorkerFolders $Root', 'Invoke-Icacls $Root @base', "Join-Path $home_ '.gitconfig'", "Join-Path $home_ 'claude.env'",
    `Invoke-Icacls (Join-Path $Root 'outbox') '/grant:r'`, 'Clear-WorkerStop', 'Enable-LocalUser', 'Register-ScheduledTask -TaskPath'].map((s) => [s, body.indexOf(s)]);
  for (const [s, at] of order) assert.ok(at >= 0, `missing: ${s}`);
  assert.deepEqual(order.map(([, at]) => at), order.map(([, at]) => at).toSorted((a, b) => a - b));
  // No line before the last step gives the worker write access outside runtime and inbox, where it only reads.
  const early = body.slice(0, body.indexOf("# The worker's own rights, last."));
  const grants = early.split(/\r?\n/).filter((l) => l.includes('/grant') && /\$\{sid\}:/.test(l));
  assert.ok(grants.length >= 3);
  for (const l of grants) assert.doesNotMatch(l, /\$\{sid\}:(\(OI\)\(CI\))?\(?[MFW]/, l);
});

test('files are removed only after a restart since the worker was switched off', { skip: !windows }, (t) => {
  const key = `SOFTWARE\\UnravisTest-${process.pid}`;
  t.after(() => pwsh(`[Microsoft.Win32.Registry]::CurrentUser.DeleteSubKeyTree('${key}', $false)`));
  const ask = `Test-RestartedSinceStop ([Microsoft.Win32.Registry]::CurrentUser) '${key}'`;
  const say = (code) => { const r = pwsh(code); assert.equal(r.status, 0, r.stderr); return r.stdout.trim(); };
  assert.equal(say(ask), 'False', 'first run only records the stop');
  assert.equal(say(ask), 'False', 'same Windows session, another process');
  // What a restart does to a volatile key.
  assert.equal(say(`[Microsoft.Win32.Registry]::CurrentUser.DeleteSubKey('${key}\\ThisStart'); ${ask}`), 'True');
  // Installed again: the account ran, so the old restart no longer counts.
  assert.equal(say(`Clear-WorkerStop ([Microsoft.Win32.Registry]::CurrentUser) '${key}'; ${ask}`), 'False');
});

test('install and uninstall remove nothing before that restart', () => {
  const gate = installer.slice(installer.indexOf('function Test-SafeToRemove'), installer.indexOf('function Write-Utf8'));
  assert.ok(gate.indexOf('Stop-Worker $Sid') < gate.indexOf('Test-RestartedSinceStop'));
  const uninstall = installer.slice(installer.indexOf('if ($Uninstall) {'), installer.indexOf('if ($HardenLinks)'));
  assert.ok(uninstall.indexOf('if (-not (Test-SafeToRemove $sid)) { return }') > 0);
  assert.ok(uninstall.indexOf('Remove-Worker $sid') > uninstall.indexOf('Test-SafeToRemove'));
  // An install over an earlier worker removes the account too, so its own tasks and registry settings cannot come back.
  const install = installer.slice(installer.indexOf('# 0. '), installer.indexOf('# 1. '));
  assert.match(install, /Test-SafeToRemove \$old\)\) \{ return \}\s+if \(\$old\) \{ Remove-Worker \$old \}/u);
  const remove = installer.slice(installer.indexOf('function Remove-Worker'), installer.indexOf('if ($Uninstall) {'));
  assert.ok(remove.indexOf('Get-WorkerMade') < remove.indexOf('Remove-LocalUser') && remove.includes('Get-WorkerTasks'));
  assert.equal(installer.split('Remove-LocalUser').length, 2);
  for (const s of ['Remove-TreeNoFollow $Root', 'Remove-CimInstance', 'Remove-LocalUser', 'Unregister-ScheduledTask', '/remove:d']) assert.ok(remove.includes(s), s);
});

test('folders any account may write to are found, and closed, system and excepted ones are not', { skip: !windows }, (t) => {
  const { dir } = setup(t);
  const drive = path.join(dir, 'drive');
  for (const d of ['open', 'closed', 'mine', 'Windows', 'Users/Public']) fs.mkdirSync(path.join(drive, d), { recursive: true });
  const r = pwsh(`foreach ($d in 'open','closed','mine','Windows') { icacls (Join-Path ${quoted(drive)} $d) /inheritance:r /grant "*$([Security.Principal.WindowsIdentity]::GetCurrent().User.Value):(OI)(CI)F" | Out-Null }
    foreach ($d in 'open','mine','Windows') { icacls (Join-Path ${quoted(drive)} $d) /grant '*S-1-5-11:(OI)(CI)M' | Out-Null }
    icacls (Join-Path ${quoted(drive)} 'closed') /grant '*S-1-5-32-545:(OI)(CI)RX' | Out-Null
    Get-OpenFolders ${quoted(drive)} @(${quoted(path.join(drive, 'mine'))})`);
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.stdout.trim().split(/\r?\n/), [path.join(drive, 'open'), path.join(drive, 'Users\\Public')]);
});

test('one account is stopped from creating anything directly in a folder, below it nothing changes, and it can be undone', { skip: !windows }, (t) => {
  const { dir } = setup(t);
  const drive = path.join(dir, 'drive');
  fs.mkdirSync(path.join(drive, 'below'), { recursive: true });
  const r = pwsh(`$d = ${quoted(drive)}; $me = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    $sddl = { (Get-Acl -LiteralPath $args[0]).Sddl }; $before = & $sddl $d; $below = & $sddl "$d\\below"
    Set-CreateDeny $d $me
    "deny $(Test-CreateDeny $d $me) other $(Test-CreateDeny $d 'S-1-5-32-546') below $((& $sddl "$d\\below") -eq $below)"
    try { New-Item -ItemType Directory "$d\\planted" -ErrorAction Stop | Out-Null; 'made' } catch { 'refused' }
    New-Item -ItemType Directory "$d\\below\\fine" | Out-Null
    Set-CreateDeny $d $me -Remove
    "after $(Test-CreateDeny $d $me) same $((& $sddl $d) -eq $before)"`);
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.stdout.trim().split(/\r?\n/), ['deny True other False below True', 'refused', 'after False same True']);
});

test('what the worker made at the top of the drive is found by its owner, whatever its rights say', { skip: !windows }, (t) => {
  const { dir } = setup(t);
  const drive = path.join(dir, 'drive');
  fs.mkdirSync(path.join(drive, 'node_modules'), { recursive: true });
  const all = ['node_modules', 'ProgramData', 'Windows.old', 'ProgramData/pip', 'ProgramData/pip/pip.ini'].map((p) => path.join(drive, p));
  for (const p of ['Windows.old', 'ProgramData/pip/pip.ini']) fs.mkdirSync(path.join(drive, p), { recursive: true });
  const r = pwsh(`$o = (Get-Acl -LiteralPath ${quoted(path.join(drive, 'node_modules'))}).GetOwner([Security.Principal.SecurityIdentifier]).Value
    Get-WorkerMade ${quoted(drive)} $o; "none $(@(Get-WorkerMade ${quoted(drive)} 'S-1-5-32-546').Count) gone $(@(Get-WorkerMade ${quoted(drive)} '').Count)"
    function Get-LocalUser { [pscustomobject]@{ SID = [pscustomobject]@{ Value = 'x'; AccountDomainSid = [pscustomobject]@{ Value = $o -replace '-\\d+$' } } } }
    "left $(@(Get-WorkerMade ${quoted(drive)} '').Count)"`);
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.stdout.trim().split(/\r?\n/), [...all, 'none 0 gone 0', `left ${all.length}`]);
});
