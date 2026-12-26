const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// "Check this PC" (the doctor): the client of the doctor routes, the pure rules, the copy. The store has its own file (blackbox.doctor.run.test.cjs).
const api = { NO_SESSION_MESSAGE: 'Open Unravis again.', forgetSession: () => {}, readSessionToken: () => 'tok' };
const C = loadTypeScript('src/lib/blackboxDoctorCollections.ts', { './copy/blackboxDoctorCopy': loadTypeScript('src/lib/copy/blackboxDoctorCopy.ts') });
const D = loadTypeScript('src/lib/blackboxDoctor.ts', { './api': api, './blackboxDoctorCollections': C });
const W = loadTypeScript('src/lib/copy/blackboxDoctorCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');

const chk = (id, state, reason = '', say = '', fix = []) => ({ id, state, reason, say, fix });
const OK = (id) => chk(id, 'ok');
const ALL = ['elevation', 'host-service', 'recording', 'settings', 'sql-service', 'sql-reader', 'sql-port', 'sql-install-record', 'mongo', 'redis', 'program-folder-rights', 'leftovers'];
/** A normal (not administrator) pass of a healthy PC with SQL not set up. */
function healthy() {
  return ALL.map((id) => id === 'elevation' ? chk(id, 'warn', 'not-elevated', 'Not running as administrator, so admin-only checks were skipped.')
    : ['sql-service', 'sql-reader', 'sql-port'].includes(id) ? chk(id, 'skipped', 'not-configured', 'SQL Server recording is not configured on this machine.', ['Optional: to record SQL Server. Run as administrator: unravis-blackbox install-sql'])
    : ['sql-install-record', 'program-folder-rights'].includes(id) ? chk(id, 'skipped', 'needs-admin', 'Skipped because this command is not running as administrator.', ['Run this command from an elevated (Run as administrator) prompt'])
    : OK(id));
}
const withChecks = (...over) => healthy().map((c) => over.find((o) => o.id === c.id) ?? c);
const STOPPED = [
  chk('host-service', 'fail', 'stopped', 'The UnravisBlackbox service is installed but stopped.', ['Run as administrator: unravis-blackbox start']),
  chk('recording', 'fail', 'late', 'The newest sample is older than expected for the configured interval.', ['unravis-blackbox status', 'Run as administrator: unravis-blackbox start'])
];

/** A fetch that answers from a script and records what it was asked. */
function fakeFetch(script) {
  const calls = [];
  const fn = async (url, init = {}) => {
    calls.push({ url, method: init.method, headers: init.headers, body: init.body ? JSON.parse(init.body) : undefined });
    const step = typeof script === 'function' ? await script(url, init, calls.length) : script;
    if (step instanceof Error) throw step;
    const status = step.status ?? 200;
    return { status, ok: status >= 200 && status < 300, json: async () => { if (step.text) throw new SyntaxError('not json'); return step.body; } };
  };
  fn.calls = calls;
  return fn;
}
const clientOf = (fetch, extra = {}) => D.createDoctorApi({ fetch, token: () => 'tok', forget: () => {}, ...extra });
const REPORT = (checks, extra = {}) => ({ supported: true, version: '1', at: '2026-12-11T14:30:00Z', verdict: 'degraded', checks, ...extra });

/* ---------------------------------------------------------------- the client: the check */

test('a full check asks the route with no query, and sends the session token', async () => {
  const f = fakeFetch({ body: REPORT(healthy()) });
  const r = await clientOf(f).report();
  assert.equal(f.calls[0].url, '/api/blackbox/this-pc/doctor');
  assert.equal(f.calls[0].method, 'GET');
  assert.equal(f.calls[0].headers['X-Audit-Token'], 'tok');
  assert.equal(r.checks.length, 12);
});

test('a quiet re-check asks for only the named checks, with quiet=1', async () => {
  const f = fakeFetch({ body: REPORT([OK('host-service')], { partial: true, only: ['host-service'] }) });
  const r = await clientOf(f).report({ quiet: true, only: ['host-service', 'recording'] });
  assert.equal(f.calls[0].url, '/api/blackbox/this-pc/doctor?quiet=1&only=host-service,recording');
  assert.equal(r.partial, true);
});

test('each failure of the check is mapped by the reason the recorder gives, then by the status', async () => {
  const cases = [
    [503, 'unavailable', 'unavailable'], [502, 'doctor-blocked', 'blocked'], [504, 'doctor-timeout', 'timeout'], [502, 'doctor-unreadable', 'unreadable'],
    [429, 'rate', 'rate'], [429, '', 'rate'], [504, '', 'timeout'], [500, '', 'other'], [401, '', 'session']
  ];
  for (const [status, reason, kind] of cases) {
    const f = fakeFetch({ status, body: { error: 'x', reason } });
    await assert.rejects(clientOf(f).report(), (e) => e.name === 'DoctorFailure' && e.kind === kind && e.status === status, status + ' ' + reason);
  }
});

test('a recorder too old for the check (supported false on a 200) is its own failure with the recorder\'s sentence', async () => {
  const f = fakeFetch({ body: { supported: false, say: 'The Blackbox on this PC is too old to run the doctor.' } });
  await assert.rejects(clientOf(f).report(), (e) => e.kind === 'unsupported' && /too old/.test(e.message));
});

test('an answer that is not the closed list is unreadable, never a result', async () => {
  for (const body of [null, 'x', {}, { supported: true }, { supported: true, checks: [{ id: 'host-service', state: 'great' }] }, { supported: true, checks: [{ state: 'ok' }] }]) {
    await assert.rejects(clientOf(fakeFetch({ body })).report(), (e) => e.kind === 'unreadable');
  }
  await assert.rejects(clientOf(fakeFetch({ text: true })).report(), (e) => e.kind === 'unreadable');
});

test('a network error is the network kind; a missing session is session and never calls the network', async () => {
  await assert.rejects(clientOf(fakeFetch(new TypeError('Failed to fetch'))).report(), (e) => e.kind === 'network');
  const f = fakeFetch({ body: REPORT([]) });
  await assert.rejects(clientOf(f, { token: () => '' }).report(), (e) => e.kind === 'session');
  assert.equal(f.calls.length, 0);
});

test('a refused session (401) makes the page forget its token', async () => {
  let forgot = 0;
  await assert.rejects(clientOf(fakeFetch({ status: 401, body: {} }), { forget: () => { forgot++; } }).report(), (e) => e.kind === 'session');
  assert.equal(forgot, 1);
});

/* ---------------------------------------------------------------- the client: changes */

const FIX = (outcome, over = {}, verify = []) => ({ status: 200, body: { result: { action: 'start-recorder', outcome, reason: 'r', say: 'Say.', next: 'Next.', ...over }, verify } });

test('every outcome of a change comes back as it is, with the recorder\'s sentence and the verify rows', async () => {
  for (const outcome of ['done', 'cancelled', 'not-permitted', 'failed', 'timed-out', 'refused', 'partial']) {
    const f = fakeFetch(FIX(outcome, { manual: ['unravis-blackbox start'] }, [{ id: 'host-service', state: 'ok' }]));
    const end = await clientOf(f).runFix('start-recorder');
    assert.equal(end.outcome, outcome);
    assert.equal(end.say, 'Say.');
    assert.equal(end.next, 'Next.');
    assert.deepEqual(end.manual, ['unravis-blackbox start']);
    assert.deepEqual(end.verify, [{ id: 'host-service', state: 'ok' }]);
  }
});

test('a change is a POST of the action, and the port only for the port', async () => {
  const f = fakeFetch(FIX('done'));
  await clientOf(f).runFix('start-recorder');
  await clientOf(f).runFix('set-sql-port', 1655);
  assert.equal(f.calls[0].url, '/api/blackbox/this-pc/doctor/fix');
  assert.equal(f.calls[0].method, 'POST');
  assert.deepEqual(f.calls[0].body, { action: 'start-recorder' });
  assert.deepEqual(f.calls[1].body, { action: 'set-sql-port', port: 1655 });
});

test('409 is "another change is running" in the page\'s own words; nothing was started', async () => {
  const end = await clientOf(fakeFetch({ status: 409, body: { error: 'Another change', reason: 'busy-here' } })).runFix('start-recorder');
  assert.equal(end.outcome, 'busy');
  assert.match(end.say, /Another change to the Blackbox on this PC is still running/);
  assert.match(end.next, /Let it finish/);
});

test('a change that could not be asked says so and never claims success', async () => {
  assert.equal((await clientOf(fakeFetch(new TypeError('x'))).runFix('start-recorder')).outcome, 'network');
  assert.equal((await clientOf(fakeFetch({}), { token: () => '' }).runFix('start-recorder')).outcome, 'session');
  assert.equal((await clientOf(fakeFetch({ body: { nope: 1 } })).runFix('start-recorder')).outcome, 'unexpected');
  assert.equal((await clientOf(fakeFetch({ body: { result: { outcome: 'great' } } })).runFix('start-recorder')).outcome, 'unexpected');
  const end = await clientOf(fakeFetch({ status: 400, body: { error: 'That fix action is not known.', reason: 'unknown-action' } })).runFix('start-recorder');
  assert.equal(end.outcome, 'failed');
  assert.match(end.say, /not known/);
});

test('the list of changes keeps only the eight known actions', async () => {
  const f = fakeFetch({ body: { fixes: [{ action: 'start-recorder', title: 'T', consent: 'C', needsPort: false, manual: ['a'] }, { action: 'format-disk', title: 'x', consent: 'y' }, { action: 'set-sql-port', title: 'P', consent: 'C2', needsPort: true, manual: [] }, { action: 'update-recorder', title: 'U', consent: 'C3', needsPort: false, manual: ['u'] }, { action: 'apply-settings', title: 'A', consent: 'C4', needsPort: false, manual: ['a'] }, { action: 'enable-sql', title: 'E', consent: 'C5', needsPort: false, manual: ['e'] }, { action: 'repair-service', title: 'R', consent: 'C6', needsPort: false, manual: ['r'] }, { action: 'repair-sql-service', title: 'RS', consent: 'C7', needsPort: false, manual: ['rs'] }] } });
  const list = await clientOf(f).fixes();
  assert.deepEqual(list.map((x) => x.action), ['start-recorder', 'set-sql-port', 'update-recorder', 'apply-settings', 'enable-sql', 'repair-service', 'repair-sql-service']);
  assert.equal(list[1].needsPort, true);
});

test('the SQL port answer keeps valid ports only and says whether one was found', async () => {
  const f = fakeFetch({ body: { candidates: [{ instance: 'MSSQLSERVER', port: 1433, source: 'registry', listening: true, dynamic: false }, { instance: 'x', port: 70000, source: 'r', listening: false, dynamic: false }], found: true, say: 'Found SQL Server listening on port 1433 (read from this PC).' } });
  const a = await clientOf(f).sqlPort();
  assert.equal(f.calls[0].url, '/api/blackbox/this-pc/doctor/sql-port');
  assert.equal(a.candidates.length, 1);
  assert.equal(D.foundPort(a), 1433);
  const none = await clientOf(fakeFetch({ body: { candidates: [], found: false, say: 'Could not read the SQL Server port from this PC. Type the port number.' } })).sqlPort();
  assert.equal(D.foundPort(none), undefined);
  await assert.rejects(clientOf(fakeFetch({ status: 429, body: { reason: 'rate' } })).sqlPort(), (e) => e.kind === 'rate');
});

test('the full check: a 404, a 405 or a page that is not JSON means "not built here"; an answer is the report', async () => {
  for (const step of [{ status: 404, body: {} }, { status: 405, body: {} }, { status: 200, text: true }]) {
    assert.deepEqual(await clientOf(fakeFetch(step)).fullCheck(), { kind: 'not-built' });
  }
  const ok = await clientOf(fakeFetch({ body: REPORT(healthy()) })).fullCheck();
  assert.equal(ok.kind, 'report');
  const f = fakeFetch({ body: REPORT(healthy()) });
  await clientOf(f).fullCheck();
  assert.equal(f.calls[0].url, '/api/blackbox/this-pc/doctor/full-check');
  assert.equal(f.calls[0].method, 'POST');
});

test('the full check answers 200 with a typed result: done carries the elevated report, the rest is an end', async () => {
  const done = await clientOf(fakeFetch({ body: { outcome: 'done', elevated: true, report: REPORT(healthy()) } })).fullCheck();
  assert.equal(done.kind, 'report');
  assert.equal(done.report.supported, true);
  for (const outcome of ['cancelled', 'not-permitted', 'failed', 'timed-out', 'refused']) {
    const ended = await clientOf(fakeFetch({ body: { outcome, reason: outcome, say: 'Said: ' + outcome, next: 'Next.', manual: ['unravis-blackbox doctor'] } })).fullCheck();
    assert.equal(ended.kind, 'end');
    assert.equal(ended.end.outcome, outcome);
    assert.equal(ended.end.say, 'Said: ' + outcome);
    assert.deepEqual(ended.end.manual, ['unravis-blackbox doctor']);
  }
  const bad = await clientOf(fakeFetch({ body: { outcome: 'done', elevated: true } })).fullCheck();
  assert.equal(bad.kind, 'end');
  assert.equal(bad.end.outcome, 'unexpected');
});

test('the full check refused by Windows or the account is an end, mapped by reason', async () => {
  const kind = async (status, reason) => (await clientOf(fakeFetch({ status, body: { error: 'x', reason } })).fullCheck()).end.outcome;
  assert.equal(await kind(422, 'declined'), 'cancelled');
  assert.equal(await kind(422, 'no-admin'), 'not-permitted');
  assert.equal(await kind(422, 'helper-changed'), 'refused');
  assert.equal(await kind(504, ''), 'timed-out');
  assert.equal(await kind(409, 'busy-here'), 'busy');
  assert.equal(await kind(500, ''), 'failed');
});

test('the support bundle: one POST with no settings; a zip is its path, a refusal or an odd answer is an end', async () => {
  const f = fakeFetch({ body: { path: 'C:\\ProgramData\\UnravisBlackbox\\snapshots\\bundle-2h-0905.zip', zipBytes: 1204567, files: 6 } });
  const saved = await clientOf(f).bundle();
  assert.equal(f.calls[0].url, '/api/blackbox/this-pc/doctor/bundle');
  assert.equal(f.calls[0].method, 'POST');
  assert.deepEqual(f.calls[0].body, {}, 'the page chooses nothing: the server always saves the last 2 hours');
  assert.deepEqual(saved, { kind: 'saved', path: 'C:\\ProgramData\\UnravisBlackbox\\snapshots\\bundle-2h-0905.zip', zipBytes: 1204567, files: 6 });
  const kind = async (status, body) => (await clientOf(fakeFetch({ status, body })).bundle()).end.outcome;
  assert.equal(await kind(422, { reason: 'declined', what: 'You did not approve it.' }), 'cancelled');
  assert.equal(await kind(422, { reason: 'no-admin' }), 'not-permitted');
  assert.equal(await kind(422, { reason: 'helper-changed' }), 'refused');
  assert.equal(await kind(504, {}), 'timed-out');
  assert.equal(await kind(409, { reason: 'busy-here' }), 'busy');
  assert.equal(await kind(500, {}), 'failed');
  assert.equal(await kind(200, {}), 'unexpected', 'a 200 without a path is never a saved zip');
  assert.equal(await kind(200, { path: '' }), 'unexpected');
  const said = await clientOf(fakeFetch({ status: 422, body: { reason: 'declined', what: 'Windows said no.', next: 'Press it again.' } })).bundle();
  assert.equal(said.end.say, 'Windows said no.');
  assert.equal(said.end.next, 'Press it again.');
});

test('the support bundle is offered only where it can work: not without the recorder, its settings or its recordings folder', () => {
  const c = (id, state, reason) => ({ id, state, reason, say: 'x' });
  assert.equal(D.bundleCanRun([c('host-service', 'fail', 'stopped'), c('recording', 'fail', 'no-samples')]), true, 'a stopped recorder still has its recordings and settings');
  assert.equal(D.bundleCanRun([c('host-service', 'fail', 'not-installed')]), false);
  for (const reason of ['unreadable', 'invalid', 'newer-format', 'missing']) assert.equal(D.bundleCanRun([c('settings', 'fail', reason)]), false, reason);
  assert.equal(D.bundleCanRun([c('recording', 'fail', 'folder-missing')]), false);
  assert.equal(D.bundleCanRun([c('settings', 'warn', 'x'), c('recording', 'warn', 'late')]), true, 'a warning does not stop the bundle');
});

/* ---------------------------------------------------------------- what the checks mean */

test('a stopped recorder: one root (the service), the recording follows from it, the headline is plain', () => {
  const an = D.analyse(withChecks(...STOPPED));
  assert.deepEqual(an.roots.map((r) => r.id), ['host-service']);
  assert.deepEqual(an.followers('host-service').map((c) => c.id), ['recording']);
  const v = D.verdictOf(an);
  assert.equal(v.tone, 'bad');
  assert.equal(v.title, 'The recorder is not running');
  assert.equal(v.sub, 'This also stops: Recording.');
});

test('healthy with skipped admin checks: good, and a skipped check is never counted as fine', () => {
  const an = D.analyse(healthy());
  const v = D.verdictOf(an);
  assert.equal(v.tone, 'good');
  assert.equal(v.title, 'No problems found in what could be checked');
  assert.match(v.sub, /2 could not run without administrator rights/);
  assert.equal(an.fine.length, 6);
  assert.equal(an.admin.length, 2);
  assert.equal(an.optional.length, 3);
  const full = D.verdictOf(D.analyse(ALL.map(OK)));
  assert.equal(full.title, 'Nothing wrong found on this PC');
});

test('the elevation warning alone is never a warning to the person; another warning is, and is not a problem', () => {
  assert.equal(D.analyse(healthy()).warn.length, 0);
  const an = D.analyse(withChecks(chk('program-folder-rights', 'warn', 'named-account-can-write', 'An extra account can change files.')));
  assert.equal(an.warn.length, 1);
  assert.equal(D.verdictOf(an).tone, 'warn');
});

test('two separate problems are ordered, with the count in the sub line', () => {
  const an = D.analyse(withChecks(chk('settings', 'fail', 'invalid', 'The settings file is not valid.', ['Run as administrator: unravis-blackbox apply']), ...STOPPED));
  assert.deepEqual(an.roots.map((r) => r.id), ['host-service', 'settings']);
  assert.equal(D.verdictOf(an).sub, '2 things need fixing. Do them in this order.');
});

test('steps: the commands become steps, read-only lines are dropped, and only the known eight can be run by Unravis', () => {
  const steps = D.stepsFor(STOPPED[1]);
  assert.equal(steps.length, 1);
  assert.equal(steps[0].title, 'Start the recorder');
  assert.equal(steps[0].action, 'start-recorder');
  assert.equal(steps[0].cmd, 'unravis-blackbox start');
  const by = (line) => D.parseStep(line, 'k');
  assert.equal(by('Run as administrator: unravis-blackbox install-sql').action, 'install-sql');
  assert.equal(by('Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>').action, 'set-sql-port');
  assert.equal(by('Run as administrator: unravis-blackbox update').action, 'update-recorder');
  assert.equal(by('Run as administrator: unravis-blackbox apply').action, 'apply-settings');
  assert.equal(by('Run as administrator: unravis-blackbox enable-sql').action, 'enable-sql');
  assert.equal(by('Run as administrator: sc.exe config UnravisBlackbox start= auto').action, 'repair-service');
  assert.equal(by('Run as administrator: sc.exe config UnravisBlackboxSql start= auto').action, 'repair-sql-service');
  for (const line of ['Run as administrator: unravis-blackbox install', 'Run as administrator: sc.exe delete UnravisBlackboxSql']) {
    assert.equal(by(line).action, undefined, line);
    assert.equal(by(line).admin, true);
  }
  assert.equal(by('Run as administrator: unravis-blackbox remove-sql --confirm-name <name>').placeholder, true);
  assert.equal(by('unravis-blackbox status'), null);
  assert.equal(by('unravis-blackbox sql-status'), null);
  assert.equal(by('unravis-blackbox doctor (check again)'), null);
  assert.equal(by('Run this command from an elevated (Run as administrator) prompt'), null);
  assert.equal(by('Run as administrator: unravis-blackbox config set probe.instance <instance name>'), null);
  assert.equal(by('Run the grant in SQL Server Management Studio').kind, 'grant');
  assert.equal(by('Free disk space on the recordings drive').kind, 'manual');
});

test('commands with extra words are never run by Unravis (only the exact command is a known change)', () => {
  assert.equal(D.actionForCommand('unravis-blackbox start --force'), undefined);
  assert.equal(D.actionForCommand('unravis-blackbox install-sql --x'), undefined);
  assert.equal(D.actionForCommand('unravis-blackbox update --x'), undefined);
  assert.equal(D.actionForCommand('unravis-blackbox apply --x'), undefined);
  assert.equal(D.actionForCommand('unravis-blackbox enable-sql --x'), undefined);
  assert.equal(D.actionForCommand('unravis-blackbox start'), 'start-recorder');
  assert.equal(D.actionForCommand('unravis-blackbox update'), 'update-recorder');
  assert.equal(D.actionForCommand('unravis-blackbox apply'), 'apply-settings');
  assert.equal(D.actionForCommand('unravis-blackbox enable-sql'), 'enable-sql');
  assert.equal(D.actionForCommand('sc.exe config UnravisBlackbox start= auto'), 'repair-service');
  assert.equal(D.actionForCommand('sc.exe failure UnravisBlackbox reset= 86400 actions= restart/5000/restart/15000/restart/60000'), 'repair-service');
  assert.equal(D.actionForCommand('sc.exe failureflag UnravisBlackbox 1'), 'repair-service');
  assert.equal(D.actionForCommand('sc.exe config UnravisBlackboxSql start= auto'), 'repair-sql-service');
  assert.equal(D.actionForCommand('sc.exe failure UnravisBlackboxSql reset= 86400 actions= restart/5000/restart/15000/restart/60000'), 'repair-sql-service');
  assert.equal(D.actionForCommand('sc.exe failureflag UnravisBlackboxSql 1'), 'repair-sql-service');
  for (const bad of [
    'sc.exe config OtherService start= auto',
    'sc.exe config UnravisBlackbox start= disabled',
    'sc.exe failure UnravisBlackbox reset= 86400 actions= restart/1000/restart/15000/restart/60000',
    'sc.exe failure UnravisBlackboxSql reset= 60 actions= restart/5000/restart/15000/restart/60000',
    'sc.exe failureflag UnravisBlackbox 0',
    'sc.exe delete UnravisBlackbox',
    'sc.exe delete UnravisBlackboxSql',
    'sc.exe config UnravisBlackbox start= auto --extra'
  ]) {
    assert.equal(D.actionForCommand(bad), undefined, bad);
  }
  assert.equal(D.isFixAction('update-recorder'), true);
  assert.equal(D.isFixAction('apply-settings'), true);
  assert.equal(D.isFixAction('enable-sql'), true);
  assert.equal(D.isFixAction('repair-service'), true);
  assert.equal(D.isFixAction('repair-sql-service'), true);
  assert.equal(D.isFixAction('unknown'), false);
  const allActions = ['start-recorder', 'install-sql', 'set-sql-port', 'update-recorder', 'apply-settings', 'enable-sql', 'repair-service', 'repair-sql-service'];
  assert.deepEqual(Object.keys(D.ACTION_CHECKS).sort(), allActions.sort());
  for (const action of allActions) {
    assert.ok(D.ACTION_CHECKS[action].length > 0, action);
  }
});

test('the SQL list: the missing service gives port, add service, grant, turn on, in that order, and ticks as the checks move', () => {
  const missing = withChecks(
    chk('sql-service', 'fail', 'not-installed', 'The SQL recording service is not installed, so SQL recording cannot run.', ['Run as administrator: unravis-blackbox install-sql', 'Run the grant in SQL Server Management Studio', 'Run as administrator: unravis-blackbox enable-sql']),
    chk('sql-reader', 'skipped', 'not-installed', 'The SQL reader cannot run because the SQL service is not installed.'),
    chk('sql-port', 'skipped', 'not-configured', 'x'));
  const mem = D.newSqlMemory();
  let plan = D.sqlPlan(D.analyse(missing), mem);
  assert.deepEqual(plan.steps.map((s) => s.key), ['sql:install', 'sql:grant', 'sql:enable']);
  assert.deepEqual(plan.done, [false, false, false]);
  const stopped = withChecks(chk('sql-service', 'fail', 'stopped', 'x', ['Run as administrator: unravis-blackbox enable-sql']), chk('sql-reader', 'skipped', 'stopped', 'x'), chk('sql-port', 'ok'));
  plan = D.sqlPlan(D.analyse(stopped), mem);
  assert.deepEqual(plan.steps.map((s) => s.key), ['sql:install', 'sql:grant', 'sql:enable']);
  assert.deepEqual(plan.done, [true, false, false]);
  const refused = withChecks(chk('sql-service', 'ok'), chk('sql-reader', 'fail', 'login', 'SQL Server refused the Windows login.', ['Run the grant in SQL Server Management Studio']), chk('sql-port', 'ok'));
  plan = D.sqlPlan(D.analyse(refused), mem);
  assert.equal(plan.steps.find((s) => s.key === 'sql:grant').unknown, false);
  const fine = withChecks(chk('sql-service', 'ok'), chk('sql-reader', 'ok'), chk('sql-port', 'ok'));
  plan = D.sqlPlan(D.analyse(fine), mem);
  assert.deepEqual(plan.done, [true, true, true]);
});

test('the SQL port step comes first when the port is not set, and the "find the port" lines are not steps', () => {
  const two = withChecks(chk('sql-service', 'fail', 'stopped', 'x', ['Run as administrator: unravis-blackbox enable-sql']), chk('sql-reader', 'skipped', 'stopped', 'x'),
    chk('sql-port', 'fail', 'port-not-set', 'probe.port is not set.', [
      'Find the port SQL Server listens on (SQL Server Configuration Manager, TCP/IP properties), or start SQL Server if it is stopped.',
      'Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>',
      'For a named instance instead. Run as administrator: unravis-blackbox config set probe.instance <instance name>',
      'unravis-blackbox doctor (to check again)']));
  const an = D.analyse(two);
  assert.deepEqual(an.roots.map((r) => r.id), ['sql-port', 'sql-service']);
  const steps = D.stepsFor(an.by['sql-port']);
  assert.deepEqual(steps.map((s) => s.kind), ['port']);
  const plan = D.sqlPlan(an, D.newSqlMemory());
  assert.equal(plan.steps[0].kind, 'port');
  assert.equal(plan.steps[0].action, 'set-sql-port');
});

test('a SQL reason outside the one SQL list (cannot connect) is listed by itself, not folded into the grant', () => {
  assert.equal(D.inSqlPlan(chk('sql-reader', 'fail', 'connect')), false);
  assert.equal(D.inSqlPlan(chk('sql-reader', 'fail', 'login')), true);
  assert.equal(D.inSqlPlan(chk('sql-reader', 'skipped', 'login')), false);
});

test('the grant: "I ran it" with the reader still refusing reopens the step with the refusal line, no false tick', () => {
  const mem = D.newSqlMemory();
  const refused = D.analyse(withChecks(chk('sql-service', 'ok'), chk('sql-reader', 'fail', 'login', 'x', ['Run the grant in SQL Server Management Studio']), chk('sql-port', 'ok')));
  mem.ack = true;
  const plan = D.sqlPlan(refused, mem);
  const grant = plan.steps.find((s) => s.key === 'sql:grant');
  assert.equal(grant.refused, true);
  assert.equal(grant.acked, false);
  assert.equal(plan.done[plan.steps.indexOf(grant)], false);
});

test('the grant: when sql-reader fails with turned-off, it stays unknown and does not flip an ack to refused', () => {
  const mem = D.newSqlMemory();
  const turnedOff = D.analyse(withChecks(chk('sql-service', 'fail', 'stopped', 'x', ['Run as administrator: unravis-blackbox enable-sql']), chk('sql-reader', 'fail', 'turned-off', 'SQL is off.'), chk('sql-port', 'ok')));
  mem.ack = true;
  const plan = D.sqlPlan(turnedOff, mem);
  const grant = plan.steps.find((s) => s.key === 'sql:grant');
  assert.equal(grant.unknown, true);
  assert.equal(grant.acked, true);
  assert.equal(grant.refused, false);
  assert.equal(mem.ack, true);
  assert.equal(mem.refused, false);
});

test('currentStep: a SQL plan skips done and unknown steps so the enable step is current', () => {
  const steps = [
    { key: 'sql:install', kind: 'fix', title: 'Add SQL service', admin: true },
    { key: 'sql:grant', kind: 'grant', title: 'Run grant', admin: false, unknown: true },
    { key: 'sql:enable', kind: 'fix', title: 'Turn SQL on', admin: true }
  ];
  assert.equal(D.currentStep(steps, [true, false, false]), 2);
  assert.equal(D.currentStep(steps, [true, true, true]), 3);
  assert.equal(D.currentStep(steps, undefined, { 'sql:install': { outcome: 'done' } }), 1);
});

test('port step title uses DOC.portTitle in parseStep and sqlPlan', () => {
  const parsed = D.parseStep('Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>', 'sql:port');
  assert.equal(parsed.title, W.DOC.portTitle);
  const two = withChecks(chk('sql-service', 'fail', 'stopped', 'x', ['Run as administrator: unravis-blackbox enable-sql']), chk('sql-reader', 'skipped', 'stopped', 'x'),
    chk('sql-port', 'fail', 'port-not-set', 'probe.port is not set.', ['Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>']));
  const plan = D.sqlPlan(D.analyse(two), D.newSqlMemory());
  assert.equal(plan.steps.find((s) => s.key === 'sql:port').title, W.DOC.portTitle);
});

/* ---------------------------------------------------------------- which checks to ask again */

test('the quiet re-check asks for the failing checks and the checks that follow from them, in the server\'s order', () => {
  assert.deepEqual(D.recheckIds(withChecks(...STOPPED)), ['host-service', 'recording']);
  const sqlMissing = withChecks(chk('sql-service', 'fail', 'not-installed', 'x'), chk('sql-reader', 'skipped', 'not-installed', 'x'), chk('sql-port', 'skipped', 'not-configured', 'x'));
  // After the SQL service is added the reader, the port and the install record move too: they must be asked, not only the failing one.
  assert.deepEqual(D.recheckIds(sqlMissing), ['sql-service', 'sql-reader', 'sql-install-record']);
});

test('a skipped check that needs an administrator or is optional is not asked again; nothing failing means nothing to ask', () => {
  assert.deepEqual(D.recheckIds(healthy()), []);
  assert.equal(D.isSettled(healthy()), true);
  assert.equal(D.isSettled(withChecks(...STOPPED)), false);
  assert.equal(D.isSettled(withChecks(chk('sql-reader', 'skipped', 'stopped', 'x'))), false);
});

test('the checks a change moves are asked as well, even when they look fine', () => {
  assert.deepEqual(D.recheckIds(healthy(), D.ACTION_CHECKS['set-sql-port']), ['sql-reader', 'sql-port'].sort((a, b) => ALL.indexOf(a) - ALL.indexOf(b)));
});

test('a partial answer is merged by check id into the last full one, and its own verdict is not used', () => {
  const full = REPORT(withChecks(...STOPPED), { verdict: 'failing' });
  const partial = REPORT([OK('host-service'), chk('recording', 'fail', 'no-samples', 'The recording folder has no samples yet.')], { partial: true, only: ['host-service', 'recording'], verdict: 'degraded' });
  const merged = D.mergeReport(full, partial);
  assert.equal(merged.checks.length, 12);
  assert.equal(merged.checks.find((c) => c.id === 'host-service').state, 'ok');
  assert.equal(merged.checks.find((c) => c.id === 'recording').reason, 'no-samples');
  assert.equal(merged.checks.find((c) => c.id === 'mongo').state, 'ok');
  assert.equal(merged.partial, false);
  assert.equal(merged.verdict, undefined);
  assert.deepEqual(D.mergeReport(undefined, REPORT(healthy())).checks.length, 12);
  assert.equal(D.mergeReport(full, REPORT(healthy())).checks.length, 12);
});

test('the answers of an approved full check stay for the checks a normal pass cannot see, and a later full pass does not erase them', () => {
  const elevated = REPORT(ALL.map((id) => id === 'program-folder-rights' ? chk(id, 'warn', 'named-account-can-write', 'An extra account can change files.') : OK(id)));
  const kept = D.adminOf(elevated);
  assert.deepEqual(Object.keys(kept).sort(), ['elevation', 'program-folder-rights', 'sql-install-record']);
  const next = D.keepAdmin(REPORT(healthy()), kept);
  assert.equal(next.checks.find((c) => c.id === 'program-folder-rights').state, 'warn');
  assert.equal(D.analyse(next.checks).admin.length, 0);
});

test('three checks that find the same thing have the same signature', () => {
  assert.equal(D.signatureOf(withChecks(...STOPPED)), 'host-service.stopped');
  assert.equal(D.signatureOf(healthy()), '');
});

/* ---------------------------------------------------------------- when to ask again (fake timers) */

function fakeTimers() {
  let now = 0, id = 0;
  const timers = new Map();
  return {
    setTimer(fn, ms) { const h = ++id; timers.set(h, { fn, at: now + ms }); return h; },
    clearTimer(h) { timers.delete(h); },
    get pending() { return [...timers.values()].map((t) => t.at - now).sort((a, b) => a - b); },
    async advance(ms) {
      const to = now + ms;
      for (;;) {
        const due = [...timers.entries()].filter(([, t]) => t.at <= to).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        now = due[1].at; timers.delete(due[0]); due[1].fn();
        for (let i = 0; i < 5; i++) await Promise.resolve();
      }
      now = to;
      for (let i = 0; i < 5; i++) await Promise.resolve();
    }
  };
}
function loopOf(results, over = {}) {
  const t = fakeTimers();
  const log = { runs: 0, visible: true, idle: true };
  const loop = D.createRecheckLoop({
    run: async () => { log.runs++; const r = results.shift() ?? 'again'; if (r === 'throw') throw new Error('x'); return r; },
    idle: () => log.idle, visible: () => log.visible, setTimer: t.setTimer, clearTimer: t.clearTimer, ...over
  });
  return { t, log, loop };
}

test('the loop first asks one full pause (10 s) after it starts, then every 10 s', async () => {
  const { t, log, loop } = loopOf([]);
  loop.start();
  await t.advance(9_999);
  assert.equal(log.runs, 0);
  await t.advance(1);
  assert.equal(log.runs, 1);
  await t.advance(10_000);
  assert.equal(log.runs, 2);
  loop.stop();
  await t.advance(60_000);
  assert.equal(log.runs, 2);
});

test('the loop stops by itself when the answer is settled', async () => {
  const { t, log, loop } = loopOf(['again', 'settled']);
  loop.start();
  await t.advance(10_000); await t.advance(10_000);
  assert.equal(log.runs, 2);
  assert.equal(loop.running, false);
  await t.advance(120_000);
  assert.equal(log.runs, 2);
  assert.deepEqual(t.pending, []);
});

test('a hidden tab asks nothing, and the loop goes on when the tab is shown again', async () => {
  const { t, log, loop } = loopOf([]);
  loop.start();
  log.visible = false;
  await t.advance(30_000);
  assert.equal(log.runs, 0);
  log.visible = true;
  loop.resume();
  await t.advance(10_000);
  assert.equal(log.runs, 1);
});

test('it never stacks a run on a run, and waits while the person is typing or Windows is asked', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const { t, log, loop } = loopOf([], { run: async () => { log.runs++; await gate; return 'again'; } });
  loop.start();
  await t.advance(10_000);
  assert.equal(log.runs, 1);
  await t.advance(60_000);
  assert.equal(log.runs, 1, 'the run is still going, no second one');
  release();
  await t.advance(0);
  const second = loopOf([]);
  second.log.idle = false;
  second.loop.start();
  await second.t.advance(30_000);
  assert.equal(second.log.runs, 0);
  second.log.idle = true;
  await second.t.advance(1_000);
  assert.equal(second.log.runs, 1);
});

test('a refusal (429) backs off: 30 s at least, then longer, up to 2 minutes; a good answer goes back to 10 s', async () => {
  assert.equal(D.recheckDelay(0, 'again'), 10_000);
  assert.equal(D.recheckDelay(1, 'rate'), 30_000);
  assert.equal(D.recheckDelay(2, 'rate'), 40_000);
  assert.equal(D.recheckDelay(5, 'rate'), 120_000);
  assert.equal(D.recheckDelay(1, 'error'), 20_000);
  const { t, log, loop } = loopOf(['rate', 'again', 'again']);
  loop.start();
  await t.advance(10_000);
  assert.equal(log.runs, 1);
  assert.equal(loop.failures, 1);
  await t.advance(29_999);
  assert.equal(log.runs, 1);
  await t.advance(1);
  assert.equal(log.runs, 2);
  assert.equal(loop.failures, 0);
  await t.advance(10_000);
  assert.equal(log.runs, 3);
});

test('a run that throws is an error with a longer pause, and the loop goes on', async () => {
  const { t, log, loop } = loopOf(['throw', 'again']);
  loop.start();
  await t.advance(10_000);
  assert.equal(loop.failures, 1);
  await t.advance(20_000);
  assert.equal(log.runs, 2);
});

/* ---------------------------------------------------------------- the port box, the words */

test('a port is a whole number from 1 to 65535', () => {
  for (const ok of ['1', '1433', '65535', '1655']) assert.equal(D.portOk(ok), true, ok);
  for (const bad of ['', '0', '65536', '-1', '14.3', '12345678', 'abc', '1e3']) assert.equal(D.portOk(bad), false, bad);
});

test('every word the screen says passes the copy lint', () => {
  assert.deepEqual(lintCopy(W.doctorLintEntries(), []).map((f) => f.id + ': ' + f.message), []);
});

test('the words name what happened, and no word names a cause or a command the person must type before trying the button', () => {
  assert.match(W.DOC.out.cancelled, /nothing ran and nothing changed/);
  assert.match(W.DOC.out.timedOut, /may or may not have happened/);
  assert.match(W.DOC.out.timedOut, /check below shows which/);
  assert.match(W.DOC.out.notPermitted, /not an administrator/);
  assert.match(W.DOC.waitText, /3 minutes/);
  assert.equal(W.DOC.copyHeading, "Can't run it here? Copy the command");
  assert.equal(W.DOC.fullButton, 'Run the full check with approval');
});
