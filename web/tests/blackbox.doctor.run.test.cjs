const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The store behind "Check this PC": the flow of a check, a re-check, a change (Windows approval, answer, result) and every ending. Fake api, fake timers.
const apiMod = { NO_SESSION_MESSAGE: 'x', forgetSession: () => {}, readSessionToken: () => 'tok' };
const C = loadTypeScript('src/lib/blackboxDoctorCollections.ts', { './copy/blackboxDoctorCopy': loadTypeScript('src/lib/copy/blackboxDoctorCopy.ts') });
const D = loadTypeScript('src/lib/blackboxDoctor.ts', { './api': apiMod, './blackboxDoctorCollections': C });
const R = loadTypeScript('src/lib/blackboxDoctorRun.svelte.ts', { './blackboxDoctor': D });

const chk = (id, state, reason = '', say = '', fix = []) => ({ id, state, reason, say, fix });
const ALL = ['elevation', 'host-service', 'recording', 'settings', 'sql-service', 'sql-reader', 'sql-port', 'sql-install-record', 'mongo', 'redis', 'program-folder-rights', 'leftovers'];
const healthy = () => ALL.map((id) => id === 'elevation' ? chk(id, 'warn', 'not-elevated', 'x')
  : ['sql-service', 'sql-reader', 'sql-port'].includes(id) ? chk(id, 'skipped', 'not-configured', 'x')
  : ['sql-install-record', 'program-folder-rights'].includes(id) ? chk(id, 'skipped', 'needs-admin', 'x') : chk(id, 'ok'));
const over = (...o) => healthy().map((c) => o.find((x) => x.id === c.id) ?? c);
const stopped = () => over(chk('host-service', 'fail', 'stopped', 'stopped', ['Run as administrator: unravis-blackbox start']), chk('recording', 'fail', 'late', 'late', ['Run as administrator: unravis-blackbox start']));
const rep = (checks, extra = {}) => ({ supported: true, at: 'now', checks, ...extra });
const partialOf = (checks, only) => rep(checks, { partial: true, only });
const END = (outcome, extra = {}) => ({ outcome, reason: '', say: '', next: '', manual: [], verify: [], ...extra });

function fakeTimers() {
  let now = 0, id = 0;
  const timers = new Map();
  return {
    get now() { return now; },
    setTimer(fn, ms) { const h = ++id; timers.set(h, { fn, at: now + ms }); return h; },
    clearTimer(h) { timers.delete(h); },
    get pending() { return timers.size; },
    async advance(ms) {
      const to = now + ms;
      for (;;) {
        const due = [...timers.entries()].filter(([, t]) => t.at <= to).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        now = due[1].at; timers.delete(due[0]); due[1].fn();
        for (let i = 0; i < 8; i++) await Promise.resolve();
      }
      now = to;
      for (let i = 0; i < 8; i++) await Promise.resolve();
    }
  };
}

/** The store with a scripted api. `script.report` is a queue of answers (a report, or an Error); `script.fix` a queue of ends. */
function make(script = {}) {
  const t = fakeTimers();
  const log = { reports: [], fixes: [], ports: 0, full: 0, visible: true, typing: false };
  const take = (q, fallback) => (q && q.length ? q.shift() : fallback);
  const api = {
    async report(ask) { log.reports.push(ask); const a = take(script.report, rep(healthy())); if (typeof a === 'function') return a(ask); if (a instanceof Error) throw a; return a; },
    async fixes() { return script.fixes ?? [{ action: 'start-recorder', title: 'Start the Blackbox recorder', consent: 'Unravis will ask Windows ...', needsPort: false, manual: ['unravis-blackbox start'] }]; },
    async sqlPort() { log.ports++; const a = take(script.port, { candidates: [], found: false, say: 'Could not read' }); if (a instanceof Error) throw a; return a; },
    async runFix(action, port) { log.fixes.push({ action, port }); const a = take(script.fix, END('done')); return typeof a === 'function' ? a() : a; },
    async fullCheck() { log.full++; return take(script.full, { kind: 'not-built' }); },
    async bundle() { log.bundles = (log.bundles ?? 0) + 1; const a = take(script.bundle, { kind: 'saved', path: 'C:\\b\\bundle-2h-0905.zip', zipBytes: 10, files: 6 }); return typeof a === 'function' ? a() : a; }
  };
  const store = R.createDoctorRun({ api, now: () => t.now, setTimer: t.setTimer, clearTimer: t.clearTimer, visible: () => log.visible, typing: () => log.typing });
  return { store, state: store.state, t, log };
}
const failure = (kind, status = 0, message = '') => new D.DoctorFailure(kind, status, '', message);
const flush = async () => { for (let i = 0; i < 10; i++) await Promise.resolve(); };

test('opening runs one full check, shows the result, and starts the 10 s re-check while something is wrong', async () => {
  const { store, state, t, log } = make({ report: [rep(stopped())] });
  await store.open('status');
  assert.equal(state.phase, 'result');
  assert.deepEqual(log.reports, [{}]);
  assert.equal(state.count, 1);
  assert.equal(t.pending, 1);
  assert.equal(state.fixes.length, 1);
});

test('a healthy PC is settled: no re-check is ever scheduled', async () => {
  const { store, t, log } = make({ report: [rep(healthy())] });
  await store.open();
  assert.equal(t.pending, 0);
  await t.advance(60_000);
  assert.equal(log.reports.length, 1);
});

test('the quiet re-check asks only for the checks that can change, merges them, and ticks the list without a press', async () => {
  const { store, state, t, log } = make({ report: [rep(stopped()), partialOf([chk('host-service', 'ok'), chk('recording', 'ok')], ['host-service', 'recording'])] });
  await store.open();
  await t.advance(10_000);
  assert.deepEqual(log.reports[1], { quiet: true, only: ['host-service', 'recording'] });
  assert.equal(state.report.checks.length, 12);
  assert.equal(state.report.checks.find((c) => c.id === 'host-service').state, 'ok');
  assert.deepEqual(state.fixed, ['Recorder service', 'Recording']);
  assert.equal(t.pending, 0, 'settled: the loop stopped');
  assert.equal(state.count, 2, 'every pass is numbered, the quiet ones too, as the approved prototype does ("check 2" after a change)');
});

test('the automatic re-check is never elevated and never presses the full check, even with skipped checks on screen', async () => {
  const skipped = () => rep(stopped().map((c) => c.id === 'leftovers' || c.id === 'program-folder-rights' ? chk(c.id, 'skipped', 'needs-admin', 'Needs administrator rights.') : c));
  const { store, t, log } = make({ report: [skipped(), skipped(), skipped(), skipped()] });
  await store.open();
  await t.advance(10_000);
  await t.advance(10_000);
  await t.advance(10_000);
  assert.equal(log.full, 0, 'only the person presses the full check');
  assert.ok(log.reports.slice(1).every((r) => r.quiet === true), 'every automatic pass is the quiet, un-elevated one');
});

test('a change: Windows is asked, the answer is read, the checks it moves are asked at once, and the step ticks with no press', async () => {
  const { store, state, log } = make({ report: [rep(stopped()), partialOf([chk('host-service', 'ok'), chk('recording', 'ok')])], fix: [END('done', { verify: [{ id: 'host-service', state: 'ok' }] })] });
  await store.open();
  const step = D.stepsFor(state.report.checks.find((c) => c.id === 'host-service'))[0];
  let waiting;
  const run = store.runStep(step);
  waiting = state.fixing;
  assert.equal(waiting.key, 'host-service:0');
  assert.equal(waiting.action, 'start-recorder');
  await run;
  assert.deepEqual(log.fixes, [{ action: 'start-recorder', port: undefined }]);
  assert.equal(state.fixing, undefined);
  assert.equal(state.ends['host-service:0']?.outcome ?? 'done', 'done');
  assert.deepEqual(log.reports[1].only, ['host-service', 'recording']);
  assert.equal(state.verifying, undefined);
  assert.equal(D.analyse(state.report.checks).bad.length, 0);
  assert.equal(state.phase, 'result');
});

test('only one change at a time; a second press while Windows is asked does nothing', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const { store, state, log } = make({ report: [rep(stopped()), rep(stopped())], fix: [() => gate.then(() => END('cancelled'))] });
  await store.open();
  const step = D.stepsFor(state.report.checks[1])[0];
  const first = store.runStep(step);
  await flush();
  await store.runStep(step);
  assert.equal(log.fixes.length, 1);
  release();
  await first;
});

test('every ending is kept for its step with the recorder\'s words; a change that did not happen is not re-checked', async () => {
  for (const outcome of ['cancelled', 'not-permitted', 'refused', 'busy']) {
    const { store, state, log } = make({ report: [rep(stopped())], fix: [END(outcome, { say: 'Say ' + outcome })] });
    await store.open();
    await store.runStep(D.stepsFor(state.report.checks[1])[0]);
    assert.equal(state.ends['host-service:0'].outcome, outcome);
    assert.equal(state.ends['host-service:0'].say, 'Say ' + outcome);
    assert.equal(log.reports.length, 1, outcome + ': nothing ran, so nothing to read');
    assert.equal(state.fixing, undefined);
  }
});

test('failed, timed out and partial endings are re-checked at once so the screen shows the truth; partial names what ran', async () => {
  for (const outcome of ['failed', 'timed-out', 'partial']) {
    const { store, state, log } = make({ report: [rep(stopped()), partialOf([chk('host-service', 'fail', 'stopped', 's', ['Run as administrator: unravis-blackbox start']), chk('recording', 'fail', 'late', 'l', [])])], fix: [END(outcome, { say: outcome + ' say' })] });
    await store.open();
    await store.runStep(D.stepsFor(state.report.checks[1])[0]);
    assert.equal(state.ends['host-service:0'].outcome, outcome);
    assert.equal(log.reports.length, 2, outcome);
    assert.equal(state.partialWhat, outcome === 'partial' ? 'Start the recorder' : '');
  }
});

test('the busy answer (409) is shown as busy, nothing is read, and a retry works once the other change ended', async () => {
  const { store, state, log } = make({ report: [rep(stopped()), partialOf([chk('host-service', 'ok'), chk('recording', 'ok')])], fix: [END('busy'), END('done')] });
  await store.open();
  const step = D.stepsFor(state.report.checks[1])[0];
  await store.runStep(step);
  assert.equal(state.ends[step.key].outcome, 'busy');
  await store.runStep(step);
  assert.equal(state.ends[step.key]?.outcome ?? 'done', 'done');
  assert.equal(log.fixes.length, 2);
  assert.equal(D.analyse(state.report.checks).bad.length, 0);
});

test('cancel stops waiting at once; the change is not undone, and its late answer replaces the note and is read', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const { store, state, log } = make({ report: [rep(stopped()), partialOf([chk('host-service', 'ok'), chk('recording', 'ok')])], fix: [() => gate.then(() => END('done'))] });
  await store.open();
  const step = D.stepsFor(state.report.checks[1])[0];
  const run = store.runStep(step);
  await flush();
  store.cancelWait();
  assert.equal(state.fixing, undefined);
  assert.equal(state.ends[step.key].outcome, 'stopped');
  assert.equal(log.reports.length, 1);
  release();
  await run;
  assert.equal(state.ends[step.key]?.outcome ?? 'done', 'done', 'the note of the stopped wait is gone');
  assert.equal(log.reports.length, 2, 'the late answer is read');
});

test('closing the screen while a change runs does not lose it: the answer still lands and the result is read', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const { store, state, log, t } = make({ report: [rep(stopped()), partialOf([chk('host-service', 'ok'), chk('recording', 'ok')])], fix: [() => gate.then(() => END('done'))] });
  await store.open();
  const run = store.runStep(D.stepsFor(state.report.checks[1])[0]);
  await flush();
  store.close();
  assert.equal(state.open, false);
  assert.ok(state.fixing, 'still waiting for Windows');
  release();
  await run;
  assert.equal(log.reports.length, 2);
  assert.equal(t.pending, 0, 'no loop is left running on a closed screen');
});

test('a second change that starts after a cancel is not confused with the first one\'s late answer', async () => {
  const gates = [];
  const mk = () => { let r; const p = new Promise((x) => { r = x; }); gates.push(r); return p; };
  const { store, state } = make({ report: [rep(stopped()), rep(stopped()), rep(stopped())], fix: [() => mk().then(() => END('done')), () => mk().then(() => END('cancelled'))] });
  await store.open();
  const step = D.stepsFor(state.report.checks[1])[0];
  const first = store.runStep(step);
  await flush();
  store.cancelWait();
  const second = store.runStep(step);
  await flush();
  assert.ok(state.fixing);
  gates[0]();
  await first;
  assert.ok(state.fixing, 'the first answer did not end the second wait');
  gates[1]();
  await second;
  assert.equal(state.fixing, undefined);
});

test('the SQL port is sent only as a valid number', async () => {
  const { store, state, log } = make({ report: [rep(over(chk('sql-service', 'ok'), chk('sql-reader', 'ok'), chk('sql-port', 'fail', 'port-not-set', 'p', ['Run as administrator: unravis-blackbox config set probe.port <x>']))), rep(healthy())], fix: [END('done')] });
  await store.open();
  const step = D.stepsFor(state.report.checks.find((c) => c.id === 'sql-port'))[0];
  await store.runStep(step, 70000);
  await store.runStep(step, undefined);
  assert.equal(log.fixes.length, 0);
  await store.runStep(step, 1655);
  assert.deepEqual(log.fixes, [{ action: 'set-sql-port', port: 1655 }]);
});

test('the port box: prefilled from what was read, empty with the recorder\'s sentence when nothing was found, never overwritten once typed', async () => {
  const found = make({ port: [{ candidates: [{ instance: 'x', port: 1655, source: 'registry', listening: true, dynamic: false }], found: true, say: 'Found' }] });
  await found.store.readPort();
  assert.equal(found.state.port.value, '1655');
  await found.store.readPort();
  assert.equal(found.log.ports, 1, 'read once, not on every render');
  found.store.setPort('14a33');
  assert.equal(found.state.port.value, '1433');
  found.store.usePortFound();
  assert.equal(found.state.port.value, '1655');
  const none = make({ port: [{ candidates: [], found: false, say: 'Could not read the SQL Server port from this PC. Type the port number.' }] });
  await none.store.readPort();
  assert.equal(none.state.port.value, '');
  assert.match(none.state.port.say, /Could not read/);
  const typed = make({ port: [{ candidates: [{ instance: 'x', port: 1433, source: 'r', listening: true, dynamic: false }], found: true, say: '' }] });
  typed.store.setPort('1655');
  await typed.store.readPort();
  assert.equal(typed.state.port.value, '1655');
  const limited = make({ port: [failure('rate', 429)] });
  await limited.store.readPort();
  assert.equal(limited.state.port.phase, 'done');
  assert.equal(limited.state.port.value, '');
});

test('the check itself failing is its own screen with its own words, and a retry recovers', async () => {
  for (const kind of ['unavailable', 'unsupported', 'blocked', 'timeout', 'unreadable', 'rate', 'network']) {
    const { store, state } = make({ report: [failure(kind, 500, kind === 'unsupported' ? 'The Blackbox on this PC is too old to run the doctor.' : '')] });
    await store.open();
    assert.equal(state.phase, 'failed', kind);
    assert.equal(state.err.kind, kind);
    assert.equal(state.report, undefined, 'nothing was checked: no result is invented');
  }
  const { store, state } = make({ report: [failure('network'), rep(stopped())] });
  await store.open();
  assert.equal(state.phase, 'failed');
  await store.checkNow();
  assert.equal(state.phase, 'result');
  assert.equal(state.err, undefined);
});

test('a re-check that fails keeps the list and says so quietly; a refusal (429) backs off and says so', async () => {
  const { store, state, t, log } = make({ report: [rep(stopped()), failure('rate', 429), failure('network'), partialOf([chk('host-service', 'ok'), chk('recording', 'ok')])] });
  await store.open();
  await t.advance(10_000);
  assert.equal(state.phase, 'result');
  assert.equal(state.backoff, true);
  assert.match(state.note, /Too many checks in a minute/);
  assert.equal(state.report.checks.length, 12);
  await t.advance(29_999);
  assert.equal(log.reports.length, 2);
  await t.advance(1);
  assert.equal(log.reports.length, 3);
  assert.match(state.note, /Could not re-check just now/);
  assert.equal(state.backoff, false);
  await t.advance(39_999);
  assert.equal(log.reports.length, 3, 'two failures in a row: 40 s');
  await t.advance(1);
  assert.equal(log.reports.length, 4);
  assert.equal(state.note, '');
});

test('the re-check waits while the tab is hidden, while a change runs and while the person types', async () => {
  const { store, state, t, log } = make({ report: [rep(stopped()), rep(stopped())] });
  await store.open();
  log.typing = true;
  await t.advance(10_000);
  assert.equal(log.reports.length, 1);
  log.typing = false;
  log.visible = false;
  await t.advance(5_000);
  assert.equal(log.reports.length, 1);
  log.visible = true;
  store.visibility();
  await t.advance(10_000);
  assert.equal(log.reports.length, 2);
  assert.equal(state.phase, 'result');
});

test('closing stops the re-check and a check that is running; reopening within 2 minutes shows the same result without asking', async () => {
  const { store, state, t, log } = make({ report: [rep(stopped())] });
  await store.open();
  store.close();
  assert.equal(t.pending, 0);
  await t.advance(60_000);
  assert.equal(log.reports.length, 1);
  await t.advance(30_000);
  await store.open();
  assert.equal(log.reports.length, 1, 'fresh result is shown as it is');
  assert.equal(t.pending, 1, 'and the re-check starts again');
  store.close();
  await t.advance(120_000);
  await store.open();
  assert.equal(log.reports.length, 2, 'an old result is checked again');
  assert.equal(state.phase, 'result');
});

test('Check now runs a full pass (no quiet, no only) and numbers it; three of the same finding are counted', async () => {
  const { store, state, log } = make({ report: [rep(stopped()), rep(stopped()), rep(stopped())] });
  await store.open();
  await store.checkNow();
  await store.checkNow();
  assert.deepEqual(log.reports, [{}, {}, {}]);
  assert.equal(state.count, 3);
  assert.equal(state.repeats, 2);
});

test('the full check not built here: the button falls back to the copy command and says so; nothing else changes', async () => {
  const { store, state, log } = make({ report: [rep(healthy())], full: [{ kind: 'not-built' }] });
  await store.open();
  assert.equal(state.fullCheck, 'unknown');
  await store.fullCheck();
  assert.equal(state.fullCheck, 'no');
  assert.equal(state.fixing, undefined);
  assert.equal(log.full, 1);
  assert.equal(D.analyse(state.report.checks).admin.length, 2);
});

test('the full check answered: the skipped checks get results, which stay through the quiet re-checks', async () => {
  const elevated = rep(ALL.map((id) => id === 'program-folder-rights' ? chk(id, 'warn', 'named-account-can-write', 'An extra account can change files.') : id.startsWith('sql-') && id !== 'sql-install-record' ? chk(id, 'skipped', 'not-configured', 'x') : chk(id, 'ok')));
  const { store, state, log } = make({ report: [rep(healthy())], full: [{ kind: 'report', report: elevated }] });
  await store.open();
  await store.fullCheck();
  assert.equal(state.fullCheck, 'yes');
  assert.equal(D.analyse(state.report.checks).admin.length, 0);
  assert.equal(D.analyse(state.report.checks).warn.length, 1);
  await store.checkNow();
  assert.equal(D.analyse(state.report.checks).admin.length, 0, 'a normal pass does not erase what the approved one found');
  assert.equal(log.full, 1);
});

test('the full check refused by Windows: the ending is kept with its words; pressing again asks again', async () => {
  const { store, state, log } = make({ report: [rep(healthy())], full: [{ kind: 'end', end: END('cancelled', { say: 'You did not approve it.' }) }, { kind: 'not-built' }] });
  await store.open();
  await store.fullCheck();
  assert.equal(state.ends.fullcheck.outcome, 'cancelled');
  assert.equal(state.fullCheck, 'unknown');
  await store.fullCheck();
  assert.equal(log.full, 2);
  assert.equal(state.ends.fullcheck, undefined);
  assert.equal(state.fullCheck, 'no');
});

test('the change that adds the SQL service asks the reader and the install record too, and forgets the old administrator answer for the record', async () => {
  const missing = over(chk('sql-service', 'fail', 'not-installed', 'x', ['Run as administrator: unravis-blackbox install-sql']), chk('sql-reader', 'skipped', 'not-installed', 'x'), chk('sql-port', 'skipped', 'not-configured', 'x'));
  const { store, state, log } = make({ report: [rep(missing), partialOf([chk('sql-service', 'fail', 'stopped', 's'), chk('sql-reader', 'skipped', 'stopped', 'r'), chk('sql-install-record', 'skipped', 'needs-admin', 'a')])], fix: [END('done')] });
  await store.open();
  const step = D.stepsFor(state.report.checks.find((c) => c.id === 'sql-service'))[0];
  assert.equal(step.action, 'install-sql');
  await store.runStep(step);
  assert.deepEqual(log.reports[1].only, ['sql-service', 'sql-reader', 'sql-install-record']);
});

test('the grant note: I ran it, then the reader still refusing reopens the step', async () => {
  const refused = over(chk('sql-service', 'ok'), chk('sql-reader', 'fail', 'login', 'x', ['Run the grant in SQL Server Management Studio']), chk('sql-port', 'ok'));
  const { store, state } = make({ report: [rep(refused)] });
  await store.open();
  store.ackGrant(true);
  assert.equal(state.sql.ack, true);
  const plan = D.sqlPlan(D.analyse(state.report.checks), state.sql);
  assert.equal(plan.steps.find((s) => s.key === 'sql:grant').refused, true);
  store.ackGrant(false);
  assert.equal(state.sql.ack, false);
});

test('reset forgets everything (a new session)', async () => {
  const { store, state, t } = make({ report: [rep(stopped())] });
  await store.open();
  store.reset();
  assert.equal(state.report, undefined);
  assert.equal(state.phase, 'none');
  assert.equal(t.pending, 0);
});

test('a fix that changes the failure reason of the same check clears the earlier done result for that key', async () => {
  const disabled = over(chk('host-service', 'fail', 'start-disabled', 'disabled', ['Run as administrator: sc.exe config UnravisBlackbox start= auto']));
  const afterRepair = partialOf([chk('host-service', 'fail', 'stopped', 'stopped', ['Run as administrator: unravis-blackbox start'])], ['host-service']);
  const { store, state } = make({ report: [rep(disabled), afterRepair], fix: [END('done')] });
  await store.open();
  const step = D.stepsFor(state.report.checks.find((c) => c.id === 'host-service'))[0];
  assert.equal(step.key, 'host-service:0');
  await store.runStep(step);
  assert.equal(state.ends['host-service:0'], undefined);
  assert.equal(state.report.checks.find((c) => c.id === 'host-service').reason, 'stopped');
});

test('a cancelled fix restarts the quiet re-check loop when the result is still unsettled', async () => {
  const { store, state, t } = make({ report: [rep(stopped())], fix: [END('cancelled')] });
  await store.open();
  assert.equal(t.pending, 1);
  const step = D.stepsFor(state.report.checks.find((c) => c.id === 'host-service'))[0];
  await store.runStep(step);
  assert.equal(state.ends['host-service:0'].outcome, 'cancelled');
  assert.equal(t.pending, 1, 'the quiet re-check loop is running again');
});

test('cancelWait restarts the quiet re-check loop when the result is still unsettled', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const { store, state, t } = make({ report: [rep(stopped())], fix: [() => gate.then(() => END('cancelled'))] });
  await store.open();
  const step = D.stepsFor(state.report.checks.find((c) => c.id === 'host-service'))[0];
  const run = store.runStep(step);
  await flush();
  assert.equal(t.pending, 0, 'loop stopped while waiting');
  store.cancelWait();
  assert.equal(t.pending, 1, 'loop restarted after cancelling wait');
  release();
  await run;
});

test('after a quiet re-check changed something, the collection list is asked again whole, never left showing the old trouble', async () => {
  const gone = { class: 'host', group: 'events', state: 'stale_or_failed', reason: 'recorder-down', say: 's', fix: [] };
  const back = { ...gone, state: 'observed', reason: 'recording' };
  const { store, state, t, log } = make({ report: [{ ...rep(stopped()), collections: [gone] }, partialOf([chk('host-service', 'ok'), chk('recording', 'ok')], ['host-service', 'recording']), { ...rep(healthy()), collections: [back] }] });
  await store.open();
  await t.advance(10_000);
  await flush();
  assert.equal(log.reports.length, 3);
  assert.deepEqual(log.reports[2], {});
  assert.deepEqual(state.report.collections, [back]);
});

test('BL-AUD-086: a change that ran after the screen closed is said in the panel until the check opens again; one that did not run is not', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const { store, state } = make({ report: [rep(stopped()), rep(stopped()), rep(stopped())], fix: [() => gate.then(() => END('done'))] });
  await store.open();
  const run = store.runStep(D.stepsFor(state.report.checks[1])[0]);
  await flush();
  store.close();
  assert.equal(state.ranClosed, false, 'nothing is said while the change still runs');
  release();
  await run;
  assert.equal(state.ranClosed, true, 'the panel says the command ran');
  await store.open();
  assert.equal(state.ranClosed, false, 'opening the check again ends the notice');
  for (const outcome of ['cancelled', 'not-permitted', 'failed']) {
    const m = make({ report: [rep(stopped()), rep(stopped())], fix: [END(outcome)] });
    await m.store.open();
    const p = m.store.runStep(D.stepsFor(m.state.report.checks[1])[0]);
    m.store.close();
    await p;
    assert.equal(m.state.ranClosed, false, outcome + ' did not run');
  }
});

test('the support bundle: saved shows where the zip is; a refusal keeps its ending; pressing again asks again; opening again starts clean', async () => {
  const { store, state, log } = make({ report: [rep(stopped())], bundle: [{ kind: 'end', end: END('cancelled', { say: 'You did not approve it.' }) }, { kind: 'saved', path: 'C:\\b\\bundle-2h-0905.zip', zipBytes: 10, files: 6 }] });
  await store.open();
  await store.saveBundle();
  assert.equal(state.ends.bundle.outcome, 'cancelled');
  assert.equal(state.bundle, undefined);
  assert.equal(state.fixing, undefined);
  await store.saveBundle();
  assert.equal(log.bundles, 2);
  assert.equal(state.ends.bundle, undefined);
  assert.equal(state.bundle.path, 'C:\\b\\bundle-2h-0905.zip');
  assert.equal(log.fixes.length, 0, 'saving a bundle changes nothing, so no change is made or re-checked');
  store.close?.();
  await store.open();
  assert.equal(state.bundle, undefined);
});

test('the support bundle: one at a time with the other steps; a zip that arrives after the person stopped waiting still shows', async () => {
  let release;
  const { store, state, log } = make({ report: [rep(stopped())], bundle: [() => new Promise((r) => { release = r; })] });
  await store.open();
  const p = store.saveBundle();
  await flush();
  assert.equal(state.fixing.key, 'bundle');
  await store.saveBundle();
  assert.equal(log.bundles, 1, 'a second press while Windows is asking does nothing');
  store.cancelWait();
  assert.equal(state.ends.bundle.outcome, 'stopped');
  release({ kind: 'saved', path: 'C:\\b\\late.zip', zipBytes: 1, files: 1 });
  await p;
  assert.equal(state.ends.bundle, undefined);
  assert.equal(state.bundle.path, 'C:\\b\\late.zip');
});
