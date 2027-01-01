const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The Servers screen: the rules it follows (case windows to hours, who may be ticked, what goes in a request body), its words,
// and how it is wired into the app. Nothing here talks to a server.

const root = path.resolve(__dirname, '..');
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8');

const sv = loadTypeScript('src/lib/servers.ts');
const { SV_TEXT, serversCopyEntries } = loadTypeScript('src/lib/copy/serversCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');
const { toFieldUtc } = loadTypeScript('src/lib/tracing/windows.ts');

const HOUR = 3600_000;
const DAY = 24 * HOUR;
const NOW = Date.UTC(2026, 10, 26, 12, 0);
const fields = (iS, iE, rS, rE) => ({ incidentStart: toFieldUtc(iS), incidentEnd: toFieldUtc(iE), referenceStart: toFieldUtc(rS), referenceEnd: toFieldUtc(rE) });

/* ------------------------------------------------------------ case windows */

test('a window start becomes whole hours back from now, at least one', () => {
  assert.equal(sv.sinceHoursFrom(NOW - 5 * HOUR, NOW), 5);
  assert.equal(sv.sinceHoursFrom(NOW - 5 * HOUR - 1, NOW), 6);
  assert.equal(sv.sinceHoursFrom(NOW, NOW), 1);
  assert.equal(sv.sinceHoursFrom(NOW + HOUR, NOW), 1);
});

test('windows the timeline starts with are not treated as the case range', () => {
  const start = NOW - 3 * HOUR;
  const untouched = fields(start, start + HOUR, start - HOUR, start);
  assert.equal(sv.looksLikeDefaultWindows(untouched), true);
  assert.equal(sv.caseRange(untouched, NOW).state, 'default-shaped');
  assert.equal(sv.caseRange(null, NOW).state, 'none');
  assert.equal(sv.caseRange(undefined, NOW).state, 'none');
  assert.equal(sv.caseRange({ incidentStart: '', incidentEnd: '', referenceStart: '', referenceEnd: '' }, NOW).state, 'none');
});

test('a chosen window gives the hours back to the earlier start and to the incident start', () => {
  const w = fields(NOW - 6 * HOUR, NOW - 3 * HOUR, NOW - 30 * HOUR, NOW - 6 * HOUR);
  const range = sv.caseRange(w, NOW);
  assert.equal(range.state, 'ok');
  assert.equal(range.windowHours, 6);
  assert.equal(range.bothHours, 30);
  assert.equal(sv.rangeHours('case', range, NOW), 30);
  assert.equal(sv.rangeHours('window', range, NOW), 6);
  assert.equal(sv.rangeHours('24', range, NOW), 24);
  assert.equal(sv.rangeHours('72', range, NOW), 72);
  assert.equal(sv.rangeHours('168', range, NOW), 168);
  assert.deepEqual(sv.rangeChoices(range), ['case', 'window', '24', '72', '168']);
});

test('without a usable case range only the fixed ranges are offered and the case ones give no hours', () => {
  const none = sv.caseRange(null, NOW);
  assert.deepEqual(sv.rangeChoices(none), ['24', '72', '168']);
  assert.equal(sv.rangeHours('case', none, NOW), null);
  assert.equal(sv.rangeHours('window', none, NOW), null);
  assert.equal(sv.rangeHours('72', none, NOW), 72);
});

test('a window longer than 7 days is refused, for the incident window and for the comparison period', () => {
  const longIncident = fields(NOW - 9 * DAY, NOW - DAY, NOW - 10 * DAY, NOW - 9 * DAY);
  assert.deepEqual(sv.caseRange(longIncident, NOW), { state: 'too-long', which: 'window' });
  const longComparison = fields(NOW - 2 * DAY, NOW - DAY, NOW - 10 * DAY, NOW - 2 * DAY);
  assert.deepEqual(sv.caseRange(longComparison, NOW), { state: 'too-long', which: 'comparison' });
  const exactlySeven = fields(NOW - 2 * DAY, NOW - DAY, NOW - 9 * DAY, NOW - 2 * DAY);
  assert.equal(sv.caseRange(exactlySeven, NOW).state, 'ok');
  assert.match(sv.caseRangeProblem({ state: 'too-long', which: 'window' }), /incident window/);
  assert.match(sv.caseRangeProblem({ state: 'too-long', which: 'comparison' }), /comparison period/);
  assert.equal(sv.caseRangeProblem(sv.caseRange(exactlySeven, NOW)), '');
});

test('windows that start more than a year back are refused, and the hours never pass what the backend takes', () => {
  const old = fields(NOW - 400 * DAY, NOW - 399 * DAY, NOW - 401 * DAY, NOW - 400 * DAY);
  assert.equal(sv.caseRange(old, NOW).state, 'too-old');
  assert.equal(sv.MAX_SINCE_HOURS, 8784);
  const body = sv.buildPullBody({ machine: 'a', pullKind: 'blackbox', dir: '/x' }, 99999);
  assert.equal(body.sinceHours, 8784);
  assert.equal(sv.buildPullBody({ machine: 'a', pullKind: 'blackbox', dir: '/x' }, -4).sinceHours, 0);
  assert.equal(sv.buildPullBody({ machine: 'a', pullKind: 'blackbox', dir: '/x' }, 7.9).sinceHours, 7);
  assert.equal(sv.buildPullBody({ machine: 'a', pullKind: 'blackbox', dir: '/x' }, Number.NaN).sinceHours, 0);
});

/* ---------------------------------------------------------------- failures */

test('a refusal is shown in the backend words first and its next step after them', () => {
  const f = sv.failureFromResponse(409, { error: 'A pull is already running on this server.', reason: 'busy', next: 'Wait for it to end.' });
  assert.equal(f.reason, 'busy');
  assert.equal(sv.failureText(f), 'A pull is already running on this server. Wait for it to end.');
  assert.equal(sv.failureText({ status: 409, error: 'Said it. Wait for it to end.', reason: 'busy', next: 'Wait for it to end.' }), 'Said it. Wait for it to end.');
});

test('a refusal with no sentence falls back to the table, and anything unreadable becomes a plain general one', () => {
  for (const reason of Object.keys(sv.FAILURE_TEXT)) {
    assert.equal(sv.failureText({ status: 0, error: '', reason }), sv.FAILURE_TEXT[reason]);
  }
  assert.equal(sv.failureFromResponse(500, 'oops').reason, 'other');
  assert.equal(sv.failureFromResponse(500, 'oops').error, sv.FAILURE_TEXT.other);
  assert.equal(sv.failureFromResponse(500, { reason: 'unlisted' }).error, 'The request failed (500).');
  assert.equal(sv.failureText({ status: 0, error: '', reason: 'never-heard-of-it' }), sv.FAILURE_TEXT.other);
});

test('a changed host key keeps both fingerprints from the refusal', () => {
  const f = sv.failureFromResponse(409, { reason: 'host-key-changed', pinned: 'SHA256:old', presented: 'SHA256:new', next: 'Ask your admin.' });
  assert.equal(f.pinned, 'SHA256:old');
  assert.equal(f.presented, 'SHA256:new');
  assert.equal(sv.failureFix('host-key-changed'), 'trust');
});

test('each failure points to the one place that fixes it', () => {
  assert.equal(sv.failureFix('need-host-key'), 'trust');
  assert.equal(sv.failureFix('sign-in'), 'connect');
  assert.equal(sv.failureFix('folder-not-allowed'), 'folders');
  assert.equal(sv.failureFix('machine-not-listed'), 'machines');
  assert.equal(sv.failureFix('busy'), 'wait');
  assert.equal(sv.failureFix('timeout'), 'none');
});

test('an error that is not a refusal never shows its own text', () => {
  assert.equal(sv.errorText(new Error('boom with a secret inside')), sv.FAILURE_TEXT.offline);
  assert.equal(sv.errorText(new sv.ServersError({ status: 400, error: 'No.', reason: 'x' })), 'No.');
});

/* ---------------------------------------------------------------- machines */

test('only an accepted machine that is not known to be off may be ticked', () => {
  assert.equal(sv.machineChoice({ state: 'accepted', online: true }).selectable, true);
  assert.equal(sv.machineChoice({ state: 'accepted', online: false }).selectable, false);
  assert.equal(sv.machineChoice({ state: 'accepted' }).selectable, true);
  assert.equal(sv.machineChoice({ state: 'pending' }).selectable, false);
  assert.equal(sv.machineChoice({ state: 'denied' }).selectable, false);
  assert.equal(sv.machineChoice({ state: 'rejected' }).selectable, false);
});

test('ticking follows the pick rules and has no machine limit', () => {
  const machines = [
    { id: 'a', state: 'accepted', online: true, chosen: true },
    { id: 'b', state: 'accepted', online: false },
    { id: 'c', state: 'pending' },
    { id: 'd', state: 'accepted', online: true },
    { id: 'e', state: 'accepted', online: false, chosen: true }
  ];
  assert.deepEqual(sv.initialPicks(machines), ['a']);
  assert.deepEqual(sv.togglePick(['a'], machines, 'b', true), ['a']);
  assert.deepEqual(sv.togglePick(['a'], machines, 'c', true), ['a']);
  assert.deepEqual(sv.togglePick(['a'], machines, 'zz', true), ['a']);
  assert.deepEqual(sv.togglePick(['a'], machines, 'd', true), ['a', 'd']);
  assert.deepEqual(sv.togglePick(['a', 'd'], machines, 'd', true), ['a', 'd']);
  assert.deepEqual(sv.togglePick(['a', 'd'], machines, 'a', false), ['d']);
  const many = Array.from({ length: 25 }, (_, i) => ({ id: 'm' + i, state: 'accepted', online: true }));
  const full = many.slice(0, 20).map((m) => m.id);
  assert.deepEqual(sv.togglePick(full, many, 'm21', true), [...full, 'm21']);
  assert.equal(sv.initialPicks(many.map((m) => ({ ...m, chosen: true }))).length, 25);
});

test('the machine counts split accepted, online, off, waiting and refused', () => {
  const machines = [
    { id: 'a', state: 'accepted', online: true }, { id: 'b', state: 'accepted', online: false }, { id: 'c', state: 'accepted' },
    { id: 'd', state: 'pending' }, { id: 'e', state: 'denied' }
  ];
  assert.deepEqual(sv.machineCounts(machines), { accepted: 3, online: 1, offline: 1, waiting: 1, refused: 1 });
});

/* ----------------------------------------------------------------- folders */

test('a folder path must be a full path to a folder', () => {
  assert.equal(sv.folderProblem('/var/log/redis'), '');
  assert.equal(sv.folderProblem('D:\\Logs'), '');
  assert.notEqual(sv.folderProblem(''), '');
  assert.notEqual(sv.folderProblem('logs'), '');
  assert.notEqual(sv.folderProblem('/var/../etc'), '');
  assert.notEqual(sv.folderProblem('D:\\'), '');
  assert.notEqual(sv.folderProblem('/'), '');
  assert.notEqual(sv.folderProblem('D:\\Log*'), '');
});

test('adding and removing a folder gives a new map and leaves the old one alone', () => {
  const before = { blackbox: ['/opt/bb'] };
  const added = sv.withFolder(before, 'iis', 'D:\\Logs\\W3SVC1');
  assert.deepEqual(added, { blackbox: ['/opt/bb'], iis: ['D:\\Logs\\W3SVC1'] });
  assert.deepEqual(before, { blackbox: ['/opt/bb'] });
  assert.deepEqual(sv.withFolder(added, 'iis', 'D:\\Logs\\W3SVC1'), added);
  assert.deepEqual(sv.withFolder(before, 'iis', 'relative'), before);
  assert.deepEqual(sv.withFolder(before, 'nothing', '/x'), before);
  assert.deepEqual(sv.withoutFolder(added, 'iis', 'D:\\Logs\\W3SVC1'), { blackbox: ['/opt/bb'] });
});

test('bulk folder additions are valid, idempotent and do not mutate the input', () => {
  const before = { other: ['/existing'] };
  const expected = { other: ['/existing'], blackbox: ['D:\\UnravisBlackbox'] };
  const added = sv.withFolders(before, [...sv.QUICK_FOLDERS, { kind: 'iis', path: 'relative' }]);
  assert.deepEqual(added, expected);
  assert.deepEqual(before, { other: ['/existing'] });
  assert.notEqual(added.other, before.other);
  assert.deepEqual(sv.withFolders(added, sv.QUICK_FOLDERS), expected);
});

test('missing quick folders reflects the folders already listed', () => {
  assert.deepEqual(sv.missingQuickFolders({}), sv.QUICK_FOLDERS);
  assert.deepEqual(sv.missingQuickFolders(sv.withFolders({}, sv.QUICK_FOLDERS)), []);
  assert.deepEqual(sv.missingQuickFolders({ blackbox: ['D:\\UnravisBlackbox'] }), []);
});

test('only a folder that could be read becomes something to copy, with the pull kind the backend uses', () => {
  const result = { folders: [
    { kind: 'blackbox', path: '/opt/bb', ok: true, files: 3 },
    { kind: 'sql', path: '/var/opt/mssql/log', ok: true, files: 1 },
    { kind: 'other', path: '/srv/app', ok: true, files: 9 },
    { kind: 'redis', path: '/var/log/redis', ok: false, files: 0, error: 'No such folder.' },
    { kind: 'unknown-kind', path: '/x', ok: true, files: 1 }
  ] };
  const targets = sv.readableTargets('web-1', result);
  assert.deepEqual(targets.map((t) => t.pullKind), ['blackbox', 'sqlserver', 'applog']);
  assert.deepEqual(targets.map((t) => t.dir), ['/opt/bb', '/var/opt/mssql/log', '/srv/app']);
  assert.equal(targets[0].key, 'web-1|blackbox|/opt/bb');
  assert.equal(targets[0].machine, 'web-1');
});

test('the checks of a machine list only what the server answered', () => {
  const result = { host: { os: 'linux', description: 'Ubuntu', clockOffset: 0 }, folders: [{ kind: 'blackbox', path: '/opt/bb', ok: true, files: 2 }, { kind: 'iis', path: '/nope', ok: false, files: 0, error: 'No such folder.' }] };
  const lines = sv.testChecks(result, 2);
  assert.deepEqual(lines.map((l) => l.id), ['master', 'machine', 'folder:blackbox:/opt/bb', 'folder:iis:/nope']);
  assert.equal(lines[2].level, 'ok');
  assert.equal(lines[3].level, 'bad');
  assert.equal(lines[3].note, 'No such folder.');
  assert.equal(sv.testVerdict(result), 'partial');
  assert.equal(sv.testVerdict({ ...result, folders: [result.folders[0]] }), 'ready');
  assert.equal(sv.testVerdict({ ...result, folders: [result.folders[1]] }), 'none');
  assert.equal(sv.testVerdict({ ...result, folders: [] }), 'none');
  assert.equal(sv.testVerdict(null), 'none');
  assert.equal(sv.testChecks(result, 0).some((l) => l.id === 'no-folders'), true);
});

/* ------------------------------------------------------------------- forms */

const goodForm = () => ({ name: '', host: 'salt.example.test', port: '22', user: 'ops', os: 'linux', auth: 'password', seedMachine: 'web-1' });
const savedServer = (fields = {}) => ({ ...goodForm(), id: 'saved', port: 22, hasSecret: true, ...fields });

test('the connect form names what is missing in plain sentences', () => {
  assert.deepEqual(sv.connectProblems(goodForm(), true), []);
  assert.equal(sv.connectProblems({ ...goodForm(), host: ' ' }, true).length, 1);
  assert.equal(sv.connectProblems({ ...goodForm(), port: '0' }, true).length, 1);
  assert.equal(sv.connectProblems({ ...goodForm(), port: '70000' }, true).length, 1);
  assert.equal(sv.connectProblems({ ...goodForm(), port: 'abc' }, true).length, 1);
  assert.equal(sv.connectProblems({ ...goodForm(), user: '' }, true).length, 1);
  assert.deepEqual(sv.connectProblems({ ...goodForm(), seedMachine: 'web/1' }, true), [SV_TEXT.fieldSeedInvalid]);
  assert.match(sv.connectProblems(goodForm(), false)[0], /password/i);
  assert.match(sv.connectProblems({ ...goodForm(), auth: 'key' }, false)[0], /key file/i);
  assert.equal(sv.connectProblems({ host: '', port: '', user: '', os: 'linux', auth: 'password' }, false).length, 4);
});

test('the draft matches a connection by address, operating system and sign-in type', () => {
  const entry = savedServer();
  const form = { ...goodForm(), host: ' SALT.example.test ', user: ' ops ', port: '022' };
  assert.equal(sv.matchesConnection(form, entry), true);
  for (const change of [{ host: 'other.test' }, { port: '2222' }, { user: 'OPS' }, { os: 'windows' }, { auth: 'key' }]) {
    assert.equal(sv.matchesConnection({ ...form, ...change }, entry), false);
  }
  assert.equal(sv.matchesConnection(form, null), false);
});

test('duplicate lookup matches just the host, port and case-sensitive user', () => {
  const entry = savedServer({ os: 'windows', auth: 'key' });
  const list = [savedServer({ user: 'OPS' }), savedServer({ port: 2222 }), entry];
  assert.equal(sv.findConnection({ ...goodForm(), host: 'SALT.EXAMPLE.TEST' }, list), entry);
  assert.equal(sv.findConnection({ ...goodForm(), host: 'different.test' }, list), undefined);
  assert.equal(sv.findConnection(goodForm(), null), undefined);
});

const makeFlow = (serversApi, env = {}) => {
  const { ServersFlow } = loadTypeScript('src/lib/serversFlow.svelte.ts', { './serversApi': { serversApi } });
  return new ServersFlow({ windows: () => null, now: () => NOW, ...env });
};

test('bulk folder additions save once and skip unchanged maps', async () => {
  const writes = [];
  const flow = makeFlow({ patch: async (id, body) => { writes.push({ id, body }); return savedServer(body); } });
  flow.server = savedServer({ folders: {} });
  assert.equal(await flow.addFolders(sv.QUICK_FOLDERS), true);
  assert.equal(writes.length, 1);
  assert.deepEqual(writes[0].body.folders, sv.withFolders({}, sv.QUICK_FOLDERS));
  assert.equal(await flow.addFolders([...sv.QUICK_FOLDERS, { kind: 'iis', path: 'relative' }]), true);
  assert.equal(writes.length, 1);
});

test('Back keeps the draft, cancels key fetching, and Next reuses the saved entry', async () => {
  const requests = [];
  let adds = 0;
  const flow = makeFlow({
    add: async () => { adds++; return savedServer(); },
    hostKeys: (id, signal) => new Promise((resolve) => requests.push({ id, signal, resolve }))
  });
  flow.draft = { ...goodForm(), host: 'SALT.example.test' };
  assert.equal(await flow.connect(flow.draft, 'fixture-password', ''), true);
  assert.equal(flow.step, 'trust');
  assert.equal(flow.busy, 'keys');
  flow.go('connect');
  assert.equal(flow.busy, '');
  assert.equal(requests[0].signal.aborted, true);
  assert.equal(flow.draft.host, 'SALT.example.test');
  assert.equal(await flow.connect(flow.draft, '', ''), true);
  assert.equal(adds, 1);
  assert.deepEqual(requests.map(({ id }) => id), ['saved', 'saved']);

  requests[0].resolve({ keys: [{ fingerprint: 'old' }] });
  await Promise.resolve();
  assert.deepEqual(flow.hostKeys, []);
  assert.equal(flow.busy, 'keys');
  requests[1].resolve({ keys: [{ fingerprint: 'current' }] });
  await Promise.resolve();
  assert.equal(flow.hostKeys[0].fingerprint, 'current');
  assert.equal(flow.error, null);
});

test('Next with a new secret updates the current entry and skips trust when it is pinned', async () => {
  const entry = savedServer({ hostKey: 'pinned' });
  const writes = [];
  const flow = makeFlow({
    setSecret: async (id, auth) => { writes.push([id, auth]); },
    machines: async () => ({ machines: [] })
  });
  flow.server = entry;
  assert.equal(await flow.connect(goodForm(), 'fixture-password', ''), true);
  assert.deepEqual(writes, [['saved', 'password']]);
  assert.equal(flow.step, 'pick');
});

test('a duplicate refreshes the list and uses the saved or newly entered secret', async () => {
  const entry = savedServer({ hostKey: 'pinned' });
  for (const secret of ['', 'fixture-password']) {
    const writes = [];
    let lists = 0;
    const flow = makeFlow({
      add: async () => { throw new sv.ServersError({ status: 409, reason: 'duplicate', error: 'Already saved.' }); },
      list: async () => { lists++; return { items: [entry] }; },
      setSecret: async (id) => { writes.push(id); },
      machines: async () => ({ machines: [] })
    });
    flow.draft = goodForm();
    assert.equal(await flow.connect(flow.draft, secret, ''), true);
    assert.equal(lists, 1);
    assert.deepEqual(writes, secret ? ['saved'] : []);
    assert.equal(flow.server.id, 'saved');
    assert.equal(flow.step, 'pick');
  }
});

test('correcting a new untrusted connection removes only the earlier entry created here', async () => {
  const older = savedServer({ id: 'older', host: 'older.example.test' });
  const forgotten = [];
  const flow = makeFlow({
    add: async (body) => savedServer({ id: body.host, host: body.host }),
    hostKeys: async () => ({ keys: [] }),
    forget: async (id) => { forgotten.push(id); }
  });
  flow.server = older;
  flow.list = [older];
  for (const host of ['typo.example.test', 'correct.example.test']) {
    flow.draft = { ...goodForm(), host };
    assert.equal(await flow.connect(flow.draft, 'fixture-password', ''), true);
    flow.go('connect');
  }
  assert.deepEqual(forgotten, ['typo.example.test']);
  assert.deepEqual(flow.list.map(({ id }) => id), ['older', 'correct.example.test']);
});

test('machine duplicates keep the strongest state and the first position and equal entry', () => {
  const m = (id, state, chosen = false) => ({ id, state, chosen });
  const accepted = { ...m('a', 'accepted', true), online: true };
  assert.deepEqual(sv.dedupeMachines([m('a', 'denied'), m('b', 'rejected'), accepted, m('b', 'pending'), m('a', 'accepted')]), [accepted, m('b', 'pending')]);
});

test('request deadline reports timeout and parent cancellation stays an abort', async () => {
  const parent = new AbortController();
  let timedSignal;
  await assert.rejects(sv.withTimeout(parent.signal, 5, (signal) => { timedSignal = signal; return new Promise(() => {}); }), (e) => e.failure?.reason === 'timeout');
  assert.equal(timedSignal.aborted, true);
  const other = new AbortController();
  const pending = sv.withTimeout(other.signal, 1000, () => new Promise(() => {}));
  other.abort();
  await assert.rejects(pending, (e) => e.name === 'AbortError');
});

test('Linux machine listing keeps sudo on after a successful retry and rolls it back after failure', async () => {
  const original = { status: 502, reason: 'salt-master', error: 'The original refusal.' };
  for (const succeeds of [true, false]) {
    const writes = [];
    let reads = 0;
    const flow = makeFlow({
      patch: async (id, body) => { writes.push(body.saltSudo); return savedServer(body); },
      machines: async () => {
        if (++reads === 1) throw new sv.ServersError(original);
        if (!succeeds) throw new sv.ServersError({ ...original, error: 'The retry refusal.' });
        return { machines: [{ id: 'web-1', state: 'accepted', online: true, chosen: true }] };
      }
    });
    flow.server = savedServer({ saltSudo: false });
    await flow.loadMachines();
    assert.equal(reads, 2);
    assert.deepEqual(writes, succeeds ? [true] : [true, false]);
    assert.equal(flow.sudo, succeeds);
    assert.equal(flow.server.saltSudo, succeeds);
    assert.deepEqual(flow.picks, succeeds ? ['web-1'] : []);
    assert.equal(flow.note, succeeds ? SV_TEXT.pickSudoSwitched : '');
    assert.equal(flow.error, succeeds ? null : original);
    assert.equal(flow.busy, '');
  }
});

test('leaving during a sudo retry rolls back the setting without showing a stale error', async () => {
  const writes = [];
  let finishEnable;
  let started;
  const enabling = new Promise((resolve) => { started = resolve; });
  const flow = makeFlow({
    patch: async (id, body) => {
      writes.push(body.saltSudo);
      if (body.saltSudo) {
        started();
        await new Promise((resolve) => { finishEnable = resolve; });
      }
      return savedServer(body);
    },
    machines: async () => { throw new sv.ServersError({ status: 502, reason: 'salt-master', error: 'Refused.' }); }
  });
  flow.server = savedServer({ saltSudo: false });
  const loading = flow.loadMachines();
  await enabling;
  flow.go('connect');
  assert.equal(flow.busy, '');
  finishEnable();
  await loading;
  assert.deepEqual(writes, [true, false]);
  assert.equal(flow.step, 'connect');
  assert.equal(flow.sudo, false);
  assert.equal(flow.error, null);
});

test('a machine name is letters, digits, dots, dashes and underscores', () => {
  assert.equal(sv.isMachineId('web-1'), true);
  assert.equal(sv.isMachineId('web_1.example'), true);
  assert.equal(sv.isMachineId(''), false);
  assert.equal(sv.isMachineId('-web'), false);
  assert.equal(sv.isMachineId('web 1'), false);
  assert.equal(sv.isMachineId('web;1'), false);
});

/* ------------------------------------------------- request bodies, no leaks */

test('the add body is the one body that holds the secret and it goes through a Salt master only', () => {
  const body = sv.buildAddBody({ ...goodForm(), seedMachine: '' }, 'the-password', '');
  assert.equal(body.secret, 'the-password');
  assert.deepEqual(body.transports, ['salt']);
  assert.deepEqual(body.minionIds, []);
  assert.equal(body.saltSudo, false);
  assert.equal(body.name, 'salt.example.test');
  assert.equal(body.port, 22);
  assert.equal(body.passphrase, '');
  const key = sv.buildAddBody({ ...goodForm(), auth: 'key', name: ' Main ' }, '-----KEY-----', 'pass');
  assert.equal(key.passphrase, 'pass');
  assert.equal(key.name, 'Main');
  assert.deepEqual(key.minionIds, ['web-1']);
  // a passphrase is dropped for a password sign in
  assert.equal(sv.buildAddBody(goodForm(), 'x', 'leftover').passphrase, '');
  assert.deepEqual(sv.buildSecretBody('password', 's', 'leftover'), { auth: 'password', secret: 's', passphrase: '' });
});

test('no other body carries a secret key at any depth', () => {
  const target = { machine: 'web-1', pullKind: 'blackbox', dir: '/opt/bb' };
  const bodies = [
    sv.buildPatchBody({ minionIds: ['a', 'b'], saltSudo: true, folders: { blackbox: ['/opt/bb'] }, name: ' x ' }),
    sv.buildPatchBody({}),
    sv.buildPullBody(target, 24),
    sv.buildPullBody(target, 24, 'job-1'),
    sv.buildPinBody('SHA256:abc'),
    sv.buildReplaceBody('SHA256:old', 'SHA256:new'),
    sv.buildMachineBody('web-1')
  ];
  for (const body of bodies) assert.deepEqual(sv.secretKeysIn(body), [], JSON.stringify(body));
  assert.deepEqual(sv.secretKeysIn(sv.buildAddBody(goodForm(), 's', 'p')).sort(), ['passphrase', 'secret']);
  assert.deepEqual(sv.secretKeysIn({ a: [{ token: 1 }], b: { c: { password: 2 } } }).sort(), ['password', 'token']);
});

test('the patch body sends only what it is given and the pull body names the folder it reads', () => {
  assert.deepEqual(sv.buildPatchBody({ saltSudo: false }), { saltSudo: false });
  assert.deepEqual(sv.buildPatchBody({ minionIds: ['a'] }), { minionIds: ['a'] });
  assert.deepEqual(sv.buildPullBody({ machine: 'm', pullKind: 'sqlserver', dir: '/d' }, 24), { machine: 'm', kind: 'sqlserver', dir: '/d', pattern: '', sinceHours: 24 });
  assert.equal(sv.buildPullBody({ machine: 'm', pullKind: 'sqlserver', dir: '/d' }, 24, 'j1').resume, 'j1');
});

/* ------------------------------------------------------------ plans, jobs */

test('the pull body only includes fresh when requested', () => {
  const target = { machine: 'm', pullKind: 'iis', dir: '/logs' };
  assert.equal(Object.hasOwn(sv.buildPullBody(target, 24), 'fresh'), false);
  assert.equal(Object.hasOwn(sv.buildPullBody(target, 24, undefined, undefined, false), 'fresh'), false);
  assert.deepEqual(sv.buildPullBody(target, 24, 'job-1', '*.log', true), {
    machine: 'm', kind: 'iis', dir: '/logs', pattern: '*.log', sinceHours: 24, resume: 'job-1', fresh: true
  });
});

test('a plan with a problem or no files is never counted', () => {
  const ok = { kind: 'blackbox', dir: '/a', files: [{ name: 'a', size: 1, mtime: '2026-11-26T10:00:00Z' }, { name: 'b', size: 2, mtime: '2026-11-26T11:00:00Z' }], skipped: [], bytes: 3 };
  const bad = { ...ok, problem: 'Too large.' };
  const empty = { ...ok, files: [], bytes: 0 };
  assert.deepEqual(sv.pickedTotals([ok, bad, empty, null, ok]), { items: 2, files: 4, bytes: 6 });
  const sum = sv.planSummary(ok);
  assert.equal(sum.files, 2);
  assert.equal(sum.empty, false);
  assert.notEqual(sum.oldest, sum.newest);
  assert.equal(sv.planSummary(bad).problem, 'Too large.');
  assert.equal(sv.planSummary(empty).empty, true);
});

test('the progress is a share of the planned bytes and never 100 until the copy is done', () => {
  const progress = { file: 'a', fileBytes: 1, jobBytes: 50, filesTotal: 2, filesDone: 1 };
  assert.equal(sv.jobPercent({ state: 'running', progress }, 100), 50);
  assert.equal(sv.jobPercent({ state: 'running', progress: { ...progress, jobBytes: 500 } }, 100), 99);
  assert.equal(sv.jobPercent({ state: 'running', progress }, 0), null);
  assert.equal(sv.jobPercent({ state: 'running' }, 100), null);
  assert.equal(sv.jobPercent({ state: 'done' }, 0), 100);
});

test('the result counts only the files that were copied', () => {
  const result = { files: [
    { name: 'a', outName: 'a', rawBytes: 5, outBytes: 5, status: 'done', verified: true, linesScrubbed: 2, linesDropped: 1 },
    { name: 'b', outName: 'b', rawBytes: 7, outBytes: 7, status: 'done', verified: false, changedWhileCopying: true, linesScrubbed: 0, linesDropped: 0 },
    { name: 'c', outName: 'c', rawBytes: 9, outBytes: 9, status: 'failed', verified: false, linesScrubbed: 5, linesDropped: 5 }
  ] };
  assert.deepEqual(sv.resultSummary(result), { files: 2, verified: 1, notChecked: 1, changed: 1, linesHidden: 2, linesDropped: 1, bytes: 12 });
  assert.equal(sv.resultSummary(undefined).files, 0);
});

test('smart copy progress clamps bytes and keeps the displayed high point on resume', () => {
  assert.equal(sv.copyPercent(), 0);
  assert.equal(sv.copyPercent(50, 200), 25);
  assert.equal(sv.copyPercent(2, 3), 66);
  assert.equal(sv.copyPercent(-1, 100), 0);
  assert.equal(sv.copyPercent(110, 100), 100);
  assert.equal(sv.copyPercent(2, 100, 80), 80);
  assert.equal(sv.copyPercent(0, 0, 80), 80);
  assert.equal(sv.copyPercent(Infinity, 10), 0);
});

test('rates and time estimates appear only with usable progress', () => {
  assert.equal(sv.speedText(), '');
  assert.equal(sv.speedText(Infinity), '');
  assert.equal(sv.speedText(3_200_000), '3.2 MB/s');
  assert.equal(sv.etaText(0, 10_000), '');
  assert.equal(sv.etaText(0, 23_000, 100), 'about 4 min left');
  assert.equal(sv.etaText(9, 10, 10), 'about 1 min left');
  assert.equal(sv.etaText(10, 10, 10), '');
});

test('BL-AUD-083: a running copy with no speed yet says Estimating time, a stopped or finished one says nothing', () => {
  const estimating = SV_TEXT.copyEstimating;
  assert.equal(estimating, 'Estimating time');
  assert.equal(sv.etaChipText(0, 10_000, undefined, true, estimating), estimating);
  assert.equal(sv.etaChipText(0, 10_000, Infinity, true, estimating), estimating);
  assert.equal(sv.etaChipText(0, 23_000, 100, true, estimating), 'about 4 min left');
  assert.equal(sv.etaChipText(0, 10_000, undefined, false, estimating), '');
  assert.equal(sv.etaChipText(0, 23_000, 100, false, estimating), 'about 4 min left');
  assert.equal(sv.etaChipText(10, 10, undefined, true, estimating), '', 'nothing left to copy needs no estimate');
  assert.equal(sv.etaChipText(0, 0, undefined, true, estimating), '', 'no planned size yet gives no chip');
});

test('BL-AUD-083 review: a quiet or stuck copy no longer says Estimating time beside Copy may be stuck', () => {
  const estimating = SV_TEXT.copyEstimating;
  assert.equal(sv.copyLooksRunning(true, null), true, 'a copy with no age yet is running');
  assert.equal(sv.copyLooksRunning(true, 29), true, 'under 30 s without news it is still running');
  assert.equal(sv.copyLooksRunning(true, 30), false, 'quiet from 30 s');
  assert.equal(sv.copyLooksRunning(true, 200), false, 'stuck');
  assert.equal(sv.copyLooksRunning(false, null), false, 'no running copy');
  assert.equal(sv.etaChipText(0, 10_000, undefined, sv.copyLooksRunning(true, 45), estimating), '', 'quiet: no estimate chip');
  assert.equal(sv.etaChipText(0, 10_000, undefined, sv.copyLooksRunning(true, 200), estimating), '', 'stuck: no estimate chip');
  assert.equal(sv.etaChipText(0, 10_000, undefined, sv.copyLooksRunning(true, 5), estimating), estimating);
});

test('BL-AUD-083: the copy step has the help the approved copy-progress prototype shows', () => {
  assert.equal(SV_TEXT.copySlowHelp, 'Files come through a slow connection to the server. Your files are kept; waiting does not restart anything.');
  assert.equal(SV_TEXT.copyResumeHelp, 'Files already copied are kept. Only the unfinished file starts again.');
  const pull = read('src/components/servers/PullStep.svelte');
  assert.match(pull, /text=\{T\.copySlowHelp\}/, 'the slow note has its help');
  assert.match(pull, /text=\{T\.copyResumeHelp\}/, 'the resume button has its help when the copy looks stuck');
  assert.match(read('src/components/servers/CopyProgress.svelte'), /etaChipText\(/, 'the ETA chip uses the shared rule');
  assert.match(pull, /<CopyProgress\b[^\n]*\brunning=\{copyLooksRunning\(!!current, age\)\}/, 'the copy step tells the progress bar a copy is running and not quiet, or Estimating time shows wrongly or never');
});

test('the active file list is capped and supports older progress', () => {
  const running = ['a', 'b', 'c', 'd'].map((name) => ({ name, bytes: 5, size: 20 }));
  assert.deepEqual(sv.activeFiles({ active: running }), running.slice(0, 3));
  assert.deepEqual(sv.activeFiles({ active: [], file: 'a' }), []);
  assert.deepEqual(sv.activeFiles({ file: 'a', fileBytes: 5 }, [{ name: 'a', size: 20 }]), running.slice(0, 1));
  assert.deepEqual(sv.activeFiles(), []);
  assert.equal(sv.leftOutCount(['ERRORLOG', 'ERRORLOG', 'other']), 2);
  assert.equal(sv.leftOutCount(), 0);
});

test('stop reasons map to the prototype statuses and permanent files are left out', () => {
  assert.equal(sv.stopCopyStatus('time-limit'), 'limited');
  assert.equal(sv.stopCopyStatus('user'), 'stopped');
  assert.equal(sv.stopCopyStatus('connection'), 'stuck');
  assert.equal(sv.stopCopyStatus(), 'stopped');
  for (const reason of ['not-plain-text', 'too-big', 'job-limit', 'gone']) assert.equal(sv.fileFailureAction(reason), 'leave-out');
  for (const reason of ['mismatch', 'disk', '', 'new-reason', undefined]) assert.equal(sv.fileFailureAction(reason), 'retry');
});

test('a narrowed pull matches literal selected names without including an excluded file', () => {
  assert.equal(sv.selectedFilePattern(['a.log', 'b.log', 'a.log'], ['ERRORLOG']), 'a.log|b.log');
  assert.equal(sv.selectedFilePattern(['a[2].log', 'b?.log'], []), 'a\\[2].log|b\\?.log');
  assert.equal(sv.selectedFilePattern(['a.log'], ['A.LOG']), null);
  assert.equal(sv.selectedFilePattern(['a|b.log'], []), null);
});

function copyFlow(startPull) {
  const requests = [];
  const jobs = {
    startPull(_, body) { requests.push(body); return startPull(requests.length, body); }
  };
  const { ServersFlow } = loadTypeScript('src/lib/serversFlow.svelte.ts', {
    './serversApi': { serversApi: jobs },
    './visibility': { pacedSleep: async () => {} },
  });
  const flow = new ServersFlow({ windows: () => null, now: () => NOW });
  flow.server = { id: 's' };
  const key = 'machine|iis|/logs';
  const files = ['a.log', 'b.log', 'ERRORLOG'].map((name) => ({ name, size: 50, mtime: '' }));
  flow.targets = [{ key, machine: 'machine', kind: 'iis', pullKind: 'iis', label: 'Logs', dir: '/logs' }];
  flow.rows[key] = { on: true, state: 'ok', range: '72', plan: { files, bytes: 150 } };
  return { flow, key, requests };
}

test('Get again starts a fresh copy without a resume id, and resuming keeps fresh', async () => {
  const { flow, key, requests } = copyFlow((attempt) => ({
    id: 'job-' + Math.min(attempt, 2), kind: 'iis', state: 'stopped', stopReason: 'user'
  }));
  await flow.startPulls();
  await flow.getAgain();
  assert.equal(flow.freshRun, true);
  assert.equal(Object.hasOwn(requests[0], 'fresh'), false);
  assert.equal(requests[1].fresh, true);
  assert.equal(Object.hasOwn(requests[1], 'resume'), false);
  await flow.resume(key);
  assert.equal(requests[2].fresh, true);
  assert.equal(requests[2].resume, 'job-2');
  await flow.startPulls();
  assert.equal(flow.freshRun, false);
  assert.equal(Object.hasOwn(requests[3], 'fresh'), false);
});

test('Get again does nothing while a copy is running', async () => {
  let complete;
  const { flow, requests } = copyFlow(() => new Promise((resolve) => { complete = resolve; }));
  const run = flow.startPulls();
  await flow.getAgain();
  assert.equal(requests.length, 1);
  assert.equal(flow.freshRun, false);
  complete({ id: 'job-1', kind: 'iis', state: 'done' });
  await run;
});

test('copy totals separate reused files and bytes from the bytes read now', async () => {
  const planFile = (name, reused) => ({ name, status: 'done', rawBytes: 50, outBytes: 40, ...(reused && { reused }) });
  const reused = [planFile('a.log', true), planFile('ERRORLOG', true)];
  const copied = planFile('b.log');
  const { flow, key } = copyFlow((attempt) => ({
    id: 'job-' + attempt, kind: 'iis', state: 'done',
    result: attempt === 1
      ? { files: [reused[0], copied, reused[1]], reusedFiles: 2, reusedBytes: 80, bytesCopied: 50 }
      : { files: [copied], bytesCopied: 50 }
  }));
  const secondKey = 'machine|iis|/other';
  flow.targets.push({ ...flow.targets[0], key: secondKey, dir: '/other' });
  flow.rows[secondKey] = { ...flow.rows[key], plan: { files: [{ name: copied.name, size: 50 }], bytes: 50 } };
  await flow.startPulls();
  assert.deepEqual(flow.copyTotals, {
    bytes: 200, planned: 200, done: 4, files: 4, reusedFiles: 2, reusedBytes: 80, copiedNowBytes: 100, percent: 100
  });
  assert.deepEqual(flow.copiedGroups[0].files, [copied, ...reused]);
  assert.deepEqual(flow.pulls[key].result.files, [reused[0], copied, reused[1]]);
});

test('time-limit resumes reuse the job id and stop automatically after six attempts', async () => {
  const { flow, key, requests } = copyFlow((attempt) => ({
    id: 'job-1', kind: 'iis', state: 'stopped', stopReason: 'time-limit',
    progress: { planBytes: 1000, bytesDone: 100 * attempt, filesTotal: 10, filesDone: 1 },
  }));
  await flow.startPulls(true);
  assert.equal(requests.length, 7);
  assert.equal(requests[0].resume, undefined);
  assert.ok(requests.slice(1).every((body) => body.resume === 'job-1'));
  assert.ok(requests.every((body) => body.fresh === true));
  assert.equal(flow.pulls[key].state, 'stopped');
  assert.equal(flow.pulls[key].continuing, false);
  assert.equal(flow.copyTotals.percent, 70);
  await flow.resume(key);
  assert.equal(requests.length, 8);
  assert.equal(requests[7].resume, 'job-1');
});

test('a second limit without progress or a refused start leaves Resume available', async () => {
  const job = { id: 'job-1', kind: 'iis', state: 'stopped', stopReason: 'time-limit', progress: { filesDone: 1 } };
  const stagnant = copyFlow(async () => job);
  await stagnant.flow.startPulls();
  assert.equal(stagnant.requests.length, 2);
  assert.equal(stagnant.flow.pulls[stagnant.key].state, 'stopped');

  const refused = copyFlow(async (attempt) => {
    if (attempt === 2) throw new Error('Start refused');
    return job;
  });
  await refused.flow.startPulls();
  assert.equal(refused.requests.length, 2);
  assert.equal(refused.flow.pulls[refused.key].state, 'stopped');
  assert.equal(refused.flow.pulls[refused.key].continuing, false);
  assert.ok(refused.flow.pulls[refused.key].failure);
});

test('leaving a permanent failure out resumes the remaining selection, or goes straight to step 7', async () => {
  const saved = (name) => ({ name, status: 'done', rawBytes: 50, outBytes: 40 });
  const failed = { name: 'ERRORLOG', status: 'failed', reason: 'not-plain-text', rawBytes: 50 };
  const restart = copyFlow((attempt) => ({
    id: 'job-1', kind: 'iis', state: attempt === 1 ? 'failed' : 'done',
    result: { files: attempt === 1 ? [saved('a.log'), failed] : [saved('a.log'), saved('b.log')] },
  }));
  await restart.flow.startPulls();
  await restart.flow.actOnFile(restart.key, failed.name);
  assert.equal(restart.requests[1].resume, 'job-1');
  assert.equal(restart.requests[1].pattern, 'a.log|b.log');
  assert.deepEqual(restart.flow.rows[restart.key].plan.files.map((file) => file.name), ['a.log', 'b.log']);
  assert.equal(restart.flow.step, 'land');
  assert.deepEqual(restart.flow.pulls[restart.key].leftOut, [failed]);

  const completed = copyFlow(() => ({
    id: 'job-1', kind: 'iis', state: 'failed', result: { files: [saved('a.log'), saved('b.log'), failed] },
  }));
  await completed.flow.startPulls();
  await completed.flow.actOnFile(completed.key, failed.name);
  assert.equal(completed.requests.length, 1);
  assert.equal(completed.flow.step, 'land');
  assert.equal(completed.flow.copyTotals.percent, 100);
});

test('retrying a failed file keeps finished files and the other failures', async () => {
  const saved = (name) => ({ name, status: 'done', rawBytes: 50, outBytes: 40 });
  const other = { name: 'ERRORLOG', status: 'failed', reason: 'not-plain-text' };
  const retry = copyFlow((attempt) => ({
    id: 'job-1', kind: 'iis', state: attempt === 1 ? 'failed' : 'done',
    result: { files: attempt === 1 ? [saved('a.log'), { name: 'b.log', status: 'failed', reason: 'mismatch' }, other] : [saved('a.log'), saved('b.log')] },
  }));
  await retry.flow.startPulls();
  await retry.flow.actOnFile(retry.key, 'b.log');
  assert.equal(retry.requests[1].pattern, 'a.log|b.log');
  assert.equal(retry.requests[1].resume, 'job-1');
  assert.equal(retry.flow.pulls[retry.key].state, 'failed');
  assert.deepEqual(retry.flow.pulls[retry.key].result.files.filter((file) => file.status === 'failed'), [other]);
  await retry.flow.actOnFile(retry.key, 'ERRORLOG');
  assert.equal(retry.requests.length, 2);
  assert.equal(retry.flow.step, 'land');
});

test('a copied file is fetched from the copy of its own server and job, with the name made safe for a URL', () => {
  assert.equal(sv.pulledFileUrl('s 1', 'j/1', 'a b.log'), '/api/servers/s%201/pulls/j%2F1/files/a%20b.log');
});

test('sizes and counts read as plain words', () => {
  assert.equal(sv.formatBytes(0), '0 B');
  assert.match(sv.formatBytes(1536), /KB/);
  assert.match(sv.formatBytes(5 * 1024 * 1024), /MB/);
  assert.equal(sv.countText(1, 'file'), '1 file');
  assert.equal(sv.countText(3, 'file'), '3 files');
});

/* -------------------------------------------------------- commands to copy */

test('the PC key check reads the fingerprint in Windows PowerShell', () => {
  const input = { os: 'linux', host: 'salt.example.test', port: 2222 };
  const lines = sv.accessCommands('key', input).split('\n');
  assert.ok(lines.includes('ssh -v -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL -o ConnectTimeout=8 -p 2222 probe@salt.example.test 2>&1 | Select-String "Server host key"'));
  assert.match(lines.filter((line) => line.startsWith('#')).join(' '), /sends no password.*Permission denied.*expected/i);
  assert.ok(lines.includes('ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub'));
  assert.match(sv.accessCommands('key', { ...input, host: 'host; whoami' }), /probe@<address> /);
});

test('the commands for the person to run only read, and name the machine and folders given', () => {
  const input = { os: 'linux', host: 'salt.example.test', port: 22, user: 'ops', machines: ['web-1'], folders: { blackbox: ['/opt/bb'] }, sudo: false };
  for (const part of ['key', 'salt', 'admin-key', 'admin-salt']) {
    const text = sv.accessCommands(part, input);
    assert.equal(typeof text, 'string');
    assert.ok(text.length > 0, part);
    assert.equal(/\brm\b|\bdel\b|systemctl (restart|stop)|salt-key (-a|-d|-A|-D)/i.test(text), false, part + ' must not change anything');
  }
  assert.match(sv.accessCommands('salt', input), /web-1/);
});

/* --------------------------------------------------------------------- copy */

test('every word of the Servers panel passes the copy lint', () => {
  assert.deepEqual(lintScreenStrings(serversCopyEntries(), deck.terms), []);
});

test('the copy lint includes every Servers text entry', () => {
  const entries = new Map(serversCopyEntries().map(({ id, text }) => [id, text]));
  for (const [name, value] of Object.entries(SV_TEXT)) {
    const id = 'servers.' + name;
    if (typeof value === 'string') assert.equal(entries.get(id), value, id);
    else if (Array.isArray(value)) value.forEach((text, i) => assert.equal(entries.get(`${id}.${i}`), text));
    else assert.ok([...entries].some(([key, text]) => (key === id || key.startsWith(id + '.')) && text), id);
  }
});

test('the folder guidance has text and is included in copy lint', () => {
  const entries = new Map(serversCopyEntries().map(({ id, text }) => [id, text]));
  for (const key of ['foldersWhy', 'foldersWhyShort', 'foldersAddSuggested', 'reachNoFolders']) {
    assert.ok(SV_TEXT[key].trim(), key);
    assert.equal(entries.get('servers.' + key), SV_TEXT[key]);
  }
});

test('the Servers words never use the internal terms, and Salt is only the Salt master', () => {
  const entries = serversCopyEntries();
  assert.ok(entries.length > 80);
  for (const entry of entries) {
    assert.equal(/transport|minion|allowlist/i.test(entry.text), false, entry.id + ': ' + entry.text);
    for (const m of entry.text.matchAll(/\bSalt\b(?! master)/g)) assert.fail(entry.id + ' says Salt on its own: ' + entry.text + ' at ' + m.index);
  }
});

test('the panel names the actions the way the owner asked', () => {
  assert.equal(SV_TEXT.title, 'Servers');
  assert.match(SV_TEXT.trustGo, /Trust/);
  assert.equal(SV_TEXT.copy, 'Copy');
  assert.equal(SV_TEXT.landGetMore, 'Get more');
  assert.match(SV_TEXT.readOnly, /only reads/);
  assert.equal(SV_TEXT.steps.length, 7);
});

/* ------------------------------------------------------------------ wiring */

test('the header opens the Servers wizard as a page', () => {
  const header = read('src/components/AppHeader.svelte');
  assert.match(header, /id: 'servers', label: 'Servers', open: \(\) => openSidePanel\('servers'\)/);
  const app = read('src/App.svelte');
  assert.match(app, /ServersPanel = lazyComponent\(\(\) => import\('\.\/components\/ServersPanel\.svelte'\)\)/);
  assert.match(app, /panels\.sidePanel === 'servers'/);
  const state = read('src/lib/appState.svelte.ts');
  assert.match(state, /'servers'/);
  const panel = read('src/components/ServersPanel.svelte');
  const page = read('src/components/servers/ServersPage.svelte');
  const stepper = read('src/components/servers/Stepper.svelte');
  assert.match(panel, /<ServersPage /);
  assert.doesNotMatch(panel, /import Drawer/);
  assert.match(page, /position: fixed; inset: 0/);
  assert.match(page, /max-width: 1100px/);
  assert.match(page, /event\.key === 'Escape'/);
  assert.match(page, /data-step-heading/);
  assert.match(stepper, /repeat\(7, minmax\(0, 1fr\)\)/);
  assert.match(stepper, /aria-current=.*'step'/);
  assert.match(stepper, /index < current[\s\S]*onStep\(item\)/);
});

test('the panel never writes the case windows or keeps a secret in its state', () => {
  const files = ['src/components/ServersPanel.svelte', 'src/lib/serversFlow.svelte.ts', 'src/lib/serversApi.ts',
    ...fs.readdirSync(path.join(root, 'src/components/servers')).map((f) => 'src/components/servers/' + f)];
  for (const file of files) {
    const text = read(file);
    assert.equal(/saveWindows|forgetWindows|savedWindows\s*=[^=]/.test(text), false, file + ' writes the case windows');
    assert.equal(/localStorage|sessionStorage|console\.(log|info|debug)/.test(text), false, file + ' stores or logs');
  }
  const flow = read('src/lib/serversFlow.svelte.ts');
  assert.equal(/\b(password|passphrase|secret)\s*=\s*\$state/i.test(flow), false);
  const connect = read('src/components/servers/ConnectStep.svelte');
  assert.match(connect, /if \(await flow\.connect\([^\n]+\)\) clearSecrets\(\)/);
  assert.match(connect, /if \([^\n]*await flow\.saveSecret\([^\n]+\)\) clearSecrets\(\)/);
  assert.equal(/finally \{[^}]*clearSecrets\(\)/.test(connect), false);
});

/* ------------------------------------------------- what a folder answer means */

test('a folder that answered with no files is a warning and the verdict is empty', () => {
  const empty = { host: { os: 'windows', description: 'Windows Server', clockOffset: 0 }, folders: [{ kind: 'iis', path: 'C:\\inetpub\\logs\\LogFiles\\W3SVC1', ok: true, files: 0 }] };
  const line = sv.folderLine(empty.folders[0]);
  assert.equal(line.level, 'warn');
  assert.match(line.note, /Find folders/);
  assert.equal(sv.testVerdict(empty), 'empty');
  assert.match(sv.emptyFolderNote('blackbox'), /recorder/);
  assert.match(sv.emptyFolderNote('other'), /remove/i);
});

test('suggestions skip sources that are missing, unreadable, empty, unusable or already allowed', () => {
  const src = (over) => ({ id: 'x', kind: 'iis', label: 'IIS site', dir: 'D:\\Logs\\W3SVC2', pattern: '*.log', origin: 'default', exists: true, readable: true, files: 4, bytes: 10, newestUnix: 0, folder: 'iis', allowed: false, ...over });
  const discovery = { sources: [src({}), src({ dir: 'D:\\Logs\\W3SVC3', exists: false }), src({ dir: 'D:\\Logs\\W3SVC4', readable: false }), src({ dir: 'D:\\Logs\\W3SVC5', files: 0 }), src({ dir: 'relative' }), src({ dir: 'd:\\logs\\w3svc2' }), src({ dir: 'D:\\Logs\\W3SVC6', folder: 'mystery', label: '' })] };
  const out = sv.suggestionsFrom(discovery, {});
  assert.deepEqual(out.map((s) => [s.kind, s.path]), [['iis', 'D:\\Logs\\W3SVC2'], ['other', 'D:\\Logs\\W3SVC6']]);
  assert.deepEqual(sv.suggestionsFrom(discovery, { iis: ['d:\\logs\\W3SVC2'] }).map((s) => s.path), ['D:\\Logs\\W3SVC6']);
  assert.deepEqual(sv.suggestionsFrom(null, {}), []);
  assert.deepEqual(sv.patternsFrom({ sources: [src({}), src({ pattern: '' })] }), [{ dir: 'D:\\Logs\\W3SVC2', pattern: '*.log' }]);
});

test('a pattern goes into the pull body only when it is safe', () => {
  const target = { machine: 'm', pullKind: 'iis', dir: 'D:\\Logs' };
  assert.equal(sv.buildPullBody(target, 5, undefined, '*.log').pattern, '*.log');
  assert.equal(sv.buildPullBody(target, 5, undefined, '..\\*').pattern, sv.safePattern('..\\*'));
  assert.equal(sv.buildPullBody(target, 5).pattern, sv.safePattern(undefined));
});

/* ------------------------------------------------------- remembered machines */

const mem = loadTypeScript('src/lib/serversMemory.ts');
const pick = loadTypeScript('src/lib/serversPick.ts');

test('machine memory records checks, pulls and patterns without mutating, and survives bad storage', () => {
  const t1 = new Date('2026-11-27T10:00:00Z');
  const a = mem.recordCheck({}, 's', 'm1', t1, true);
  assert.equal(mem.machineMemory(a, 's', 'm1').connected, t1.toISOString());
  assert.equal(mem.machineMemory(a, 's', 'm1').blackbox, true);
  const b = mem.recordCheck(a, 's', 'm1', t1, undefined);
  assert.equal(mem.machineMemory(b, 's', 'm1').blackbox, true);
  const c = mem.recordPull(b, 's', 'm1', t1);
  assert.equal(mem.machineMemory(c, 's', 'm1').pulled, t1.toISOString());
  assert.equal(mem.machineMemory(a, 's', 'm1').pulled, undefined);
  const d = mem.recordPatterns(c, 's', 'm1', [{ dir: 'D:\\x', pattern: '*.log' }, { dir: 'D:\\y', pattern: '' }]);
  assert.equal(mem.patternFor(d, 's', 'm1', 'D:\\x'), '*.log');
  assert.equal(mem.patternFor(d, 's', 'm1', 'D:\\y'), '');
  assert.equal(mem.recordPatterns(d, 's', 'm1', []), d);
  assert.deepEqual(mem.forgetServer(d, 's'), {});
  const store = new Map();
  const fake = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
  mem.saveMemory(fake, d);
  assert.deepEqual(mem.loadMemory(fake), d);
  mem.saveMemory({ getItem: () => null, setItem: () => { throw new Error('full'); } }, d);
  mem.saveMemory(null, d);
  assert.deepEqual(mem.loadMemory(null), {});
  store.set(mem.MEMORY_KEY, '{not json');
  assert.deepEqual(mem.loadMemory(fake), {});
  assert.deepEqual(mem.cleanMemory({ s: { m: { connected: 'nope', pulled: 5, blackbox: 'yes', patterns: { a: 1, b: '*.x' } }, bad: 3 }, t: 4 }), { s: { m: { patterns: { b: '*.x' } } } });
  assert.deepEqual(mem.cleanMemory([]), {});
});

const machine = (id, over = {}) => ({ id, state: 'accepted', online: true, ...over });

test('the machine list searches, filters, orders and selects in bulk', () => {
  const machines = [machine('web-1'), machine('web-2', { online: false }), machine('db-1'), machine('sql-9', { state: 'pending' })];
  const T = (h) => new Date(Date.UTC(2026, 10, 27, h)).toISOString();
  const memory = { s: { 'db-1': { connected: T(8), blackbox: true }, 'web-1': { connected: T(9) } } };
  assert.equal(pick.matchesQuery('BG-SRV-UK-01', 'srv uk'), true);
  assert.equal(pick.matchesQuery('web-1', 'db'), false);
  assert.equal(pick.matchesQuery('web-1', '  '), true);
  assert.deepEqual(pick.pickRows(machines, memory, 's', '', 'all').map((r) => r.machine.id), ['web-1', 'db-1', 'web-2', 'sql-9']);
  assert.deepEqual(pick.pickRows(machines, memory, 's', 'web', 'all').map((r) => r.machine.id), ['web-1', 'web-2']);
  assert.deepEqual(pick.pickRows(machines, memory, 's', '', 'before').map((r) => r.machine.id), ['web-1', 'db-1']);
  assert.deepEqual(pick.pickRows(machines, memory, 's', '', 'blackbox').map((r) => r.machine.id), ['db-1']);
  assert.deepEqual(pick.pickRows(machines, memory, 's', '', 'online').map((r) => r.machine.id), ['web-1', 'db-1', 'sql-9']);
  assert.deepEqual(pick.filterCounts(machines, memory, 's'), { all: 4, online: 3, before: 2, blackbox: 1 });
  const rows = pick.pickRows(machines, memory, 's', '', 'all');
  assert.deepEqual(rows.map((r) => r.eligible), [true, true, false, false]);
  const sel = pick.selectShown(['db-1'], rows);
  assert.deepEqual(sel, ['db-1', 'web-1']);
  assert.deepEqual(pick.clearShown(['db-1', 'web-1', 'zzz'], rows.slice(0, 2)), ['zzz']);
  const many = Array.from({ length: 30 }, (_, i) => machine('m' + i));
  const big = pick.selectShown([], pick.pickRows(many, {}, 's', '', 'all'));
  assert.equal(big.length, 30);
});

test('how long ago reads in plain words', () => {
  const now = Date.UTC(2026, 10, 27, 12);
  const ago = (ms) => new Date(now - ms).toISOString();
  assert.equal(pick.relativeAgo(undefined, now), '');
  assert.equal(pick.relativeAgo('junk', now), '');
  assert.equal(pick.relativeAgo(ago(10_000), now), 'just now');
  assert.equal(pick.relativeAgo(ago(60_000), now), '1 minute ago');
  assert.equal(pick.relativeAgo(ago(5 * 60_000), now), '5 minutes ago');
  assert.equal(pick.relativeAgo(ago(3 * HOUR), now), '3 hours ago');
  assert.equal(pick.relativeAgo(ago(3 * DAY), now), '3 days ago');
  assert.equal(pick.relativeAgo(ago(90 * DAY), now), new Date(now - 90 * DAY).toISOString().slice(0, 10));
  assert.equal(pick.historyText({}, now), '');
  assert.equal(pick.historyText({ connected: ago(5 * 60_000), pulled: ago(2 * HOUR) }, now), 'Connected 5 minutes ago, last pulled 2 hours ago');
});

test('the reach step runs the real check for each machine once until folders change', async () => {
  const checked = [];
  const result = { host: { os: 'linux', description: 'Linux', clockOffset: 0 }, folders: [] };
  const flow = makeFlow({
    test: async (id, machine) => { checked.push([id, machine]); return result; },
    sources: async () => ({ found: false })
  });
  flow.server = savedServer({ minionIds: ['web-1', 'db-1'] });
  flow.step = 'reach';
  await Promise.all([flow.testAll(), flow.testAll()]);
  await flow.testAll();
  assert.deepEqual(checked, [['saved', 'web-1'], ['saved', 'db-1']]);
  assert.equal(flow.tests['web-1'].result, result);
  flow.tests = {};
  await flow.testAll();
  assert.equal(checked.length, 4);
});

test('many machines: tests and folder lookups wait out the per-minute limit and every machine is checked', async () => {
  let calls = 0, waits = 0, inFlight = 0, most = 0;
  const result = { host: { os: 'linux', description: 'Linux', clockOffset: 0 }, folders: [] };
  // Like the app: 60 connections a minute, then refused until the wait is over.
  const limited = async (answer) => {
    if (calls >= 60) throw new sv.ServersError({ status: 429, reason: 'rate', error: 'Too many tries in a minute.' });
    calls++; most = Math.max(most, ++inFlight);
    await Promise.resolve();
    inFlight--;
    return answer;
  };
  const order = [];
  const { ServersFlow } = loadTypeScript('src/lib/serversFlow.svelte.ts', { './serversApi': { serversApi: {
    test: (_id, m) => { order.push('t' + m); return limited(result); }, sources: (_id, m) => { order.push('s' + m); return limited({ found: false }); }
  } }, './servers': sv });
  const said = new Set();
  const flow = new ServersFlow({ windows: () => null, now: () => NOW, sleep: async () => { for (const m of Object.keys(flow.rateWaiting)) said.add(m); if (++waits % 12 === 0) calls = 0; } });
  const ids = Array.from({ length: 45 }, (_, i) => 'm' + i);
  flow.server = savedServer({ minionIds: ids });
  flow.step = 'reach';
  await flow.testAll();
  assert.ok(waits > 0);
  // A waiting row can say why, and stops saying it once the call goes through.
  assert.ok(said.size > 0);
  assert.deepEqual(Object.keys(flow.rateWaiting), []);
  assert.equal(most, 1);
  // Twenty are checked, then their folders found, before the twenty-first is asked.
  assert.ok(order.indexOf('sm19') < order.indexOf('tm20') && order.indexOf('tm19') < order.indexOf('sm0'));
  assert.deepEqual(ids.filter((m) => flow.tests[m]?.state !== 'done' || flow.discoveries[m]?.state !== 'done'), []);
});

test('case purpose replans each item using its case windows or the ordinary default', async () => {
  const planned = [];
  const open = fields(NOW - 6 * HOUR, NOW - 3 * HOUR, NOW - 8 * HOUR, NOW - 7 * HOUR);
  const other = fields(NOW - 8 * HOUR, NOW - 5 * HOUR, NOW - 12 * HOUR, NOW - 10 * HOUR);
  const flow = makeFlow({
    plan: async (_id, body) => {
      planned.push(body.sinceHours);
      return { files: [{ name: 'site.log', size: 4 }], skipped: [], bytes: 4 };
    }
  }, { activeCaseId: () => 'open', windows: () => open });
  flow.server = savedServer({ minionIds: ['web-1'] });
  flow.tests['web-1'] = { state: 'done', result: { folders: [{ kind: 'other', path: '/var/log/site', ok: true, files: 1 }] } };
  await flow.openHas();
  assert.deepEqual(flow.pullHours, [8]);
  await flow.setPurpose('other', other);
  assert.equal(flow.caseId, 'other');
  assert.deepEqual(flow.pullHours, [12]);
  await flow.setPurpose('', null);
  assert.equal(flow.caseId, '');
  assert.deepEqual(flow.pullHours, [72]);
  assert.deepEqual(planned, [8, 12, 72]);
});

test('a check that found no folders (the server sends null) reads as empty, never a crash', () => {
  const none = { host: { os: 'windows', description: '', clockOffset: 0 }, folders: null };
  assert.deepEqual(sv.readableTargets('M-1', none), []);
  assert.equal(sv.testVerdict(none), 'none');
  assert.doesNotThrow(() => sv.testChecks(none, 0));
});

test('a plan answer that comes back after a newer range was chosen is dropped (WO32-F02)', async () => {
  const pending = [];
  const flow = makeFlow({ plan: (_id, body) => new Promise((resolve) => pending.push({ body, resolve })) });
  flow.server = savedServer();
  const key = 'web-1|iis|D:\\Logs';
  flow.targets = [{ key, machine: 'web-1', kind: 'iis', pullKind: 'iis', label: 'IIS logs', dir: 'D:\\Logs' }];
  flow.rows[key] = { on: true, range: '72', state: 'idle', plan: null };
  const older = flow.setRange(key, '24');
  const newer = flow.setRange(key, '168');
  assert.equal(pending.length, 2);
  assert.deepEqual(pending.map((p) => p.body.sinceHours), [24, 168]);
  const weekPlan = { kind: 'iis', dir: 'D:\\Logs', files: [{ name: 'week.log', size: 7, mtime: '' }], skipped: [], bytes: 7 };
  const dayPlan = { kind: 'iis', dir: 'D:\\Logs', files: [], skipped: [], bytes: 0 };
  pending[1].resolve(weekPlan);
  await newer;
  pending[0].resolve(dayPlan);
  await older;
  assert.equal(flow.rows[key].range, '168');
  assert.equal(flow.rows[key].plan, weekPlan);
  assert.equal(flow.rows[key].state, 'ok');
  assert.equal(flow.rows[key].on, true);
});

test('one range for all servers drops a single-row plan read still running (WO32 review)', async () => {
  const pending = [];
  const tick = () => new Promise((r) => setImmediate(r));
  const flow = makeFlow({ plan: (_id, body) => new Promise((resolve) => pending.push({ body, resolve })) });
  flow.server = savedServer();
  const a = 'web-1|iis|D:\\Logs', b = 'db-1|iis|D:\\Logs';
  flow.targets = [
    { key: a, machine: 'web-1', kind: 'iis', pullKind: 'iis', label: 'IIS logs', dir: 'D:\\Logs' },
    { key: b, machine: 'db-1', kind: 'iis', pullKind: 'iis', label: 'IIS logs', dir: 'D:\\Logs' }
  ];
  flow.rows[a] = { on: true, range: '72', state: 'ok', plan: null };
  flow.rows[b] = { on: true, range: '72', state: 'ok', plan: null };
  flow.step = 'has';
  const plan = (name) => ({ kind: 'iis', dir: 'D:\\Logs', files: [{ name, size: 1, mtime: '' }], skipped: [], bytes: 1 });
  const single = flow.setRange(b, '24');
  const all = flow.setAllRanges('168');
  assert.deepEqual(pending.map((p) => [p.body.sinceHours]), [[24], [168]]);
  const dayPlan = plan('day.log');
  pending[0].resolve(dayPlan);
  await single;
  await tick();
  pending[1].resolve(plan('a-week.log'));
  await tick();
  assert.equal(pending.length, 3, 'a 168-hour read is made for B');
  assert.equal(pending[2].body.sinceHours, 168);
  const weekPlan = plan('b-week.log');
  pending[2].resolve(weekPlan);
  await all;
  assert.equal(flow.rows[b].range, '168');
  assert.equal(flow.rows[b].plan, weekPlan);
  assert.equal(flow.rows[b].state, 'ok');
});

/* ------------------------------------------------ BL-AUD-084: approved wizard prototype wording */

test('BL-AUD-084: the range choices use the approved wizard prototype words', () => {
  assert.equal(sv.rangeLabel('window'), 'Case window only');
  assert.equal(sv.rangeLabel('case'), 'Case window + reference');
  assert.equal(sv.rangeLabel('24'), 'Last 24 hours');
  assert.equal(sv.rangeLabel('72'), 'Last 3 days');
  assert.equal(sv.rangeLabel('168'), 'Last 7 days');
});

test('BL-AUD-084: connect, trust and copy words match the approved wizard prototype', () => {
  assert.equal(SV_TEXT.fieldHost, 'Salt master address');
  assert.equal(SV_TEXT.trustPurpose, 'Compare this ID with the one your admin gives you.');
  assert.equal(SV_TEXT.trustGood, 'The fingerprint from your PC and the one from the server are the same. If they differ, stop and tell your admin.');
  assert.equal(SV_TEXT.commandsToRun, 'Commands to run');
  assert.equal(SV_TEXT.copyAdminNote, 'Copy a note for your IT admin');
  assert.equal(SV_TEXT.copyQuietNote, 'The link is slow, not broken. Wait up to 3 minutes. If nothing arrives, press Resume the copy.');
  assert.equal(SV_TEXT.copyFileProgress('a.ndjson'), 'Current file progress: a.ndjson');
  const trust = read('src/components/servers/TrustStep.svelte');
  assert.match(trust, /purpose=\{T\.trustPurpose\}/, 'the trust step shows the short purpose line');
  assert.match(trust, /\{T\.trustLead\}/, 'the longer explanation stays on the trust step');
  for (const step of ['TrustStep', 'PickStep', 'ReachStep']) {
    const source = read('src/components/servers/' + step + '.svelte');
    assert.match(source, /copyLabel=\{T\.copyAdminNote\}/, step + ': the admin note has its own copy button words');
  }
  assert.match(read('src/components/servers/CommandBlock.svelte'), /aria-label=\{textLabel\}/, 'the command text has an accessible name');
  assert.match(read('src/components/servers/CopySource.svelte'), /T\.copyFileProgress\(/, 'a copying file bar is named as the current file');
});

test('BL-AUD-084 review: the labelled command text has a role that may carry a name', () => {
  // ARIA 1.2 forbids aria-label on a generic element such as a bare <pre>; screen readers may then never read "Commands to run".
  assert.match(read('src/components/servers/CommandBlock.svelte'), /<pre\b[^>]*\brole="group"[^>]*\baria-label=\{textLabel\}/);
});
