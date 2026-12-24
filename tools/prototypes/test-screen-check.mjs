// BL-1323: the full screen check a release waits for starts by itself, once per state of the screen, and never while a release runs.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { staleScreens } from '../ci/check-fidelity-attest.mjs';
import { validatePacket } from '../factory/watchdog/lib/packets.mjs';
import { buildPacket, detect, main, packetId, resultFile, run, screenLines, stateFile } from './screen-check.mjs';
import { sha256, treeHash } from './treehash.mjs';

const screen = (prototype = 'p1', built = 'b1', slug = 'status') => ({ slug, prototype, built, problems: ['stale'] });
function setup(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'screen-check-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const stateDir = path.join(dir, 'factory');
  const packetsDir = path.join(stateDir, 'packets');
  const world = { head: 'h1', screens: [screen()], held: false, looked: 0, started: [] };
  const deps = { stateDir, dataDir: path.join(dir, 'release'), cwd: dir, range: () => ({ base: 'v1', head: world.head }),
    stale: () => { world.looked += 1; return world.screens; }, held: () => world.held, advance: async ({ only }) => { world.started.push(only); } };
  const settle = (id, status) => fs.writeFileSync(path.join(packetsDir, id, 'progress.json'), JSON.stringify({ steps: { check: { status } } }));
  const finish = (id, outcome) => {
    fs.mkdirSync(path.dirname(resultFile(stateDir, id)), { recursive: true });
    fs.writeFileSync(resultFile(stateDir, id), JSON.stringify({ outcome, needsLook: 4, report: 'D:/r' }));
    settle(id, 'done');
  };
  return { dir, stateDir, world, deps, settle, finish, packets: () => (fs.existsSync(packetsDir) ? fs.readdirSync(packetsDir) : []) };
}

test('BL-1323: a stale screen starts one check, and the same state never a second one', async (t) => {
  const s = setup(t);
  const id = packetId(screen());
  assert.match(await detect(s.deps), /started$/u);
  assert.match(await detect(s.deps), /already started/u);
  s.finish(id, 'finished');
  s.world.head = 'h2'; // Another merge that leaves this screen as it was.
  assert.match(await detect(s.deps), /already started/u);
  assert.deepEqual([s.packets(), s.world.started, s.world.looked], [[id], [id], 2], 'the files are hashed once per commit');
  assert.match(screenLines(s.stateDir).lines[0].text, /4 groups of differences need a look in D:\/r/u);
  s.world.head = 'h3'; s.world.screens = [];
  assert.match(await detect(s.deps), /current attestation/u);
  assert.deepEqual(screenLines(s.stateDir).lines, []);
});

test('a new state waits for the running check, then the newest one starts', async (t) => {
  const s = setup(t);
  await detect(s.deps);
  s.world.head = 'h2'; s.world.screens = [screen('p1', 'b2')];
  assert.match(await detect(s.deps), /waits for screen-check-status/u);
  s.world.head = 'h3'; s.world.screens = [screen('p1', 'b3')];
  assert.match(await detect(s.deps), /waits for/u);
  s.finish(packetId(screen()), 'superseded');
  await detect(s.deps);
  assert.deepEqual(s.world.started, [packetId(screen()), packetId(screen('p1', 'b3'))]);
  s.settle(packetId(screen('p1', 'b3')), 'escalated');
  assert.match(screenLines(s.stateDir).lines[0].text, /stopped before it finished/u);
  s.world.head = 'h4'; s.world.screens = [screen()]; // Back to the first state, whose check ended with nothing to do.
  assert.match(await detect(s.deps), /started$/u);
  assert.equal(s.world.started.at(-1), `${packetId(screen())}-2`);
});

test('a running release delays the check and does not lose it', async (t) => {
  const s = setup(t);
  s.world.held = true;
  assert.match(await detect(s.deps), /waits for the running release/u);
  assert.deepEqual(s.packets(), []);
  assert.match(screenLines(s.stateDir).lines[0].text, /not started yet/u);
  s.world.held = false;
  assert.match(await detect(s.deps), /started$/u);
});

test('a detector that cannot look starts nothing', async (t) => {
  const s = setup(t);
  await assert.rejects(detect({ ...s.deps, stale: () => { throw new Error('git failed'); } }), /git failed/u);
  assert.deepEqual([s.packets(), fs.existsSync(stateFile(s.stateDir))], [[], false]);
});

test('only the factory runtime checkout may start a check', async (t) => {
  const s = setup(t);
  assert.equal(await main(['detect'], { WATCHDOG_STATE_DIR: s.stateDir }), 0);
  assert.equal(fs.existsSync(s.stateDir), false);
});

test('the packet is one the factory accepts, with the longest name too', (t) => {
  const { dir } = setup(t);
  const slug = 'a-very-long-screen-name-that-goes-on-and-on';
  fs.mkdirSync(path.join(dir, 'tools', 'prototypes'), { recursive: true });
  fs.writeFileSync(path.join(dir, 'tools', 'prototypes', 'screen-check.mjs'), '');
  assert.deepEqual(validatePacket(buildPacket({ id: `${packetId(screen('p', 'b', slug))}-19`, slug, cwd: dir })), []);
});

test('the step waits for the release, checks the newest version and reports differences as a result', async (t) => {
  const s = setup(t);
  const id = packetId(screen());
  let looks = 0; const calls = [];
  const gate = (code, triage) => async (args) => {
    calls.push(args);
    if (triage) fs.writeFileSync(path.join(args[args.indexOf('-OutDir') + 1], 'triage.json'), JSON.stringify(triage));
    return code;
  };
  const base = { ...s.deps, slug: 'status', id, fetch: () => {}, pollMs: 1, out: () => {} };
  const found = { states: 10, notPass: 3, look: 3, needsLook: 2 };
  assert.equal(await run({ ...base, held: () => (looks += 1) < 3, gate: gate(0, found) }), 0);
  assert.equal(looks, 3);
  assert.equal(calls[0][calls[0].indexOf('-Commit') + 1], 'h1');
  const result = () => JSON.parse(fs.readFileSync(resultFile(s.stateDir, id), 'utf8'));
  assert.deepEqual([result().outcome, result().notPass, result().needsLook], ['finished', 3, 2]);
  fs.rmSync(resultFile(s.stateDir, id));
  assert.equal(await run({ ...base, gate: gate(1, found) }), 1, 'a gate that broke off is not a result');
  assert.equal(await run({ ...base, gate: gate(0, null) }), 1, 'nor is one that left no sorted differences');
  assert.equal(await run({ ...base, held: () => true, waitMs: 0, gate: gate(0, found) }), 1);
  assert.equal(fs.existsSync(resultFile(s.stateDir, id)), false);
  assert.equal(calls.length, 3, 'no gate ran while the release did');
  s.world.screens = [screen('p1', 'b2')];
  assert.equal(await run({ ...base, gate: gate(0, found) }), 0);
  assert.deepEqual([result().outcome, calls.length], ['superseded', 3]);
});

test('a screen is stale when only its prototype or only its built files changed, as the release check sees it', (t) => {
  const { dir } = setup(t);
  const old = process.cwd();
  process.chdir(dir);
  try {
    staleCases();
  } finally { process.chdir(old); } // Windows cannot remove the folder a process stands in.
});

function staleCases() {
  const git = (...args) => execFileSync('git', args, { stdio: 'pipe', windowsHide: true });
  const commit = (name) => { git('add', '.'); git('commit', '-qm', name); git('tag', name); };
  const entry = { slug: 'test', prototype: 'screen/proto', builtGlobs: ['screen/*.js'], attestation: 'docs/prototypes/test.json' };
  fs.mkdirSync('docs/prototypes', { recursive: true }); fs.mkdirSync('screen');
  git('init', '-q'); git('config', 'user.email', 'test@example.com'); git('config', 'user.name', 'Test');
  git('config', 'core.autocrlf', 'false'); git('config', 'commit.gpgsign', 'false');
  fs.writeFileSync('docs/prototypes/registry.json', JSON.stringify({ screens: [entry] }));
  fs.writeFileSync('screen/proto', 'one'); fs.writeFileSync('screen/a.js', 'one'); commit('first');
  fs.writeFileSync('screen/a.js', 'two'); commit('built');
  const attest = () => fs.writeFileSync(entry.attestation, JSON.stringify({ slug: 'test', prototypeSha256: sha256(fs.readFileSync('screen/proto')), builtTreeHash: treeHash(entry.builtGlobs),
    gate: { fail: 0, missing: 0, unreproducible: 0, uncoveredControls: 0, capsHit: 0, verdictsMatches: 1, verdictsTotal: 1 } }));
  attest(); commit('attested');
  const stale = (head) => staleScreens({ base: 'first', head }).map((s) => s.problems.join('; '));
  assert.match(stale('built')[0], /attestation is missing/u);
  assert.deepEqual(stale('attested'), []);
  fs.writeFileSync('screen/a.js', 'three'); commit('newer');
  assert.match(stale('newer')[0], /^built screen attestation stale[^;]*$/u);
  attest(); fs.writeFileSync('screen/proto', 'two'); commit('redrawn');
  assert.match(stale('redrawn')[0], /^prototype attestation stale[^;]*$/u);
}
