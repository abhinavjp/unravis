// Test for tools/ci/check-hidden-windows.mjs: fixtures in a temp folder (no git there, so the checker walks the folder).
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { scan } from './check-hidden-windows.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'hidden-windows-test-'));
let counter = 0;
// A fresh root holding the given files (repo-relative path -> text).
const tree = (files) => {
  const root = path.join(tmp, `case-${++counter}`);
  for (const [rel, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(root, rel)), { recursive: true });
    fs.writeFileSync(path.join(root, rel), text);
  }
  return root;
};
const flagged = (files) => scan(tree(files)).violations.map((v) => `${v.file}:${v.line}`);
const HEAD = "import { spawn, spawnSync as ss, execFileSync } from 'node:child_process';\nimport cp from 'node:child_process';\n";

try {
  // A bare spawn is flagged, with its line.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "spawn('git', ['status']);\n" }), ['tools/a.mjs:3']);
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "spawn('git', ['status'], { stdio: 'ignore' });\n" }), ['tools/a.mjs:3']);
  // Every function and spelling is covered: aliases, cp.x, child_process.x, childProcess.x, require, promisify.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "ss('git', []);\nexecFileSync('git', []);\ncp.exec('dir');\n" }), ['tools/a.mjs:3', 'tools/a.mjs:4', 'tools/a.mjs:5']);
  assert.deepEqual(flagged({ 'tools/a.cjs': "const child_process = require('child_process');\nchild_process.spawn('x');\nchild_process.fork('y.js');\n" }), ['tools/a.cjs:2', 'tools/a.cjs:3']);
  assert.deepEqual(flagged({ 'tools/a.mjs': "import * as childProcess from 'node:child_process';\nchildProcess.execFileSync('x', []);\n" }), ['tools/a.mjs:2']);
  assert.deepEqual(flagged({ 'tools/a.mjs': "import { execFile } from 'node:child_process';\nimport { promisify } from 'node:util';\nconst run = promisify(execFile);\nawait run('x', []);\nawait run('x', [], { windowsHide: true });\n" }), ['tools/a.mjs:4']);
  // windowsHide: true is accepted, in any position and with other options.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "spawn('git', [], { windowsHide: true });\nexecFileSync('git', [], { cwd: '.', windowsHide: true, encoding: 'utf8' });\ncp.spawnSync('x', { windowsHide: true });\n" }), []);
  // windowsHide: false does not count.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "spawn('git', [], { windowsHide: false });\n" }), ['tools/a.mjs:3']);
  // Multi-line options, nested calls and commas in nested values.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "spawn('git', ['a', 'b'], {\n  cwd: process.cwd(),\n  env: { ...process.env, X: '1' },\n  windowsHide: true,\n});\n" }), []);
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "spawn('git', ['a', 'b'], {\n  cwd: process.cwd(),\n  env: { ...process.env, X: '1' },\n});\n" }), ['tools/a.mjs:3']);
  // An options variable defined in the file counts when it holds windowsHide: true (also as a spread); one that does not, does not.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "const opts = {\n  cwd: '.',\n  windowsHide: true,\n};\nspawn('x', [], opts);\nspawn('x', [], { ...opts, stdio: 'ignore' });\n" }), []);
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "const opts = { cwd: '.' };\nspawn('x', [], opts);\nspawn('x', [], other);\n" }), ['tools/a.mjs:4', 'tools/a.mjs:5']);
  // The opt-out comment on the line before the call is accepted; it needs a reason and must be on the line before.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "// hidden-windows: allow the child is a GUI the person asked for\nspawn('notepad', []);\n" }), []);
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "// hidden-windows: allow\nspawn('notepad', []);\n" }), ['tools/a.mjs:4']);
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "// hidden-windows: allow reason\n\nspawn('notepad', []);\n" }), ['tools/a.mjs:5']);
  // Text that only looks like a call is ignored: comments, strings, method calls, regex exec, a file with no child_process import.
  assert.deepEqual(flagged({ 'tools/a.mjs': HEAD + "// spawn('x')\nconst s = \"spawn('x')\";\nconst t = `exec(${1})`;\n/re/.exec('x');\nfoo.spawn('x');\nfunction spawn2() {}\n" }), []);
  assert.deepEqual(flagged({ 'tools/a.mjs': "const re = /a/;\nre.exec('x');\nfunction exec(x) { return x; }\nexec('y');\n" }), []);
  // node_modules, test files, fixtures, e2e specs and files outside tools/ are not scanned.
  const bare = HEAD + "spawn('git', []);\n";
  assert.deepEqual(flagged({
    'tools/node_modules/x/index.js': bare,
    'tools/screens/node_modules/y.mjs': bare,
    'tools/test-a.mjs': bare,
    'tools/ci/test-b.mjs': bare,
    'tools/c.test.mjs': bare,
    'tools/c.test.ts': bare,
    'tools/ci/fixtures/d.mjs': bare,
    'tools/e2e/specs/e.mjs': bare,
    'web/f.mjs': bare,
    'tools/readme.md': bare,
  }), []);
  // ...while a sibling that is scanned is still flagged, so the ignores are not a broken scan.
  assert.deepEqual(flagged({ 'tools/node_modules/x/index.js': bare, 'tools/ci/real.mjs': bare }), ['tools/ci/real.mjs:3']);

  // PowerShell: scheduled task actions.
  const ps = (text, name = 'tools/x/Install.ps1') => flagged({ [name]: text });
  assert.deepEqual(ps("$a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument '-File x.ps1'\n"), ['tools/x/Install.ps1:1']);
  assert.deepEqual(ps("$a = New-ScheduledTaskAction -Execute \"$env:SystemRoot\\System32\\wscript.exe\" -Argument '//B //Nologo hidden-launch.vbs x'\n"), []);
  assert.deepEqual(ps("$a = New-ScheduledTaskAction -Execute wscript.exe -Argument '//B hidden-launch.vbs'\n"), []);
  assert.deepEqual(ps("$a = New-ScheduledTaskAction -Execute $wscript -Argument '//B //Nologo hidden-launch.vbs'\n"), []);
  assert.deepEqual(ps("$a = New-ScheduledTaskAction -Execute wscript.exe -Argument 'x.vbs'\n"), ['tools/x/Install.ps1:1']);
  assert.deepEqual(ps("$a = New-ScheduledTaskAction -Execute wscript.exe -Argument '//B x.vbs'\n"), ['tools/x/Install.ps1:1']);
  assert.deepEqual(ps("$a = New-ScheduledTaskAction -Execute wscript.exe -Argument 'hidden-launch.vbs'\n"), ['tools/x/Install.ps1:1']);
  assert.deepEqual(ps("$a = New-HiddenTaskAction -Script 'x.ps1'\n"), []);
  assert.deepEqual(ps("$a = New-ScheduledTaskAction `\n  -Execute 'cmd.exe' `\n  -Argument '/c x'\n"), ['tools/x/Install.ps1:1']);
  assert.deepEqual(ps("# hidden-windows: allow interactive task for the person\n$a = New-ScheduledTaskAction -Execute 'cmd.exe'\n"), []);
  assert.deepEqual(ps("# New-ScheduledTaskAction -Execute 'cmd.exe'\n<#\nNew-ScheduledTaskAction -Execute 'cmd.exe'\n#>\n"), []);
  // Formerly pending installers are no longer skipped.
  assert.deepEqual(ps("Start-Process git\n", 'tools/maint/Housekeeping.ps1'), ['tools/maint/Housekeeping.ps1:1']);
  // PowerShell: Start-Process of a console program.
  assert.deepEqual(ps("Start-Process git -ArgumentList 'status'\n"), ['tools/x/Install.ps1:1']);
  assert.deepEqual(ps("Start-Process -FilePath git -ArgumentList 'status' -WindowStyle Hidden\n"), []);
  assert.deepEqual(ps("Start-Process git -NoNewWindow -Wait\n"), []);
  assert.deepEqual(ps("Start-Process -FilePath 'go' `\n  -ArgumentList 'build' `\n  -WindowStyle Hidden\n"), []);
  assert.deepEqual(ps("Start-Process -FilePath 'go' `\n  -ArgumentList 'build'\n"), ['tools/x/Install.ps1:1']);
  assert.deepEqual(ps("# hidden-windows: allow opens the report for the person\nStart-Process $report\n"), []);
  assert.deepEqual(ps("Start-Process https://example.com\nStart-Process notepad $file\n"), []);
  // *.ps1 at the repo root is scanned, other folders are not.
  assert.deepEqual(ps("Start-Process git\n", 'build.ps1'), ['build.ps1:1']);
  assert.deepEqual(ps("Start-Process git\n", 'docs/build.ps1'), []);

  // Command line: exit 1 and file:line when something is wrong, exit 0 and --json otherwise.
  const run = (root, ...args) => spawnSync(process.execPath, [path.join(here, 'check-hidden-windows.mjs'), '--root', root, ...args], { encoding: 'utf8', windowsHide: true });
  const bad = tree({ 'tools/a.mjs': bare });
  let r = run(bad);
  assert.equal(r.status, 1, r.stdout + r.stderr);
  assert.match(r.stdout, /tools\/a\.mjs:3: spawn/);
  r = run(bad, '--json');
  assert.equal(r.status, 1);
  assert.deepEqual(JSON.parse(r.stdout), { ok: false, scanned: 1, violations: [{ file: 'tools/a.mjs', line: 3, call: 'spawn' }] });
  const good = tree({ 'tools/a.mjs': HEAD + "spawn('git', [], { windowsHide: true });\n" });
  r = run(good);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.equal(JSON.parse(run(good, '--json').stdout).ok, true);
  assert.equal(run(good, '--nope').status, 2);

  console.log('ok: check-hidden-windows');
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
