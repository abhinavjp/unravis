// Automatic rc as factory packet steps (BL-1214). The rc slot (Invoke-RcSlot.ps1) decides; this file freezes its decision into a
// BL-1212 work packet and holds the fixed-shape steps that packet runs. No AI, no free text: every argument is checked here.
//
//   node tools/release/rc-cadence.mjs plan     --sha <G> --previous <tag> [--release-only] [--work-tree <dir>] [--repo o/n]
//   node tools/release/rc-cadence.mjs freeze   --sha <G> --previous <tag> [--release-only] --work-tree <dir> [--repo o/n] [--state-dir <dir>] [--no-advance]
//   node tools/release/rc-cadence.mjs refused  --sha <G> --previous <tag> [--state-dir <dir>]   exit 1 while G is in its cooldown after a refused promote
//   node tools/release/rc-cadence.mjs active   [--state-dir <dir>]                  rc packets still open (exit 0 none, 1 some)
// Packet steps (run by the packet, in the frozen work tree; cwd is that tree):
//   node tools/release/rc-cadence.mjs snapshot --sha <G>                             the tree is exactly G, nothing changed
//   node tools/release/rc-cadence.mjs gates    --sha <G> [--repo o/n]                Promote-Develop.ps1 -UpTo <G> -GatesOnly: every mandatory gate, changes nothing,
//                                                                                    so the factory retries it (3 tries, 5/15/45 min); a pass is recorded for G and its tree
//   node tools/release/rc-cadence.mjs promote  --sha <G> [--repo o/n]                Promote-Develop.ps1 -UpTo <G>; refuses (exit 7, nothing changed) without a pass for exactly G
//   node tools/release/rc-cadence.mjs release  --sha <G> --version <V> [--repo o/n]  Release.ps1 -Channel rc -Version <V> -Yes
//   node tools/release/rc-cadence.mjs verify   --sha <G> --version <V> --previous <tag> [--repo o/n]   the published rc is the frozen G
// Asked by the factory about a promote step that stopped (read only, one JSON line; promote-state.mjs):
//   node tools/release/rc-cadence.mjs promote-state --sha <G> --tag <vV> [--repo o/n]
// Asked when the factory replaces that release: closes its unmerged promotion pull request (one JSON line):
//   node tools/release/rc-cadence.mjs promote-close --sha <G> [--repo o/n]
//   node tools/release/rc-cadence.mjs verify-ahead --sha <G> [--repo o/n]           BL-1314, its own packet, added when the gates passed: Invoke-VerifyAhead.ps1 runs the
//                                                                                    release's own checks on the tree the release will judge, while the promotion waits for
//                                                                                    CI. The release finds the stored passes; it still runs whatever is not there.
// Every step also takes --tree <dir> (the frozen work tree; default: the current folder, which is what the packet's cwd is). The packet declares
// tooling: 'runtime', so the factory runs THIS script from its own current checkout while the frozen tree is only the content: gates and
// promote's pass check run the current gate runner, and a repair merged after the freeze reaches a frozen packet. Release.ps1 and the
// tree being promoted stay the frozen ones (Release.ps1 refuses a script that differs from master's).
//
// Why node wrappers and not pwsh in the packet allow-list: the allow-list stays as it is (node scripts inside the packet folder), and
// the only PowerShell these steps can start is the two repository scripts below with the arguments built here. Never passed:
// -NoUserVisibleChange, -Again, -From, -LastGreen, -KeyFile, -KeyDir, -PassphraseFromProtonPass, -SkipVerify (a person's calls).
// No passphrase or key is read here: Release.ps1 fetches its own from Proton Pass. Exit codes: 0 ok, 1 refused or failed, 2 usage,
// 9 the release stopped itself or was withdrawn (a person decides; never re-run by this script).
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { closePromotion, masterContains, promoteState } from './promote-state.mjs';

export const DEFAULT_REPO = 'abhinavjp/unravis';
export const REQUESTER = 'rc-cadence';
const SHA = /^[0-9a-f]{40}$/u;
const REPO = /^[A-Za-z0-9-]{1,39}\/[A-Za-z0-9._-]{1,100}$/u;
const RC_VERSION = /^(\d{1,4})\.(\d{1,4})\.(\d{1,4})-rc\.(\d{1,5})$/u;
const TAG = /^v(\d{1,4})\.(\d{1,4})\.(\d{1,4})(?:-rc\.(\d{1,5}))?$/u;
// Release.ps1 states after which a person decides (release-resume.mjs reports them; nothing resumes them by itself).
const PERSON_STATES = new Set(['stopped', 'withdrawn', 'withdraw-pending']);
const self = fileURLToPath(import.meta.url);
const SCRIPT = 'tools/release/rc-cadence.mjs';
const RELEASE_SCRIPTS = ['tools/release/Release.ps1', 'tools/release/ReleaseLib.ps1', 'tools/release/ProtonPass.ps1'];

/**
 * Exit codes of Promote-Develop.ps1 that are guaranteed to happen BEFORE any repository change (see its REFUSAL CONTRACT): 7 = the
 * completeness, click-matrix or blackbox-reliability gate refused. Not 1 (also raised after the pull request exists), not 5 (also raised
 * before the merge), not 6 (the slot's "nothing new"). test-rc-cadence.mjs fails if the script can raise one of these after its
 * PRE-MUTATION LINE.
 */
export const PROMOTE_PRE_MUTATION_EXITS = Object.freeze([7]);
/** A gate pass is used for a promotion at most this long after it was recorded (the same ceiling as the completeness cache's UNRAVIS_COMPLETENESS_CACHE_HOURS, 24). */
export const GATE_PASS_MAX_AGE_MS = 24 * 60 * 60_000;
/** promote's refusal when there is no matching gate pass: a pre-change refusal (PROMOTE_PRE_MUTATION_EXITS), so the packet is superseded and refrozen with fresh gates. */
export const NO_GATE_PASS_EXIT = 7;
/** Consecutive refused rc packets for one refusal before the factory stops superseding and asks a person (once). */
export const MAX_SUPERSEDED_REFUSALS = 3;

export class Usage extends Error {}

/** The rc after a release tag: v0.1.0-rc.96 -> 0.1.0-rc.97; a stable v0.1.0 -> 0.1.1-rc.1 (numbering restarts after a stable). */
export function nextRcVersion(previous) {
  const m = TAG.exec(String(previous ?? ''));
  if (!m) throw new Usage(`--previous must be a release tag like v0.1.0-rc.96, got ${JSON.stringify(previous)}`);
  const [, a, b, c, rc] = m;
  return rc === undefined ? `${a}.${b}.${Number(c) + 1}-rc.1` : `${a}.${b}.${c}-rc.${Number(rc) + 1}`;
}

/** Version key for ordering tags: [x, y, z, rc] with a stable above every rc of its version. */
export function tagKey(tag) {
  const m = TAG.exec(String(tag ?? ''));
  if (!m) return null;
  return [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? Infinity : Number(m[4])];
}
export function tagNewer(a, b) {
  const x = tagKey(a); const y = tagKey(b);
  if (!x || !y) return false;
  for (let i = 0; i < 4; i++) if (x[i] !== y[i]) return x[i] > y[i];
  return false;
}

/** One packet id per (version, snapshot): a second freeze of the same pair is refused by addPacket (packets are written once). */
export const packetIdFor = (version, sha, attempt = 1) => `rc-${version.replace(/[^0-9a-z]+/gu, '-')}-${sha.slice(0, 7)}${attempt > 1 ? `-r${attempt}` : ''}`;
/** A commit whose packet was refused is tried again under a suffixed id only after this long: exit 7 can also mean "the check could not run". */
export const REFUSAL_COOLDOWN_MS = 60 * 60_000;
const MAX_SAME_SHA_ATTEMPTS = 6;

/**
 * The packet that carries one frozen rc. cwd is a detached work tree at exactly G that nothing writes to, so the evidence binding
 * (HEAD plus uncommitted changes) stays the same through every step and nothing is reopened. Promote merges G on GitHub; later
 * merges into develop are not part of it and wait for the next slot.
 */
export function buildPacket({ sha, previous, releaseOnly = false, workTree, repo = DEFAULT_REPO, now = new Date(), attempt = 1 }) {
  if (!SHA.test(sha ?? '')) throw new Usage('--sha must be a full 40-character commit id');
  if (!REPO.test(repo ?? '')) throw new Usage('--repo must be owner/name');
  if (typeof workTree !== 'string' || !path.isAbsolute(workTree)) throw new Usage('--work-tree must be an absolute folder');
  const version = nextRcVersion(previous);
  const node = (...args) => ['node', SCRIPT, ...args];
  const steps = [
    { name: 'snapshot', needs: 'machine', command: node('snapshot', '--sha', sha), maxAttempts: 2, timeoutMinutes: 5 },
  ];
  // The costly mandatory gates (completeness with its tests, click matrix, blackbox reliability) run here FIRST, in a step that changes nothing:
  // a transient failure is an ordinary bounded retry (3 tries, 5/15/45 minutes), not a supersede or a person. Exit 7 is retried too (it also
  // means "the check could not run") and only the LAST try supersedes the packet. promote below still runs every gate and also demands this pass.
  if (!releaseOnly) steps.push({ name: 'gates', needs: 'machine', command: node('gates', '--sha', sha, '--repo', repo), maxAttempts: 3, timeoutMinutes: 150, refusalExitCodes: [...PROMOTE_PRE_MUTATION_EXITS] });
  // Merges into master (mutates): one attempt, and any other end is looked at on GitHub first (promote-state), then continued a bounded number
  // of times, refrozen, or left to a person (BL-1302, watchdog/lib/promote-recovery.mjs). A pre-mutation refusal (exit 7,
  // refusalExitCodes) changed nothing: the packet is superseded and the next slot freezes a fresh one at the newest green develop commit.
  if (!releaseOnly) steps.push({ name: 'promote', needs: 'machine', mutates: true, command: node('promote', '--sha', sha, '--repo', repo), maxAttempts: 1, timeoutMinutes: 240, refusalExitCodes: [...PROMOTE_PRE_MUTATION_EXITS] });
  // Not "mutates": the wrapper is safe to run again. A published rc is left alone, a stopped or withdrawn one is a person's (exit 9; a Preflight stop runs once more),
  // and otherwise Release.ps1 continues its own unfinished run under its own locks. Two attempts at most: a cut-off resumes once.
  steps.push({ name: 'release', needs: 'machine', command: node('release', '--sha', sha, '--version', version, '--repo', repo), maxAttempts: 2, timeoutMinutes: 360 });
  steps.push({ name: 'verify', needs: 'machine', command: node('verify', '--sha', sha, '--version', version, '--previous', previous, '--repo', repo), maxAttempts: 2, timeoutMinutes: 10 });
  return {
    schema: 1, id: packetIdFor(version, sha, attempt), supersede: { group: 'rc-cadence', maxConsecutive: MAX_SUPERSEDED_REFUSALS }, title: `rc ${version} from develop ${sha.slice(0, 7)} (frozen)`, cwd: workTree, tooling: 'runtime', inputs: [], steps,
    rcCadence: { version, tag: `v${version}`, sha, previous, releaseOnly: Boolean(releaseOnly), repo, frozenAt: now.toISOString() },
  };
}

/** rc packets that are not finished. A completed packet is done; one the owner stopped (stop file) is ended by the owner. */
export function activeRcPackets(packetsDir, read = readJson) {
  const open = [];
  let names = [];
  try { names = fs.readdirSync(packetsDir); } catch { return open; }
  for (const id of names.filter((n) => /^rc-[a-z0-9-]+$/u.test(n))) {
    const dir = path.join(packetsDir, id);
    const packet = read(path.join(dir, 'packet.json'));
    if (!packet?.rcCadence) continue;
    if (fs.existsSync(path.join(dir, 'stop'))) continue;
    const progress = read(path.join(dir, 'progress.json'));
    if (progress?.completedAt) continue;
    // Superseded by the factory after a declared pre-change refusal: finished, a newer packet carries the work.
    if (progress?.supersededAt) continue;
    const steps = (packet.steps ?? []).map((s) => ({ name: s.name, ...(progress?.steps?.[s.name] ?? { status: 'pending' }) }));
    const stuck = steps.find((s) => s.status === 'escalated');
    const at = stuck ?? steps.find((s) => s.status !== 'done') ?? steps.at(-1);
    open.push({ id, version: packet.rcCadence.version, sha: packet.rcCadence.sha, step: at?.name ?? null, status: at?.status ?? 'pending',
      needsPerson: Boolean(stuck), reason: stuck?.reason ?? at?.reason ?? null });
  }
  return open;
}

function readJson(file) { try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; } }

export function defaultStateDir(env = process.env) {
  return env.WATCHDOG_STATE_DIR || path.join(env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory');
}
export function releaseDataDir(env = process.env) {
  return env.UNRAVIS_RELEASE_DATA || path.join(env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'release');
}

// ---- argument parsing: known flags only, each once, values checked -----------------------------------------------------------

const FLAGS = {
  plan: { values: ['--sha', '--previous', '--work-tree', '--repo'], switches: ['--release-only', '--json'] },
  refused: { values: ['--sha', '--previous', '--state-dir'], switches: [] },
  freeze: { values: ['--sha', '--previous', '--work-tree', '--repo', '--state-dir'], switches: ['--release-only', '--no-advance'] },
  active: { values: ['--state-dir'], switches: ['--json'] },
  snapshot: { values: ['--sha', '--tree'], switches: [] },
  gates: { values: ['--sha', '--repo', '--tree'], switches: [] },
  promote: { values: ['--sha', '--repo', '--tree'], switches: [] },
  'promote-state': { values: ['--sha', '--tag', '--repo', '--tree'], switches: [] },
  'promote-close': { values: ['--sha', '--repo', '--tree'], switches: [] },
  release: { values: ['--sha', '--version', '--repo', '--tree'], switches: [] },
  verify: { values: ['--sha', '--version', '--previous', '--repo', '--tree'], switches: [] },
  'verify-ahead': { values: ['--sha', '--repo', '--tree'], switches: [] },
};

export function parseArgs(argv) {
  const [verb, ...rest] = argv;
  const spec = FLAGS[verb];
  if (!spec) throw new Usage(`unknown command ${JSON.stringify(verb ?? '')}; one of ${Object.keys(FLAGS).join(', ')}`);
  const opts = { verb };
  for (let i = 0; i < rest.length; i++) {
    const flag = rest[i];
    if (Object.hasOwn(opts, flag)) throw new Usage(`${flag} given twice`);
    if (spec.switches.includes(flag)) { opts[flag] = true; continue; }
    if (!spec.values.includes(flag)) throw new Usage(`${verb}: ${JSON.stringify(flag)} is not accepted`);
    const value = rest[++i];
    if (value === undefined || value.startsWith('--')) throw new Usage(`${flag} needs a value`);
    opts[flag] = value;
  }
  const repo = opts['--repo'] ?? DEFAULT_REPO;
  if (!REPO.test(repo)) throw new Usage('--repo must be owner/name');
  opts.repo = repo;
  if (spec.values.includes('--sha') && !SHA.test(opts['--sha'] ?? '')) throw new Usage('--sha must be a full 40-character lowercase commit id');
  if (spec.values.includes('--version') && verb !== 'plan' && !RC_VERSION.test(opts['--version'] ?? '')) throw new Usage('--version must be X.Y.Z-rc.N');
  if (spec.values.includes('--tag') && !TAG.test(opts['--tag'] ?? '')) throw new Usage('--tag must be a release tag like v0.1.0-rc.97');
  if (opts['--tree'] !== undefined && (!path.isAbsolute(opts['--tree']) || !fs.existsSync(opts['--tree']))) throw new Usage('--tree must be an existing absolute folder');
  if (['plan', 'freeze', 'verify', 'refused'].includes(verb) && !TAG.test(opts['--previous'] ?? '')) throw new Usage('--previous must be a release tag like v0.1.0-rc.96');
  return opts;
}

// ---- the outside world (replaced in tests) ----------------------------------------------------------------------------------

/** A gate pass is one small file per frozen commit: <release data>/rc-gates/<sha>.json. Another commit's pass is another file, so it is never read for this one. */
export function gatePassFile(sha, env = process.env) { return path.join(releaseDataDir(env), 'rc-gates', `${sha}.json`); }

/** Why a recorded gate pass may not be used for promoting `sha` (null = it may). Bound to the commit, its tree, the repository and its age. */
export function gatePassProblem(record, { sha, tree, repo, nowMs = Date.now() }) {
  if (!record || typeof record !== 'object') return `no gate pass is recorded for ${sha.slice(0, 7)}; the gates step has not passed for this exact commit`;
  if (record.schema !== 1 || record.sha !== sha) return `the recorded gate pass is for ${String(record.sha ?? 'another commit').slice(0, 7)}, not ${sha.slice(0, 7)}`;
  if (!tree || record.tree !== tree) return `the recorded gate pass is for tree ${String(record.tree ?? '').slice(0, 7)}, the frozen tree is ${String(tree ?? 'unreadable').slice(0, 7)}`;
  if (record.repo !== repo) return `the recorded gate pass is for ${record.repo}, not ${repo}`;
  const age = nowMs - Date.parse(record.passedAt);
  if (!Number.isFinite(age) || age < -60_000 || age > GATE_PASS_MAX_AGE_MS) return `the recorded gate pass (${record.passedAt}) is older than 24 hours or unreadable`;
  return null;
}

export function realDeps({ cwd = process.cwd(), env = process.env } = {}) {
  const toolingRoot = path.resolve(path.dirname(self), '..', '..');
  const quiet = { cwd, encoding: 'utf8', windowsHide: true, timeout: 120_000, maxBuffer: 16 << 20, env: { ...env, GIT_TERMINAL_PROMPT: '0', GH_PROMPT_DISABLED: '1' } };
  const run = (exe, args, options = quiet) => {
    // hidden-windows: allow every options object passed here sets windowsHide: true (quiet above, and the pwsh call below)
    const r = spawnSync(exe, args, options);
    return { code: r.status ?? (r.error ? 127 : 1), out: `${r.stdout ?? ''}`.trim(), err: `${r.stderr ?? ''}`.trim() };
  };
  return {
    git: (args) => run('git', ['--no-optional-locks', ...args]),
    gh: (args) => run('gh', args),
    // The release scripts print to the job log (inherit) and decide their own waits; the packet step's timeout bounds them.
    // from 'tree' (default): the frozen work tree's own script (Release.ps1, promote). from 'tooling': this checkout's script (the gate runner).
    pwsh: (script, args, from = 'tree') => run('pwsh', ['-NoProfile', '-NonInteractive', '-File', path.join(from === 'tooling' ? toolingRoot : cwd, script), ...args],
      { cwd, windowsHide: true, stdio: 'inherit', env: quiet.env }),
    // One tooling script with a time limit. At the limit everything it started ends with it (spawnSync's own timeout ends pwsh only and leaves its
    // builds and test browsers running), then its work tree is removed, because the script can no longer do that itself.
    pwshWithin: async (script, args, limitMs, workTree) => {
      const { killTree } = await import(pathToFileURL(path.join(toolingRoot, 'tools', 'factory', 'watchdog', 'lib', 'jobs.mjs')).href);
      const child = spawn('pwsh', ['-NoProfile', '-NonInteractive', '-File', path.join(toolingRoot, script), ...args],
        { cwd, windowsHide: true, stdio: 'inherit', env: quiet.env, detached: process.platform !== 'win32' });
      let timedOut = false; let stopped = true; let timer;
      const code = await new Promise((resolve) => {
        child.once('error', () => resolve(127));
        child.once('exit', (status) => resolve(status ?? 1));
        timer = setTimeout(() => { timedOut = true; stopped = killTree(child.pid); if (!stopped) { child.unref(); resolve(1); } }, limitMs);
      });
      clearTimeout(timer);
      if (timedOut && workTree) {
        run('git', ['-C', toolingRoot, 'worktree', 'remove', '--force', workTree]);
        try { fs.rmSync(workTree, { recursive: true, force: true, maxRetries: 10, retryDelay: 500 }); } catch { /* the next pass removes it */ }
        run('git', ['-C', toolingRoot, 'worktree', 'prune']);
      }
      return { code, timedOut, stopped };
    },
    verifyAheadTree: path.join(releaseDataDir(env), 'verify-ahead', 'wt'),
    cwd, toolingRoot,
    toolingRevision: () => run('git', ['--no-optional-locks', '-C', toolingRoot, 'rev-parse', 'HEAD']).out || null,
    readGatePass: (sha) => readJson(gatePassFile(sha, env)),
    writeGatePass: (record) => {
      const file = gatePassFile(record.sha, env);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(`${file}.tmp`, `${JSON.stringify(record, null, 2)}\n`);
      fs.renameSync(`${file}.tmp`, file);
    },
    now: () => Date.now(),
    sleep: (ms) => { Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms); },
    // True only for the first record of this version and commit ('wx' fails when the file is there).
    recordPreflightRerun: (record) => {
      const file = path.join(path.dirname(gatePassFile(record.sha, env)), `preflight-rerun-${record.version}-${record.sha}.json`);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      try { fs.writeFileSync(file, `${JSON.stringify(record, null, 2)}\n`, { flag: 'wx' }); return true; } catch (e) { if (e.code === 'EEXIST') return false; throw e; }
    },
    readState: () => readJson(path.join(releaseDataDir(env), 'state.json')),
    queueVerifyAhead: ({ sha, repo }) => queueVerifyAhead({ sha, repo, workTree: cwd, stateDir: defaultStateDir(env) }),
    verifyAheadStep: (sha) => readJson(path.join(defaultStateDir(env), 'packets', verifyAheadId(sha), 'progress.json'))?.steps?.['verify-ahead'] ?? null,
    // Invoke-VerifyAhead.ps1's record of its last finished pass, in the git folder every work tree shares.
    readVerifyAhead: () => {
      const dir = run('git', ['--no-optional-locks', 'rev-parse', '--path-format=absolute', '--git-common-dir']);
      return dir.code === 0 && dir.out ? readJson(path.join(dir.out, 'unravis-verify-ahead.json')) : null;
    },
    // null when it cannot be read or one line is not JSON: then nothing may be concluded from it.
    readAudit: () => {
      try { return fs.readFileSync(path.join(releaseDataDir(env), 'audit.jsonl'), 'utf8').split(/\r?\n/u).filter((l) => l.trim()).map((l) => JSON.parse(l)); } catch { return null; }
    },
    log: (line) => process.stdout.write(`${line}\n`),
  };
}

// ---- packet steps ---------------------------------------------------------------------------------------------------------

function headIs(deps, sha) {
  const head = deps.git(['rev-parse', 'HEAD']);
  if (head.code !== 0) return 'git could not read HEAD of the work tree';
  if (head.out !== sha) return `the work tree is at ${head.out.slice(0, 7)}, not the frozen snapshot ${sha.slice(0, 7)}`;
  return null;
}

export function stepSnapshot(opts, deps) {
  const sha = opts['--sha'];
  const why = headIs(deps, sha);
  if (why) { deps.log(why); return 1; }
  const dirty = deps.git(['status', '--porcelain', '--untracked-files=all']);
  if (dirty.code !== 0) { deps.log('git status failed in the work tree'); return 1; }
  if (dirty.out) { deps.log(`the frozen work tree has changes; refusing (${dirty.out.split('\n').length} path(s))`); return 1; }
  const tree = deps.git(['rev-parse', 'HEAD^{tree}']);
  deps.log(JSON.stringify({ snapshot: sha, tree: tree.code === 0 ? tree.out : null }));
  return 0;
}

/**
 * The mandatory gates, before the step that changes anything. Promote-Develop.ps1 -GatesOnly runs the same checks as a real promotion, with the
 * same strictness (a refusal is a real exit 7, not the dry run's "would stop"), from the CURRENT tooling against the frozen tree, and creates
 * nothing. A pass is recorded for this exact commit and tree; a failure records nothing. Safe to run again, so the factory retries it.
 */
export async function stepGates(opts, deps) {
  const sha = opts['--sha'];
  const why = headIs(deps, sha);
  if (why) { deps.log(why); return 1; }
  const before = deps.git(['rev-parse', 'HEAD^{tree}']);
  if (before.code !== 0 || !SHA.test(before.out)) { deps.log('git could not read the tree of the frozen work tree'); return 1; }
  const dirty = deps.git(['status', '--porcelain', '--untracked-files=all']);
  if (dirty.code !== 0 || dirty.out) { deps.log('the frozen work tree is not clean (or git status failed); the gates judge exactly the snapshot'); return 1; }
  deps.log(`gates: Promote-Develop.ps1 -UpTo ${sha} -GatesOnly (current tooling${deps.toolingRoot ? ` ${deps.toolingRoot}` : ''}, frozen tree${deps.cwd ? ` ${deps.cwd}` : ''}); nothing is created`);
  const args = ['-UpTo', sha, '-GatesOnly', '-CiWaitMinutes', '60', '-Repo', opts.repo];
  if (deps.cwd) args.push('-TreeRoot', deps.cwd);
  const code = deps.pwsh('tools/release/Promote-Develop.ps1', args, 'tooling').code;
  if (code !== 0) return code;
  // The tree must be the same after the run (a gate that wrote into it would make the pass describe something else).
  const after = deps.git(['rev-parse', 'HEAD^{tree}']);
  const still = deps.git(['status', '--porcelain', '--untracked-files=all']);
  if (after.code !== 0 || after.out !== before.out || still.code !== 0 || still.out) { deps.log('the frozen work tree changed while the gates ran; the pass is not recorded'); return 1; }
  const record = { schema: 1, sha, tree: before.out, repo: opts.repo, passedAt: new Date(deps.now?.() ?? Date.now()).toISOString(), tooling: deps.toolingRevision?.() ?? null };
  deps.writeGatePass(record);
  deps.log(JSON.stringify({ gatesPassed: sha, tree: before.out, repo: opts.repo, tooling: record.tooling }));
  // A head start for the release, never a condition of it: whatever goes wrong here, the gates have passed.
  try { deps.log(`verify-ahead: ${await deps.queueVerifyAhead?.({ sha, repo: opts.repo }) ?? 'not available'}`); } catch (error) { deps.log(`verify-ahead: not queued (${error.message}); the release runs its own checks`); }
  return 0;
}

// ---- the release's own checks, started while the promotion waits (BL-1314) --------------------------------------------------

/** How long the release waits for a verify-ahead pass that is still running: doing the same half hour of checks next to it takes longer than waiting. */
export const VERIFY_AHEAD_WAIT_MS = 45 * 60_000;
const VERIFY_AHEAD_POLL_MS = 15_000;
const VERIFY_AHEAD_TIMEOUT_MINUTES = 120;
/** The step stops the script itself before the packet's limit: running into that one would ask a person about work that is optional. */
export const VERIFY_AHEAD_SCRIPT_MS = 105 * 60_000;

/** Not an rc packet (no rcCadence block, id not rc-…): it never counts as an open release and never holds the slot. */
export function verifyAheadId(sha) { return `verify-ahead-${sha.slice(0, 12)}`; }

export function buildVerifyAheadPacket({ sha, repo = DEFAULT_REPO, workTree }) {
  return { schema: 1, id: verifyAheadId(sha), title: `Check the release tree of ${sha.slice(0, 7)} ahead of the release`, cwd: workTree, tooling: 'runtime', inputs: [],
    steps: [{ name: 'verify-ahead', needs: 'machine', command: ['node', SCRIPT, 'verify-ahead', '--sha', sha, '--repo', repo], maxAttempts: 1, timeoutMinutes: VERIFY_AHEAD_TIMEOUT_MINUTES }] };
}

/** Adds and starts the packet once per commit; gates that pass again for the same commit find it there. Returns what happened, in words. */
export async function queueVerifyAhead({ sha, repo, workTree, stateDir }, load = () => import(pathToFileURL(path.join(path.dirname(self), '..', 'factory', 'watchdog', 'lib', 'packets.mjs')).href)) {
  const packetsDir = path.join(stateDir, 'packets');
  const packet = buildVerifyAheadPacket({ sha, repo, workTree });
  if (fs.existsSync(path.join(packetsDir, packet.id))) return `${packet.id} is already there`;
  const { addPacket, advanceNow } = await load();
  addPacket(packetsDir, packet);
  try { await advanceNow({ stateDir, only: packet.id }); } catch (error) { return `${packet.id} added, not started yet (${error.message}); the pulse starts it`; }
  return `${packet.id} started`;
}

/**
 * Runs Invoke-VerifyAhead.ps1 for G. Always exit 0: a failed or skipped pass changes nothing for the release, which then runs the checks itself and
 * decides. The script also exits 0 when it did not start (a release or another pass is running), so only its record says that the checks passed.
 */
export async function stepVerifyAhead(opts, deps) {
  const sha = opts['--sha'];
  const workTree = deps.verifyAheadTree;
  const { code, timedOut = false, stopped = true } = await deps.pwshWithin('tools/release/Invoke-VerifyAhead.ps1',
    ['-Repo', opts.repo, '-RepoFolder', deps.toolingRoot, '-Commit', sha, '-WorkTree', workTree], VERIFY_AHEAD_SCRIPT_MS, workTree);
  if (timedOut) deps.log(`verify-ahead: stopped at its limit of ${VERIFY_AHEAD_SCRIPT_MS / 60_000} minutes${stopped ? '' : '; some of its programs could not be stopped'}`);
  const record = deps.readVerifyAhead?.() ?? null;
  const mine = record?.g === sha ? record : null;
  const result = !mine ? 'not-run' : mine.completeness?.ok === true && mine.click?.ok === true ? 'ran-pass' : 'ran-fail';
  deps.log(JSON.stringify({ verifyAhead: result, sha, exitCode: code, tree: mine?.finalTree ?? null, seconds: mine?.totalSeconds ?? null,
    message: result === 'ran-fail' ? [mine.completeness, mine.click].filter((v) => v?.ok !== true).map((v) => v?.message ?? 'no verdict').join('; ').slice(0, 400) : null }));
  return 0;
}

/** The release waits while a pass for its own commit is running; not started, finished, failed or unreadable: it goes on at once. */
export function waitForVerifyAhead(sha, deps) {
  const running = () => deps.verifyAheadStep?.(sha)?.status === 'running';
  if (!running()) return;
  const from = deps.now();
  deps.log(`release: the same checks are already running ahead for ${sha.slice(0, 7)}; waiting for them, at most ${VERIFY_AHEAD_WAIT_MS / 60_000} minutes`);
  while (running() && deps.now() - from < VERIFY_AHEAD_WAIT_MS) deps.sleep(VERIFY_AHEAD_POLL_MS);
  deps.log(`release: ${running() ? 'they are still running; going on without them' : 'they have ended'} after ${Math.round((deps.now() - from) / 60_000)} minute(s)`);
}

export function stepPromote(opts, deps) {
  const sha = opts['--sha'];
  const why = headIs(deps, sha);
  if (why) { deps.log(why); return 1; }
  // A run that was cut off after its merge: the promotion is done, whatever the age of the gate pass is by now. Unknown (null) goes on as usual.
  if (masterContains({ sha, repo: opts.repo }, deps.gh) === true) { deps.log(`promote: master already contains ${sha}; nothing left to do`); return 0; }
  // No promotion without a pass for exactly this commit and tree (the gates step records it). A missing, stale or other-commit pass is a refusal
  // BEFORE any change (exit 7): the packet is superseded and a fresh one runs the gates. Promote-Develop.ps1 below still runs every gate itself
  // (a pass on the same tree is remembered by its own cache, not skipped), so this is an addition to the gates, never a replacement.
  const tree = deps.git(['rev-parse', 'HEAD^{tree}']);
  const problem = gatePassProblem(deps.readGatePass?.(sha) ?? null, { sha, tree: tree.code === 0 ? tree.out : null, repo: opts.repo, nowMs: deps.now?.() ?? Date.now() });
  if (problem) { deps.log(`promote refused: ${problem}`); return NO_GATE_PASS_EXIT; }
  deps.log(`promote: Promote-Develop.ps1 -UpTo ${sha} (frozen snapshot)`);
  return deps.pwsh('tools/release/Promote-Develop.ps1', ['-UpTo', sha, '-CiWaitMinutes', '60', '-Repo', opts.repo]).code;
}

// A stop in Preflight (no stage finished: nothing built, tagged or published) recorded before the frozen commit existed is about an
// earlier candidate of the same version, so the fixed one runs, with every Release.ps1 check again. A stop of this candidate stays a
// person's: its record is newer than the commit. Anything unreadable stays a person's too.
function stoppedBeforeThisCandidate(state, sha, deps) {
  if (state.status !== 'stopped' || state.stage !== '') return false;
  const made = deps.git(['show', '-s', '--format=%cI', sha]);
  if (made.code !== 0 || !(Date.parse(state.updated) < Date.parse(made.out.trim()))) return false;
  deps.log(`release ${state.version}: the stop recorded ${state.updated} is older than the frozen commit (an earlier candidate); running it`);
  return true;
}

// The only Preflight stops a machine may run again: plainly transient ones, matched whole. Everything else (who signed or pushed something,
// a tag elsewhere, a failed gate table, a new or changed message) is a person's, so an unknown reason is never run again.
const NETWORK_STOP = /^git (?:fetch of origin\/\S+ failed|could not ask GitHub whether the tag \S+ exists) \(network\?\)[.,]/u;
export function transientPreflightStop(reason) {
  const text = String(reason ?? '').trim();
  if (NETWORK_STOP.test(text)) return true;
  // Completeness: every open question must be a test that ran into its own time limit, not one that failed or is missing.
  const open = /^Completeness check: (\d+) open question\(s\)\./u.exec(text);
  if (!open) return false;
  const whys = text.split(/\sWhy:\s/u).slice(1);
  return whys.length > 0 && whys.length === Number(open[1]) && whys.every((why) => /^\S+ timed out after \d+ seconds(?:\s+To close:|\s*$)/u.test(why));
}

// The stop must come from a run of this very candidate: in Release.ps1's own audit file, the newest stop of the version carries the same
// reason, and the run before it started at a commit that contains the frozen one. Not provable means it stays a person's.
function stopIsOfCandidate(state, sha, deps) {
  if (!Number.isFinite(Date.parse(state.updated))) return false;
  const events = (deps.readAudit() ?? []).filter((e) => e.version === state.version && (e.event === 'run-start' || e.event === 'stopped'));
  const [start, stop] = events.slice(-2);
  if (start?.event !== 'run-start' || stop?.event !== 'stopped' || stop.reason !== state.reason || !SHA.test(start.head ?? '')) return false;
  return deps.git(['merge-base', '--is-ancestor', sha, start.head]).code === 0;
}

// BL-1304: Preflight changes nothing, and one slow check in it (rc.99: a 90 second time limit) used to spend the packet's second attempt on
// "a person decides". Such a stop of this very candidate therefore runs once more: Release.ps1 starts at Preflight again, so every check is
// read again and none is skipped. The rerun is written down before it starts; without that record, or with one already there, it stays a person's.
function rerunPreflightOnce(state, sha, deps) {
  if (state.status !== 'stopped' || state.stage !== '' || !transientPreflightStop(state.reason) || !stopIsOfCandidate(state, sha, deps)) return false;
  const record = { schema: 1, version: state.version, sha, stoppedAt: state.updated, reason: state.reason.slice(0, 500), rerunAt: new Date(deps.now()).toISOString() };
  try { if (!deps.recordPreflightRerun(record)) return false; } catch (e) { deps.log(`the Preflight rerun could not be recorded (${e.message}); not run again`); return false; }
  deps.log(`release ${state.version}: stopped in Preflight (${record.reason.slice(0, 200)}); running every check once more (the only automatic rerun of this candidate)`);
  return true;
}

// GitHub's own words for a machine lost before the job could give a verdict. A check that failed writes "Process completed with exit code".
// A time limit does not count: the install test takes under a minute of its 30, so reaching the limit most likely means the installer hung.
const JOB_CUT = /^(?:The hosted runner lost communication with the server|The hosted runner: .+ lost communication with the server|The runner has received a shutdown signal)/u;
export function jobWasCut(annotations) {
  const texts = (Array.isArray(annotations) ? annotations : []).filter((a) => a?.annotation_level === 'failure').map((a) => String(a.message ?? '').trim());
  return texts.some((t) => JOB_CUT.test(t)) && !texts.some((t) => /^Process completed with exit code|maximum execution time/u.test(t));
}

// BL-1307: a stop in Wait (tag pushed, nothing signed or published) says the release.yml run on GitHub failed. That run is the evidence, so
// it is read again: when the same run, of the tag's commit, is now green or running again, Release.ps1 continues at Wait and judges it
// itself, with every later stage. When only install tests lost their machine on the run's first attempt, with no failed step, they are
// asked for once more. A check that failed or ran out of time is never run again here, and anything unreadable stays a person's.
function continueAfterWait(state, sha, tag, opts, deps) {
  if (state.status !== 'stopped' || state.stage !== 'Tag') return false;
  const stop = /^release\.yml run (\d+) failed \((?:failure|cancelled|timed_out)\): https:\/\/github\.com\/(\S+)\/actions\/runs\/(\d+)$/u.exec(String(state.reason ?? '').trim());
  if (!stop || stop[1] !== stop[3] || stop[2] !== opts.repo || !stopIsOfCandidate(state, sha, deps)) return false;
  const id = stop[1];
  const commit = deps.git(['rev-list', '-n', '1', tag]);
  if (commit.code !== 0 || !SHA.test(commit.out.trim())) return false;
  const read = () => {
    const r = deps.gh(['run', 'view', id, '--repo', opts.repo, '--json', 'status,conclusion,attempt,headSha,workflowName,event,jobs']);
    try { return r.code === 0 ? JSON.parse(r.out) : null; } catch { return null; }
  };
  const run = read();
  if (!run || run.headSha !== commit.out.trim() || run.workflowName !== 'Release' || run.event !== 'push') return false;
  if (run.status !== 'completed') { deps.log(`release ${state.version}: release.yml run ${id} is running again (attempt ${run.attempt}); continuing at Wait`); return true; }
  if (run.conclusion === 'success') { deps.log(`release ${state.version}: release.yml run ${id} is green now (attempt ${run.attempt}${run.attempt > 1 ? '; an earlier attempt failed and was run again outside this script, see the run' : ''}); continuing at Wait`); return true; }
  // "draft" waits for the install tests, so it is skipped when one of them did not pass.
  const bad = (run.jobs ?? []).filter((j) => j.conclusion !== 'success' && j.conclusion !== 'skipped');
  if (run.attempt !== 1 || !bad.length || !bad.every((j) => /^smoke \(/u.test(j.name ?? ''))) return false;
  const cut = bad.every((j) => {
    if (!Array.isArray(j.steps) || j.steps.some((s) => s?.conclusion === 'failure' || s?.conclusion === 'timed_out')) return false;
    const notes = deps.gh(['api', `repos/${opts.repo}/check-runs/${j.databaseId}/annotations`]);
    try { return notes.code === 0 && jobWasCut(JSON.parse(notes.out)); } catch { return false; }
  });
  if (!cut) return false;
  if (deps.gh(['run', 'rerun', id, '--repo', opts.repo, '--failed']).code !== 0) { deps.log(`release.yml run ${id}: GitHub refused to run the install test again`); return false; }
  deps.log(`release ${state.version}: GitHub lost the machine of the install test of run ${id} before a verdict; asked for it once more`);
  // GitHub lists the first attempt as completed for a moment after the request; Release.ps1 must not read that old answer.
  for (let i = 0; i < 12; i += 1) {
    deps.sleep(10_000);
    if ((read()?.attempt ?? 1) > 1) return true;
  }
  deps.log(`release.yml run ${id}: the second attempt did not show up within two minutes`);
  return false;
}

export function stepRelease(opts, deps) {
  const sha = opts['--sha']; const version = opts['--version']; const tag = `v${version}`;
  const why = headIs(deps, sha);
  if (why) { deps.log(why); return 1; }
  const state = deps.readState();
  if (state && state.version === version && PERSON_STATES.has(state.status) && !stoppedBeforeThisCandidate(state, sha, deps) && !rerunPreflightOnce(state, sha, deps)
      && !continueAfterWait(state, sha, tag, opts, deps)) {
    deps.log(`release ${version} is ${state.status}${state.reason ? ` (${String(state.reason).slice(0, 200)})` : ''}: a person decides; not run again`);
    return 9;
  }
  // Only Release.ps1's own record says the release finished: a public GitHub release is not enough (a run cut off after Publish has not
  // moved the feed or run Verify, and Verify is what withdraws a bad rc). Anything short of done is resumed by Release.ps1 below.
  if (state && state.version === version && state.status === 'done') { deps.log(`release ${version} is done (Release.ps1 state); the verify step checks it`); return 0; }
  // Before the checks of master below, never after them: a promotion that lands during the wait must still be seen.
  waitForVerifyAhead(sha, deps);
  // Release.ps1 runs from this frozen tree; its bootstrap pins the newest green master commit and refuses when its own scripts differ from
  // that commit's. Say so plainly before starting: master must hold G (the promotion merged) and the same three release scripts.
  if (deps.git(['fetch', '--quiet', 'origin', '+refs/heads/master:refs/remotes/origin/master', '+refs/heads/develop:refs/remotes/origin/develop']).code !== 0) { deps.log('git fetch of master and develop failed'); return 1; }
  const onMaster = deps.git(['merge-base', '--is-ancestor', sha, 'origin/master']);
  if (onMaster.code !== 0) { deps.log(`master does not contain the frozen snapshot ${sha.slice(0, 7)} (promotion not merged?); not releasing`); return 1; }
  // Not tagged yet: Release.ps1 will pin master's newest green commit, so a later promotion (another harness, a person) would ship in this
  // rc. Refuse when develop's first merge after G is on master. Once the tag exists Release.ps1 pins the tag's commit instead.
  const tagged = deps.git(['ls-remote', '--tags', 'origin', `refs/tags/${tag}`]);
  if (tagged.code !== 0) { deps.log(`git could not ask GitHub whether ${tag} exists`); return 1; }
  if (!tagged.out.trim()) {
    const later = deps.git(['rev-list', '--first-parent', '--reverse', `${sha}..origin/develop`]);
    if (later.code !== 0) { deps.log('git rev-list of develop after the snapshot failed'); return 1; }
    const next = later.out.split('\n').find((l) => SHA.test(l.trim()))?.trim() ?? null;
    if (next) {
      const leaked = deps.git(['merge-base', '--is-ancestor', next, 'origin/master']);
      if (leaked.code === 0) { deps.log(`master already holds ${next.slice(0, 7)}, a develop merge after the frozen snapshot (a later promotion): this rc would not be the frozen one; a person decides`); return 1; }
      if (leaked.code !== 1) { deps.log('git merge-base for the later develop merge failed'); return 1; }
    }
  }
  const same = deps.git(['diff', '--quiet', sha, 'origin/master', '--', ...RELEASE_SCRIPTS]);
  if (same.code !== 0) { deps.log(`master's ${RELEASE_SCRIPTS.join(', ')} differ from the frozen snapshot's (a release-script change on master only): a person releases this one`); return 1; }
  deps.log(`release: Release.ps1 -Channel rc -Version ${version} -Yes (master contains ${sha.slice(0, 7)})`);
  return deps.pwsh('tools/release/Release.ps1', ['-Channel', 'rc', '-Version', version, '-Yes', '-Requester', REQUESTER,
    '-WaitMinutes', '30', '-CiWaitMinutes', '60', '-Repo', opts.repo]).code;
}

/** The published rc is the frozen snapshot: an rc newer than the previous release, public, containing G and not develop's next merge. */
export function stepVerify(opts, deps) {
  const sha = opts['--sha']; const version = opts['--version']; const tag = `v${version}`; const previous = opts['--previous'];
  const fail = (text) => { deps.log(`verify: ${text}`); return 1; };
  if (!tagNewer(tag, previous)) return fail(`${tag} is not newer than ${previous}`);
  const view = deps.gh(['release', 'view', tag, '--repo', opts.repo, '--json', 'tagName,isDraft,isPrerelease,publishedAt,url']);
  if (view.code !== 0) return fail(`no GitHub release ${tag}`);
  let rel; try { rel = JSON.parse(view.out); } catch { return fail('gh release view gave unreadable output'); }
  if (rel.tagName !== tag || rel.isDraft !== false) return fail(`${tag} is not published (draft or missing)`);
  if (deps.git(['fetch', '--quiet', '--force', 'origin', `+refs/tags/${tag}:refs/tags/${tag}`, '+refs/heads/develop:refs/remotes/origin/develop']).code !== 0) return fail('git fetch failed');
  const tagCommit = deps.git(['rev-list', '-n', '1', tag]);
  if (tagCommit.code !== 0 || !SHA.test(tagCommit.out)) return fail(`cannot read the commit of ${tag}`);
  const has = deps.git(['merge-base', '--is-ancestor', sha, tag]);
  if (has.code !== 0) return fail(`${tag} does not contain the frozen snapshot ${sha.slice(0, 7)}`);
  // Develop's next merge after G (if any) must not be in the rc: later merges belong to the next slot.
  const later = deps.git(['rev-list', '--first-parent', '--reverse', `${sha}..origin/develop`]);
  if (later.code !== 0) return fail('git rev-list of develop after the snapshot failed');
  const next = later.out.split('\n').find((l) => SHA.test(l.trim()))?.trim() ?? null;
  if (next) {
    const leaked = deps.git(['merge-base', '--is-ancestor', next, tag]);
    if (leaked.code === 0) return fail(`${tag} contains ${next.slice(0, 7)}, a develop merge after the frozen snapshot`);
    if (leaked.code !== 1) return fail('git merge-base for the later develop merge failed');
  }
  deps.log(JSON.stringify({ verified: tag, tagCommit: tagCommit.out, snapshot: sha, previous, publishedAt: rel.publishedAt ?? null, url: rel.url ?? null,
    developMovedPastSnapshot: Boolean(next), firstLaterDevelopMerge: next, laterMergesInRc: false }));
  return 0;
}

// ---- freeze (called by the rc slot) ---------------------------------------------------------------------------------------

/**
 * Release reconciliation (tools/release/reconcile.mjs, BL-1213) as part of the freeze: what really goes into this rc, read from GitHub,
 * written to <stateDir>/release-reconcile/<packet id>/ (one folder per packet, so an older freeze can never stand in for this one).
 * Returns null when the reconciliation froze exactly G, else the reason the freeze is refused (it fails closed: unreadable is a refusal).
 */
export async function reconcileFreeze({ sha, previous, repo, out }, run = runReconcile) {
  const lines = [];
  let code;
  try { code = await run(['--from', previous, '--head', sha, '--out', out, '--repo', repo], (l) => lines.push(String(l))); }
  catch (error) { return `release reconciliation failed: ${error.message}`; }
  if (code !== 0) return `release reconciliation refused (exit ${code}): ${lines.at(-1) ?? 'no output'}`.slice(0, 400);
  const snap = readJson(path.join(out, 'snapshot.json'));
  if (snap?.frozen?.sha !== sha) return `release reconciliation froze ${String(snap?.frozen?.sha ?? 'nothing').slice(0, 7)}, not ${sha.slice(0, 7)}`;
  if (snap.from !== previous) return `release reconciliation counted from ${snap.from}, not ${previous}`;
  return null;
}

async function runReconcile(argv, log) {
  const { main } = await import(pathToFileURL(path.join(path.dirname(self), 'reconcile.mjs')).href);
  return main(argv, { log });
}

/**
 * Earlier packets for the same commit. Superseded ones (refused before any change) allow another try under a suffixed id (-r2, -r3, ...) after the
 * cooldown (exit 7 may mean the check could not run); the per-packet bound in packets.mjs (3 same refusals) still ends the loop. Anything else at
 * this id (a completed or escalated packet) is not touched: addPacket then refuses a duplicate as before.
 */
export function sameShaAttempts(packetsDir, baseId, nowMs = Date.now()) {
  let n = 0; let latest = 0; let last = null;
  for (let attempt = 1; attempt <= MAX_SAME_SHA_ATTEMPTS + 1; attempt++) {
    const id = attempt === 1 ? baseId : `${baseId}-r${attempt}`;
    if (!fs.existsSync(path.join(packetsDir, id))) break;
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    if (!progress?.supersededAt) return { next: attempt, waiting: false, exhausted: false };
    n = attempt; last = progress; latest = Math.max(latest, Date.parse(progress.supersededAt) || 0);
  }
  if (!n) return { next: 1, waiting: false, exhausted: false };
  const what = `refused (${last.superseded?.step ?? 'promote'} exit ${last.superseded?.exitCode ?? '?'}) and superseded at ${last.supersededAt}: ${String(last.superseded?.tail ?? '').slice(-160)}`;
  if (n >= MAX_SAME_SHA_ATTEMPTS) return { next: n + 1, waiting: false, exhausted: true, reason: `this commit was ${what}; ${n} tries are enough: waiting for a newer green develop commit` };
  if (nowMs - latest < REFUSAL_COOLDOWN_MS) return { next: n + 1, waiting: true, exhausted: false, reason: `this commit was ${what}; trying it again after ${new Date(latest + REFUSAL_COOLDOWN_MS).toISOString()}, or a newer green develop commit sooner` };
  return { next: n + 1, waiting: false, exhausted: false };
}

export async function freeze(opts, { stateDir = opts['--state-dir'] ?? defaultStateDir(), advance = !opts['--no-advance'], log = (l) => process.stdout.write(`${l}\n`), reconcile = runReconcile, nowMs = Date.now() } = {}) {
  const packetsDir = path.join(stateDir, 'packets');
  const open = activeRcPackets(packetsDir);
  if (open.length) { log(JSON.stringify({ frozen: false, reason: `rc packet ${open[0].id} is still open (${open[0].step}: ${open[0].status})`, open })); return 1; }
  // Checked BEFORE the reconciliation, so a superseded packet's release-reconcile evidence (one folder per packet id) is never overwritten and nothing is fetched for nothing.
  const baseline = buildPacket({ sha: opts['--sha'], previous: opts['--previous'], releaseOnly: Boolean(opts['--release-only']), workTree: opts['--work-tree'], repo: opts.repo });
  const tries = sameShaAttempts(packetsDir, baseline.id, nowMs);
  if (tries.waiting || tries.exhausted) { log(JSON.stringify({ frozen: false, waiting: true, reason: tries.reason })); return 1; }
  const packet = tries.next === 1 ? baseline : buildPacket({ sha: opts['--sha'], previous: opts['--previous'], releaseOnly: Boolean(opts['--release-only']), workTree: opts['--work-tree'], repo: opts.repo, attempt: tries.next });
  const out = path.join(stateDir, 'release-reconcile', packet.id);
  const refused = await reconcileFreeze({ sha: packet.rcCadence.sha, previous: packet.rcCadence.previous, repo: packet.rcCadence.repo, out }, reconcile);
  if (refused) { log(JSON.stringify({ frozen: false, reason: refused })); return 1; }
  packet.rcCadence.reconcile = path.join(out, 'report.md');
  const lib = path.join(path.dirname(self), '..', 'factory', 'watchdog', 'lib', 'packets.mjs');
  const { addPacket, advanceNow } = await import(pathToFileURL(lib).href);
  let dir;
  try { dir = addPacket(packetsDir, packet); } catch (error) { log(JSON.stringify({ frozen: false, reason: error.message })); return 1; }
  let first = null;
  // The first step starts now; every later step starts when the one before writes its completion record (the job supervisor).
  if (advance) { try { first = (await advanceNow({ stateDir, only: packet.id })).actions.map((a) => a.result); } catch (error) { first = [`not started yet (${error.message}); the pulse starts it`]; } }
  log(JSON.stringify({ frozen: true, packet: packet.id, dir, version: packet.rcCadence.version, sha: packet.rcCadence.sha, releaseOnly: packet.rcCadence.releaseOnly, started: first }));
  return 0;
}

export async function main(argv = process.argv.slice(2), deps = null) {
  let opts;
  try { opts = parseArgs(argv); } catch (error) { if (error instanceof Usage) { process.stderr.write(`rc-cadence: ${error.message}\n`); return 2; } throw error; }
  const d = deps ?? realDeps({ cwd: opts['--tree'] ?? process.cwd() });
  switch (opts.verb) {
    case 'plan': {
      const packet = buildPacket({ sha: opts['--sha'], previous: opts['--previous'], releaseOnly: Boolean(opts['--release-only']),
        workTree: opts['--work-tree'] ?? path.join('D:\\Scratch\\rc-cadence', opts['--sha'].slice(0, 7)), repo: opts.repo });
      if (opts['--json']) d.log(JSON.stringify(packet, null, 2));
      else {
        d.log(`would freeze ${packet.rcCadence.sha.slice(0, 7)} as ${packet.rcCadence.tag} (after ${packet.rcCadence.previous}) in packet ${packet.id}, work tree ${packet.cwd}`);
        for (const s of packet.steps) d.log(`  ${s.name.padEnd(8)} ${s.command.join(' ')}${s.mutates ? '   (changes the repository: continued by itself only after a look at GitHub)' : ''}`);
      }
      return 0;
    }
    case 'freeze': return freeze(opts);
    case 'refused': {
      // Cheap pre-check for the slot (before the expensive promote dry run): is this commit inside its cooldown after a refusal?
      const id = packetIdFor(nextRcVersion(opts['--previous']), opts['--sha']);
      const tries = sameShaAttempts(path.join(opts['--state-dir'] ?? defaultStateDir(), 'packets'), id);
      d.log(JSON.stringify({ refused: Boolean(tries.waiting || tries.exhausted), reason: tries.reason ?? null }));
      return tries.waiting || tries.exhausted ? 1 : 0;
    }
    case 'active': {
      const open = activeRcPackets(path.join(opts['--state-dir'] ?? defaultStateDir(), 'packets'));
      d.log(opts['--json'] ? JSON.stringify(open) : open.length ? open.map((o) => `${o.id} ${o.step} ${o.status}${o.needsPerson ? ' (needs a person)' : ''}`).join('\n') : 'no open rc packet');
      return open.length ? 1 : 0;
    }
    case 'snapshot': return stepSnapshot(opts, d);
    case 'gates': return stepGates(opts, d);
    case 'promote': return stepPromote(opts, d);
    case 'promote-state': d.log(JSON.stringify(promoteState({ sha: opts['--sha'], repo: opts.repo, tag: opts['--tag'] }, d))); return 0;
    case 'promote-close': d.log(JSON.stringify(closePromotion({ sha: opts['--sha'], repo: opts.repo }, d))); return 0;
    case 'release': return stepRelease(opts, d);
    case 'verify': return stepVerify(opts, d);
    case 'verify-ahead': return stepVerifyAhead(opts, d);
    default: return 2;
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === self) {
  main().then((code) => { process.exitCode = code; }, (error) => { process.stderr.write(`rc-cadence: ${error.message}\n`); process.exitCode = 1; });
}
