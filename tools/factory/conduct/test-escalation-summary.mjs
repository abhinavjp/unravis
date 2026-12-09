import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { readSessions } from '../observe/sessions.mjs';
import { escalation, updateEpisodes } from '../watchdog/lib/episodes.mjs';
import { plan } from './planner.mjs';
import { escalationActions } from './escalation.mjs';
import { dailySummary, writeDailySummary } from './daily-summary.mjs';

const now = '2026-12-09T12:00:00.000Z';
const run = promisify(execFile);
const episode = {
  id: 'session:one', kind: 'session', class: 'stalled', since: '2026-12-09T11:00:00.000Z',
  evidence: ['last activity 2026-12-09T10:00:00.000Z'], suggestedAction: 'check session one',
  attempts: 1, escalations: 1,
};
const watchdog = { schema: 1, generatedAt: now, subjects: {}, history: [] };
const report = (open = [], unknown = []) => ({ schema: 1, generatedAt: now, open, unknown });
const facts = () => ({
  generatedAt: now, github: { value: { pulls: [], truncated: { pulls: false }, findings: [] } },
  rounds: [], sessions: { episodes: { value: watchdog }, escalation: { value: report(), source: 'escalation.json', observedAt: now } },
});

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-summary-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const write = (name, value) => fs.writeFileSync(path.join(root, name), typeof value === 'string' ? value : JSON.stringify(value));
  const read = () => readSessions({ stateDir: root, now: () => Date.parse(now) });
  write('watchdog.json', watchdog);
  return { root, write, read };
}

test('open-episode-becomes-you-action', (t) => {
  const f = fixture(t);
  f.write('escalation.json', report([episode]));
  const first = escalationActions(f.read(), now);
  assert.deepEqual(first.findings, []);
  assert.equal(first.actions.length, 1);
  const entry = first.actions[0];
  assert.equal(entry.kind, 'you');
  assert.equal(entry.item, null);
  assert.equal(entry.since, episode.since);
  assert.equal(entry.requestTemplate.episodeId, episode.id);
  assert.equal(entry.requestTemplate.suggestedAction, episode.suggestedAction);
  assert.equal(entry.guard.owner, true);
  assert.deepEqual(entry.evidence, [path.join(f.root, 'escalation.json')]);
  f.write('escalation.json', report([{ ...episode, attempts: 2, escalations: 2, suggestedAction: 'updated' }, episode]));
  const repeated = escalationActions(f.read(), now).actions;
  assert.equal(repeated.length, 1);
  assert.equal(repeated[0].key, entry.key);
  assert.equal(repeated[0].id, entry.id);
  f.write('escalation.json', report([{ ...episode, since: '2026-12-09T11:30:00.000Z' }]));
  assert.notEqual(escalationActions(f.read(), now).actions[0].key, entry.key);
});

test('closed-episode-no-action', (t) => {
  const f = fixture(t);
  const row = {
    id: episode.id, kind: episode.kind, class: episode.class,
    subject: { sessionId: 'one' }, evidence: episode.evidence, suggestedAction: episode.suggestedAction,
  };
  const first = updateEpisodes({ schema: 1, subjects: {}, history: [] }, [row], Date.parse(episode.since));
  assert.deepEqual(first.open, []);
  const second = updateEpisodes(first.state, [row], Date.parse(now));
  f.write('escalation.json', report(escalation(second.open)));
  assert.equal(escalationActions(f.read(), now).actions.length, 1);
  const closed = updateEpisodes(second.state, [], Date.parse(now) + 1);
  f.write('watchdog.json', { ...closed.state, generatedAt: now });
  f.write('escalation.json', report(escalation(closed.open)));
  assert.deepEqual(escalationActions(f.read(), now), { actions: [], findings: [] });
});

test('unreadable-is-health-finding', (t) => {
  const f = fixture(t);
  for (const contents of ['{bad json', JSON.stringify({ schema: 1, open: 'broken', unknown: [] })]) {
    f.write('escalation.json', contents);
    const result = escalationActions(f.read(), now);
    assert.deepEqual(result.actions, []);
    assert.equal(result.findings.length, 1);
    assert.equal(result.findings[0].kind, 'watchdog-unknown');
    assert.match(result.findings[0].reason, /escalation\.json/u);
    assert.ok(result.findings[0].since);
  }
  f.write('escalation.json', report([], ['unknown: scheduled task lookup failed']));
  const unknown = escalationActions(f.read(), now);
  assert.deepEqual(unknown.actions, []);
  assert.match(unknown.findings[0].reason, /scheduled task lookup/u);
  f.write('escalation.json', report([{ ...episode, since: null }]));
  const invalid = escalationActions(f.read(), now);
  assert.deepEqual(invalid.actions, []);
  assert.match(invalid.findings[0].reason, /invalid watchdog episode/u);
  f.write('escalation.json', { ...report([episode]), generatedAt: '2026-12-09T10:00:00.000Z' });
  const stale = escalationActions(f.read(), now);
  assert.deepEqual(stale.actions, []);
  assert.match(stale.findings[0].reason, /stale/u);
  assert.equal(dailySummary([], { ...facts(), sessions: f.read() }).command.content.health[0].kind, 'watchdog-unknown');
  f.write('escalation.json', report([episode]));
  f.write('watchdog.json', '{bad json');
  const missingState = escalationActions(f.read(), now);
  assert.equal(missingState.actions.length, 1);
  assert.match(missingState.findings[0].reason, /watchdog\.json/u);
});

test('summary-once-per-day', async (t) => {
  const f = fixture(t);
  const input = facts();
  input.health = [{ kind: 'failure', reason: 'check failed', since: now, evidence: ['check.log'] }];
  const first = dailySummary([], input);
  assert.equal(first.key, 'summary-2026-12-09');
  assert.equal(first.kind, 'auto');
  assert.deepEqual(dailySummary([], input), first);
  assert.equal(dailySummary([], { ...input, generatedAt: '2026-12-09T23:59:59Z' }).key, first.key);
  assert.notEqual(dailySummary([], { ...input, generatedAt: '2026-12-10T00:00:00Z' }).key, first.key);
  const directory = path.join(f.root, 'board');
  const env = { LOCALAPPDATA: f.root };
  assert.equal(writeDailySummary(first, { directory, env }).reason, 'dry-run');
  assert.equal(fs.existsSync(directory), false);
  const pauseDir = path.join(f.root, 'Unravis', 'factory');
  fs.mkdirSync(pauseDir, { recursive: true });
  fs.writeFileSync(path.join(pauseDir, 'PAUSE'), '');
  assert.equal(writeDailySummary(first, { directory, env, act: true }).reason, 'paused');
  assert.equal(fs.existsSync(directory), false);
  fs.unlinkSync(path.join(pauseDir, 'PAUSE'));
  const written = writeDailySummary(first, { directory, env, act: true });
  assert.equal(written.written, true);
  assert.deepEqual(JSON.parse(fs.readFileSync(written.file, 'utf8')), first.command.content);
  const changed = dailySummary([], { ...input, health: [{ kind: 'failure', reason: 'later', since: now }] });
  assert.equal(writeDailySummary(changed, { directory, env, act: true }).reason, 'exists');
  assert.deepEqual(JSON.parse(fs.readFileSync(written.file, 'utf8')), first.command.content);
  assert.deepEqual(fs.readdirSync(directory), ['summary-2026-12-09.json']);
  assert.throws(() => writeDailySummary({ ...first, command: { ...first.command, filename: '../other.json' } }, { directory, env, act: true }), /invalid/u);
  const next = dailySummary([], { ...input, generatedAt: '2026-12-10T00:00:00Z' });
  const script = `
    import { writeDailySummary } from ${JSON.stringify(new URL('./daily-summary.mjs', import.meta.url).href)};
    const result = writeDailySummary(JSON.parse(process.argv[1]), {
      directory: process.argv[2], act: true, env: { LOCALAPPDATA: process.argv[3] },
    });
    process.stdout.write(JSON.stringify(result));
  `;
  const results = await Promise.all(Array.from({ length: 4 }, () =>
    run(process.execPath, ['--input-type=module', '-e', script, JSON.stringify(next), directory, f.root])));
  const outcomes = results.map(({ stdout }) => JSON.parse(stdout));
  assert.equal(outcomes.filter((entry) => entry.written).length, 1);
  assert.equal(outcomes.filter((entry) => entry.reason === 'exists').length, 3);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(directory, 'summary-2026-12-10.json'), 'utf8')), next.command.content);
  assert.deepEqual(fs.readdirSync(directory).sort(), ['summary-2026-12-09.json', 'summary-2026-12-10.json']);
});

test('quiet-day-no-summary', () => {
  const input = facts();
  assert.equal(dailySummary(plan(input, [], [], []), input), null);
  assert.equal(dailySummary([], { ...input, generatedAt: 'invalid' }), null);
  const routine = [
    { kind: 'auto', why: 'advance' },
    { kind: 'wait', key: 'waiting', why: 'CI running' },
    { kind: 'you', requestTemplate: { kind: 'approve-prototype' } },
    { kind: 'claude', requestTemplate: { kind: 'judge' } },
  ];
  assert.equal(dailySummary(routine, input), null);
});

test('summary-lists-decisions-and-health-only', () => {
  const input = facts();
  input.rounds = [
    { item: 'demo', roundId: 'R1', revision: 2, status: 'pending' },
    { item: 'demo', roundId: 'R2', revision: 1, status: 'answered' },
  ];
  input.github.value.findings = [{
    kind: 'advisory-red-workflow', workflow: 'nightly',
    run: { html_url: 'https://example.test/run/1', created_at: now, conclusion: 'failure', privateDetails: 'excluded' },
  }];
  input.sessions.escalation.value = report([episode]);
  const actions = plan(input, [], [], []);
  actions.push(
    { kind: 'you', why: 'approval', requestTemplate: { kind: 'approve-prototype' } },
    { kind: 'auto', why: 'routine work', command: { type: 'advance' } },
    { kind: 'claude', why: 'judge job' },
  );
  const snapshot = structuredClone({ input, actions });
  const summary = dailySummary(actions, input);
  assert.deepEqual({ input, actions }, snapshot);
  const { date, decisions, health } = summary.command.content;
  assert.equal(date, '2026-12-09');
  assert.deepEqual(decisions.map(({ item, kind, roundId, revision }) => ({ item, kind, roundId, revision })),
    [{ item: 'demo', kind: 'answer-round', roundId: 'R1', revision: 2 }]);
  assert.deepEqual(health.map((entry) => entry.kind), ['advisory-red-workflow', 'watchdog-escalation']);
  assert.deepEqual(health[0].evidence, ['https://example.test/run/1']);
  assert.equal(health[1].episodeId, episode.id);
  assert.doesNotMatch(JSON.stringify(summary.command.content), /privateDetails|routine work|judge job|approval/u);
  const partial = structuredClone(input);
  partial.github.value.findings = { unknown: true, reason: 'output-cap', since: now, partial: input.github.value.findings };
  const partialHealth = dailySummary(actions, partial).command.content.health;
  assert.deepEqual(partialHealth.map((entry) => entry.kind), ['github-unknown', 'advisory-red-workflow', 'watchdog-escalation']);
  const degraded = facts();
  degraded.hub = { local: { unknown: true, reason: 'hub unavailable', since: now } };
  degraded.usage = { unknown: true, reason: 'usage unreadable', since: now };
  degraded.rounds = [{ item: 'demo', unknown: true, reason: 'malformed-round', since: now }];
  degraded.github.value.truncated.advisoryWorkflows = true;
  assert.deepEqual(dailySummary([], degraded).command.content.health.map((entry) => entry.kind),
    ['usage-unknown', 'hub-unknown', 'rounds-unknown', 'github-unknown']);
});
