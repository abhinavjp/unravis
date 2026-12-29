import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { bottleneck, developState, headline, hostedQueue, localChecks, machineLoad, stuckPulls, waitedSecs } from './headline.mjs';

const MIN = 60000, HOUR = 60 * MIN, now = Date.parse('2026-12-23T08:15:00Z');
const iso = (ms) => new Date(ms).toISOString();
const push = (workflowName, conclusion, ago, extra) => ({ workflowName, event: 'push', status: conclusion ? 'completed' : 'queued', conclusion, headSha: `${ago}`.padEnd(40, 'a'), createdAt: iso(now - ago), url: 'https://example.test/run', ...extra });

function factory(t) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), 'headline-'));
  t.after(() => fs.rmSync(base, { recursive: true, force: true }));
  const dir = path.join(base, 'factory');
  for (const name of ['gate-history', 'gate-logs', 'resource']) fs.mkdirSync(path.join(dir, name), { recursive: true });
  const gate = (ago, record, log) => {
    const at = iso(now - ago).replaceAll(':', '-');
    if (log !== undefined) fs.writeFileSync(path.join(dir, 'gate-logs', `${ago}-9.log`), log);
    fs.writeFileSync(path.join(dir, 'gate-history', `${at}-abc.json`), JSON.stringify({ verdict: 'pass', secs: 1000,
      steps: [{ id: '9', status: 'ok', secs: 800, logFile: `C:\\Users\\x\\gate-logs\\${ago}-9.log` }], ...record }));
  };
  const samples = (rows) => fs.writeFileSync(path.join(dir, 'resource', 'samples.csv'), `ts,cpu,freeRamGB,commitPct\n${rows.map(([ago, cpu, ram]) => `${iso(now - ago).slice(0, 19)},${cpu},${ram},60`).join('\n')}\n`);
  return { dir, slotFile: path.join(base, 'status.json'), gate, samples };
}

test('develop is broken from its first failed run, and cancelled or other runs do not count', () => {
  const runs = [push('Fast gate', 'cancelled', MIN), push('Fast gate', 'failure', HOUR), push('Fast gate', 'failure', 21 * HOUR), push('Fast gate', 'success', 22 * HOUR),
    push('CI', 'success', HOUR), push('CI', 'failure', MIN, { event: 'workflow_dispatch' })];
  const { state, broken } = developState(runs);
  assert.equal(state, 'broken');
  assert.deepEqual([broken.length, broken[0].name, now - broken[0].since, broken[0].atLeast], [1, 'Fast gate', 21 * HOUR, false]);
  assert.equal(developState([push('CI', 'failure', HOUR)]).broken[0].atLeast, true);
  assert.equal(developState([push('CI', 'success', HOUR), push('Fast gate', 'success', HOUR)]).state, 'green');
});

test('develop is unknown, not green, when a workflow gave no answer', () => {
  assert.equal(developState(null).state, 'unknown');
  assert.equal(developState([]).state, 'unknown');
  assert.equal(developState([push('Fast gate', 'success', HOUR), push('CI', '', MIN)]).state, 'unknown');
});

test('waiting time is the last running total of each lock, not their sum', () => {
  const log = ['exclusive: waiting for "desktop-first-instance", waited 30s so far (gives up at 45m0s): held by a.exe',
    'exclusive: waiting for "desktop-first-instance", waited 22m38s so far (gives up at 45m0s): held by b.exe',
    'heavy-slot: Go tests waits for one of 2 heavy slots on this PC, 60s so far', 'heavy-slot: Go tests waits for one of 2 heavy slots on this PC, 90s so far'].join('\n');
  assert.equal(waitedSecs(log), 22 * 60 + 38 + 90);
  assert.equal(waitedSecs('exclusive: waiting for "x", waited 1h2m3s so far'), 3723);
  assert.equal(waitedSecs('heavy-slot: Go tests waits for memory on this PC: 5.0 GB of memory is free and 8 GB is needed, 120s so far'), 120);
  assert.equal(waitedSecs('a test printed: waited 40s'), 0);
});

test('local checks count finished runs of the window, with failures by step', (t) => {
  const { dir, gate } = factory(t);
  gate(HOUR, {}, 'exclusive: waiting for "d", waited 10m0s so far');
  gate(2 * HOUR, { verdict: 'fail', failing: { step: '4' } });
  gate(10 * MIN, { verdict: 'running' });
  gate(5 * HOUR, {});
  const got = localChecks(dir, now);
  assert.deepEqual([got.runs, got.failed, got.longestWait, got.medianWait, got.waitShare], [2, 1, 600, 300, 0.3]);
  assert.deepEqual(got.steps, [['4', 1]]);
  assert.equal(localChecks(path.join(dir, 'missing'), now), null);
});

test('a branch that was only behind develop is counted apart from failed checks', (t) => {
  const { dir, slotFile, gate } = factory(t);
  const behind = { verdict: 'fail', secs: 30, failing: { step: '1', tail: ['== 1. branch is current with develop', 'FAIL: branch is 4 commit(s) behind origin/develop: merge or rebase it first'] } };
  gate(HOUR, {}); gate(50 * MIN, {}); gate(40 * MIN, {});
  for (const ago of [5, 6, 7, 8]) gate(ago * MIN, behind);
  const got = localChecks(dir, now);
  assert.deepEqual([got.runs, got.failed, got.behind, got.medianSecs, got.steps], [3, 0, 4, 1000, []]);
  const { bottleneck: neck, lines } = headline({ dir, slotFile, now, pulls: [], runs: null, escalation: null });
  assert.notEqual(neck.key, 'failures');
  assert.equal(lines.filter((l) => /behind develop: 4\./u.test(l.text)).length, 1);
  gate(9 * MIN, { verdict: 'fail', secs: 30, failing: { step: '1', tail: ['FAIL: git fetch failed'] } });
  assert.deepEqual([localChecks(dir, now).failed, localChecks(dir, now).behind], [1, 4]);
  // A full run goes on after step 1: a second failure is a real one, and it is named instead of step 1.
  gate(10 * MIN, { ...behind, steps: [{ id: '1', status: 'failed', secs: 3 }, { id: '2', status: 'ok', secs: 1 }, { id: '13', status: 'failed', secs: 20 }] });
  const both = localChecks(dir, now);
  assert.deepEqual([both.failed, both.behind, both.steps], [2, 4, [['1', 1], ['13', 1]]]);
});

test('PC load reads the guard\'s UTC times and ignores old samples', (t) => {
  const { dir, samples } = factory(t);
  assert.equal(machineLoad(dir, now), null);
  samples([[3 * HOUR, 100, 1], [10 * MIN, 20, 24], [5 * MIN, 40, 20]]);
  assert.deepEqual(machineLoad(dir, now), { cpu: 30, ram: 20 });
  samples([[3 * HOUR, 100, 1]]);
  assert.equal(machineLoad(dir, now), null);
});

test('stuck pull requests: red ones, and quiet ones that are not drafts', () => {
  const pull = (number, conclusion, ago, extra) => ({ number, baseRefName: 'develop', isDraft: false, updatedAt: iso(now - ago),
    statusCheckRollup: [{ name: 'fast-build', status: conclusion ? 'COMPLETED' : 'IN_PROGRESS', conclusion, completedAt: iso(now - ago) }], ...extra });
  assert.deepEqual(stuckPulls([pull(1, 'FAILURE', HOUR), pull(2, 'SUCCESS', 25 * HOUR), pull(3, 'SUCCESS', HOUR), pull(4, '', HOUR),
    pull(5, 'FAILURE', 25 * HOUR, { isDraft: true }), pull(6, 'FAILURE', HOUR, { baseRefName: 'master' })], now), { red: [1], conflict: [], ready: [], idle: [2] });
  assert.equal(stuckPulls(null, now), null);
  const sha = 'a'.repeat(40);
  const open = [pull(1, 'SUCCESS', 3 * HOUR, { mergeable: 'MERGEABLE', headRefOid: sha }), pull(2, 'SUCCESS', 3 * HOUR, { mergeable: 'MERGEABLE', headRefOid: sha }),
    pull(3, 'SUCCESS', 3 * HOUR, { mergeable: 'CONFLICTING', headRefOid: sha }), pull(4, 'SUCCESS', HOUR, { mergeable: 'MERGEABLE', headRefOid: sha }),
    pull(5, '', 3 * HOUR, { mergeable: 'MERGEABLE', headRefOid: sha }), pull(6, 'SUCCESS', 3 * HOUR, { mergeable: 'UNKNOWN', headRefOid: sha }),
    pull(7, 'FAILURE', 3 * HOUR, { mergeable: 'CONFLICTING', headRefOid: sha })];
  assert.deepEqual(stuckPulls(open, now, new Set([`2-${'a'.repeat(9)}`])), { red: [7], conflict: [3], ready: [1], idle: [] }, 'a registered one is being merged');
  assert.deepEqual(stuckPulls(open, now, null).ready, [], 'nothing is called unattended while the registrations cannot be read');
});

test('one bottleneck, in a fixed order, and never "none" while something could not be read', () => {
  const quiet = { develop: { state: 'green' }, packets: [], slot: { failed: false }, load: { cpu: 20, ram: 20 },
    checks: { runs: 4, failed: 0, medianWait: 0, waitShare: 0, longestWait: 0, steps: [] }, hosted: { count: 0, longestMs: 0 }, stuck: { red: [], idle: [] } };
  const key = (change) => bottleneck({ ...quiet, ...change }).key;
  assert.equal(key({}), 'none');
  const waiting = { checks: { ...quiet.checks, waitShare: 0.4, longestWait: 1500 } };
  assert.equal(key(waiting), 'queue');
  assert.equal(key({ checks: { ...waiting.checks, failed: 3, steps: [['4', 3]] } }), 'failures');
  assert.equal(key({ ...waiting, load: { cpu: 20, ram: 3 } }), 'pc');
  assert.equal(key({ ...waiting, slot: { failed: true, reason: 'x' } }), 'release');
  assert.equal(key({ ...waiting, packets: ['rc-1:gates'], develop: { state: 'broken' } }), 'develop');
  assert.equal(key({ hosted: { count: 2, longestMs: 20 * MIN } }), 'hosted');
  assert.equal(key({ stuck: { red: [1], idle: [] } }), 'red');
  for (const gone of [{ develop: { state: 'unknown' } }, { load: null }, { checks: null }, { stuck: null }, { packets: null }, { slot: null }, { hosted: null }]) assert.equal(key(gone), 'unknown', JSON.stringify(gone));
  assert.equal(hostedQueue(null, now), null);
  assert.deepEqual(hostedQueue([push('CI', '', 20 * MIN), push('CI', 'success', HOUR)], now), { count: 1, longestMs: 20 * MIN });
});

test('the section reads a failed slot without the crash text, and drops an old one', (t) => {
  const { dir, slotFile, gate, samples } = factory(t);
  gate(HOUR, {}); samples([[5 * MIN, 20, 24]]);
  const slot = (ago) => fs.writeFileSync(slotFile, JSON.stringify({ at: iso(now - ago), outcome: 'failed', reason: 'scope could not run: }  Node.js v22.23.5\nnote: more' }));
  const run = () => headline({ dir, slotFile, now, pulls: [], runs: [push('CI', 'success', HOUR), push('Fast gate', 'success', HOUR)], escalation: { generatedAt: iso(now), open: [] } });
  slot(HOUR);
  assert.equal(run().lines[0].text, 'Bottleneck: the last release slot failed: scope could not run');
  const stalled = headline({ dir, slotFile, now, pulls: [], runs: [], escalation: { generatedAt: iso(now), open: [
    { id: 'rcstall:age', class: 'release-stalled', evidence: ['cause class: approval-dependent', 'no release for 13 hours', 'last tag v0.1.0-rc.99'] }] } });
  assert.equal(stalled.bottleneck.text, 'a release step stopped: no release for 13 hours.');
  const person = headline({ dir, slotFile, now, pulls: [], runs: [], escalation: { generatedAt: iso(now), open: [{ id: 'release:0.1.0-rc.99', class: 'release-needs-person' }] } });
  assert.equal(person.bottleneck.text, 'a release step stopped: release:0.1.0-rc.99.');
  slot(4 * HOUR);
  assert.deepEqual([run().bottleneck.key, run().lines[0].label], ['unknown', 'unknown']);
});

test('a failed slot whose release went on is no bottleneck; once that release ended without a new slot, it is one again (BL-1305)', (t) => {
  const { dir, slotFile, gate, samples } = factory(t);
  gate(HOUR, {}); samples([[5 * MIN, 20, 24]]);
  const id = 'rc-0-1-0-rc-98-aaaaaaa', packet = path.join(dir, 'packets', id);
  fs.mkdirSync(packet, { recursive: true });
  fs.writeFileSync(path.join(packet, 'packet.json'), JSON.stringify({ id, rcCadence: { version: '0.1.0-rc.98', frozenAt: iso(now - 5 * HOUR) }, steps: [{ name: 'promote' }] }));
  fs.writeFileSync(slotFile, JSON.stringify({ at: iso(now - 2 * HOUR), outcome: 'failed', reason: `rc packet ${id} (0.1.0-rc.98) needs a person at step promote: x` }));
  const run = (progress) => {
    fs.writeFileSync(path.join(packet, 'progress.json'), JSON.stringify(progress));
    const r = headline({ dir, slotFile, now, pulls: [], runs: [push('CI', 'success', HOUR), push('Fast gate', 'success', HOUR)], escalation: { generatedAt: iso(now), open: [] } });
    return [r.bottleneck.key, r.lines.map((l) => l.text).join(' ')];
  };
  const history = [{ at: iso(now - HOUR), step: 'promote', text: 'continued' }];
  let [key, text] = run({ steps: { promote: { status: 'escalated' } }, history });
  assert.equal(key, 'release'); assert.match(text, /needs a person/u);
  [key, text] = run({ steps: { promote: { status: 'running' } }, history });
  assert.notEqual(key, 'release'); assert.match(text, /went on after that \(now at step promote \(running\)\)/u); assert.doesNotMatch(text, /needs a person/u);
  [key, text] = run({ steps: { promote: { status: 'escalated' } }, history, supersededAt: iso(now - HOUR) });
  assert.equal(key, 'release'); assert.match(text, /now superseded, but no slot has run since/u); assert.doesNotMatch(text, /needs a person/u);
});

test('a merge that was stopped or replaced does not count as somebody merging the pull request (BL-1305)', (t) => {
  const { dir, slotFile } = factory(t);
  const sha = 'b'.repeat(40), name = `pr-7-${sha.slice(0, 9)}`, packet = path.join(dir, 'packets', `merge-${name}`);
  fs.mkdirSync(path.join(dir, 'merge-when-green', name), { recursive: true }); fs.mkdirSync(packet, { recursive: true });
  const pulls = [{ number: 7, baseRefName: 'develop', isDraft: false, mergeable: 'MERGEABLE', headRefOid: sha, updatedAt: iso(now - 3 * HOUR),
    statusCheckRollup: [{ name: 'fast-build', status: 'COMPLETED', conclusion: 'SUCCESS', completedAt: iso(now - 3 * HOUR) }] }];
  const told = () => headline({ dir, slotFile, now, pulls, runs: null, escalation: null }).lines.some((l) => /nobody is merging: #7/u.test(l.text));
  assert.equal(told(), false);
  fs.writeFileSync(path.join(packet, 'progress.json'), JSON.stringify({ supersededAt: iso(now) }));
  assert.equal(told(), true);
  fs.rmSync(path.join(packet, 'progress.json')); fs.writeFileSync(path.join(packet, 'stop'), '');
  assert.equal(told(), true);
});
