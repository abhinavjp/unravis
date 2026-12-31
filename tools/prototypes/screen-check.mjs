#!/usr/bin/env node
// Starts the full screen check a release waits for, without anyone asking (BL-1323, docs/prototypes/PIPELINE.md).
//
//   node tools/prototypes/screen-check.mjs detect            every factory pass: a screen on develop has no current attestation -> one work packet
//   node tools/prototypes/screen-check.mjs run --slug <s> --id <packet id>   the packet's only step: wait for a free PC, run the gate, sort the result
//   node tools/prototypes/screen-check.mjs drop-superseded --out <dir>   removes the pictures of older runs beside a finished one
//   node tools/prototypes/screen-check.mjs wait-release      waits until no release runs
//   node tools/prototypes/screen-check.mjs when-free -- <node arguments>     started under the heavy-work slot: runs node, or exits 75 when a release runs
//
// It runs the check and sorts the differences. It never attests: someone still looks at every group and runs attest.mjs.
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { staleScreens } from '../ci/check-fidelity-attest.mjs';
import { addPacket, advanceNow, listPackets } from '../factory/watchdog/lib/packets.mjs';
import { releaseHeld } from '../factory/watchdog/lib/release-resume.mjs';
import { defaultStateDir, releaseDataDir } from '../release/rc-cadence.mjs';

const PREFIX = 'screen-check-';
const RELEASE_WAIT_MS = 4 * 3600_000;
const PACKET_MINUTES = 720; // 4 h for a release to end, 3 h for a heavy-work slot, then the build and a run of about 2 hours on a busy PC.
const KEEP_RUNS = 3;
const OLD_LOOK_MS = 3600_000; // It looks every 10 minutes.
const FULL_EVERY_MS = 24 * 3600_000; // Evidence is reused only this long after a full run of the screen (owner, 25 Dec).
export const RELEASE_RUNS = 75;
const git = (...args) => execFileSync('git', args, { windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
const readJson = (file) => { try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; } };
const writeJson = (file, value) => {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temporary = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temporary, `${JSON.stringify(value, null, 1)}\n`);
  fs.renameSync(temporary, file);
};
export const stateFile = (stateDir) => path.join(stateDir, 'screen-check.json');
export const resultFile = (stateDir, id) => path.join(stateDir, 'screen-check', id, 'result.json');

// One check per state of the screen: the same prototype and the same built files are never checked twice.
export const packetId = ({ slug, prototype, built }) =>
  `${PREFIX}${slug.slice(0, 24)}-${createHash('sha256').update(`${slug}\0${prototype}\0${built}`).digest('hex').slice(0, 12)}`;

// The commit a release would be made of and the release it is compared with, as Preflight-Release.ps1 picks them.
export function releaseRange() {
  const tag = git('-c', 'versionsort.suffix=-rc.', 'tag', '--list', 'v*', '--sort=-v:refname').split('\n')[0];
  return { base: tag, head: git('rev-parse', 'origin/develop') };
}

export const buildPacket = ({ id, slug, cwd }) => ({
  schema: 1, id, title: `Full screen check of ${slug}`, cwd, inputs: [],
  steps: [{ name: 'check', needs: 'machine', command: ['node', 'tools/prototypes/screen-check.mjs', 'run', '--slug', slug, '--id', id],
    maxAttempts: 3, timeoutMinutes: PACKET_MINUTES }],
});

function packetOpen(packetsDir, id) {
  const dir = path.join(packetsDir, id);
  if (fs.existsSync(path.join(dir, 'stop'))) return false;
  const progress = readJson(path.join(dir, 'progress.json'));
  return !progress?.supersededAt && !['done', 'escalated'].includes(progress?.steps?.check?.status);
}

// A run that found nothing left to do does not count as a check of that state, so the state may be checked later under the next name.
function freeId(stateDir, packetsDir, base) {
  for (let n = 1; n < 20; n++) {
    const id = n === 1 ? base : `${base}-${n}`;
    const result = readJson(resultFile(stateDir, id));
    if (result?.outcome === 'superseded') continue;
    return { id, taken: Boolean(result) || fs.existsSync(path.join(packetsDir, id)) };
  }
  return { id: base, taken: true };
}

export async function detect({ stateDir, dataDir, cwd, now = Date.now(), range = releaseRange, stale = staleScreens, held = releaseHeld,
  add = addPacket, advance = advanceNow }) {
  const packetsDir = path.join(stateDir, 'packets');
  const { base, head } = range();
  if (!base) return 'no release tag to compare with';
  // Hashing every built file is slow, so it is done once per commit; what to start is decided on every pass.
  const before = readJson(stateFile(stateDir));
  const screens = before?.base === base && before?.head === head && Array.isArray(before.screens) ? before.screens : stale({ base, head });
  const waiting = screens.map((s) => ({ ...s, ...freeId(stateDir, packetsDir, packetId(s)) }));
  writeJson(stateFile(stateDir), { base, head, checkedAt: new Date(now).toISOString(),
    screens: waiting.map(({ slug, prototype, built, problems, id }) => ({ slug, prototype, built, problems, id })) });
  const next = waiting.find((s) => !s.taken);
  if (!waiting.length) return 'every changed screen has a current attestation';
  if (!next) return `already started or done: ${waiting.map((s) => s.id).join(', ')}`;
  const open = fs.existsSync(packetsDir) ? listPackets(packetsDir).find((id) => id.startsWith(PREFIX) && packetOpen(packetsDir, id)) : null;
  if (open) return `${next.id} waits for ${open}`;
  if (held(dataDir)) return `${next.id} waits for the running release`;
  add(packetsDir, buildPacket({ id: next.id, slug: next.slug, cwd }));
  try { await advance({ stateDir, only: next.id }); } catch (error) { return `${next.id} added, the next pass starts it (${error.message})`; }
  return `${next.id} started`;
}

function pwsh(args) {
  const script = fileURLToPath(new URL('./Invoke-ScreenCheck.ps1', import.meta.url));
  return new Promise((resolve) => {
    const child = spawn('pwsh', ['-NoProfile', '-NonInteractive', '-File', script, ...args], { windowsHide: true, stdio: 'inherit' });
    child.once('error', () => resolve(127));
    child.once('exit', (code) => resolve(code ?? 1));
  });
}

// The pictures of a run are large: only the newest runs keep theirs, and every run a release still waits for. The result line of every run stays.
// Finished and broken-off runs are counted apart, so finished ones never push out a run that can still be continued.
// `keep` is a report folder the next run is about to reuse: it is never touched.
export function dropOldRuns(stateDir, outRoot = path.join(stateDir, 'screen-check'), keep = null) {
  const root = path.join(stateDir, 'screen-check');
  const waiting = new Set((readJson(stateFile(stateDir))?.screens ?? []).map((s) => s.id));
  const runs = fs.readdirSync(root, { withFileTypes: true })
    .filter((e) => e.isDirectory() && e.name.startsWith(PREFIX) && !waiting.has(e.name) && fs.existsSync(path.join(outRoot, e.name, 'report')))
    .map((e) => ({ dir: path.join(outRoot, e.name, 'report'), at: fs.statSync(path.join(outRoot, e.name, 'report')).mtimeMs,
      done: fs.existsSync(path.join(root, e.name, 'result.json')), result: readJson(path.join(root, e.name, 'result.json')) }))
    .sort((a, b) => b.at - a.at).filter((r) => !keep || path.resolve(r.dir) !== path.resolve(keep));
  // Of the older clean runs only the reports stay: their pictures are gigabytes. The newest of each screen keeps its own.
  const newest = new Set();
  for (const { dir, result } of runs.filter((r) => r.done)) {
    if (newest.has(result?.slug) && result?.notPass === 0) dropPictures(dir);
    newest.add(result?.slug);
  }
  for (const done of [true, false]) {
    for (const { dir } of runs.filter((r) => r.done === done).slice(KEEP_RUNS)) fs.rmSync(dir, { recursive: true, force: true });
  }
}

// The pictures are nearly all of a run's size. The reports, the verdicts and the contact sheets stay.
function dropPictures(dir) {
  for (const name of ['shots', 'delta']) fs.rmSync(path.join(dir, name), { recursive: true, force: true });
}

// Written into every run Invoke-ScreenCheck.ps1 makes, so only its own run folders are ever cleared.
export const RUN_MARK = 'screen-check-run.txt';
const readMark = (dir) => { try { return fs.readFileSync(path.join(dir, RUN_MARK), 'utf8').trim(); } catch { return null; } };
const finishedAt = (dir) => { try { return fs.statSync(path.join(dir, 'report.json')).mtimeMs; } catch { return null; } };

// Runs started by hand sit side by side and nothing else clears them. After a finished run the older finished runs of the same
// screen beside it lose their pictures. The run the new one was compared with keeps them: it may hold the only reviewed verdicts.
export function dropSuperseded(outDir, baseline = null) {
  const current = path.resolve(outDir);
  const slug = readMark(current);
  const at = finishedAt(current);
  // A run that could not capture some screens does not replace anything yet.
  if (!slug || at === null || readJson(path.join(current, 'report.json'))?.summary?.['tooling-error'] > 0) return [];
  const keep = [current, ...(baseline ? [path.resolve(baseline)] : [])].map((d) => d.toLowerCase());
  const dropped = [];
  for (const entry of fs.readdirSync(path.dirname(current), { withFileTypes: true })) {
    const dir = path.join(path.dirname(current), entry.name);
    if (!entry.isDirectory() || keep.includes(dir.toLowerCase()) || readMark(dir) !== slug) continue;
    const before = finishedAt(dir);
    if (before === null || before >= at || !['shots', 'delta'].some((n) => fs.existsSync(path.join(dir, n)))) continue;
    dropPictures(dir);
    dropped.push(dir);
  }
  return dropped;
}

// The newest finished run of this screen whose unchanged states the next one may reuse. The gate itself decides what is safe to reuse
// (tools/prototypes/gate/incremental.mjs); this only offers a run, and none once the last full run is older than a day.
export function pickBaseline(stateDir, slug, now = Date.now()) {
  const root = path.join(stateDir, 'screen-check');
  if (!fs.existsSync(root)) return null;
  return fs.readdirSync(root).filter((name) => name.startsWith(PREFIX)).map((name) => readJson(path.join(root, name, 'result.json')))
    .filter((r) => r?.outcome === 'finished' && r.slug === slug && now - Date.parse(r.fullAt) < FULL_EVERY_MS
      && ['report.json', 'verdicts.json'].every((f) => fs.existsSync(path.join(r.report, f))))
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at))[0] ?? null;
}

// What the gate can continue from after a try that broke off: its journal and the pictures the journal names. The rest is made again.
export function keepFinished(report) {
  if (!fs.existsSync(report)) return;
  for (const name of fs.readdirSync(report)) {
    if (name !== 'journal.jsonl' && name !== 'shots') fs.rmSync(path.join(report, name), { recursive: true, force: true });
  }
}

export async function waitForRelease({ dataDir, held = releaseHeld, waitMs = RELEASE_WAIT_MS, pollMs = 60_000 }) {
  for (const end = Date.now() + waitMs; held(dataDir);) {
    if (Date.now() >= end) return false;
    await new Promise((resolve) => { setTimeout(resolve, pollMs); });
  }
  return true;
}

// A release can start while the check waits for its heavy-work slot, so it looks again once it has the slot.
// Exit 75 gives the slot back; the caller waits for the release and asks for a slot again.
export function whenFree({ dataDir, command, held = releaseHeld }) {
  if (held(dataDir)) return RELEASE_RUNS;
  return new Promise((resolve) => {
    const child = spawn(process.execPath, command, { windowsHide: true, stdio: 'inherit' });
    child.once('error', () => resolve(127));
    child.once('exit', (code) => resolve(code ?? 1));
  });
}

// A retry after develop moved stays on the commit of the broken-off try, because the journal only continues the same build. A change
// of the check's own code gives the pin up: the journal would be refused then anyway, and a fixed check has to be the one that runs.
const sameCheck = (from, to) => { try { git('diff', '--quiet', from, to, '--', 'tools/prototypes', 'tools/release'); return true; } catch { return false; } };

export async function run({ slug, id, stateDir, dataDir, cwd, range = releaseRange, stale = staleScreens, held = releaseHeld, gate = pwsh, outRoot = path.join(stateDir, 'screen-check'),
  fetch = () => git('fetch', '--quiet', 'origin', 'develop'), unchanged = sameCheck, waitMs = RELEASE_WAIT_MS, pollMs = 60_000, out = console.log }) {
  const file = resultFile(stateDir, id);
  // The factory refuses a result when develop moved while the step ran, and starts the step again. The check is of one state of the
  // screen, so what it found still holds and is not done a second time.
  const before = readJson(file);
  if (before && (before.outcome !== 'finished' || fs.existsSync(path.join(before.report, 'triage.json')))) {
    out(`${slug}: this version already has its result (${before.outcome})`);
    return 0;
  }
  if (!await waitForRelease({ dataDir, held, waitMs, pollMs })) { out('a release still runs; this check was not started'); return 1; }
  fetch();
  const { base, head } = range();
  const screen = stale({ base, head }).find((s) => s.slug === slug);
  if (!screen || !id.startsWith(packetId(screen))) {
    writeJson(file, { slug, outcome: 'superseded', head, at: new Date().toISOString() });
    out(screen ? `${slug} changed again; the next pass checks the newer version` : `${slug} no longer needs a check`);
    return 0;
  }
  const report = path.join(outRoot, id, 'report');
  keepFinished(report); // A try that broke off.
  const attempt = path.join(path.dirname(file), 'attempt.json');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const pinned = fs.existsSync(path.join(report, 'journal.jsonl')) ? readJson(attempt)?.head : null;
  const commit = pinned && unchanged(pinned, head) ? pinned : head;
  writeJson(attempt, { head: commit });
  fs.mkdirSync(report, { recursive: true });
  const baseline = pickBaseline(stateDir, slug);
  dropOldRuns(stateDir, outRoot, baseline?.report);
  dropOldRuns(stateDir, undefined, baseline?.report); // Runs made before the pictures moved.
  const code = await gate(['-RepoFolder', cwd, '-Commit', commit, '-Slug', slug, '-OutDir', report, '-CacheDir', path.join(outRoot, 'cache', slug),
    ...(baseline ? ['-Baseline', baseline.report] : [])]);
  const triage = readJson(path.join(report, 'triage.json'));
  if (code !== 0 || !(triage?.states > 0)) { out(`the screen check did not finish (exit ${code})`); return 1; }
  // A screen that could not be captured is not a result. The next try continues from the journal and captures only what is not clean.
  const made = readJson(path.join(report, 'report.json'));
  const broken = made?.summary?.['tooling-error'] ?? 0;
  if (broken > 0) { out(`the screen check could not capture ${broken} states; the next try repeats what is not clean`); return 1; }
  // Differences are the result of the check, not a failed try.
  const reused = made?.summary?.reused ?? 0;
  const at = new Date().toISOString();
  writeJson(file, { slug, outcome: 'finished', reused, fullAt: reused > 0 ? baseline.fullAt : at, baseline: baseline?.report ?? null,
    fullReason: reused > 0 ? null : made?.incremental?.reasons?.[0] ?? made?.incremental?.reason ?? null, head: commit, prototype: screen.prototype, built: screen.built, states: triage.states, notPass: triage.notPass,
    look: triage.look, needsLook: triage.needsLook, report, at });
  out(`${slug}: ${triage.states} states (${reused} reused), ${triage.notPass} not PASS, ${triage.needsLook} groups to look at in ${report}`);
  return 0;
}

// For the hourly report: one line per screen the next release waits for, and one when the look itself keeps failing.
export function screenLines(stateDir, now = Date.now()) {
  const state = readJson(stateFile(stateDir));
  if (!state) return { checkedAt: null, problem: 'It is not known whether a changed screen holds the next release: the screen look has never worked here.', lines: [] };
  const old = !(now - Date.parse(state.checkedAt) < OLD_LOOK_MS);
  const packetsDir = path.join(stateDir, 'packets');
  return { checkedAt: state.checkedAt, problem: old ? `The look for changed screens has not worked since ${state.checkedAt}; a newer screen change may hold the next release.` : null, lines: state.screens.map(({ slug, id }) => {
    const result = readJson(resultFile(stateDir, id));
    const wait = `The next release waits for a full screen check of ${slug}`;
    if (result?.outcome === 'finished') return { look: true, text: `${wait}: the check finished, ${result.needsLook} groups of differences need a look in ${result.report}` };
    if (result) return { look: false, text: `${wait}: ${result.note ?? 'handled elsewhere'}` };
    if (!fs.existsSync(path.join(packetsDir, id))) return { look: false, text: `${wait}: not started yet` };
    return packetOpen(packetsDir, id) ? { look: false, text: `${wait}: the check has started and is not finished yet` }
      : { look: true, text: `${wait}: the check stopped before it finished (packet ${id})` };
  }) };
}

export async function main([verb, ...args], env = process.env) {
  const stateDir = defaultStateDir(env);
  const at = (flag) => { const i = args.indexOf(flag); return i < 0 ? '' : args[i + 1] ?? ''; };
  const cwd = process.cwd();
  const common = { stateDir, dataDir: releaseDataDir(env), cwd };
  if (verb === 'detect') {
    // Only the factory's own checkout may start work: a developer's tree or a test must not.
    if (path.relative(path.join(stateDir, 'runtime'), cwd) !== '') { console.log('not the factory runtime checkout; nothing started'); return 0; }
    console.log(await detect(common));
    return 0;
  }
  if (verb === 'drop-superseded' && at('--out')) {
    for (const dir of dropSuperseded(at('--out'), at('--baseline') || null)) console.log(`removed the superseded pictures of ${dir}`);
    return 0;
  }
  if (verb === 'wait-release') return await waitForRelease(common) ? 0 : 1;
  if (verb === 'when-free' && args[0] === '--' && args.length > 1) return whenFree({ ...common, command: args.slice(1) });
  if (verb === 'run' && /^[a-z0-9][a-z0-9-]*$/u.test(at('--slug')) && at('--id').startsWith(PREFIX) && /^[a-z0-9-]+$/u.test(at('--id'))) {
    // The pictures of a run are gigabytes: they go to the data drive where the PC has one.
    const outRoot = env.UNRAVIS_CHECK_OUT || (process.platform === 'win32' && fs.existsSync('D:\\Scratch') ? 'D:\\Scratch\\screen-check' : undefined);
    return run({ ...common, outRoot, slug: at('--slug'), id: at('--id') });
  }
  console.error('usage: screen-check.mjs detect | run --slug <slug> --id <packet id> | wait-release | when-free -- <node arguments> | drop-superseded --out <dir> [--baseline <dir>]');
  return 2;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code; }, (error) => { console.error(`screen check: ${error.message}`); process.exitCode = 1; });
}
