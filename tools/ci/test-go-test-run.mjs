import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { scaleLocalTestTimeout } from './go-test-run.mjs'

const localEnv = { LOCAL_CI_RUNNER: 'true' }
const timeoutArgs = ['-json', '-timeout', '8m', '-count=1']
assert.deepEqual(scaleLocalTestTimeout(timeoutArgs, {}), timeoutArgs)
assert.deepEqual(scaleLocalTestTimeout(timeoutArgs, { LOCAL_CI_RUNNER: 'false' }), timeoutArgs)
assert.deepEqual(scaleLocalTestTimeout(timeoutArgs, localEnv), ['-json', '-timeout', '32m', '-count=1'])
assert.deepEqual(timeoutArgs, ['-json', '-timeout', '8m', '-count=1'], 'input arguments are not mutated')
assert.deepEqual(localEnv, { LOCAL_CI_RUNNER: 'true' }, 'input environment is not mutated')
for (const [value, expected] of [['8m', '32m'], ['90s', '30m'], ['1h30m', '360m'], ['8m1s', '33m']]) {
  assert.deepEqual(scaleLocalTestTimeout(['-timeout', value], localEnv), ['-timeout', expected])
  assert.deepEqual(scaleLocalTestTimeout([`-timeout=${value}`], localEnv), [`-timeout=${expected}`])
}
assert.deepEqual(scaleLocalTestTimeout(['-json', '-count=1'], localEnv), ['-json', '-count=1'])
// -timeout 0 means no limit in go test: it stays as given instead of becoming the 30-minute floor.
for (const value of ['0', '0s', '0m0s']) {
  assert.deepEqual(scaleLocalTestTimeout(['-timeout', value], localEnv), ['-timeout', value])
  assert.deepEqual(scaleLocalTestTimeout([`-timeout=${value}`], localEnv), [`-timeout=${value}`])
}
for (const args of [['-timeout', 'invalid'], ['-timeout=8m-invalid'], ['-timeout']]) {
  assert.deepEqual(scaleLocalTestTimeout(args, localEnv), args, 'invalid flags are left for Go to reject')
}

const dir = fs.mkdtempSync(path.resolve('tools/ci/.test-run-'))
try {
  const fake = path.join(dir, 'fake.cjs'), log = path.join(dir, 'args.jsonl')
  fs.writeFileSync(fake, `
const fs = require('node:fs'), path = require('node:path');
if (/^lock helper(?:\\.exe)?$/.test(path.basename(process.execPath))) {
 const a = process.argv.slice(1);
 a[0]=path.basename(a[0]);
 fs.appendFileSync(process.env.EXCLUSIVE_LOG,JSON.stringify(a)+'\\n');
 if(process.env.LOCK_BUSY) process.exit(75);
 const sep=a.indexOf('--');
 const r=require('node:child_process').spawnSync(a[sep+1],a.slice(sep+2),{stdio:'inherit'});
 process.exit(r.status ?? 2);
}
if (/^go(?:\\.exe)?$/.test(path.basename(process.execPath)) || process.argv[1] === __filename) {
 const a = process.argv.slice(process.argv[1] === __filename ? 2 : 1);
 a[0]=path.basename(a[0]);
 fs.appendFileSync(process.env.ARG_LOG, JSON.stringify(a)+'\\n');
 if(a.includes('-list')) {
  if(process.env.LIST_FAIL) { console.error('listing exploded'); process.exit(1); }
  if(!process.env.LIST_EMPTY) console.log('TestD\\nTestA\\nTestC\\nTestB\\nExampleX\\nFuzzY\\nBenchmarkNo\\nok m/split 1s'); process.exit(0);
 }
 const cover = a.find(x=>x.startsWith('-coverprofile='));
 if(cover) fs.writeFileSync(cover.slice(14), 'mode: set\\nm/file.go:1.1,2.1 1 1\\n');
 console.log('unchanged stdout'); console.error('unchanged stderr');
 const regex = a[a.indexOf('-run')+1];
 process.exit(process.env.PART_FAIL && a.includes('-run') ? (regex.includes('ExampleX') ? 7 : 9) : a.includes('m/fail') ? 7 : a.includes('m/later') ? 9 : 0);
}
`)
  // A renamed Node executable plus a preload is a shell-free fake go on Windows and Linux.
  const executable = path.join(dir, process.platform === 'win32' ? 'go.exe' : 'go')
  fs.copyFileSync(process.execPath, executable)
  fs.chmodSync(executable, 0o755)
  const helper=path.join(dir, process.platform === 'win32' ? 'lock helper.exe' : 'lock helper')
  fs.copyFileSync(process.execPath,helper); fs.chmodSync(helper,0o755)
  const desktopFile=path.join(dir,'desktop.json'), lockLog=path.join(dir,'lock.jsonl')
  fs.writeFileSync(desktopFile,JSON.stringify({packages:[{package:'m/desktop',why:'fixture'},{package:'m/desktop2',why:'fixture'}]}))
  const run = (packages, flags = [], extra = {}, stdin = false, only = []) => {
    fs.writeFileSync(log, '')
    fs.writeFileSync(lockLog,'')
    const file = path.join(dir, 'packages.txt'); fs.writeFileSync(file, packages.join('\n'))
    const r = spawnSync(process.execPath, ['tools/ci/go-test-run.mjs',...only,'--packages-file',stdin ? '-' : file,'--desktop-packages',desktopFile,'--',...flags], {
      encoding:'utf8', input:stdin ? packages.join('\n') : undefined,
      env:{...process.env, UNRAVIS_CI_EXCLUSIVE_CMD:'', PATH:dir+path.delimiter+process.env.PATH, NODE_OPTIONS:`--require "${fake.split(path.sep).join('/')}"`, ARG_LOG:log,EXCLUSIVE_LOG:lockLog,...extra}
    })
    return {...r, calls:fs.readFileSync(log,'utf8').trim().split('\n').filter(Boolean).map(JSON.parse)}
  }
  const parts = ['m/split@1/2','m/split@2/2']
  for (const [local, expected] of [['true', '32m'], ['false', '8m'], ['', '8m']]) {
    const result = run(['m/a', 'm/split@1/2', 'm/desktop'], ['-timeout', '8m'], { LOCAL_CI_RUNNER: local })
    assert.equal(result.status, 0, result.stderr)
    for (const call of result.calls.filter(a => !a.includes('-list'))) {
      assert.equal(call[call.indexOf('-timeout') + 1], expected, 'final go test command uses effective timeout')
    }
  }
  let r = run(['m/a','m/b',...parts],['-count=1','-tags','special','-skip','TestD','-json'],{},true)
  assert.equal(r.status,0,r.stderr)
  const tests = r.calls.filter(a=>!a.includes('-list'))
  assert.equal(tests.length,3); assert.deepEqual(tests[0].slice(-2),['m/a','m/b'])
  assert.equal(tests[1][tests[1].indexOf('-run')+1],'^(ExampleX|TestA|TestC)$')
  assert.equal(tests[2][tests[2].indexOf('-run')+1],'^(FuzzY|TestB|TestD)$')
  const listing = r.calls.find(a=>a.includes('-list'))
  assert.ok(listing.includes('special')); assert.ok(!listing.includes('-skip'))
  assert.match(r.stdout,/unchanged stdout/); assert.match(r.stderr,/unchanged stderr/)
  r=run(['m/fail',...parts,'m/later']); assert.equal(r.status,7); assert.equal(r.calls.filter(a=>!a.includes('-list')).length,3)
  r=run(parts,[],{LIST_FAIL:'1'}); assert.equal(r.status,2); assert.match(r.stderr,/listing exploded/); assert.ok(r.calls.every(a=>a.includes('-list')))
  r=run(parts,[],{LIST_EMPTY:'1'}); assert.equal(r.status,2); assert.match(r.stderr,/empty part/); assert.ok(r.calls.every(a=>a.includes('-list')))
  r=run(parts,[],{PART_FAIL:'1'}); assert.equal(r.status,7); assert.equal(r.calls.filter(a=>!a.includes('-list')).length,2, 'later calls run after a failed part; first failure wins')
  // UNRAVIS_CI_PARTS_JOBS runs parts side by side: every part still runs once, the first failure still wins, and cover or -json stay serial.
  const two={UNRAVIS_CI_PARTS_JOBS:'2'}, both=[...parts,'m/other@1/2','m/other@2/2']
  r=run(['m/a',...both,'m/desktop'],['-count=1'],two); assert.equal(r.status,0,r.stderr)
  const ran=r.calls.filter(a=>!a.includes('-list'))
  assert.equal(ran.length,6); assert.deepEqual(ran[0].slice(-1),['m/a']); assert.deepEqual(ran.at(-1).slice(-1),['m/desktop'])
  assert.deepEqual(ran.filter(a=>a.includes('-run')).map(a=>a.at(-1)+' '+a[a.indexOf('-run')+1]).sort(),
    ['m/other ^(ExampleX|TestA|TestC)$','m/other ^(FuzzY|TestB|TestD)$','m/split ^(ExampleX|TestA|TestC)$','m/split ^(FuzzY|TestB|TestD)$'])
  assert.match(r.stdout,/unchanged stdout/); assert.match(r.stdout,/unchanged stderr/)
  r=run(both,[],{...two,PART_FAIL:'1'}); assert.ok([7,9].includes(r.status)); assert.equal(r.calls.filter(a=>!a.includes('-list')).length,4)
  r=run(both,[],{...two,LIST_FAIL:'1'}); assert.equal(r.status,2)
  r=run(both,['-json'],two); assert.equal(r.status,0,r.stderr); assert.match(r.stderr,/unchanged stderr/)
  for(const packages of [['m/a',...parts],parts,['m/a']]) {
    const cover=path.join(dir,'out.cover'); r=run(packages,[`-coverprofile=${cover}`]); assert.equal(r.status,0,r.stderr)
    const lines=fs.readFileSync(cover,'utf8').trim().split('\n')
    assert.equal(lines.filter(l=>l.startsWith('mode:')).length,1)
    assert.equal(lines.length,1+packages.length)
  }
  // A very long package list runs in several calls that together hold every package once (a Windows command line is limited).
  const many = Array.from({length: 600}, (_, i) => `example.com/some/long/module/path/internal/package${String(i).padStart(4, '0')}`)
  r = run(many); assert.equal(r.status, 0, r.stderr)
  const manyCalls = r.calls.filter(a => !a.includes('-list'))
  assert.ok(manyCalls.length > 1, 'split into several calls')
  assert.deepEqual(manyCalls.flatMap(a => a.filter(x => x.startsWith('example.com/'))), many)
  assert.equal(run([]).status,2)
  assert.equal(run(parts,['-run','TestA']).status,2)
  assert.equal(run(['m/split@7/2']).status,2)
  const prefix=`'${helper.replaceAll("'", "'\"'\"'")}' exclusive desktop-first-instance --state 'path with spaces' --`
  r=run(['m/desktop',...parts,'m/a','m/desktop2'],['-count=1','-json'],{UNRAVIS_CI_EXCLUSIVE_CMD:prefix})
  assert.equal(r.status,0,r.stderr)
  const ordered=r.calls.filter(a=>!a.includes('-list'))
  assert.equal(ordered.length,4)
  assert.deepEqual(ordered[0].slice(-1),['m/a'])
  assert.deepEqual(ordered[3],['test','-count=1','-json','m/desktop','m/desktop2'])
  assert.deepEqual(JSON.parse(fs.readFileSync(lockLog,'utf8').trim()),['exclusive','desktop-first-instance','--state','path with spaces','--','go',...ordered[3]])
  r=run(['m/a'],[],{UNRAVIS_CI_EXCLUSIVE_CMD:prefix}); assert.equal(r.status,0); assert.equal(fs.readFileSync(lockLog,'utf8'),'')
  r=run(['m/desktop','m/a']); assert.equal(r.status,0); assert.equal(fs.readFileSync(lockLog,'utf8'),''); assert.deepEqual(r.calls.at(-1).slice(-1),['m/desktop'])
  r=run(['m/fail','m/desktop'],[],{UNRAVIS_CI_EXCLUSIVE_CMD:prefix,LOCK_BUSY:'1'})
  assert.equal(r.status,75); assert.match(r.stderr,/lock was not free in time/); assert.ok(!r.calls.some(a=>a.includes('m/desktop')))
  // --only: the two halves together run every package once, and only the desktop half takes the lock (BL-1257).
  const mixed=['m/desktop',...parts,'m/a','m/desktop2'], half=(o,p=mixed,x={})=>run(p,['-json'],{UNRAVIS_CI_EXCLUSIVE_CMD:prefix,...x},false,['--only',o])
  r=half('ordinary',mixed,{LOCK_BUSY:'1'}); assert.equal(r.status,0,r.stderr); assert.equal(fs.readFileSync(lockLog,'utf8'),'')
  assert.deepEqual(r.calls.filter(a=>!a.includes('-list')).map(a=>a.find(x=>x.startsWith('m/'))),['m/a','m/split','m/split'])
  r=half('desktop'); assert.equal(r.status,0,r.stderr); assert.deepEqual(r.calls,[['test','-json','m/desktop','m/desktop2']])
  assert.equal(fs.readFileSync(lockLog,'utf8').trim().split('\n').length,1)
  assert.equal(half('desktop',mixed,{LOCK_BUSY:'1'}).status,75)
  r=half('desktop',['m/a']); assert.equal(r.status,0); assert.deepEqual(r.calls,[]); assert.equal(fs.readFileSync(lockLog,'utf8'),'')
  r=half('ordinary',['m/desktop']); assert.equal(r.status,0); assert.deepEqual(r.calls,[])
  assert.equal(half('both').status,2)
  assert.equal(run(['m/desktop@1/2']).status,2,'desktop parts rejected before listing')
  const cover=path.join(dir,'desktop.cover')
  r=run(['m/desktop','m/a',...parts],[`-coverprofile=${cover}`],{UNRAVIS_CI_EXCLUSIVE_CMD:prefix})
  assert.equal(r.status,0,r.stderr); assert.equal(fs.readFileSync(cover,'utf8').trim().split('\n').length,5)
  console.log('go-test-run: ok')
} finally { fs.rmSync(dir,{recursive:true,force:true}) }
