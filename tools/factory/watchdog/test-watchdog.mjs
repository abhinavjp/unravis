import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { command, executeAction, executeAllowed, powershell } from './lib/actions.mjs';
import { atomicWrite, writeLog } from './lib/episodes.mjs';
import { buildPaths } from './lib/paths.mjs';
import { checkHub, lookupWindows, MINUTE, readDesktop, readRegistry, sessionActivity } from './lib/signals.mjs';
import { readTail, readTranscript, TAIL_BYTES } from './lib/transcript-tail.mjs';
import { classifySession } from './lib/classify.mjs';
import { main, runWatchdog } from './watchdog.mjs';
import { hubGet } from '../sweep/hub-jobs.mjs';

const root = fs.mkdtempSync(path.join(path.dirname(fileURLToPath(import.meta.url)), '.watchdog-fixture-'));
const base = Date.parse('2026-11-01T00:00:00Z');
const domain = 'win32:fixture';
const start = String((BigInt(base) + 11644473600000n) * 10000n);
const token = 'fixture-token-not-for-output';
const task = 'Unravis-Housekeeping';
const project = 'C--fixture';
const starts = new Map();
const taken = [];
let now = base;
let response = 'ok';
let requests = 0;
let credentials = true;
const spy = [];
// Fake remote hub: no network. Mirrors hubGet's { ok, data } / { ok:false, reason } contract.
const remote = { url: 'https://hub.invalid', token };
const fakeGet = async (hub, route, opts) => {
  assert.deepEqual(hub, remote);
  assert.equal(route, '/api/jobs?limit=100');
  assert.deepEqual([opts.timeoutMs, opts.maxBytes, opts.follow], [3000, 1024 * 1024, false]);
  requests++;
  if (response === 'html') return { ok: false, reason: 'http 502' };
  if (response === 'redirect') return { ok: false, reason: 'http 302' };
  const jobs = response === 'empty' ? [] : [
    { id: 'delegated', status: 'running', started: base / 1000 - 60, timeout: 10_000 },
    { id: 'overdue', status: 'running', created: base / 1000 - 599.5, timeout: 20 },
    { id: 'probe', status: 'running', owner: 'probe', created: base / 1000 - 999, timeout: 20 },
    ...['done', 'failed', 'error', 'cancelled', 'canceled', 'timeout', 'timed_out', 'aborted'].map((status) => ({
      id: status, status, created: base / 1000 - 999, timeout: 20,
    })),
  ];
  return { ok: true, data: { items: jobs, total: jobs.length } };
};
const loadHub = () => credentials ? { hub: remote } : { reason: 'no credentials file' };

function put(file, contents, age = 0) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, typeof contents === 'string' ? contents : JSON.stringify(contents));
  fs.utimesSync(file, new Date(base - age * MINUTE), new Date(base - age * MINUTE));
}

const fail = { all: false, starts: false, tasks: false };
let lookups = 0;
let running = 0;
let overlap = false;
const options = {
  lookupWindows: (pids, names) => lookupWindows(pids, names, async (script) => {
    lookups++;
    overlap ||= running++ > 0;
    await new Promise((resolve) => setImmediate(resolve));
    running--;
    assert(script.includes('Get-Process -Id') || !pids.length);
    assert(script.includes('Get-ScheduledTaskInfo'));
    spy.push(script);
    if (fail.all) throw new Error('timed out');
    return JSON.stringify({
      starts: fail.starts ? null : [...starts].filter(([pid]) => pids.includes(pid)).map(([pid, time]) => ({ pid, start: time })),
      tasks: fail.tasks ? null : [
        { name: task, state: 'Ready', lastRunTime: new Date(base - 181 * MINUTE).toISOString(), lastTaskResult: 1 },
        { name: 'Homestretch-AutoRedeploy', state: 'Disabled', lastRunTime: null },
        { name: 'Unravis rc slot', state: 'Ready', lastRunTime: null },
        { name: 'unwatched', state: 'Ready', lastRunTime: null },
      ],
    });
  }),
  checkHub: (paths, at) => checkHub(paths, at, { load: loadHub, get: fakeGet }),
  execute: (cmd, args) => taken.push([cmd, args]),
};

const markerTime = new Date(base - 20 * MINUTE).toISOString();
const limit = (minute) => ({
  type: 'assistant', apiError: 'usage_limit_reached',
  quotaLimits: { resetsAt: (base + minute * MINUTE) / 1000, status: 'rejected' },
});
const lost = { type: 'assistant', timestamp: markerTime, message: { model: '<synthetic>', content: [
  { type: 'text', text: 'Connection lost mid-response PRIVATE MESSAGE' },
] } };
const netDown = { type: 'system', subtype: 'api_error', timestamp: markerTime, error: { isNetworkDown: true }, retryAttempt: 3, maxRetries: 3 };
let pid = 100;

function session(paths, id, status, age, record = null, overrides = {}) {
  const registry = {
    pid: ++pid, sessionId: id, cwd: 'C:\\fixture', status, name: `Session ${id}`, pidDomain: domain,
    procStart: start, updatedAt: base - age * MINUTE, ...overrides,
  };
  const file = path.join(paths.claudeHome, 'sessions', `${pid}.json`);
  put(file, registry);
  if (id !== 'gone') starts.set(pid, id === 'healthy' ? String(BigInt(start) + 20_000_000n) : start);
  const transcript = path.join(paths.claudeHome, 'projects', project, `${id}.jsonl`);
  if (record) put(transcript, JSON.stringify(record) + '\n' + ['data-flow-records', 'cost-state', 'last-prompt',
    'file-history-snapshot', 'tools-used', 'derived-from', 'attachment', 'queue-operation', 'api-request-end']
    .map((type) => JSON.stringify({ type })).join('\n'), age);
  return transcript;
}

try {
  const flags = [
    '--json', '--once', '--state-dir', path.join(root, 'state'), '--claude-home', path.join(root, 'claude'),
    '--desktop-root', path.join(root, 'desktop'), '--temp-root', root,
  ];
  const env = { WATCHDOG_HOST_DOMAIN: domain };
  const paths = buildPaths(flags, env, () => now);
  assert.equal(buildPaths([...flags, '--now', markerTime], env).now(), Date.parse(markerTime));
  assert.throws(() => buildPaths([...flags, '--hub-url', 'http://127.0.0.1:1'], env), /Unknown option/u);
  assert.throws(() => buildPaths([...flags, '--hub-token-file', 'x'], env), /Unknown option/u);
  const cases = [
    ['healthy', 'healthy-long-run', 'busy', 2], ['idle', 'intentional-idle', 'idle', 2000, limit(-10)],
    ['pending', 'pending-decision', 'busy', 110, lost], ['delegated', 'delegated-job', 'busy', 30],
    ['limited', 'usage-limited', 'busy', 80, limit(15)], ['limit-due', 'limit-reset-due', 'busy', 90, limit(-40)],
    ['network', 'disconnected', 'idle', 30, netDown], ['lost', 'disconnected', 'busy', 21, lost],
    ['stalled', 'stalled', 'busy', 100], ['gone', 'dead-record', 'busy', 100, limit(-10)],
    ['reused', 'dead-record', 'busy', 100, lost, { procStart: String(BigInt(start) - 20_000_001n) }],
    ['foreign', 'dead-record', 'busy', 100, limit(10), { pidDomain: 'win32:other' }],
    ['output', 'healthy-long-run', 'busy', 100, { type: 'user' }],
    ['subagents', 'healthy-long-run', 'busy', 100], ['tool-results', 'healthy-long-run', 'busy', 100],
    ['archived', 'stalled', 'busy', 110], ['text-only', 'stalled', 'busy', 105, { ...lost, message: { ...lost.message, model: 'real' } }],
    ['still-retrying', 'stalled', 'busy', 105, { ...netDown, retryAttempt: 2 }],
  ];
  for (const [id, , status, age, record, overrides] of cases) session(paths, id, status, age, record, overrides);
  const registry = path.join(paths.claudeHome, 'sessions');
  put(path.join(registry, 'bad.json'), '{');
  put(path.join(registry, 'ignore.key'), '[unparsed]');
  const vanished = path.join(registry, 'vanished.json');
  put(vanished, '{}');
  const readdir = fs.readdirSync;
  try {
    fs.readdirSync = (dir, flags) => {
      const entries = readdir(dir, flags);
      if (dir === registry) fs.unlinkSync(vanished);
      return entries;
    };
    assert.equal(readRegistry(paths.claudeHome).invalid, 2);
  } finally {
    fs.readdirSync = readdir;
  }
  assert.equal(readRegistry(path.join(root, 'missing')).sessions.length, 0);
  put(path.join(root, 'claude', 'random', 'output', 'tasks', 'foreground.output'), 'never read', 1);
  for (const id of ['subagents', 'tool-results']) {
    put(path.join(paths.claudeHome, 'projects', project, id, id, 'nested', 'activity'), 'never read', 1);
  }
  const desktop = path.join(paths.desktopRoot, 'account', 'claude-code-sessions', 'workspace', 'thread');
  const staleDesktop = path.join(desktop, 'local_stale.json');
  const largeDesktop = path.join(desktop, 'local_large.json');
  put(staleDesktop, { cliSessionId: 'stale', lastActivityAt: base }, 8 * 24 * 60);
  put(largeDesktop, { cliSessionId: 'large', lastActivityAt: base, padding: 'x'.repeat(512 * 1024) });
  const readFile = fs.readFileSync;
  const skippedReads = [];
  try {
    fs.readFileSync = (file, ...args) => {
      if ([staleDesktop, largeDesktop].includes(file)) skippedReads.push(file);
      return readFile(file, ...args);
    };
    const metadata = readDesktop(paths.desktopRoot, base);
    assert.deepEqual(skippedReads, []);
    assert.equal(metadata.size, 0);
  } finally {
    fs.readFileSync = readFile;
  }
  for (const id of ['pending', 'limit-due', 'archived']) {
    put(path.join(desktop, `local_${id}.json`), {
      cliSessionId: id, lastActivityAt: base - 80 * MINUTE, isArchived: id === 'archived',
      postTurnSummary: { needs_action: id !== 'limit-due', status_category: 'PRIVATE MESSAGE' },
      remoteControlSpawn: { ccrSessionId: 'ccr-1', projectThreadChild: 'thread-1', folder: 'PRIVATE MESSAGE' },
    });
  }
  const huge = path.join(root, 'huge.jsonl');
  put(huge, 'a'.repeat(1024 * 1024) + '\n' + JSON.stringify(lost));
  const tail = readTranscript(huge, base);
  assert.equal(tail.bytesRead, TAIL_BYTES + 1);
  assert.equal(tail.marker.kind, 'synthetic-connection-lost');
  const lines = [];
  const first = await main(flags, { ...options, env, clock: paths.now, print: (line) => lines.push(line) });
  assert.deepEqual(JSON.parse(lines[0]), first);
  assert.equal(lines.length, 1);
  assert(!lines.join('\n').includes(token), '--json stdout leaks the token');
  for (const [id, expected] of cases) assert.equal(first.classifications.find((row) => row.id === `session:${id}`)?.class, expected, id);
  assert.deepEqual(first.classifications.filter((row) => row.kind === 'job').map((row) => row.id), ['job:overdue']);
  assert.equal(first.counts['task-info'], 2);
  assert.equal(first.counts['task-overdue'], 1);
  assert.equal(first.invalidRegistry, 1);
  assert.equal(first.deadRecords, 3);
  assert.deepEqual(first.open, []);
  assert.equal(first.hub.status, 'ok');
  assert(!first.classifications.some((row) => row.kind === 'hub'), 'remote hub ok: no hub row');
  assert(spy.length > 0 && spy.every((script) => !/docker/iu.test(script)), 'no docker command');
  const escalation = path.join(paths.stateDir, 'escalation.dryrun.json');
  assert.deepEqual(JSON.parse(fs.readFileSync(escalation, 'utf8')).open, []);
  const originalFile = fs.statSync(escalation).ino;
  const second = await runWatchdog(paths, options);
  assert.notEqual(fs.statSync(escalation).ino, originalFile);
  assert.deepEqual(JSON.parse(fs.readFileSync(escalation, 'utf8')).open, second.open);
  assert.equal(new Set(second.open.map((row) => row.id)).size, second.open.length);
  assert.deepEqual(second.open.find((row) => row.id === 'session:limit-due').subject,
    { sessionId: 'limit-due', name: 'Session limit-due', ccrSessionId: 'ccr-1', projectThreadChild: 'thread-1' });
  const taskCommand = ['Start-ScheduledTask', ['-TaskName', task]];
  assert.deepEqual(second.actions, [{ command: taskCommand.flat().join(' '), result: 'would run' }]);
  assert.deepEqual(taken, []);
  // Item 3: a failed process-start lookup must not turn live sessions into dead records.
  const sessionEntries = () => Object.fromEntries(Object.entries(JSON.parse(fs.readFileSync(path.join(paths.stateDir, 'watchdog.dryrun.json'), 'utf8')).subjects)
    .filter(([id]) => id.startsWith('session:')));
  const beforeStarts = sessionEntries();
  assert(Object.keys(beforeStarts).length > 0);
  const lookupsBefore = lookups;
  for (const mode of ['starts', 'all']) {
    fail[mode] = true;
    const blind = await runWatchdog(paths, options);
    fail[mode] = false;
    assert(blind.unknown.includes('unknown: process start lookup failed'));
    assert.equal(blind.deadRecords, 1);
    assert.equal(blind.classifications.find((row) => row.id === 'session:gone'), undefined);
    assert.equal(blind.classifications.find((row) => row.id === 'session:healthy'), undefined);
    assert.deepEqual(sessionEntries(), beforeStarts);
  }
  assert.equal(lookups, lookupsBefore + 2, 'one PowerShell call per run');
  assert(!overlap, 'lookups overlapped');
  // Item 8: dry-run keeps to its own files.
  assert(!fs.existsSync(path.join(paths.stateDir, 'watchdog.json')));
  assert(!fs.existsSync(path.join(paths.stateDir, 'escalation.json')));
  response = 'html';
  const htmlLines = [];
  await main(flags, { ...options, env, clock: paths.now, print: (line) => htmlLines.push(line) });
  response = 'ok';
  assert(!htmlLines.join('\n').includes(token), '--json stdout leaks the token');
  await assert.rejects(executeAction(['docker', ['restart', 'fj-hub']], options.execute), /allowlist/u);
  const lock = path.join(paths.stateDir, 'watchdog.dryrun.json.lock');
  fs.writeFileSync(lock, JSON.stringify({ pid: process.pid, time: Date.now() }));
  assert.equal((await runWatchdog(paths, options)).skipped, 'locked');
  fs.writeFileSync(lock, JSON.stringify({ pid: process.pid, time: Date.now() - 11 * MINUTE }));
  assert.equal((await runWatchdog(paths, options)).skipped, undefined);
  assert(!fs.existsSync(lock));

  const isolated = { ...paths, claudeHome: path.join(root, 'empty'), desktopRoot: path.join(root, 'empty'),
    stateDir: path.join(root, 'isolated'), act: true };
  const stateFile = path.join(isolated.stateDir, 'watchdog.json');
  const state = () => JSON.parse(fs.readFileSync(stateFile, 'utf8'));
  response = 'html';
  const html = await runWatchdog(isolated, options);
  assert.equal(html.hub.status, 'unknown');
  assert.equal(html.counts['hub-stalled-job'], undefined);
  assert.deepEqual(html.open, []);
  response = 'redirect';
  const beforeRedirect = requests;
  assert.equal((await runWatchdog(isolated, options)).hub.status, 'unknown');
  assert.equal(requests, beforeRedirect + 1);
  response = 'empty';
  const taskEntry = () => state().subjects[`task:${task}`];
  assert.equal(taskEntry().nextAttemptAt, base + 5 * MINUTE);
  for (const [minutes, attempts, next] of [[4, 1, 5], [5, 2, 20], [19, 2, 20], [20, 3, 65], [65, 3, 65]]) {
    now = base + minutes * MINUTE;
    await runWatchdog(isolated, options);
    assert.equal(taskEntry().attempts, attempts);
    assert.equal(taskEntry().nextAttemptAt, base + next * MINUTE);
  }
  for (const [minutes, escalations, next] of [[65, 2, 125], [125, 3, 245], [245, 4, 485], [485, 5, 845], [845, 6, 1205]]) {
    now = base + minutes * MINUTE;
    const current = await runWatchdog(isolated, options);
    assert.equal(current.open[0].escalations, escalations);
    assert.equal(taskEntry().nextEscalationAt, base + next * MINUTE);
  }
  assert.deepEqual(taken, [taskCommand, taskCommand, taskCommand]);
  const withTasks = (tasks) => ({ ...options, lookupWindows: () => ({ starts: new Map(), tasks }) });
  const noTasks = withTasks([]);
  const recovered = await runWatchdog(isolated, withTasks([{ name: task, state: 'Ready', lastRunTime: now }]));
  assert.deepEqual(recovered.open, []);
  assert.equal(recovered.counts['task-info'], 1);
  assert.equal(state().history.at(-1).attempts, 3);
  // Item 2: a failed task lookup must not close the episode or reset attempts.
  const flap = { ...isolated, stateDir: path.join(root, 'flap') };
  const flapEntry = () => JSON.parse(fs.readFileSync(path.join(flap.stateDir, 'watchdog.json'), 'utf8')).subjects[`task:${task}`];
  const flapNow = base + 2000 * MINUTE;
  const flapRun = (minutes, failing) => {
    now = flapNow + minutes * MINUTE;
    fail.tasks = failing;
    return runWatchdog(flap, options);
  };
  const takenBefore = taken.length;
  await flapRun(0, false);
  await flapRun(1, false);
  const opened = flapEntry();
  assert.equal(opened.attempts, 1);
  assert.equal(taken.length, takenBefore + 1);
  for (const minutes of [2, 10]) {
    const failed = await flapRun(minutes, true);
    assert(failed.unknown.includes('unknown: scheduled task lookup failed'));
    assert.deepEqual(flapEntry(), opened, 'failed task probe changed the entry');
    assert.deepEqual(JSON.parse(fs.readFileSync(path.join(flap.stateDir, 'escalation.json'), 'utf8')).unknown, failed.unknown);
    assert.equal(taken.length, takenBefore + 1);
  }
  await flapRun(10, false);
  assert.equal(flapEntry().attempts, 2);
  const afterSecond = { ...flapEntry() };
  await flapRun(11, true);
  assert.deepEqual(flapEntry(), afterSecond);
  await flapRun(11, false);
  assert.equal(flapEntry().attempts, 2);
  assert.equal(flapEntry().consecutive, afterSecond.consecutive + 1);
  assert.equal(taken.length, takenBefore + 2);
  fail.tasks = false;
  now = base;

  // Item 9: delegated verdict links by owner or remote_id; unlinked jobs have a shorter window.
  const delegateSession = { sessionId: 'sid', name: 'My session', status: 'busy' };
  const delegateRow = (age, jobs, desktop = null) => classifySession({
    session: delegateSession, desktop, dead: null, activity: { at: base - age * MINUTE, marker: null }, jobs, now: base, stallMinutes: 45,
  });
  assert.equal(delegateRow(80, [{ owner: 'sid' }]).class, 'delegated-job');
  assert.equal(delegateRow(80, [{ owner: 'My session' }]).class, 'delegated-job');
  assert.equal(delegateRow(80, [{ remoteId: 'ccr-9' }], { ccrSessionId: 'ccr-9' }).class, 'delegated-job');
  const unlinked = delegateRow(60, [{ owner: 'someone' }]);
  assert.equal(unlinked.class, 'delegated-job');
  assert.match(unlinked.reason, /unlinked in-flight hub job/u);
  assert.equal(delegateRow(70, [{ owner: 'someone' }]).class, 'stalled');
  assert.equal(delegateRow(70, [{}]).class, 'stalled');

  const hubOptions = { ...noTasks, checkHub: (p, at) => checkHub(p, at, { load: loadHub, get: async () => ({ ok: false, reason: 'network ECONNREFUSED' }) }) };
  for (const count of [1, 2, 3]) {
    const run = await runWatchdog(isolated, hubOptions);
    assert.equal(run.hub.unknownRuns, count);
    assert.equal(run.open.length, count === 3 ? 1 : 0);
    assert.equal(run.classifications.filter((row) => row.class === 'hub-unreachable').length, count === 3 ? 1 : 0);
    assert.deepEqual(run.actions, []);
  }
  {
    const row = (await runWatchdog(isolated, hubOptions)).open.find((r) => r.class === 'hub-unreachable');
    assert.equal(row.subject.name, 'remote-hub');
    assert.match(row.suggestedAction, /remote Runner Hub/u);
    assert(!JSON.stringify(row).match(/hub\.invalid|fixture-token|docker|fj-hub/iu), 'row names no host, token or docker');
    assert.deepEqual(taken.filter(([cmd]) => cmd === 'docker'), [], 'no docker recovery');
  }
  // Missing credentials: unknown with a reason, no crash.
  credentials = false;
  const noCreds = await checkHub(paths, base, { load: loadHub, get: fakeGet });
  assert.deepEqual(noCreds, { status: 'unknown', reason: 'no remote hub credentials', jobs: [] });
  const realLoad = await checkHub(paths, base, { env: { HUB_ENV: path.join(root, 'missing.env') }, get: () => assert.fail('no request') });
  assert.equal(realLoad.reason, 'no remote hub credentials');
  const noCredPaths = { ...isolated, stateDir: path.join(root, 'nocreds') };
  const noCredOptions = { ...noTasks, checkHub: (p, at) => checkHub(p, at, { load: loadHub, get: fakeGet }) };
  let credRun;
  for (let i = 0; i < 3; i++) credRun = await runWatchdog(noCredPaths, noCredOptions);
  assert.equal(credRun.hub.status, 'unknown');
  assert.equal(credRun.open.find((r) => r.kind === 'hub').class, 'hub-unreachable');
  credentials = true;
  // hubGet: 1 MiB cap, no redirect following, timeout, one attempt.
  const stub = (body, status = 200) => async (url, init) => {
    assert.equal(url, 'https://hub.invalid/x');
    assert.equal(init.redirect, 'manual');
    assert(init.signal instanceof AbortSignal);
    return new Response(body, { status });
  };
  const opts = { timeoutMs: 3000, maxBytes: 1024 * 1024, retry: false, follow: false };
  assert.deepEqual(await hubGet(remote, '/x', { ...opts, fetchFn: stub('{"items":[]}') }), { ok: true, data: { items: [] } });
  assert.deepEqual(await hubGet(remote, '/x', { ...opts, fetchFn: stub(' '.repeat(1024 * 1024 + 1)) }), { ok: false, reason: 'response too large' });
  assert.deepEqual(await hubGet(remote, '/x', { ...opts, fetchFn: stub('', 302) }), { ok: false, reason: 'http 302' });
  let attempts = 0;
  await hubGet(remote, '/x', { ...opts, fetchFn: async () => { attempts++; return new Response('', { status: 503 }); } });
  assert.equal(attempts, 1);
  const hubTimeout = await hubGet(remote, '/x', { ...opts, fetchFn: async () => { throw Object.assign(new Error('t'), { name: 'TimeoutError' }); } });
  assert.deepEqual(hubTimeout, { ok: false, reason: 'timeout' });
  for (const dir of [paths.stateDir, isolated.stateDir]) {
    assert.deepEqual(fs.readdirSync(dir).sort(), dir === paths.stateDir
      ? ['escalation.dryrun.json', 'watchdog.dryrun.json', 'watchdog.log'] : ['escalation.json', 'watchdog.json', 'watchdog.log']);
    for (const name of fs.readdirSync(dir)) assert(!/PRIVATE MESSAGE|fixture-token-not-for-output/u.test(fs.readFileSync(path.join(dir, name), 'utf8')));
  }
  const log = path.join(root, 'rotation.log');
  for (const [length, count] of [[4, 300], [1000, 33]]) {
    await atomicWrite(log, ('x'.repeat(length) + '\n').repeat(350));
    await writeLog(log, 'last');
    const contents = fs.readFileSync(log, 'utf8');
    assert(contents.endsWith('last\n'));
    assert.equal(contents.trimEnd().split('\n').length, count);
    assert(Buffer.byteLength(contents) <= 32 * 1024);
  }
  // Item 6: an invalid state file is set aside as .bad and the run starts fresh.
  const bad = stateFile + '.bad';
  put(bad, 'older bad file');
  put(stateFile, '{');
  const reset = await runWatchdog(isolated, noTasks);
  assert.equal(reset.stateReset, true);
  assert.equal(fs.readFileSync(bad, 'utf8'), '{');
  assert.equal(state().schema, 1);
  assert(fs.readFileSync(path.join(isolated.stateDir, 'watchdog.log'), 'utf8').includes('watchdog.json.bad'));
  put(stateFile, JSON.stringify({ schema: 1, subjects: { 'task:x': { class: 'stalled' } }, history: [] }));
  assert.equal((await runWatchdog(isolated, noTasks)).stateReset, true);
  assert.equal(JSON.parse(fs.readFileSync(bad, 'utf8')).subjects['task:x'].class, 'stalled');

  // Items 1 and 10: timeouts, and a real subprocess kill through executeAllowed.
  const seen = [];
  const slow = (cmd, args, timeout) => {
    seen.push([cmd, timeout]);
    return command(process.execPath, ['-e', 'setTimeout(() => {}, 5000)'], 150);
  };
  const killed = (error) => error.killed === true;
  await assert.rejects(async () => executeAllowed('docker', ['start', 'fj-hub'], slow), /outside/u);
  await assert.rejects(executeAllowed('Start-ScheduledTask', ['-TaskName', task], slow), killed);
  assert.deepEqual(seen, [['powershell.exe', 30_000]]);
  await assert.rejects(async () => executeAllowed('Start-ScheduledTask', ['-TaskName', 'Unravis-FactoryWatchdog-Test'], slow), /outside/u);
  await assert.rejects(async () => executeAllowed('docker', ['start', 'other'], slow), /outside/u);
  seen.length = 0;
  await assert.rejects(powershell('x', undefined, slow), killed);
  assert.deepEqual(seen, [['powershell.exe', 15_000]]);
  taken.length = 0;
  const failedRun = await runWatchdog({ ...isolated, stateDir: path.join(root, 'timeout') }, {
    ...withTasks([{ name: task, state: 'Ready', lastRunTime: null }]), execute: (cmd, args) => executeAllowed(cmd, args, slow),
  });
  assert.deepEqual(failedRun.actions, []);
  now = base + 60 * MINUTE;
  const timedOut = await runWatchdog({ ...isolated, stateDir: path.join(root, 'timeout') }, {
    ...withTasks([{ name: task, state: 'Ready', lastRunTime: null }]), execute: (cmd, args) => executeAllowed(cmd, args, slow),
  });
  assert.deepEqual(timedOut.actions.map((action) => action.result), ['failed']);
  assert.equal(timedOut.open[0].attempts, 1);
  now = base;

  // Items 4 and 5: bounded scans.
  const home = path.join(root, 'scan-claude');
  const scanDir = (id) => path.join(home, 'projects', 'C--fixture', id);
  const old = new Date(base - 3 * 24 * 60 * MINUTE);
  for (let i = 0; i < 600; i++) put(path.join(scanDir('cap'), 'subagents', `f${i}`), 'x', 3 * 24 * 60);
  put(path.join(scanDir('deep'), 'subagents', 'a', 'b', 'c', 'fresh'), 'x');
  for (const dir of [path.join('subagents', 'a', 'b', 'c'), path.join('subagents', 'a', 'b'), path.join('subagents', 'a'), 'subagents', '']) {
    fs.utimesSync(path.join(scanDir('deep'), dir), old, old);
  }
  fs.utimesSync(path.join(scanDir('cap'), 'subagents'), old, old);
  fs.utimesSync(scanDir('cap'), old, old);
  const lstat = fs.lstatSync;
  let statCalls = 0;
  try {
    fs.lstatSync = (...args) => { statCalls++; return lstat(...args); };
    const capped = sessionActivity({ sessionId: 'cap', cwd: 'C:\\fixture', status: 'busy' }, undefined, home, [], base);
    assert(statCalls <= 500, `${statCalls} stat calls`);
    assert(capped.at > 0);
    assert.equal(sessionActivity({ sessionId: 'deep', cwd: 'C:\\fixture', status: 'busy' }, undefined, home, [], base).at, 0);
    put(path.join(scanDir('deep'), 'subagents', 'a', 'b', 'shallow'), 'x');
    fs.utimesSync(path.join(scanDir('deep'), 'subagents', 'a', 'b'), old, old);
    assert.equal(sessionActivity({ sessionId: 'deep', cwd: 'C:\\fixture', status: 'busy' }, undefined, home, [], base).at, base);
  } finally {
    fs.lstatSync = lstat;
  }

  const benchmark = { ...isolated, claudeHome: path.join(root, 'benchmark-claude'), stateDir: path.join(root, 'benchmark'), act: false };
  for (let i = 0; i < 150; i++) session(benchmark, `bench-${i}`, 'busy', 2, { type: 'assistant' });
  const timing = await runWatchdog(benchmark, noTasks);
  assert.equal(timing.classifications.length, 150);
  console.log(`150-session fixture run: ${timing.elapsedMs} ms (injected process and task probes)`);
  console.log('test-watchdog ok');
} finally {
  fs.rmSync(root, { recursive: true, force: true });
}

function hashFixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'watchdog-hash-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const source = path.resolve(dir, 'repo', 'tools', 'factory', 'watchdog', 'watchdog.mjs');
  const installed = path.resolve(dir, 'installed', 'watchdog.mjs');
  const manifestFile = path.resolve(dir, 'manifest.json');
  const runtimeDir = path.resolve(dir, 'runtime');
  const runtimeSource = path.join(runtimeDir, 'tools', 'factory', 'watchdog', 'watchdog.mjs');
  fs.mkdirSync(path.dirname(source), { recursive: true });
  fs.mkdirSync(path.dirname(installed), { recursive: true });
  fs.writeFileSync(source, 'original');
  fs.writeFileSync(installed, 'original');
  fs.writeFileSync(manifestFile, JSON.stringify({ schema: 1, files: [{
    source, installed, repoPath: 'tools/factory/watchdog/watchdog.mjs',
    sha256: createHash('sha256').update('original').digest('hex'),
  }] }));
  const paths = buildPaths(['--act', '--state-dir', path.join(dir, 'state'),
    '--claude-home', path.join(dir, 'claude'), '--desktop-root', path.join(dir, 'desktop'),
    '--temp-root', dir], {}, () => base);
  const options = {
    manifestFile, runtimeDir, lookupWindows: () => ({ starts: new Map(), tasks: [] }),
    checkHub: () => ({ status: 'ok', total: 0, jobs: [] }),
    resourceUsage: () => ({ maxRSS: 1024 }),
    monotonicNow: () => 0,
    // The repair start (Unravis-WatchdogRefresh) is recorded, never run against the real Task Scheduler.
    starts: [], execute: async (...action) => { options.starts.push(action.flat().join(' ')); },
  };
  return { dir, source, installed, manifestFile, runtimeDir, runtimeSource, paths, options };
}

test('read-tail-keeps-first-line-when-file-fits', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'wd-tail-'));
  try {
    const file = path.join(dir, 't.jsonl');
    fs.writeFileSync(file, 'ab\ncd');
    // 5 bytes with a limit of 4: the read starts at byte 0, so nothing was cut and the first line stays.
    assert.equal(readTail(file, 4).text, 'ab\ncd');
    assert.equal(readTail(file, 5).text, 'ab\ncd');
    // A limit of 3 starts the read inside the first line, which is dropped as partial.
    assert.equal(readTail(file, 3).text, 'cd');
    // A limit of 2 starts on the newline itself: the line after it is whole.
    assert.equal(readTail(file, 2).text, 'cd');
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('sweep-import-closure-and-installed-layout', async (t) => {
  const here = path.dirname(fileURLToPath(import.meta.url));
  const installer = fs.readFileSync(path.join(here, 'Install-Watchdog.ps1'), 'utf8');
  const fn = installer.match(/function Get-SweepFiles \{[\s\S]*?\n\}\r?\n/u)?.[0];
  assert.ok(fn, 'installer must compute the sweep import closure');
  const ps = process.env.PWSH || (process.platform === 'win32' ? 'powershell.exe' : null);
  if (!ps) return t.skip('PowerShell unavailable');
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "sweep closure's-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const factory = path.join(dir, 'repo', 'tools', 'factory');
  fs.mkdirSync(path.join(factory, 'lib'), { recursive: true });
  fs.cpSync(path.join(here, '..', 'sweep'), path.join(factory, 'sweep'), { recursive: true });
  for (const file of ['cli-util.mjs', 'derived-done.mjs', 'ledger.mjs', 'state.mjs']) {
    fs.copyFileSync(path.join(here, '..', 'lib', file), path.join(factory, 'lib', file));
  }
  for (const file of ['ledger-hub.mjs', 'stages.json', 'evidence-cutover.json']) {
    fs.copyFileSync(path.join(here, '..', file), path.join(factory, file));
  }
  fs.cpSync(path.join(here, '..', 'dashboard', 'peer.mjs'), path.join(factory, 'dashboard', 'peer.mjs'));
  fs.mkdirSync(path.join(dir, 'repo', 'tools', 'ci'), { recursive: true });
  fs.copyFileSync(path.join(here, '..', '..', 'ci', 'check-hub-trailer.mjs'),
    path.join(dir, 'repo', 'tools', 'ci', 'check-hub-trailer.mjs'));
  // A newly introduced, transitive import must be discovered without updating a list.
  fs.appendFileSync(path.join(factory, 'sweep', 'hub-jobs.mjs'), "\nimport './extra.mjs';\n");
  fs.writeFileSync(path.join(factory, 'sweep', 'extra.mjs'), "import '../lib/state.mjs';\nimport '../../../root-extra.mjs';\n");
  fs.writeFileSync(path.join(dir, 'repo', 'root-extra.mjs'), 'export const value = 1;\n');
  const script = path.join(dir, 'closure.ps1');
  fs.writeFileSync(script, `$ErrorActionPreference = 'Stop'\n${fn}\nConvertTo-Json -Compress -InputObject @(Get-SweepFiles $env:TEST_FACTORY)\n`);
  const run = () => spawnSync(ps, ['-NoProfile', '-NonInteractive', '-File', script], {
    encoding: 'utf8', windowsHide: true, env: { ...process.env, TEST_FACTORY: factory },
  });
  const result = run();
  assert.equal(result.status, 0, result.stderr);
  const files = JSON.parse(result.stdout).map((file) => file.replaceAll('\\', '/'));
  for (const file of ['sweep/sweep.mjs', 'sweep/hub-jobs.mjs', 'sweep/match-outcome.mjs', '../ci/check-hub-trailer.mjs',
    'dashboard/peer.mjs', 'sweep/extra.mjs', '../../root-extra.mjs', 'lib/state.mjs', 'stages.json', 'evidence-cutover.json']) assert(files.includes(file), file);
  assert.equal(new Set(files).size, files.length);
  assert(!files.some((file) => file.includes('test-')));
  const destination = path.join(dir, 'installed', 'watchdog');
  for (const file of files) {
    const target = path.resolve(destination, file);
    fs.mkdirSync(path.dirname(target), { recursive: true });
    fs.copyFileSync(path.resolve(factory, file), target);
  }
  const sweep = await import(pathToFileURL(path.join(destination, 'sweep', 'sweep.mjs')).href);
  assert.equal(typeof sweep.shouldSkip, 'function');
  fs.unlinkSync(path.join(factory, 'sweep', 'extra.mjs'));
  const missing = run();
  assert.notEqual(missing.status, 0);
  assert.match(missing.stderr, /Sweep dependency is missing/u);
});

test('installer-copies-and-hashes-sweep-closure', async (t) => {
  const ps = process.env.PWSH || (process.platform === 'win32' ? 'powershell.exe' : null);
  if (!ps) return t.skip('PowerShell unavailable');
  const here = path.dirname(fileURLToPath(import.meta.url));
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "watchdog installer's-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const repo = path.join(dir, 'repo');
  const factory = path.join(repo, 'tools', 'factory');
  const dog = path.join(factory, 'watchdog');
  fs.mkdirSync(dog, { recursive: true });
  fs.cpSync(path.join(here, 'lib'), path.join(dog, 'lib'), { recursive: true });
  for (const name of ['Install-Watchdog.ps1', 'watchdog.mjs', 'resume-release.mjs', 'README.md', 'job.mjs', 'packet.mjs']) fs.copyFileSync(path.join(here, name), path.join(dog, name));
  if (process.platform !== 'win32') {
    const installer = path.join(dog, 'Install-Watchdog.ps1');
    fs.writeFileSync(installer, fs.readFileSync(installer, 'utf8').replace('[Security.Principal.WindowsIdentity]::GetCurrent().Name', "'test-user'"));
  }
  fs.cpSync(path.join(here, '..', 'tasklog'), path.join(factory, 'tasklog'), { recursive: true });
  fs.cpSync(path.join(here, '..', 'sweep'), path.join(factory, 'sweep'), { recursive: true });
  fs.mkdirSync(path.join(factory, 'lib'), { recursive: true });
  for (const name of ['cli-util.mjs', 'derived-done.mjs', 'ledger.mjs', 'state.mjs']) fs.copyFileSync(path.join(here, '..', 'lib', name), path.join(factory, 'lib', name));
  for (const name of ['ledger-hub.mjs', 'stages.json', 'evidence-cutover.json']) fs.copyFileSync(path.join(here, '..', name), path.join(factory, name));
  fs.cpSync(path.join(here, '..', 'dashboard', 'peer.mjs'), path.join(factory, 'dashboard', 'peer.mjs'));
  fs.mkdirSync(path.join(repo, 'tools', 'ci'), { recursive: true });
  fs.copyFileSync(path.join(here, '..', '..', 'ci', 'check-hub-trailer.mjs'), path.join(repo, 'tools', 'ci', 'check-hub-trailer.mjs'));
  const local = path.join(dir, 'local');
  const runtime = path.join(local, 'Unravis', 'factory', 'runtime');
  const gitDir = path.join(repo, '.git', 'worktrees', 'runtime');
  fs.mkdirSync(gitDir, { recursive: true });
  fs.mkdirSync(path.join(runtime, 'tools', 'factory', 'conduct'), { recursive: true });
  fs.writeFileSync(path.join(runtime, '.git'), `gitdir: ${gitDir}\n`);
  fs.writeFileSync(path.join(gitDir, 'HEAD'), `${'c'.repeat(40)}\n`);
  fs.writeFileSync(path.join(runtime, 'tools', 'factory', 'conduct', 'conduct.mjs'), '');
  fs.appendFileSync(path.join(factory, 'tasklog', 'HiddenTask.ps1'), `
function Invoke-WatchdogGit {
  param($FilePath, [string[]]$ArgumentList)
  $runtime = Join-Path $env:LOCALAPPDATA 'Unravis/factory/runtime'
  $common = Join-Path $env:TEST_REPO '.git'
  if ($ArgumentList[2] -eq 'worktree') { $script:HiddenProcessOutput = "worktree $runtime" + [char]0; return 0 }
  $script:HiddenProcessOutput = switch ($ArgumentList[-1]) {
    '--show-toplevel' { $runtime }
    '--git-dir' { Join-Path $common 'worktrees/runtime' }
    default { $common }
  }
  return 0
}
`);
  const bin = path.join(dir, 'bin');
  fs.mkdirSync(bin);
  for (const name of ['node.exe', 'git.exe']) {
    if (process.platform === 'win32') fs.copyFileSync(process.execPath, path.join(bin, name));
    else fs.symlinkSync(process.execPath, path.join(bin, name));
  }
  const harness = path.join(dir, 'install.ps1');
  fs.writeFileSync(harness, `
$ErrorActionPreference = 'Stop'
function New-ScheduledTaskTrigger { param([switch]$Once, [switch]$AtLogOn, $User, $At, $RepetitionInterval, $RepetitionDuration) return @{} }
function New-ScheduledTaskSettingsSet { param($ExecutionTimeLimit, $MultipleInstances, [switch]$Hidden, [switch]$AllowStartIfOnBatteries, [switch]$DontStopIfGoingOnBatteries, [switch]$StartWhenAvailable) return @{} }
function New-ScheduledTaskPrincipal { param($UserId, $LogonType, $RunLevel) return @{} }
function New-ScheduledTaskAction { param($Execute, $Argument) return @{ Execute = $Execute; Arguments = $Argument } }
function Register-ScheduledTask { param($TaskName, $TaskPath, $Action, $Trigger, $Settings, $Principal, [switch]$Force) }
& (Join-Path $env:TEST_REPO 'tools/factory/watchdog/Install-Watchdog.ps1') -Install
`);
  const result = spawnSync(ps, ['-NoProfile', '-NonInteractive', '-File', harness], {
    encoding: 'utf8', windowsHide: true,
    env: { ...process.env, PATH: `${bin}${path.delimiter}${process.env.PATH}`, LOCALAPPDATA: local, TEST_REPO: repo },
  });
  assert.equal(result.status, 0, result.stderr);
  const destination = path.join(local, 'Unravis', 'factory', 'watchdog');
  const manifest = JSON.parse(fs.readFileSync(path.join(destination, 'install-hashes.json'), 'utf8').replace(/^\uFEFF/u, ''));
  assert.equal(manifest.runtimeHead, 'c'.repeat(40));
  const sweep = manifest.files.filter((entry) => entry.sweep);
  for (const repoPath of ['tools/factory/sweep/match-outcome.mjs', 'tools/ci/check-hub-trailer.mjs',
    'tools/factory/evidence-cutover.json']) assert(sweep.some((entry) => entry.repoPath === repoPath), repoPath);
  assert.equal(new Set(manifest.files.map((entry) => entry.installed)).size, manifest.files.length);
  for (const entry of manifest.files) {
    assert.equal(createHash('sha256').update(fs.readFileSync(entry.installed)).digest('hex'), entry.sha256);
    assert.equal(path.resolve(repo, entry.repoPath), path.resolve(entry.source));
  }
  const installed = await import(pathToFileURL(path.join(destination, 'sweep', 'sweep.mjs')).href);
  assert.equal(typeof installed.shouldSkip, 'function');
  // A module the installer forgot stops the installed watchdog from starting at all.
  for (const name of ['watchdog.mjs', 'packet.mjs', 'lib/deps.mjs']) await import(pathToFileURL(path.join(destination, 'watchdog', name)).href);
});

function runtimeFixture(f) {
  fs.mkdirSync(f.runtimeDir, { recursive: true });
  const git = spawnSync('git', ['init', '--quiet', f.runtimeDir], { encoding: 'utf8', windowsHide: true });
  assert.equal(git.status, 0, git.stderr);
  fs.mkdirSync(path.dirname(f.runtimeSource), { recursive: true });
  fs.writeFileSync(f.runtimeSource, 'original');
  fs.writeFileSync(path.join(f.runtimeDir, '.git', 'HEAD'), `${'a'.repeat(40)}\n`);
}

function assertDrift(result) {
  assert.equal(result.open.find((entry) => entry.id === 'task:watchdog-hash')?.class, 'hash-drift');
  assert(!result.unknown.some((line) => /manifest|file unavailable/u.test(line)));
}

test('hash-drift-changed-content', async (t) => {
  const f = hashFixture(t);
  fs.writeFileSync(f.installed, 'changed');
  assertDrift(await runWatchdog(f.paths, f.options));
  assert.equal(JSON.parse(fs.readFileSync(path.join(f.paths.stateDir, 'escalation.json'), 'utf8')).open[0].class, 'hash-drift');
  fs.writeFileSync(f.source, 'changed');
  assertDrift(await runWatchdog(f.paths, f.options)); // Matching changed copies still differ from the fallback hash.
  runtimeFixture(f);
  assertDrift(await runWatchdog(f.paths, f.options)); // The runtime still has the original.
  fs.writeFileSync(f.runtimeSource, 'changed');
  assert.deepEqual((await runWatchdog(f.paths, f.options)).open, []); // Runtime, not install-time hashes, is authoritative.
  fs.writeFileSync(f.runtimeSource, 'new runtime');
  assertDrift(await runWatchdog(f.paths, f.options));
});

test('hash-drift-missing-runtime-source', async (t) => {
  const f = hashFixture(t);
  runtimeFixture(f);
  fs.unlinkSync(f.runtimeSource);
  assertDrift(await runWatchdog(f.paths, f.options));
});

test('hash-drift-missing-installed', async (t) => {
  const f = hashFixture(t);
  fs.unlinkSync(f.installed);
  assertDrift(await runWatchdog(f.paths, f.options));
});

test('hash-drift-unreadable-files', async (t) => {
  const f = hashFixture(t);
  runtimeFixture(f);
  const read = fs.readFileSync;
  try {
    for (const inaccessible of [f.installed, f.runtimeSource]) {
      fs.readFileSync = (file, ...args) => {
        if (file === inaccessible) throw Object.assign(new Error('denied'), { code: 'EACCES' });
        return read(file, ...args);
      };
      assertDrift(await runWatchdog(f.paths, f.options));
    }
  } finally {
    fs.readFileSync = read;
  }
});

test('hash-drift-missing-manifest', async (t) => {
  const f = hashFixture(t);
  fs.unlinkSync(f.manifestFile);
  const result = await runWatchdog(f.paths, f.options);
  assertDrift(result);
  assert.match(result.open[0].evidence[0], /manifest missing or invalid/u);
});

test('hash-drift-invalid-manifest', async (t) => {
  const f = hashFixture(t);
  for (const invalid of ['{bad', JSON.stringify({ schema: 1, files: [] })]) {
    fs.writeFileSync(f.manifestFile, invalid);
    assertDrift(await runWatchdog(f.paths, f.options));
  }
});

test('runtime-is-authoritative-and-head-is-informational', async (t) => {
  const f = hashFixture(t);
  runtimeFixture(f);
  fs.unlinkSync(f.source);
  let result = await runWatchdog(f.paths, f.options);
  assert.deepEqual(result.open, []);
  assert.equal(result.runtimeHead, 'a'.repeat(40));
  fs.writeFileSync(path.join(f.runtimeDir, '.git', 'HEAD'), `${'b'.repeat(40)}\n`);
  result = await runWatchdog(f.paths, f.options);
  assert.deepEqual(result.open, []);
  assert.equal(result.runtimeHead, 'b'.repeat(40));
  const report = JSON.parse(fs.readFileSync(path.join(f.paths.stateDir, 'escalation.json'), 'utf8'));
  const log = fs.readFileSync(path.join(f.paths.stateDir, 'watchdog.log'), 'utf8').trim().split('\n').map(JSON.parse).at(-1);
  assert.equal(report.runtimeHead, 'b'.repeat(40));
  assert.equal(log.runtimeHead, 'b'.repeat(40));
  fs.rmSync(f.runtimeDir, { recursive: true, force: true });
  assert.deepEqual((await runWatchdog(f.paths, f.options)).open, []); // The vanished installer worktree is irrelevant.
  fs.writeFileSync(f.installed, 'changed');
  assertDrift(await runWatchdog(f.paths, f.options)); // Hash fallback still detects changed installed files.
});

test('legacy-manifest-uses-runtime-relative-source', async (t) => {
  const f = hashFixture(t);
  runtimeFixture(f);
  const manifest = JSON.parse(fs.readFileSync(f.manifestFile, 'utf8'));
  delete manifest.files[0].repoPath;
  fs.writeFileSync(f.manifestFile, JSON.stringify(manifest));
  fs.unlinkSync(f.source);
  assert.deepEqual((await runWatchdog(f.paths, f.options)).open, []);
  fs.unlinkSync(f.runtimeSource);
  assertDrift(await runWatchdog(f.paths, f.options));
});

test('hash-match-ok', async (t) => {
  const f = hashFixture(t);
  const result = await runWatchdog(f.paths, f.options);
  assert.deepEqual(result.open, []);
  assert.deepEqual(result.unknown, []);
  // Exercise discovery from the installed module, even with an overridden state directory.
  const factory = path.join(f.dir, 'factory');
  const dog = path.join(factory, 'watchdog', 'watchdog');
  fs.mkdirSync(path.join(factory, 'watchdog', 'lib'), { recursive: true });
  fs.mkdirSync(dog, { recursive: true });
  fs.cpSync(path.join(path.dirname(fileURLToPath(import.meta.url)), 'lib'), path.join(dog, 'lib'), { recursive: true });
  fs.copyFileSync(fileURLToPath(new URL('./watchdog.mjs', import.meta.url)), path.join(dog, 'watchdog.mjs'));
  fs.copyFileSync(fileURLToPath(new URL('../lib/cli-util.mjs', import.meta.url)), path.join(factory, 'watchdog', 'lib', 'cli-util.mjs'));
  // The installed watchdog imports the sweep hub reader (the installer copies the sweep closure beside it).
  const installedRoot = path.join(factory, 'watchdog');
  fs.cpSync(fileURLToPath(new URL('../sweep', import.meta.url)), path.join(installedRoot, 'sweep'), { recursive: true });
  fs.cpSync(fileURLToPath(new URL('../lib', import.meta.url)), path.join(installedRoot, 'lib'), { recursive: true });
  fs.copyFileSync(fileURLToPath(new URL('../ledger-hub.mjs', import.meta.url)), path.join(installedRoot, 'ledger-hub.mjs'));
  fs.cpSync(fileURLToPath(new URL('../dashboard/peer.mjs', import.meta.url)), path.join(installedRoot, 'dashboard', 'peer.mjs'));
  fs.writeFileSync(path.join(factory, 'watchdog', 'install-hashes.json'), JSON.stringify({ schema: 1, files: [{
    source: f.source, installed: f.installed, sha256: createHash('sha256').update('original').digest('hex'),
  }] }));
  const installedModule = await import(pathToFileURL(path.join(dog, 'watchdog.mjs')).href);
  const runtimeDir = path.join(factory, 'runtime');
  const runtimeSource = path.join(runtimeDir, 'tools', 'factory', 'watchdog', 'watchdog.mjs');
  runtimeFixture({ ...f, runtimeDir, runtimeSource });
  const { manifestFile, runtimeDir: ignoredRuntime, ...defaults } = f.options;
  const installedResult = await installedModule.runWatchdog(f.paths, defaults);
  assert(!installedResult.unknown.includes('unknown: installed task hash manifest unavailable or invalid'));
  assert.equal(installedResult.runtimeHead, 'a'.repeat(40));
  fs.unlinkSync(f.source);
  assert.deepEqual((await installedModule.runWatchdog(f.paths, defaults)).open, []);
  fs.unlinkSync(runtimeSource);
  assertDrift(await installedModule.runWatchdog(f.paths, defaults));
  fs.writeFileSync(runtimeSource, 'original');
  fs.writeFileSync(f.installed, 'drift');
  assert.equal((await installedModule.runWatchdog(f.paths, defaults)).open[0].class, 'hash-drift');
});

test('over-budget-finding', async (t) => {
  const f = hashFixture(t);
  const taskLogIndex = path.join(f.dir, 'index.json');
  fs.writeFileSync(taskLogIndex, JSON.stringify({ tasks: { 'factory-watchdog': { runs: [{ durationMs: 600001 }] } } }));
  const result = await runWatchdog(f.paths, { ...f.options, taskLogIndex });
  assert.equal(result.measurement.previousTaskSeconds, 600.001);
  assert.equal(result.measurement.watchdogPeakBytes, 1024 * 1024);
  assert(!Object.hasOwn(result.measurement, 'taskPeakBytes'));
  assert.equal(result.open[0].class, 'resource-budget');
  assert(!result.unknown.includes('unknown: scheduled task peak memory unavailable'));
  fs.writeFileSync(taskLogIndex, JSON.stringify({ tasks: { 'factory-watchdog': { runs: [{ durationMs: 600000 }] } } }));
  assert.deepEqual((await runWatchdog(f.paths, { ...f.options, taskLogIndex,
    resourceUsage: () => ({ maxRSS: 100 * 1024 }) })).open, []);
  const memory = await runWatchdog(f.paths, { ...f.options, taskLogIndex,
    resourceUsage: () => ({ maxRSS: 100 * 1024 + 1 }) });
  assert.equal(memory.open[0].class, 'resource-budget');
  const conductorFile = path.join(f.dir, 'conductor.json');
  const start = '2026-11-01T00:00:00.000Z';
  const end = '2026-11-01T00:01:00.000Z';
  fs.writeFileSync(taskLogIndex, JSON.stringify({ tasks: { 'factory-watchdog': { runs: [{ start, end, durationMs: 60000 }] } } }));
  fs.writeFileSync(conductorFile, JSON.stringify({ passTime: start, peakMemoryBytes: 256 * 1024 * 1024 }));
  assert.deepEqual((await runWatchdog(f.paths, { ...f.options, taskLogIndex, conductorFile })).open, []);
  fs.writeFileSync(conductorFile, JSON.stringify({ passTime: start, peakMemoryBytes: 256 * 1024 * 1024 + 1 }));
  const conductor = await runWatchdog(f.paths, { ...f.options, taskLogIndex, conductorFile });
  assert.equal(conductor.open[0].class, 'resource-budget');
  assert.equal(conductor.measurement.previousConductorPeakBytes, 256 * 1024 * 1024 + 1);
  assert.equal(conductor.measurement.taskPeakBytes, 256 * 1024 * 1024 + 1);
  fs.writeFileSync(conductorFile, JSON.stringify({ passTime: start, peakMemoryBytes: 512 * 1024 }));
  const watchdogPeak = await runWatchdog(f.paths, { ...f.options, taskLogIndex, conductorFile });
  assert.equal(watchdogPeak.measurement.taskPeakBytes, 1024 * 1024);
  fs.writeFileSync(conductorFile, JSON.stringify({ passTime: '2026-10-31T23:59:59.000Z', peakMemoryBytes: 256 * 1024 * 1024 + 1 }));
  const stale = await runWatchdog(f.paths, { ...f.options, taskLogIndex, conductorFile });
  assert.deepEqual(stale.open, []);
  assert(!Object.hasOwn(stale.measurement, 'taskPeakBytes'));
  let reads = 0;
  const time = await runWatchdog(f.paths, { ...f.options, taskLogIndex,
    monotonicNow: () => reads++ ? 120001 : 0 });
  assert.equal(time.measurement.watchdogSeconds, 120.001);
  assert.equal(time.open[0].class, 'resource-budget');
  const log = fs.readFileSync(path.join(f.paths.stateDir, 'watchdog.log'), 'utf8').trim().split('\n').map(JSON.parse).at(-1);
  assert.deepEqual(log.measurement, time.measurement);
});

test('the installed task has a fifteen minute limit, longer than the watchdog and conductor steps together', () => {
  const install = fs.readFileSync(fileURLToPath(new URL('./Install-Watchdog.ps1', import.meta.url)), 'utf8');
  assert.match(install, /New-ScheduledTaskSettingsSet -ExecutionTimeLimit \(New-TimeSpan -Minutes 15\)/u);
});

test('hash-drift is a repair job: the refresh task starts with backoff, three times at most, then a person is named', async (t) => {
  const f = hashFixture(t);
  fs.writeFileSync(f.installed, 'changed');
  let clock = base;
  const paths = { ...f.paths, now: () => clock };
  const first = await runWatchdog(paths, f.options);
  assert.deepEqual(first.actions, [{ command: 'Start-ScheduledTask -TaskName Unravis-WatchdogRefresh', result: 'ran' }]);
  assert.match(first.open.find((e) => e.id === 'task:watchdog-hash').suggestedAction, /Unravis-WatchdogRefresh ran/u);
  clock += 60_000;
  assert.deepEqual((await runWatchdog(paths, f.options)).actions, [], 'backoff: no second start within 5 minutes');
  for (const minutes of [5, 15, 45]) { clock += minutes * 60_000; await runWatchdog(paths, f.options); }
  assert.equal(f.options.starts.length, 3, 'three starts at most');
  const last = await runWatchdog(paths, f.options);
  assert.equal(last.open.find((e) => e.id === 'task:watchdog-hash').attempts, 3);
  assert.match(last.open.find((e) => e.id === 'task:watchdog-hash').suggestedAction, /still differ after 3 starts/u);
  // Repaired (the installer copied develop's file): the episode closes on the next run.
  fs.writeFileSync(f.installed, 'original');
  clock += 60_000;
  assert.equal((await runWatchdog(paths, f.options)).open.find((e) => e.id === 'task:watchdog-hash'), undefined);
});
