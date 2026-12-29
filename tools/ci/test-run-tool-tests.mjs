import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { addedByHead, failureLines, parseList, root, runTests } from './run-tool-tests.mjs'
import { buildList } from './prepush-tool-list.mjs'

// Frozen from origin/develop's 53-command step; independent of shallow CI refs.
const original = [
  "node tools/ci/test-ci-lint-cache.mjs",
  "node tools/ci/test-fast-scope.mjs",
  "node tools/ci/test-impact.mjs",
  "node tools/ci/test-scope-audit.mjs",
  "node tools/ci/test-diff-cover.mjs",
  "node tools/ci/test-web-scope.mjs",
  "node tools/ci/test-compare.mjs",
  "node tools/ci/test-promote-dist.mjs",
  "node tools/ci/test-check-no-e2e-switch.mjs",
  "node tools/ci/test-check-hidden-windows.mjs",
  "node tools/ci/test-compare-e2e.mjs",
  "node tools/ci/test-backlog-ids.mjs",
  "node tools/factory/test-factory.mjs",
  "node tools/factory/test-profiles.mjs",
  "node tools/factory/watchdog/test-watchdog.mjs",
  "node tools/factory/matrix/test-matrix.mjs",
  "node tools/factory/matrix/check-matrix.mjs",
  "node tools/decisions/test-decisions.mjs",
  "node tools/decide/test/test-decide.mjs",
  "node tools/factory/evidence/test-evidence.mjs",
  "node tools/factory/test-routing.mjs",
  "node tools/factory/test-ledger-hub.mjs",
  "node tools/factory/test-auto-start.mjs",
  "node tools/factory/test-sync.mjs",
  "node tools/factory/test-queue.mjs",
  "node tools/factory/sweep/test-sweep.mjs",
  "node tools/factory/tasklog/test-tasklog.mjs",
  "node tools/factory/factory.mjs validate",
  "node tools/factory/factory.mjs ledger validate",
  "node tools/ci/test-backlog-reach.mjs",
  "node tools/ci/test-button-coverage.mjs",
  "node tools/ci/test-check-parity-answer.mjs",
  "node --test tools/prototypes/test-attest.mjs tools/ci/test-check-fidelity-attest.mjs tools/release/test-drift-gate.mjs",
  "node tools/ci/test-check-feature-groups.mjs",
  "node tools/ci/test-uiaudit-reach.mjs",
  "node tools/ci/test-whatsnew.mjs",
  "node tools/ci/test-trufflehog-allowlist.mjs",
  "node tools/ci/test-windows-risk.mjs",
  "node tools/ci/test-no-real-dialogs.mjs",
  "node tools/ci/test-ci-gating.mjs",
  "node tools/ci/test-job-timeouts.mjs",
  "node tools/ci/test-fast-gate-jobs.mjs",
  "node tools/ci/test-shard.mjs",
  "node tools/ci/test-desktop-packages.mjs",
  "node tools/ci/test-go-test-parts.mjs",
  "node tools/ci/test-go-test-run.mjs",
  "node tools/ci/test-ci-package.mjs",
  "node tools/ci/test-refresh-go-weights.mjs",
  "node tools/ci/test-go-test-timings.mjs",
  "node tools/ci/no-real-dialogs.mjs",
  "node tools/security/check-action-pins.mjs",
  "node tools/completeness/test-check.mjs",
  "node tools/completeness/test-report.mjs",
  "node tools/completeness/hooks/test-hooks.mjs",
  "node tools/completeness/test-release-stage.mjs",
  "node tools/completeness/test-click-matrix.mjs"
]
const entries = parseList(fs.readFileSync(path.join(root, 'tools/ci/tool-tests.txt'), 'utf8'))
// The manifest may grow: every original entry stays, in order; new packets append one line each; no entry is doubled.
const commands = entries.map(e => e.command)
assert.deepEqual(commands.slice(0, original.length + 1), [...original, 'node tools/ci/test-run-tool-tests.mjs'])
assert.equal(new Set(commands).size, commands.length)
const workflow = fs.readFileSync(path.join(root, '.github/workflows/fast-gate.yml'), 'utf8').replaceAll('\r\n', '\n')
const step = workflow.split('      - name: Checks that always run (tests of the CI tools, action pins)')[1]?.split('\n      - name:')[0]
assert.equal(step?.trim(), 'run: |\n          set -euo pipefail\n          node tools/ci/run-tool-tests.mjs')

// Execute every manifest entry through a shell stub: none may be dropped or doubled.
const blocks = []
assert.equal(await runTests(entries.map(e => ({ ...e, command: `node() { printf '%s\\n' 'manifest-${e.index}'; }; ${e.command}` })), 3, block => blocks.push(block), false, false), 0)
for (const entry of entries) assert.equal(blocks.filter(b => b.split('\n').includes(`manifest-${entry.index}`)).length, 1)

// prepush step 4 builds its list from the manifest: weights and serial markers are kept, unknown commands run as they are, duplicates once
assert.equal(buildList(['tools/a.mjs', 'tools/b.mjs', 'tools/a.mjs'], ['node --test t.mjs', 'node tools/b.mjs'], '@12 serial node tools/a.mjs\n# c\n@7 node tools/c.mjs\n'),
  '@12 serial node tools/a.mjs\nnode tools/b.mjs\nnode --test t.mjs\n@7 node tools/c.mjs\n')
// "node X" and "node --test X" are the same tests; a command with more words is its own.
assert.equal(buildList(['tools/a.mjs'], [], '@4 serial node --test tools/a.mjs\nnode tools/a.mjs --check\n'), '@4 serial node tools/a.mjs\nnode tools/a.mjs --check\n')
{ // The gate's list leaves out nothing that GitHub's list has (BL-1319).
  const manifest = fs.readFileSync('tools/ci/tool-tests.txt', 'utf8')
  const plain = text => parseList(text).map(e => e.command.replace('node --test ', 'node '))
  const built = new Set(plain(buildList(['tools/ci/test-impact.mjs'], [], manifest)))
  assert.deepEqual(plain(manifest).filter(c => !built.has(c)), [])
}

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tool-tests-'))
try {
  const fixture = path.join(dir, 'fixture.mjs')
  const trace = path.join(dir, 'trace.jsonl')
  fs.writeFileSync(fixture, `import fs from 'node:fs';
const [trace, id, code] = process.argv.slice(2);
fs.appendFileSync(trace, JSON.stringify(['start', id]) + '\\n');
console.log('begin-' + id);
await new Promise(resolve => setTimeout(resolve, 150));
console.error('end-' + id);
fs.appendFileSync(trace, JSON.stringify(['end', id]) + '\\n');
process.exitCode = Number(code);
`)
  const quote = value => "'" + value.replaceAll("'", "'\\''") + "'"
  const command = (id, code = 0, traceFile = trace) => `node ${quote(fixture.replaceAll('\\', '/'))} ${quote(traceFile.replaceAll('\\', '/'))} ${id} ${code}`
  const list = path.join(dir, 'list.txt')
  fs.writeFileSync(list, `# comments and CRLF\r\n\r\n${command('a')}\r\n@20 ${command('b', 7)}\r\n@30 ${command('c')}\r\nserial ${command('solo')}\r\n${command('last')}\r\n`)
  const { LOCAL_CI_RUNNER: ignoredLocalCiRunner, ...defaultEnv } = process.env
  const run = (args = [], env = defaultEnv) => spawnSync(process.execPath, [path.join(root, 'tools/ci/run-tool-tests.mjs'), '--list', list, ...args], { cwd: dir, encoding: 'utf8', env })
  const result = run(['--jobs', '2'])
  assert.equal(result.status, 1, result.stderr)
  assert.match(result.stdout, /tool tests: 4 ok, 1 failed/)
  assert.match(result.stdout, /Failed commands:[\s\S]*b 7 \(exit 7/)
  const events = fs.readFileSync(trace, 'utf8').trim().split('\n').map(JSON.parse)
  assert.deepEqual(events.filter(e => e[0] === 'start').slice(0, 2).map(e => e[1]).sort(), ['b', 'c'])
  let active = new Set(), maximum = 0
  for (const [kind, id] of events) {
    if (kind === 'start') { if (id === 'solo' || active.has('solo')) assert.equal(active.size, 0); active.add(id); maximum = Math.max(maximum, active.size) }
    else active.delete(id)
  }
  assert.equal(maximum, 2)
  assert.equal(active.size, 0)
  for (const id of ['a', 'b', 'c', 'solo', 'last']) {
    assert.equal(events.filter(e => e[0] === 'start' && e[1] === id).length, 1)
    assert.equal(events.filter(e => e[0] === 'end' && e[1] === id).length, 1)
    assert.match(result.stdout, new RegExp(`begin-${id}\\r?\\nend-${id}\\r?\\n`))
  }
  const retryTrace = path.join(dir, 'retry-trace.jsonl')
  fs.writeFileSync(list, `${command('a', 0, retryTrace)}\n@20 ${command('b', 7, retryTrace)}\n@30 ${command('c', 0, retryTrace)}\nserial ${command('solo', 0, retryTrace)}\n${command('last', 0, retryTrace)}\n`)
  const retryFailure = run(['--jobs', '2'], { ...defaultEnv, LOCAL_CI_RUNNER: 'true' })
  const retryEvents = fs.readFileSync(retryTrace, 'utf8').trim().split('\n').map(JSON.parse)
  assert.equal(retryEvents.filter(e => e[0] === 'start' && e[1] === 'b').length, 3) // first try and two retries
  for (const id of ['a', 'c', 'solo', 'last']) assert.equal(retryEvents.filter(e => e[0] === 'start' && e[1] === id).length, 1)
  assert.equal(retryFailure.status, 1)
  assert.match(retryFailure.stdout, /tool tests: 4 ok, 1 failed/)
  assert.doesNotMatch(retryFailure.stdout, /\[flaky\]/)
  fs.writeFileSync(list, `node ${quote(path.join(dir, 'missing.mjs').replaceAll('\\', '/'))}\n${command('survivor')}\n`)
  const missing = run(['--jobs', '2'])
  assert.equal(missing.status, 1)
  assert.match(missing.stdout, /MODULE_NOT_FOUND/)
  assert.match(missing.stdout, /begin-survivor/)
  assert.match(missing.stdout, /tool tests: 1 ok, 1 failed/)
  // The local runner retries a failed command once, alone: a load-only failure passes, a real one fails again.
  const flaky = path.join(dir, 'flaky.mjs'), marker = path.join(dir, 'flaky.marker')
  fs.writeFileSync(flaky, `import fs from 'node:fs'; const m = process.argv[2]; if (fs.existsSync(m)) { console.log('second-try-ok'); process.exit(0) } fs.writeFileSync(m, '1'); console.log('first-try-fails'); process.exit(3)`)
  fs.writeFileSync(list, `node ${quote(flaky.replaceAll('\\', '/'))} ${quote(marker.replaceAll('\\', '/'))}\n${command('steady')}\n`)
  const retried = run(['--jobs', '2'], { ...process.env, LOCAL_CI_RUNNER: 'true' })
  assert.equal(retried.status, 0, retried.stdout)
  assert.match(retried.stdout, /\[retry\] .*flaky\.mjs/)
  assert.match(retried.stdout, /second-try-ok/)
  assert.match(retried.stdout, /tool tests: 2 ok, 0 failed/)
  assert.match(retried.stdout, /\[flaky\] .*flaky\.marker' failed, then passed on retry/) // a flake is named, never silent
  fs.rmSync(marker, { force: true })
  assert.equal(run(['--jobs', '2'], { ...process.env, LOCAL_CI_RUNNER: 'false' }).status, 1) // GitHub: no second chance
  fs.writeFileSync(list, `${command('always', 7)}\n`)
  const stillFails = run(['--jobs', '2'], { ...process.env, LOCAL_CI_RUNNER: 'true' })
  assert.equal(stillFails.status, 1)
  assert.match(stillFails.stdout, /tool tests: 0 ok, 1 failed/)
  // --quiet: passing commands print nothing, a failing one prints in full, the summary stays
  fs.writeFileSync(list, `${command('calm')}\n${command('loud', 5)}\n`)
  const quiet = run(['--jobs', '2', '--quiet'])
  assert.equal(quiet.status, 1)
  assert.doesNotMatch(quiet.stdout, /begin-calm/)
  assert.match(quiet.stdout, /begin-loud\r?\nend-loud/)
  assert.match(quiet.stdout, /tool tests: 1 ok, 1 failed/)
  assert.match(quiet.stdout, /slowest: /)
  // --quiet also says why each command failed, after the list: its last run, not the first output that happens to be there
  const why = quiet.stdout.slice(quiet.stdout.indexOf('Failed commands:'))
  assert.match(why, /Why .*loud.* failed \(its last run\):\r?\n {2}begin-loud\r?\n {2}end-loud/)
  const tap = ['TAP version 13', '# Subtest: outer', '    # Subtest: fine', '    ok 1 - fine', '      ---', '      duration_ms: 1', '      ...',
    '    # Subtest: broken', '    not ok 2 - broken', '      ---', "      error: 'took too long'", '      ...', '    ok 3 - later', '    1..3',
    'not ok 1 - outer', '  ---', "  error: '1 subtest failed'", '  ...', '# fail 1']
  assert.deepEqual(failureLines(tap.join('\r\n')), ['    not ok 2 - broken', '      ---', "      error: 'took too long'"])
  assert.deepEqual(failureLines('a\nb\nc\n', 2), ['b', 'c'])
  // --retry-failed is the flag form of LOCAL_CI_RUNNER, so prepush need not put that variable into every child's environment
  fs.writeFileSync(list, `node ${quote(flaky.replaceAll('\\', '/'))} ${quote(marker.replaceAll('\\', '/'))}\n`)
  fs.rmSync(marker, { force: true })
  assert.equal(run(['--jobs', '1', '--retry-failed'], { ...process.env, LOCAL_CI_RUNNER: 'false' }).status, 0)
  fs.writeFileSync(list, `${command('polite')}\n`)
  assert.equal(run(['--jobs', '2', '--nice']).status, 0) // priority is best effort, never a failure
  for (const n of ['0', '-1', '1.5', 'nope']) assert.equal(run(['--jobs', n]).status, 1)
  // --limit: a command that hangs, with a child of its own holding the output open, is stopped and named; the others still run.
  const hang = path.join(dir, 'hang.mjs')
  const hangChild = path.join(dir, 'hang-child.txt')
  fs.writeFileSync(hang, `import { spawn } from 'node:child_process'; import { writeFileSync } from 'node:fs'; const c = spawn(process.execPath, ['-e', 'setTimeout(() => {}, 60000)'], { stdio: 'inherit' }); writeFileSync(${JSON.stringify(hangChild)}, String(c.pid)); console.log('hang-began'); setTimeout(() => {}, 60000)`)
  fs.writeFileSync(list, `node ${quote(hang.replaceAll('\\', '/'))}\n${command('beside')}\n`)
  const hangStart = Date.now()
  const hung = run(['--jobs', '1', '--limit', '5'], { ...process.env, LOCAL_CI_RUNNER: 'false' })
  assert.equal(hung.status, 1, hung.stdout)
  assert.ok(Date.now() - hangStart < 40_000, 'a hung command must not be waited for')
  assert.match(hung.stdout, /\[FAILED\] .*hang\.mjs/)
  assert.match(hung.stdout, /hang-began[\s\S]*stopped after 5 s/)
  assert.match(hung.stdout, /still running at the limit:[\s\S]*hang\.mjs/, 'the processes of the hung command are named')
  assert.match(hung.stdout, /tool tests: 1 ok, 1 failed/)
  const childPid = Number(fs.readFileSync(hangChild, 'utf8'))
  assert.ok(childPid > 0)
  const childAlive = () => { try { process.kill(childPid, 0); return true } catch { return false } }
  for (let i = 0; i < 50 && childAlive(); i++) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 100)
  assert.equal(childAlive(), false, 'the child of a stopped command is stopped too')
  const stuck = run(['--jobs', '1', '--limit', '2', '--retry-failed'], { ...process.env, LOCAL_CI_RUNNER: 'true' })
  assert.equal(stuck.status, 1, stuck.stdout)
  assert.doesNotMatch(stuck.stdout, /\[retry\]/, 'a command stopped at the limit is not run again')
  for (const n of ['0', '-1', '1.5', 'nope']) assert.equal(run(['--limit', n]).status, 1)
  fs.writeFileSync(list, `${command('success')}\n`)
  for (const local of ['true', 'false']) assert.equal(run([], { ...process.env, LOCAL_CI_RUNNER: local }).status, 0)
} finally {
  fs.rmSync(dir, { recursive: true, force: true })
}
// A pull request's own new lines, when the list was read from its base: added, never removed, and only test files outside tools/ci.
{
  const base = parseList('node tools/a/test-old.mjs\n')
  const head = ['node tools/a/test-old.mjs', '@3 node --test tools/a/test-new.mjs', 'node tools/ci/test-new.mjs', 'node tools/a/../ci/test-x.mjs', 'node tools/a/test-y.mjs; curl x', 'echo hi'].join('\r\n')
  assert.deepEqual(addedByHead(base, head).map(e => [e.command, e.weight, e.index]), [['node --test tools/a/test-new.mjs', 3, 1]])
  assert.deepEqual(addedByHead(base, ''), [])
}
console.log('run-tool-tests: ok (manifest preservation, exactly once, pool, hints, serial, output, failures, missing script)')
