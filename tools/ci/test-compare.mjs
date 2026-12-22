// Tests for compare-go-failures.mjs. Run: node tools/ci/test-compare.mjs
import { execFileSync, spawnSync } from 'node:child_process';
import assert from 'node:assert/strict';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import fs from 'node:fs';
const here = path.dirname(fileURLToPath(import.meta.url));
const fx = (n) => path.join(here, '..', '..', 'testdata', 'ci', n);
const run = (json) => spawnSync('node', [path.join(here, 'compare-go-failures.mjs'), '--json', fx(json), '--baseline', fx('baseline.txt')], { encoding: 'utf8' });
let r = run('go-test-ok.json');
assert.equal(r.status, 0, r.stdout);
r = run('go-test-new-failure.json');
assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE p\/b\.TestBrandNew/); assert.doesNotMatch(r.stdout, /NEW FAILURE p\/b\.TestKnown/);
r = run('go-test-build-fail.json');
assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE pkg\.p\/d/);
r = run('go-test-panic.json');
assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE pkg\.p\/e/);
// A Windows host uses the sibling baseline.windows.txt when it exists; any other host keeps the Linux baseline.
const runOS = (os) => spawnSync('node', [path.join(here, 'compare-go-failures.mjs'), '--json', fx('go-test-new-failure.json'), '--baseline', fx('win/baseline.txt'), '--os', os], { encoding: 'utf8' });
r = runOS('linux');
assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE p\/b\.TestBrandNew/);
r = runOS('win32');
assert.equal(r.status, 0, r.stdout); assert.match(r.stdout, /Windows host: comparing with .*baseline\.windows\.txt/);
// The race job's baseline is a concatenation with no sibling file: a Windows host still adds the Windows-only failures.
const runExtra = (os) => spawnSync('node', [path.join(here, 'compare-go-failures.mjs'), '--json', fx('go-test-new-failure.json'), '--baseline', fx('baseline.txt'), '--os', os, '--windows-extra', fx('win/baseline.windows.txt')], { encoding: 'utf8' });
r = runExtra('linux');
assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE p\/b\.TestBrandNew/);
r = runExtra('win32');
assert.equal(r.status, 0, r.stdout);
// --packages-file: a package with no final result means the run was cut off, even when nothing that ran failed.
{
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'compare-cut-'));
  const go = (events, packages, cwd) => {
    fs.writeFileSync(path.join(dir, 'go.json'), events.map((e) => JSON.stringify(e)).join('\n'));
    fs.writeFileSync(path.join(dir, 'packages.txt'), packages);
    return spawnSync('node', [path.join(here, 'compare-go-failures.mjs'), '--json', path.join(dir, 'go.json'), '--baseline', fx('baseline.txt'), '--packages-file', path.join(dir, 'packages.txt')], { encoding: 'utf8', cwd });
  };
  const done = [{ Action: 'start', Package: 'm/a' }, { Action: 'pass', Package: 'm/a' }];
  try {
    r = go([...done, ...done, { Action: 'skip', Package: 'm/b' }, { Action: 'fail', Package: 'm/c', Test: 'TestX' }, { Action: 'fail', Package: 'm/c' }], 'm/a@1/2\nm/a@2/2\nm/b\n');
    assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE m\/c\.TestX/); assert.doesNotMatch(r.stdout, /NOT FINISHED/);
    // one finished part of a split package does not stand for the parts that never ran
    r = go(done, 'm/a@1/2\nm/a@2/2\n');
    assert.equal(r.status, 1, r.stdout); assert.match(r.stdout, /NOT FINISHED m\/a \(1 of 2 parts\)/);
    r = go([...done, { Action: 'start', Package: 'm/b' }], 'm/a\nm/b\nm/never\n');
    assert.equal(r.status, 1, r.stdout); assert.match(r.stdout, /NOT FINISHED m\/b\n/); assert.match(r.stdout, /NOT FINISHED m\/never\n/);
    // ./... stands for every package of the module. One that was still compiling when the run was stopped left no event at all.
    const mod = path.join(dir, 'mod');
    const file = (name, text) => { fs.mkdirSync(path.dirname(path.join(mod, name)), { recursive: true }); fs.writeFileSync(path.join(mod, name), text); };
    file('go.mod', 'module m\n\ngo 1.21\n');
    file('a/a_test.go', 'package a\n\nimport "testing"\n\nfunc TestA(*testing.T) {}\n');
    file('notests/n.go', 'package notests\n');
    file('never/n.go', '//go:build neverbuilt\n\npackage never\n');
    file('late/l_test.go', 'package late\n\nimport "testing"\n\nfunc TestL(*testing.T) {}\n');
    const events = execFileSync('go', ['test', '-count=1', '-json', './...'], { cwd: mod, encoding: 'utf8' }).trim().split('\n').map((l) => JSON.parse(l));
    r = go(events, './...\n', mod);
    assert.equal(r.status, 0, r.stdout + r.stderr);
    r = go(events.filter((e) => e.Package !== 'm/late'), './...\n', mod);
    assert.equal(r.status, 1, r.stdout); assert.match(r.stdout, /NOT FINISHED m\/late\n/);
    r = go(events.filter((e) => e.Package !== 'm/late'), './a\n./late\n', mod);
    assert.equal(r.status, 1, r.stdout); assert.match(r.stdout, /NOT FINISHED m\/late\n/); assert.doesNotMatch(r.stdout, /m\/a\b/);
    // a pattern that cannot be looked up is not a pass either
    r = go(events, './...\n', dir);
    assert.equal(r.status, 1, r.stdout); assert.match(r.stdout, /cannot tell which packages/);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}
console.log('compare-go-failures: ok');
// Quarantine: a listed failure is reported, not new; an expired, id-less or malformed line quarantines nothing.
const runQ = (file, today = '2026-11-26') => spawnSync('node', [path.join(here, 'compare-go-failures.mjs'), '--json', fx('go-test-new-failure.json'), '--baseline', fx('baseline.txt'), '--quarantine', fx(file), '--today', today], { encoding: 'utf8' });
r = runQ('quarantine.txt');
assert.equal(r.status, 0, r.stdout); assert.match(r.stdout, /quarantined failure \(BL-593, until 2026-12-10\): p\/b\.TestBrandNew/); assert.match(r.stdout, /0 new/);
r = runQ('quarantine.txt', '2026-12-11');
assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE p\/b\.TestBrandNew/);
r = runQ('quarantine-bad.txt');
assert.equal(r.status, 1); assert.match(r.stdout, /ended on 2026-11-01/); assert.match(r.stdout, /not a valid quarantine line/); assert.match(r.stdout, /NEW FAILURE p\/b\.TestBrandNew/);
console.log('quarantine: ok');
// A test that fails only because its temp folder could not be removed is a notice, not a new failure; any other output still fails.
const runC = (file) => spawnSync('node', [path.join(here, 'compare-go-failures.mjs'), '--json', fx(file), '--baseline', fx('baseline.txt'), '--quarantine', fx('none.txt')], { encoding: 'utf8' });
r = runC('go-test-cleanup-only.json');
assert.equal(r.status, 0, r.stdout); assert.match(r.stdout, /only the temp folder cleanup failed.*p\/c\.TestCleanupOnly/); assert.doesNotMatch(r.stdout, /NEW FAILURE/);
r = runC('go-test-cleanup-and-more.json');
assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE p\/c\.TestCleanupAndMore/);
console.log('cleanup-only: ok');
// A known failure in one part must never mask a package failure in another.
const temp = fs.mkdtempSync(path.join(here, '.compare-parts-'));
try {
  const known = [{Action:'start',Package:'p/b'},{Action:'fail',Package:'p/b',Test:'TestKnown'},{Action:'fail',Package:'p/b'}];
  const broken = [{Action:'start',Package:'p/b'},{Action:'fail',Package:'p/b'}];
  const pass = [{Action:'start',Package:'p/b'},{Action:'pass',Package:'p/b'}];
  for (const events of [[...known,...broken],[...broken,...known],[...broken,...pass],[...known,...broken.slice(1)]]) {
    const file=path.join(temp,'parts.json'); fs.writeFileSync(file,events.map(e=>JSON.stringify(e)).join('\n'));
    const result=spawnSync(process.execPath,[path.join(here,'compare-go-failures.mjs'),'--json',file,'--baseline',fx('baseline.txt'),'--os','linux'],{encoding:'utf8'});
    assert.equal(result.status,1,result.stderr); assert.match(result.stdout,/NEW FAILURE pkg\.p\/b/);
  }
} finally { fs.rmSync(temp,{recursive:true,force:true}); }
// A package that failed as a whole says why (a timeout names no failing test), and only from the line that explains it.
r = run('go-test-panic.json');
assert.match(r.stdout, /NEW FAILURE pkg\.p\/e\n\s+\| panic:/);
{
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'compare-why-'));
  try {
    const ev = (o) => JSON.stringify({ Package: 'p/slow', ...o });
    const file = path.join(dir, 't.json');
    fs.writeFileSync(file, [ev({ Action: 'start' }), ev({ Action: 'output', Test: 'TestA', Output: 'chatter\n' }),
      ev({ Action: 'output', Test: 'TestA', Output: 'panic: test timed out after 10m0s\n' }), ev({ Action: 'output', Test: 'TestA', Output: '\trunning tests:\n' }),
      ev({ Action: 'output', Output: 'FAIL\tp/slow\t600.0s\n' }), ev({ Action: 'fail' })].join('\n'));
    r = spawnSync(process.execPath, [path.join(here, 'compare-go-failures.mjs'), '--json', file, '--baseline', fx('baseline.txt'), '--os', 'linux'], { encoding: 'utf8' });
    assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE pkg\.p\/slow\n\s+\| panic: test timed out after 10m0s\n\s+\| \s*running tests:/); assert.doesNotMatch(r.stdout, /chatter/);
    // The crash is named even when an earlier part of the package, or a test's own output, has a line that looks like a failure.
    const crash = [ev({ Action: 'output', Test: 'TestA', Output: 'panic: test timed out after 10m0s\n' }), ev({ Action: 'fail' })];
    const earlierPart = [ev({ Action: 'start' }), ev({ Action: 'fail', Test: 'TestOld' }), ev({ Action: 'output', Output: 'FAIL\tp/slow\t1.0s\n' }), ev({ Action: 'fail' })];
    const ownLine = ev({ Action: 'output', Test: 'TestA', Output: 'exit status 1\n' });
    const compare = (lines) => {
      fs.writeFileSync(file, lines.join('\n'));
      return spawnSync(process.execPath, [path.join(here, 'compare-go-failures.mjs'), '--json', file, '--baseline', fx('baseline.txt'), '--os', 'linux'], { encoding: 'utf8' });
    };
    for (const lines of [[...earlierPart, ev({ Action: 'start' }), ...crash], [ev({ Action: 'start' }), ownLine, ...crash]]) {
      r = compare(lines);
      assert.equal(r.status, 1); assert.match(r.stdout, /NEW FAILURE pkg\.p\/slow\n\s+\| panic: test timed out after 10m0s/);
    }
    // A later part that cannot build has no start event.
    r = compare([...earlierPart, ev({ Action: 'output', Output: 'FAIL\tp/slow [build failed]\n' }), ev({ Action: 'fail' })]);
    assert.match(r.stdout, /NEW FAILURE pkg\.p\/slow\n\s+\| FAIL\tp\/slow \[build failed\]/);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}
