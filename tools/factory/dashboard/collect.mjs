// Unravis Factory status page, collector. No AI, read-only, no secrets.
//
// Every panel is one SOURCE: a function that reads one authoritative thing (a file the factory or the watchdog writes, git, gh, the
// process list) and says when that thing was true (`asOf`). The runner below turns that into a status the page cannot dress up:
//   OK           the source was read now and its own time is inside its freshness limit
//   STALE        the source's time is older than its limit, or the read just failed and an older good read is shown
//   UNAVAILABLE  the source cannot be read and nothing older is held
// A source never reports "healthy" because it is quiet; it reports the age of what it saw.
//
// What is reused instead of rebuilt: the release detector's lock probe and sign-of-life rule (watchdog/lib/release-resume.mjs), the
// reservations reader (lib/reservations.mjs), the files the sweep, the conductor, the watchdog and the resource guard already write.
import { execFile } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { HEARTBEAT_STALE, defaultReleaseData, lastSignOfLife, lockHeld } from '../watchdog/lib/release-resume.mjs';
import { ATTEMPT_DELAYS } from '../watchdog/lib/episodes.mjs';
import { listPackets } from '../watchdog/lib/packets.mjs';
import { parseBacklogText } from '../../requirements/lib/sources.mjs';
import { activeRcPackets } from '../../release/rc-cadence.mjs';
import { deferralOf, parseDependencies } from '../queue.mjs';
import { listItems, readState } from '../lib/state.mjs';
import { classify } from '../lib/priority.mjs';
import { parseBacklog } from '../../completeness/lib/backlog.mjs';
import { isDone, readClosed } from '../lib/derived-done.mjs';
import { hsState, probeHttp, readBuildInfo } from './homestretch.mjs';

const MIN = 60_000;
const HOUR = 60 * MIN;
const here = path.dirname(fileURLToPath(import.meta.url));

// Freshness limit per source (ms), and why. The page prints these next to each panel.
export const LIMITS = {
  pipeline: { ms: 30 * MIN, why: 'the sweep rewrites status.json every 10 min' },
  conductor: { ms: 30 * MIN, why: 'the conductor pass runs every 10 min' },
  delivery: { ms: 90 * MIN, why: 'the hourly report is written once an hour' },
  claims: { ms: 5 * MIN, why: 'read from git on each refresh (cached 30 s)' },
  processes: { ms: 2 * MIN, why: 'read from Windows on each refresh (cached 10 s)' },
  release: { ms: HEARTBEAT_STALE, why: 'a running release writes a sign of life at least every 10 min (the watchdog uses the same rule)' },
  watchdog: { ms: 25 * MIN, why: 'the watchdog task runs every 10 min' },
  tasks: { ms: 2 * MIN, why: 'read from Task Scheduler on each refresh (cached 30 s)' },
  prs: { ms: 3 * MIN, why: 'gh is called at most once a minute' },
  gate: { ms: 10 * MIN, why: 'a live fidelity gate logs progress at least every 10 min' },
  decisions: { ms: 5 * MIN, why: 'the rounds folder is read on each refresh' },
  resources: { ms: 2 * MIN, why: 'disk and memory are read on each refresh' },
  backlog: { ms: 30 * MIN, why: 'as of the last fetch of develop; the watchdog fetches every 10 min' },
  work: { ms: 2 * MIN, why: 'job and packet records are read on each refresh' },
  ci: { ms: 5 * MIN, why: 'the Home Stretch agent rewrites its record every few seconds while it runs' },
  rc: { ms: 3 * MIN, why: 'gh is called at most once a minute' },
  usage: { ms: 30 * MIN, why: 'the sweep rewrites status.json every 10 min' },
  stages: { ms: 30 * MIN, why: 'as of the last fetch of develop into the factory runtime; the watchdog fetches every 10 min' },
  homestretch: { ms: 2 * MIN, why: 'read from Windows on each refresh (cached 10 s)' },
};

// The five words the page uses for every panel and every listed item. One rule, tested: a source that cannot be read is
// "unavailable", one older than its limit is "stale"; otherwise the source's own verdict (failed, blocked) or "healthy".
export const HEALTH = ['healthy', 'failed', 'blocked', 'stale', 'unavailable'];
export function healthOf({ status, level, health }) {
  if (status === 'UNAVAILABLE') return 'unavailable';
  if (status === 'STALE') return 'stale';
  if (HEALTH.includes(health)) return health;
  return level === 'bad' ? 'failed' : level === 'warn' ? 'blocked' : 'healthy';
}

// The factory's own tasks, the Home Stretch redeploy and the rc slot (its Disabled state is how automatic release is shown off).
export const TASK_NAMES = ['Unravis-*', 'Unravis rc slot', 'Homestretch-AutoRedeploy'];
export const RC_SLOT_TASK = 'Unravis rc slot';
// Task Scheduler results that are not failures: 267009 running, 267011 never run. 0x800710E0 is a refused trigger because the last
// run has not ended; it is shown with that meaning (a run that never ends blocks every later one).
const TASK_OK = new Set([0, 267009, 267011]);
const TASK_REFUSED_STILL_RUNNING = 2147946720;

// BL-745: required on master next to `build`. A pull request to another branch may not report them, and then says so.
export const REQUIRED_CHECKS = ['build', 'linux-gates', 'powershell-syntax'];

const safe = (text, max = 160) => {
  const clean = String(text ?? '').replace(/[^\p{L}\p{N} ._:@/+\-,()#=;'%*\\]/gu, '?').replace(/[A-Za-z0-9_\-]{36,}/g, '[hidden]');
  return clean.length > max ? clean.slice(0, max) + '...' : clean;
};
const ms = (value) => { const t = typeof value === 'number' ? value : Date.parse(value); return Number.isFinite(t) ? t : null; };
const mtime = (file) => { try { return fs.statSync(file).mtimeMs; } catch { return null; } };

function readJson(file) {
  let text;
  try { text = fs.readFileSync(file, 'utf8'); } catch (error) {
    if (error.code === 'ENOENT') throw new Error(`${path.basename(file)} does not exist`);
    throw new Error(`${path.basename(file)} cannot be read (${error.code ?? 'error'})`);
  }
  try { return JSON.parse(text.replace(/^\uFEFF/u, '')); } catch { throw new Error(`${path.basename(file)} is not valid JSON`); }
}

function run(file, args, { timeout = 15_000, cwd, input } = {}) {
  return new Promise((resolve, reject) => {
    const child = execFile(file, args, { timeout, cwd, windowsHide: true, maxBuffer: 16 * 1024 * 1024, env: { ...process.env, GH_PROMPT_DISABLED: '1', GIT_TERMINAL_PROMPT: '0' } },
      (error, stdout, stderr) => {
        if (error) reject(new Error(safe((String(stderr).trim().split(/\r?\n/u)[0] || error.message), 140)));
        else resolve(String(stdout));
      });
    if (input !== undefined) child.stdin.end(input); else child.stdin?.end();
  });
}

const ps = (script) => run('powershell.exe', ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-Command', script], { timeout: 25_000 });

const asList = (out) => { if (!out) return []; const v = JSON.parse(out); return Array.isArray(v) ? v : [v]; };

// ---- default (real) context -----------------------------------------------------------------------------------------------------
export function realContext(env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  const factoryDir = env.UNRAVIS_FACTORY_DIR ? path.resolve(env.UNRAVIS_FACTORY_DIR) : path.join(local, 'Unravis', 'factory');
  const ctx = {
    now: Date.now,
    factoryDir,
    releaseData: defaultReleaseData(env),
    roundsDir: env.UNRAVIS_ROUNDS_DIR ? path.resolve(env.UNRAVIS_ROUNDS_DIR) : path.join(os.homedir(), '.claude', 'decision-pipeline', 'rounds'),
    repo: env.UNRAVIS_GH_REPO || 'abhinavjp/unravis',
    gateLog: env.UNRAVIS_GATE_LOG ? path.resolve(env.UNRAVIS_GATE_LOG) : null,
    diskPath: env.UNRAVIS_DISK_PATH || 'D:\\',
    ciStore: env.UNRAVIS_CI_STORE ? path.resolve(env.UNRAVIS_CI_STORE) : path.join(local, 'Unravis', 'ci', 'store'),
    rcslotDir: env.UNRAVIS_RCSLOT_DIR ? path.resolve(env.UNRAVIS_RCSLOT_DIR) : path.join(local, 'Unravis', 'rcslot'),
    // The factory runtime checkout (kept on origin/develop by the watchdog): its .forge folder is what the sweep counts.
    runtimeDir: env.UNRAVIS_RUNTIME_DIR ? path.resolve(env.UNRAVIS_RUNTIME_DIR) : path.join(factoryDir, 'runtime'),
    closedFile: path.join(factoryDir, 'closed.json'),
    // Where Home Stretch is installed (open-homestretch.ps1 and auto-redeploy.ps1 use this folder).
    hsDir: env.UNRAVIS_HS_DIR ? path.resolve(env.UNRAVIS_HS_DIR) : 'D:\\Projects\\unravis-ci-live',
    readBuildInfo, httpProbe: probeHttp,
    lockHeld,
    pidAlive: (pid) => { try { process.kill(pid, 0); return true; } catch (error) { return error.code === 'EPERM'; } },
    mem: () => ({ total: os.totalmem(), free: os.freemem() }),
    statfs: (p) => { const s = fs.statfsSync(p); return { free: s.bavail * s.bsize, total: s.blocks * s.bsize }; },
  };
  let mainRepo = null;
  const repoRoot = async () => {
    if (mainRepo) return mainRepo;
    const common = (await run('git', ['-C', here, 'rev-parse', '--path-format=absolute', '--git-common-dir'])).trim();
    mainRepo = path.dirname(common);
    return mainRepo;
  };
  ctx.git = async (args) => run('git', ['-C', await repoRoot(), ...args], { timeout: 20_000 });
  ctx.gh = async (args) => run('gh', args, { timeout: 25_000 });
  // The commit the runtime's working tree is at, and the develop commit last fetched into it: they differ when a fetch ran but the
  // checkout did not move, and then the work items read from the tree are older than the fetch time says.
  ctx.runtimeShas = async () => {
    // The runtime is checked out detached at origin/develop (FETCH_HEAD can point elsewhere): the two are compared directly. --short verifies one rev at a time.
    const sha = async (rev) => (await run('git', ['-C', ctx.runtimeDir, 'rev-parse', '--short=9', rev])).trim();
    return { head: await sha('HEAD'), develop: await sha('refs/remotes/origin/develop') };
  };
  ctx.developFetchedAt = async () => { try { return mtime((await run('git', ['-C', path.join(factoryDir, 'runtime'), 'rev-parse', '--path-format=absolute', '--git-path', 'FETCH_HEAD'])).trim()); } catch { return null; } };
  ctx.listProcesses = async () => {
    if (process.platform !== 'win32') throw new Error('the process list needs Windows');
    const script = `$ErrorActionPreference='Stop'; Get-CimInstance Win32_Process -Filter "Name='node.exe' OR Name='go.exe' OR Name='claude.exe' OR Name='unravis-ci.exe' OR Name='unravis.exe' OR Name='unravis-blackbox.exe' OR Name='git.exe' OR Name='pwsh.exe' OR Name='homestretch.exe' OR Name='homestretch-app.exe'" | ForEach-Object { [pscustomobject]@{ pid=$_.ProcessId; name=$_.Name; started=$(if($_.CreationDate){$_.CreationDate.ToUniversalTime().ToString('o')}else{$null}); cmd=$_.CommandLine; path=$_.ExecutablePath; rss=[int64]$_.WorkingSetSize; cpuSeconds=[math]::Round(([int64]$_.KernelModeTime+[int64]$_.UserModeTime)/1e7,1) } } | ConvertTo-Json -Compress`;
    const out = (await ps(script)).trim();
    return asList(out);
  };
  // The loopback ports these processes listen on (Home Stretch picks a new port on every start, so it is found by pid).
  ctx.listeningPorts = async (pids) => {
    if (process.platform !== 'win32') throw new Error('the port list needs Windows');
    const ids = pids.filter((p) => Number.isSafeInteger(p) && p > 0);
    if (!ids.length) return [];
    const script = `$ErrorActionPreference='Stop'; @(Get-NetTCPConnection -State Listen -OwningProcess ${ids.join(',')} -ErrorAction SilentlyContinue | ForEach-Object { [pscustomobject]@{ pid=[int]$_.OwningProcess; port=[int]$_.LocalPort; address=[string]$_.LocalAddress } }) | ConvertTo-Json -Compress`;
    return asList((await ps(script)).trim());
  };
  // Two panels read the task list (tasks, rc); one PowerShell call serves both for 20 s.
  let taskMemo = null;
  ctx.listTasks = () => {
    if (taskMemo && Date.now() - taskMemo.at < 20_000) return taskMemo.promise;
    const promise = readTasks();
    taskMemo = { at: Date.now(), promise };
    promise.catch(() => { taskMemo = null; });
    return promise;
  };
  const readTasks = async () => {
    if (process.platform !== 'win32') throw new Error('Task Scheduler needs Windows');
    const script = `$ErrorActionPreference='Stop'; @(Get-ScheduledTask -TaskName ${TASK_NAMES.map((n) => `'${n}'`).join(',')} -ErrorAction SilentlyContinue | ForEach-Object { $i = $_ | Get-ScheduledTaskInfo; [pscustomobject]@{ name=$_.TaskName; state=[string]$_.State; lastRun=$(if($i.LastRunTime -and $i.LastRunTime.Year -gt 2000){$i.LastRunTime.ToUniversalTime().ToString('o')}else{$null}); lastResult=[int64]$i.LastTaskResult; nextRun=$(if($i.NextRunTime -and $i.NextRunTime.Year -gt 2000){$i.NextRunTime.ToUniversalTime().ToString('o')}else{$null}) } }) | ConvertTo-Json -Compress`;
    const out = (await ps(script)).trim();
    return asList(out);
  };
  return ctx;
}

// ---- sources ---------------------------------------------------------------------------------------------------------------------
// Each returns { asOf (ms), summary (one line), level ('ok'|'warn'|'bad'|'idle'), data, limitMs? , notes? }.

function pipeline(ctx) {
  const file = path.join(ctx.factoryDir, 'status.json');
  const value = readJson(file);
  const asOf = ms(value.generatedAt);
  if (asOf === null) throw new Error('status.json has no generatedAt');
  const items = value.items ?? {};
  const blocked = Array.isArray(items.blocked) ? items.blocked : [];
  const stale = Array.isArray(items.stale) ? items.stale : [];
  const byStage = items.byStage ?? {};
  const active = Object.entries(byStage).filter(([stage]) => stage !== 'done').reduce((n, [, c]) => n + (Number(c) || 0), 0);
  return {
    asOf, level: blocked.length ? 'warn' : 'ok',
    summary: `${items.total ?? '?'} work items, ${active} not done, ${blocked.length} blocked, ${stale.length} stale`,
    data: {
      byStage, blocked: blocked.slice(0, 10).map((b) => ({ item: safe(b.item, 60), blockers: b.blockers })),
      stale: stale.slice(0, 10).map((s) => ({ item: safe(s.item, 60), stage: safe(s.stage, 20), days: s.days })),
    },
  };
}

// Every work item with its stage, read from the factory runtime's .forge folder with the sweep's own readers (listItems, readState,
// isDone over closed.json), so a stage drill-down can list what is in it. The sweep's status.json carries counts only.
// The page groups stages the same way it counts them: Plan = clarify + spec + plan, Review = review + merge.
export const STAGE_GROUPS = { discover: 'Discover', prototype: 'Prototype', clarify: 'Plan', spec: 'Plan', plan: 'Plan', implement: 'Build', review: 'Review', merge: 'Review', done: 'Done' };
async function stages(ctx) {
  const now = ctx.now();
  const root = ctx.runtimeDir;
  if (!fs.existsSync(path.join(root, '.forge'))) throw new Error('the factory runtime has no .forge folder');
  const fetchedAt = await ctx.developFetchedAt();
  if (fetchedAt === null) throw new Error('cannot tell when develop was last fetched into the factory runtime (no FETCH_HEAD)');
  const closed = readClosed(ctx.closedFile);
  const items = []; let unreadable = 0;
  for (const name of listItems(root)) {
    let state;
    try { state = readState(root, name); } catch { unreadable += 1; continue; }
    const done = isDone(state, closed);
    const stage = done ? 'done' : state.stage;
    const updated = done ? ms(closed.items?.[state.item]?.mergedAt) ?? ms(state.stages?.[state.stage]?.updatedAt) : ms(state.stages?.[state.stage]?.updatedAt);
    const blockers = done ? [] : (state.blockers ?? []).filter((b) => b.resolvedAt === null).map((b) => ({ text: safe(b.text, 140), since: ms(b.since) }));
    items.push({ item: safe(state.item, 60), title: safe(state.title, 120), stage: safe(stage, 20), group: STAGE_GROUPS[stage] ?? 'Plan',
      updatedAt: updated, idleDays: !done && updated !== null ? Math.floor((now - updated) / DAY) : null, blockers,
      branch: state.links?.branch ? safe(state.links.branch, 70) : null, pr: Number.isSafeInteger(state.links?.pr) ? state.links.pr : null,
      next: done ? null : state.handoff?.next ? safe(state.handoff.next, 160) : null });
  }
  items.sort((a, b) => (b.updatedAt ?? 0) - (a.updatedAt ?? 0));
  const counts = {};
  for (const i of items) counts[i.group] = (counts[i.group] ?? 0) + 1;
  let shas = null;
  try { shas = await ctx.runtimeShas(); } catch { /* shown as unknown */ }
  const commit = shas?.head ? safe(shas.head, 12) : null;
  const behind = !shas?.head || !shas?.develop ? 'the checkout commit cannot be read' : shas.head !== shas.develop ? `the checkout is at ${safe(shas.head, 12)} but develop was fetched at ${safe(shas.develop, 12)}` : null;
  return {
    asOf: fetchedAt, level: behind || unreadable ? 'warn' : 'ok', health: behind ? 'stale' : unreadable ? 'blocked' : 'healthy',
    summary: `${behind ? `OLD: ${behind}, so these items are older than the fetch time; ` : ''}${items.length} work items read from the runtime checkout${commit ? ` (${commit})` : ''}: ${['Discover', 'Prototype', 'Plan', 'Build', 'Review', 'Done'].map((g) => `${g} ${counts[g] ?? 0}`).join(', ')}${unreadable ? `; ${unreadable} unreadable` : ''}`,
    data: { items, counts, unreadable, commit, developCommit: shas?.develop ? safe(shas.develop, 12) : null, behind, rule: 'Done = the item says done, or closed.json records its merge (the sweep\'s rule). Idle = days since its current stage was last updated.' },
  };
}

// Home Stretch, the app: which homestretch processes run and the loopback port each really listens on (the launcher's log can name
// an old port). The link is the bare port: the session code is never read or passed on, so the browser needs that process's
// session cookie (from opening it once through its launcher), otherwise Home Stretch answers "Open the link printed".
// BL-1235: the lifecycle state (stopped, ready, unhealthy, conflict, not-installed), the installed build and the actions that fit it
// come from homestretch.mjs, the same code the actions run, so the page never offers what the action would refuse.
async function homestretch(ctx, shared) {
  if (!Array.isArray(shared.raw)) throw new Error('cannot tell whether Home Stretch runs: the process list is unavailable');
  const s = await hsState(ctx, shared.raw);
  const build = s.install.build ? `installed build ${s.install.build.revision ?? '?'}${s.install.build.time ? ` of ${s.install.build.time.slice(0, 10)}` : ''}` : 'no build info';
  const word = { ready: 'Home Stretch is ready', stopped: 'Home Stretch app is not running on this PC', unhealthy: 'Home Stretch runs but does not answer', conflict: 'Several Home Stretch copies answer', 'not-installed': 'Home Stretch is not installed' }[s.state];
  return {
    asOf: s.asOf, level: s.ready ? 'ok' : 'warn', health: s.ready ? 'healthy' : s.state === 'unhealthy' ? 'failed' : 'blocked',
    summary: `${word}: ${s.why}; ${build}`,
    data: { state: s.state, why: s.why, ready: s.ready, url: s.url, port: s.port, install: s.install, apps: s.copies, launcherLogAt: s.launcherLogAt, actions: s.actions,
      note: 'Open signs in with the launcher\'s link only when hs.log is newer than the running copy and names its port; the link is never part of this reading.' },
  };
}

// BL-1269: what the hourly report worked out (next release, progress by priority, idle workers), shown as written, never worked out twice.
function delivery(ctx) {
  const dir = path.join(ctx.factoryDir, 'board', 'reports');
  let names = [];
  try { names = fs.readdirSync(dir); } catch { /* said below */ }
  const name = names.filter((n) => /^report-\d{4}-\d\d-\d\dT\d\d\.json$/u.test(n)).sort().at(-1);
  if (!name) throw new Error('no hourly report has been written');
  const file = path.join(dir, name);
  const told = readJson(file).delivery;
  if (!told) throw new Error(`${name} was written by an older report without these lines`);
  const lines = (list) => (Array.isArray(list) ? list : []).map(([label, text]) => ({ label: safe(label, 12), text: safe(text, 600) }));
  const data = { headline: safe(told.headline, 200), release: lines(told.release), priorities: lines(told.priorities), workers: lines(told.workers) };
  return { asOf: mtime(file), level: 'ok', summary: data.headline, data };
}

function conductor(ctx) {
  const cond = readJson(path.join(ctx.factoryDir, 'conductor.json'));
  const asOf = ms(cond.passTime);
  if (asOf === null) throw new Error('conductor.json has no passTime');
  let liveness = null;
  try { liveness = readJson(path.join(ctx.factoryDir, 'liveness.json')); } catch { /* shown as unknown below */ }
  const health = (Array.isArray(cond.health) ? cond.health : []).map((h) => ({ kind: safe(h.kind, 40), reason: safe(h.reason, 140), since: h.since }));
  const livenessAt = liveness ? ms(liveness.passAt) : null;
  return {
    asOf, level: cond.overBudget || health.length ? 'warn' : 'ok',
    summary: `last pass ${Math.round((cond.seconds ?? 0) * 10) / 10} s, ${health.length} health note(s)${cond.overBudget ? ', OVER BUDGET' : ''}`,
    data: {
      passSeconds: cond.seconds, peakMemoryMB: Math.round((cond.peakMemoryBytes ?? 0) / 1048576), overBudget: !!cond.overBudget, health,
      liveness: liveness ? { state: liveness.state ?? liveness.lastStatus?.state ?? null, passAt: livenessAt, paused: !!liveness.paused, status: safe(liveness.status, 30) } : null,
    },
  };
}

const BL = /(?:^|[\/-])bl-?(\d{3,4}[a-z]?)(?![0-9])/iu;
// Engineering enablement is the factory and its machinery: Factory, Home Stretch, CI, release and repo tooling. Product is the Unravis app
// (the rc slot's product paths without tools/release). A branch that changes any product file is product; one that changes only
// enablement files is enablement; one that changes neither (docs, backlog) or cannot be read is unclassified. Never read from its name.
const ENABLEMENT_PATH = /^(?:tools\/(?:ci|factory|maint|release|requirements|completeness|decisions|dev|instant|uiaudit|prototypes|e2e|screens|security|ops-spike)\/|cmd\/(?:homestretch|unravis-ci|unravis-releases)\/|internal\/(?:cicli|hsaction|hscli|localci|releasedash|releasehold)\/|\.github\/|\.claude\/|docs\/(?:ci|factory)\/|docs\/prototypes\/(?:factory|homestretch)[^/]*\/)/u;
const PRODUCT_PATH = /^(?:internal\/|cmd\/|web\/|tools\/(?:blackbox|blackbox-reliability|remote|salt|desktop|codemode|icon|whatsnew)\/|go\.(?:mod|sum)$|[^/]+\.go$|docs\/user\/)/u;
export const WORK_KIND_RULE = 'Product: the branch changes a file of the Unravis app (internal/, cmd/, web/, go.mod, root *.go, its tools and user docs). Enablement: it changes only Factory, Home Stretch, CI, release or repo tooling (tools/ci, tools/factory, tools/release, cmd/homestretch, cmd/unravis-ci, cmd/unravis-releases, .github and the like). Unclassified: neither (docs, backlog) or the change list could not be read. Read from git diff origin/develop...<branch>, never from the branch name.';
export function workKindOf(files) {
  let enablement = false;
  for (const f of files) {
    const file = f.replace(/\\/gu, '/');
    if (ENABLEMENT_PATH.test(file)) { enablement = true; continue; }
    if (PRODUCT_PATH.test(file)) return 'product';
  }
  return enablement ? 'enablement' : 'unclassified';
}
async function claims(ctx) {
  const now = ctx.now();
  const out = await ctx.git(['worktree', 'list', '--porcelain']);
  const refs = await ctx.git(['for-each-ref', 'refs/heads', '--format=%(refname:short)|%(committerdate:unix)']);
  const tips = new Map(refs.split(/\r?\n/u).filter(Boolean).map((line) => { const [name, t] = line.split('|'); return [name, Number(t) * 1000]; }));
  const trees = [];
  for (const block of out.split(/\r?\n\r?\n/u)) {
    const lines = block.split(/\r?\n/u);
    const tree = lines.find((l) => l.startsWith('worktree '))?.slice(9);
    if (!tree) continue;
    const branch = lines.find((l) => l.startsWith('branch '))?.slice(7).replace(/^refs\/heads\//u, '') ?? null;
    const head = lines.find((l) => l.startsWith('HEAD '))?.slice(5, 12) ?? null;
    const lastCommit = branch ? tips.get(branch) ?? null : null;
    const id = branch ? BL.exec(branch) : null;
    trees.push({
      worktree: path.basename(tree), branch: branch ? safe(branch, 70) : `(detached ${head ?? ''})`.trim(), backlog: id ? `BL-${id[1].toUpperCase().replace(/^0+/u, '')}` : null,
      lastCommit, ageHours: lastCommit ? Math.round(((now - lastCommit) / HOUR) * 10) / 10 : null,
      activity: lastCommit === null ? 'unknown' : now - lastCommit < 2 * HOUR ? 'active' : now - lastCommit < 24 * HOUR ? 'recent' : 'idle',
    });
  }
  // The first block is the main checkout; the factory runtime and detached trees are not work claims.
  const work = trees.slice(1).filter((t) => !t.branch.startsWith('(detached')).sort((a, b) => (b.lastCommit ?? 0) - (a.lastCommit ?? 0));
  // Product or engineering enablement, from the files the branch changes against develop (only branches with a commit in 24 h).
  await Promise.all(work.filter((t) => t.lastCommit !== null && now - t.lastCommit <= 24 * HOUR).map(async (t) => {
    try { t.kind = workKindOf((await ctx.git(['diff', '--name-only', `origin/develop...${t.branch}`])).split(/\r?\n/u).filter(Boolean)); }
    catch { t.kind = 'unclassified'; }
  }));
  let reservations = null; let reservationsError = null;
  try {
    const text = await ctx.git(['show', 'origin/develop:docs/factory/reservations.json']);
    const parsed = JSON.parse(text);
    reservations = (parsed.reservations ?? []).filter((r) => !r.releasedAt).map((r) => ({ package: safe(r.package, 60), executor: safe(r.executor, 30), items: (r.items ?? []).slice(0, 12).map((i) => safe(i, 20)), expiresAt: safe(r.expiresAt, 12), expired: String(r.expiresAt) < new Date(now).toISOString().slice(0, 10) }));
  } catch (error) { reservationsError = safe(error.message, 120); }
  const active = work.filter((t) => t.activity === 'active').length;
  return {
    asOf: now, level: reservationsError ? 'warn' : 'ok',
    summary: `${work.length} branch worktrees (${work.filter((t) => t.activity !== 'idle' && t.activity !== 'unknown').length} with a commit in the last 24 h, ${active} in the last 2 h), ${reservations ? reservations.length : '?'} reservation(s) for outside executors`,
    data: { kindRule: WORK_KIND_RULE, worktrees: work.slice(0, 40), moreWorktrees: Math.max(0, work.length - 40), totalWorktrees: work.length, reservations, reservationsError },
  };
}

function roleOf(p) {
  const cmd = String(p.cmd ?? '');
  const lower = cmd.toLowerCase();
  const script = (() => { const m = cmd.match(/([^\s"\\/]+\.(?:mjs|cjs|js|ps1))(?:["\s]|$)/iu); return m ? m[1] : null; })();
  const name = String(p.name).toLowerCase();
  if (name === 'node.exe') {
    if (lower.includes('fidelity-gate.mjs')) return { role: 'gate: fidelity', gate: true };
    if (lower.includes('tools\\ci\\') || lower.includes('tools/ci/')) return { role: `ci: ${script ?? 'node'}` };
    if (lower.includes('factory')) return { role: `factory: ${script ?? 'node'}` };
    return { role: `node: ${script ?? 'node'}` };
  }
  if (name === 'go.exe') { const sub = lower.match(/\bgo(?:\.exe)?"?\s+(test|build|vet|run|generate|install)\b/u); return { role: `go ${sub ? sub[1] : ''}`.trim() }; }
  if (name === 'unravis-ci.exe') return { role: 'unravis-ci (local CI)' };
  if (name === 'unravis-blackbox.exe') return { role: 'unravis blackbox recorder' };
  if (name === 'unravis.exe') return { role: 'unravis app' };
  if (name === 'claude.exe') return lower.includes('stream-json') ? { role: 'claude: AI session' } : lower.includes('--type=') || lower.includes('--ant-search-server') ? { role: null } : { role: 'Claude Desktop' };
  if (name === 'git.exe') return { role: 'git' };
  if (name === 'pwsh.exe') return { role: 'powershell 7' };
  if (name === 'homestretch.exe' || name === 'homestretch-app.exe') return { role: 'Home Stretch app' };
  return { role: null };
}

async function processes(ctx, shared) {
  const now = ctx.now();
  const list = await ctx.listProcesses();
  shared.raw = list;
  const rows = [];
  for (const p of list) {
    const { role } = roleOf(p);
    if (!role) continue;
    const started = ms(p.started);
    rows.push({ pid: p.pid, role, started, runningMinutes: started ? Math.round((now - started) / MIN) : null, cpuSeconds: p.cpuSeconds, memoryMB: Math.round((Number(p.rss) || 0) / 1048576) });
  }
  rows.sort((a, b) => b.memoryMB - a.memoryMB);
  const counts = {};
  for (const r of rows) { const k = r.role.split(':')[0].toLowerCase(); counts[k] = (counts[k] ?? 0) + 1; }
  const shown = rows.filter((r) => r.role !== 'git').slice(0, 40);
  return {
    asOf: now, level: 'ok',
    summary: `${rows.length} relevant processes (${Object.entries(counts).map(([k, v]) => `${k} ${v}`).join(', ') || 'none'})`,
    data: { rows: shown, more: Math.max(0, rows.length - shown.length) },
  };
}

function tasks(ctx) { return ctx.listTasks().then((list) => {
  const now = ctx.now();
  const rows = list.map((t) => {
    const row = { name: safe(t.name, 40), state: safe(t.state, 20), lastRun: ms(t.lastRun), lastResult: t.lastResult, nextRun: ms(t.nextRun) };
    row.meaning = TASK_OK.has(t.lastResult) ? null : t.lastResult === TASK_REFUSED_STILL_RUNNING
      ? `trigger refused: the previous run has not ended (task state ${row.state})` : `last result ${t.lastResult}`;
    // A Disabled task's old result is history, not a current failure (the rc slot is Disabled on purpose while automatic release is off).
    if (row.state === 'Disabled' && row.meaning) row.meaning = `disabled; ${row.meaning} on its last run`;
    row.health = row.lastRun === null || TASK_OK.has(t.lastResult) || row.state === 'Disabled' ? 'healthy' : t.lastResult === TASK_REFUSED_STILL_RUNNING ? 'blocked' : 'failed';
    return row;
  });
  const dog = rows.find((t) => t.name === 'Unravis-FactoryWatchdog');
  const overdue = dog && dog.lastRun !== null && now - dog.lastRun > 35 * MIN;
  const failed = rows.filter((t) => t.health !== 'healthy');
  return {
    asOf: now, level: overdue || failed.length ? 'warn' : 'ok',
    summary: `${rows.length} tasks${overdue ? ', FactoryWatchdog OVERDUE (last run over 35 min ago)' : ''}${failed.length ? `, ${failed.length} with a non-zero last result` : ''}`,
    data: { rows },
  };
}); }

// The release data folder's audit log (Release.ps1 appends one JSON line per event). Only the events since the newest lock-acquired
// matter for the run in progress: its pinned commit (the frozen candidate), its version and its newest event. Unparsable lines are
// counted, never guessed. Reads the last 256 KiB.
export function auditTail(file) {
  let text;
  try {
    const fd = fs.openSync(file, 'r');
    try { const size = fs.fstatSync(fd).size; const len = Math.min(size, 256 * 1024); const buf = Buffer.alloc(len); fs.readSync(fd, buf, 0, len, size - len); text = buf.toString('utf8'); }
    finally { fs.closeSync(fd); }
  } catch (error) { if (error.code === 'ENOENT') return null; throw new Error(`audit.jsonl cannot be read (${error.code ?? 'error'})`); }
  const events = []; let bad = 0;
  for (const line of text.split(/\r?\n/u)) { if (!line.trim()) continue; try { const e = JSON.parse(line); if (e && typeof e.event === 'string') events.push(e); else bad += 1; } catch { bad += 1; } }
  let start = -1;
  for (let i = events.length - 1; i >= 0; i -= 1) if (events[i].event === 'lock-acquired') { start = i; break; }
  const run = start < 0 ? [] : events.slice(start);
  const released = run.some((e) => e.event === 'lock-released');
  const newest = run.length > 1 ? run.at(-1) : null;   // the newest event of this run after lock-acquired
  const pinned = [...run].reverse().find((e) => e.event === 'pinned' && /^[0-9a-f]{7,40}$/u.test(String(e.commit ?? '')));
  const version = [...run].reverse().find((e) => typeof e.version === 'string' && e.version)?.version ?? null;
  const last = run.at(-1) ?? events.at(-1) ?? null;
  const done = [...events].reverse().find((e) => e.event === 'done' && e.version);
  return { open: start >= 0 && !released, runId: run[0]?.id ?? null, startedAt: ms(run[0]?.ts), version, candidate: pinned ? String(pinned.commit) : null, pinnedAt: ms(pinned?.ts),
    pinnedWhy: pinned?.why ?? null, lastEvent: last ? { event: safe(last.event, 30), at: ms(last.ts) } : null, stageEvent: newest ? safe(newest.event === 'run-start' && newest.from ? `run-start from ${newest.from}` : newest.event, 40) : null, lastDone: done ? { version: safe(done.version, 40), at: ms(done.ts) } : null, unparsable: bad };
}

// The release run, reconciled (BL-1235). state.json is written when a stage finishes, so it lags: on 20 Dec it said "rc.96 done"
// while rc.97 ran. The run in progress is proven by execution state instead: a held lock or a live lock-info.json holder, and an audit
// run with no lock-released. state.json is then reported as the last finished record, never as the current state.
function release(ctx, shared = {}) {
  const dir = ctx.releaseData;
  const now = ctx.now();
  const file = path.join(dir, 'state.json');
  let state = null;
  if (fs.existsSync(file)) {
    state = readJson(file);
    if (typeof state !== 'object' || state === null || Array.isArray(state)) throw new Error('release state.json is not an object');
  }
  const held = ctx.lockHeld(path.join(dir, 'run.lock')) || ctx.lockHeld(path.join(dir, 'release.lock'));
  let info = null;
  try { info = readJson(path.join(dir, 'lock-info.json')); } catch { /* no lock-info.json: a clean exit removes it */ }
  let holder = info && Number.isSafeInteger(info.pid) ? { pid: info.pid, started: ms(info.started), alive: ctx.pidAlive(info.pid) } : null;
  // A live pid is not proof: after a crash lock-info.json stays and Windows reuses pids. A process in the process list that started
  // after the lock was taken cannot be the holder (2 s for clock rounding), so the run is not shown as running on its account.
  if (holder?.alive && holder.started != null && Array.isArray(shared.raw)) {
    const now = shared.raw.find((x) => x.pid === holder.pid);
    const began = now ? ms(now.started) : null;
    if (began != null && began > holder.started + 2000) holder = { ...holder, alive: false, reused: true };
  }
  let audit = null; let auditError = null;
  try { audit = auditTail(path.join(dir, 'audit.jsonl')); } catch (error) { auditError = safe(error.message, 100); }
  const status = state ? safe(state.status, 30) : '';
  const last = lastSignOfLife(dir, state);
  const staleMs = ctx.heartbeatStaleMs ?? HEARTBEAT_STALE;
  const age = now - last;
  const stateRunning = status === 'running' || status === 'withdraw-pending';
  const alive = held || !!holder?.alive;
  // A run is in progress when the record says so, or when the lock and the audit say so although the record lags.
  const running = stateRunning || (!!info && alive) || (!!audit?.open && alive);
  // A live or interrupted run without a version yet (an rc slot run before run-start: lock-info's version is empty) is never given the
  // last finished run's version.
  const unfinished = running || (!!audit?.open && !!info && !alive);
  const runVersion = (stateRunning && state.version) || info?.version || (audit?.open ? audit.version : null) || null;
  const version = unfinished ? (runVersion || 'version not chosen yet') : (state ? state.version : null);
  let verdict; let level;
  if (running && age >= staleMs && !alive) { verdict = 'INTERRUPTED'; level = 'bad'; }
  else if (running && age >= staleMs) { verdict = 'LOCKED, NO SIGN OF LIFE'; level = 'bad'; }
  else if (running) { verdict = 'running'; level = 'ok'; }
  else if (audit?.open && info && !alive) { verdict = 'INTERRUPTED'; level = 'bad'; }    // the audit run never released its lock and nothing holds it
  else if (!state) { verdict = 'idle'; level = 'idle'; }
  else if (status === 'done') { verdict = 'done'; level = 'idle'; }
  else if (status === 'withdrawn') { verdict = 'withdrawn'; level = 'idle'; }
  else { verdict = `stopped (${status || 'no status'})`; level = 'bad'; }
  const lags = running && !stateRunning && state && state.version !== version;
  const execution = running || verdict === 'INTERRUPTED' ? {
    // Stage: state.json's own when it runs this version; else the newest audit event of this run; lock-info's (the stage when the lock
    // was taken, 'Pinned') only last.
    version: safe(version, 40), stage: safe((stateRunning && state.version === version ? state.stage : '') || (audit?.open ? audit.stageEvent : '') || info?.stage, 40), state: verdict === 'running' ? 'running' : verdict === 'INTERRUPTED' ? 'interrupted' : 'no-sign-of-life',
    holder, lockHeld: held, startedAt: ms(info?.started) ?? audit?.startedAt ?? null, lastEvent: audit?.lastEvent ?? null,
    candidate: audit?.open && audit.candidate ? audit.candidate.slice(0, 12) : null, candidateWhy: audit?.open && audit.pinnedWhy ? safe(audit.pinnedWhy, 80) : null,
    source: [info ? 'lock-info.json' : null, held ? 'run.lock/release.lock held' : null, audit?.open ? 'audit.jsonl run with no lock-released' : null, stateRunning ? 'state.json running' : null].filter(Boolean).join(', '),
  } : null;
  const record = state ? { version: safe(state.version, 40), stage: safe(state.stage, 20), status, at: ms(state.updated) } : null;
  const never = !running;       // a finished or stopped release is a record, not a heartbeat: it does not age into STALE
  return {
    asOf: running ? last : (record?.at ?? (audit?.lastEvent?.at) ?? now), level, limitMs: never ? Infinity : staleMs,
    summary: execution ? `${execution.version || 'no version'}: ${verdict}${execution.stage ? `, at ${execution.stage}` : ''}${execution.candidate ? `, candidate ${execution.candidate.slice(0, 9)}` : ''}, last sign of life ${Math.round(age / MIN)} min ago${lags ? ` (state.json still shows the last finished run, ${record.version} ${record.status})` : ''}`
      : record ? `${record.version || 'no version'}: ${verdict}, last finished stage ${record.stage || 'none'}` : 'no release in progress (no state.json and no lock in the release data folder)',
    data: {
      version: safe(version, 40), stage: execution?.stage ?? record?.stage ?? null, status, verdict, reason: state?.reason ? safe(state.reason, 160) : null,
      lockHeld: held, lockHolder: holder, lastSignOfLife: last, noAutoResume: fs.existsSync(path.join(dir, 'no-auto-resume')),
      execution, record, recordLags: !!lags, audit: audit ? { open: audit.open, lastEvent: audit.lastEvent, lastDone: audit.lastDone, unparsable: audit.unparsable } : null, auditError,
    },
  };
}

// Who acts on an open episode without a person. The rc slot: a release stall with a transient or recoverable cause, never a stuck
// packet (an approval-dependent or permanent cause waits for a person). The watchdog: a recovery it says it runs, or has tried
// fewer than its limit. Anything else has no executor.
export function executorOf(e) {
  const id = String(e.id);
  if (id.startsWith('rcstall:')) return !id.startsWith('rcstall:packet:') && /^cause class: (transient|recoverable)$/u.test((e.evidence ?? [])[0] ?? '') ? 'rc-slot' : null;
  const attempts = e.attempts ?? 0;
  if (attempts >= ATTEMPT_DELAYS.length) return null;
  return attempts > 0 || /^(the watchdog starts scheduled task|automatic resume)/iu.test(e.suggestedAction ?? '') ? 'watchdog' : null;
}
function watchdog(ctx) {
  const esc = readJson(path.join(ctx.factoryDir, 'escalation.json'));
  const asOf = ms(esc.generatedAt);
  if (asOf === null) throw new Error('escalation.json has no generatedAt');
  const open = (Array.isArray(esc.open) ? esc.open : []).map((e) => ({
    id: safe(e.id, 60), class: safe(e.class, 40), since: ms(e.since), escalations: e.escalations ?? 0, attempts: e.attempts ?? 0,
    action: safe(e.suggestedAction, 140), evidence: safe((e.evidence ?? [])[0], 160), executor: executorOf(e),
  }));
  const unknown = (Array.isArray(esc.unknown) ? esc.unknown : []).map((u) => safe(typeof u === 'string' ? u : (u.reason ?? u.id ?? 'unknown'), 100));
  let history = [];
  try {
    const wd = readJson(path.join(ctx.factoryDir, 'watchdog.json'));
    history = (wd.history ?? []).slice(-5).reverse().map((h) => ({ class: safe(h.class, 40), id: safe(h.id, 50), firstSeen: ms(h.firstSeen), closedAt: ms(h.closedAt), escalations: h.escalations ?? 0, attempts: h.attempts ?? 0 }));
  } catch { /* history is a courtesy */ }
  return {
    asOf, level: open.length || unknown.length ? 'warn' : 'ok',
    summary: `${open.length} open episode(s), ${unknown.length} probe(s) unknown, ${esc.deadRecords ?? 0} dead record(s)`,
    data: { open, unknown, history },
  };
}

const REVIEW = { APPROVED: 'approved', CHANGES_REQUESTED: 'changes requested', REVIEW_REQUIRED: 'review required' };
// Which harness opened a branch, read only from the branch prefix the harnesses use (claude/, factory/, codex/ ...); anything else is "other".
export function harnessOf(branch) {
  const m = /^([a-z][a-z0-9-]{1,20})\//u.exec(String(branch ?? ''));
  return m ? m[1] : 'other';
}

async function prs(ctx) {
  const now = ctx.now();
  const fields = 'number,title,headRefName,baseRefName,isDraft,updatedAt,statusCheckRollup,reviewDecision,author';
  let text;
  try { text = await ctx.gh(['pr', 'list', '--repo', ctx.repo, '--state', 'open', '--limit', '30', '--json', fields]); }
  catch (error) { throw new Error(`gh unavailable: ${safe(error.message, 120)}`); }
  let list;
  try { list = JSON.parse(text); } catch { throw new Error('gh unavailable: answer was not JSON'); }
  const rows = list.map((pr) => {
    const checks = (pr.statusCheckRollup ?? []).map((c) => ({ name: c.name ?? c.context, state: String(c.conclusion || c.state || c.status || '').toUpperCase() }));
    const bucket = (c) => ['SUCCESS', 'NEUTRAL', 'SKIPPED'].includes(c.state) ? 'pass' : ['FAILURE', 'ERROR', 'TIMED_OUT', 'CANCELLED', 'ACTION_REQUIRED', 'STARTUP_FAILURE'].includes(c.state) ? 'fail' : 'wait';
    const tally = { pass: 0, fail: 0, wait: 0 };
    for (const c of checks) tally[bucket(c)] += 1;
    const toMaster = pr.baseRefName === 'master';
    const required = toMaster ? REQUIRED_CHECKS.map((name) => { const c = checks.find((x) => x.name === name); return { name, state: c ? bucket(c) : 'not reported' }; }) : null;
    const failing = checks.filter((c) => bucket(c) === 'fail').map((c) => safe(c.name, 40));
    const review = REVIEW[pr.reviewDecision] ?? 'no review required or requested';
    return { number: pr.number, title: safe(pr.title, 90), branch: safe(pr.headRefName, 60), harness: harnessOf(pr.headRefName), author: safe(pr.author?.login, 30),
      base: safe(pr.baseRefName, 20), draft: !!pr.isDraft, updatedAt: ms(pr.updatedAt), tally, failing: failing.slice(0, 4), running: checks.filter((c) => bucket(c) === 'wait').map((c) => safe(c.name, 40)).slice(0, 4), required, review,
      health: failing.length ? 'failed' : pr.reviewDecision === 'CHANGES_REQUESTED' || pr.isDraft ? 'blocked' : 'healthy' };
  });
  const failing = rows.filter((r) => r.tally.fail).length;
  return {
    asOf: now, level: failing ? 'warn' : 'ok', health: failing ? 'failed' : 'healthy',
    summary: `${rows.length} open pull request(s) (${Object.entries(rows.reduce((m, r) => ({ ...m, [r.harness]: (m[r.harness] ?? 0) + 1 }), {})).map(([k, v]) => `${k} ${v}`).join(', ') || 'none'}), ${failing} with a failing check, ${rows.filter((r) => r.running.length).length} with checks running, ${rows.filter((r) => r.review === 'review required').length} waiting for review`,
    data: { rows, requiredNote: `Required on master (BL-745): ${REQUIRED_CHECKS.join(', ')}. Pull requests to other branches show their check tally only.` },
  };
}

async function gate(ctx, shared) {
  const now = ctx.now();
  if (!Array.isArray(shared.raw)) throw new Error('cannot tell whether a gate is running: the process list is unavailable');
  const raw = shared.raw.find((p) => /fidelity-gate\.mjs/iu.test(String(p.cmd ?? '')));
  const proc = raw ? { pid: raw.pid, started: ms(raw.started) } : null;
  let outDir = null;
  const m = raw && /--out\s+"?([^"\s]+)"?/u.exec(String(raw.cmd ?? ''));
  if (m) outDir = m[1];
  const candidates = [];
  if (ctx.gateLog) candidates.push(ctx.gateLog);
  if (outDir) { candidates.push(path.join(outDir, 'gate.log'), `${outDir}.log`); try { for (const f of fs.readdirSync(path.dirname(outDir))) if (/\.log$/iu.test(f)) candidates.push(path.join(path.dirname(outDir), f)); } catch { /* none */ } }
  const found = candidates.map((file) => ({ file, t: mtime(file) })).filter((c) => c.t !== null).sort((a, b) => b.t - a.t)[0] ?? null;
  if (!proc) {
    if (found && now - found.t < 12 * HOUR) {
      const info = parseGateLog(found.file);
      if (!info.finished) return { asOf: found.t, level: 'bad', limitMs: 12 * HOUR, summary: `NO gate process, but the log ${Math.round((now - found.t) / MIN)} min ago has no final report: the run was interrupted`, data: { running: false, verdict: 'INTERRUPTED', ...info.progress } };
      return { asOf: found.t, level: 'idle', limitMs: Infinity, summary: `no gate running; last run finished: ${info.finalLine}`, data: { running: false, verdict: 'finished', finalLine: info.finalLine } };
    }
    return { asOf: now, level: 'idle', limitMs: Infinity, summary: 'no fidelity gate run in progress (no fidelity-gate.mjs process)', data: { running: false, verdict: 'idle' } };
  }
  if (!found) throw new Error(`a fidelity gate process (pid ${proc.pid}) is running but its log was not found${outDir ? '' : ' (no --out folder on its command line)'}; set UNRAVIS_GATE_LOG`);
  const info = parseGateLog(found.file);
  const startedAt = proc.started ?? found.t;
  const elapsedMin = Math.max(1 / 60, (found.t - startedAt) / MIN);
  const p = info.progress;
  let rate = null; let etaMinutes = null;
  if (p.captured !== null && p.total && p.captured > 0) { rate = p.captured / elapsedMin; if (elapsedMin >= 3) etaMinutes = Math.round((p.total - p.captured) / rate); }
  return {
    asOf: found.t, level: 'ok',
    summary: p.captured !== null ? `capture ${p.captured} of ${p.total} in this phase${etaMinutes !== null ? `, about ${etaMinutes} min left at ${Math.round(rate * 10) / 10}/min (this phase only)` : ', ETA after 3 min of progress'}` : `running ${Math.round((now - startedAt) / MIN)} min, no capture progress line yet`,
    data: { running: true, pid: proc.pid, startedAt, runningMinutes: Math.round((now - startedAt) / MIN), ...p, ratePerMinute: rate === null ? null : Math.round(rate * 10) / 10, etaMinutes, verdict: 'running', lastLogLine: info.lastLine },
  };
}

// Reads the last 128 KiB of the gate's own log. Only counts and one short status line leave this function.
export function parseGateLog(file) {
  let text = '';
  try {
    const fd = fs.openSync(file, 'r');
    try {
      const size = fs.fstatSync(fd).size; const len = Math.min(size, 128 * 1024);
      const buf = Buffer.alloc(len); fs.readSync(fd, buf, 0, len, size - len); text = buf.toString('utf8');
    } finally { fs.closeSync(fd); }
  } catch { /* unreadable: no progress */ }
  const lines = text.split(/\r?\n/u).filter(Boolean);
  let captured = null; let total = null; let plan = null; let retried = 0; let finalLine = null;
  for (const line of lines) {
    const m = /^Captured (\d+) of (\d+)/u.exec(line);
    if (m) { captured = Number(m[1]); total = Number(m[2]); }
    const pl = /^Capture plan: (\d+) baseline \+ (\d+) additional/u.exec(line);
    if (pl) plan = { baseline: Number(pl[1]), additional: Number(pl[2]) };
    if (/^Retried \d+ time/u.test(line)) retried += 1;
    if (/^\d+ states \| PASS/u.test(line)) finalLine = safe(line, 140);
  }
  const finished = lines.some((l) => /^Report: /u.test(l));
  return { finished, finalLine: finalLine ?? (finished ? 'report written' : null), lastLine: safe(lines.at(-1) ?? '', 120), progress: { captured, total, plan, retries: retried } };
}

// The shared rounds folder (~/.claude/decision-pipeline/rounds) holds every project's rounds. Framework 1.3: each round names its
// "project" (an id from the pipeline's projects.json, or "unclassified"). This page shows only Unravis-family rounds as its own;
// another project's round, or one whose owner is not recorded, is listed apart and never counted, ranked or marked as Unravis's.
export const UNRAVIS_FAMILY = { unravis: 1, factory: 2, 'home-stretch': 2 };
export const projectKey = (project) => (typeof project === 'string' ? project.trim().toLowerCase().replace(/\s+/gu, '-') : '');
export const UNCLASSIFIED = 'unclassified';
export const isUnravisProject = (project) => Object.hasOwn(UNRAVIS_FAMILY, projectKey(project).replace(/^homestretch$/u, 'home-stretch'));
// Where a round sorts: 0 holds the Unravis release or explicitly blocks Unravis work, 1 Unravis, 2 its factory (Factory, Home
// Stretch), 3 another project, 4 owner not recorded (no "project", or "unclassified"). Only ranks 0-2 are this page's own.
export function decisionRank({ holdsRelease, blocksUnravis, project }) {
  const key = projectKey(project).replace(/^homestretch$/u, 'home-stretch');
  if (!key || key === UNCLASSIFIED) return 4;
  if (!Object.hasOwn(UNRAVIS_FAMILY, key)) return 3;
  if (holdsRelease || blocksUnravis) return 0;
  return UNRAVIS_FAMILY[key];
}
export const OWN_RANK_MAX = 2;
// The release warning. A run in progress is "held" only by a gate that fails; an open stall beside it is said as a stall.
export function rcWarning(d) {
  if (!d.executing) return `Release: ${d.auto.oldSlot ? d.auto.why : d.cadence ?? d.readiness}`;
  const failing = (d.gates ?? []).filter((g) => g.state === 'fail').map((g) => g.name);
  if (failing.length) return `Release: the next cut is held by ${failing.join('; ')} (the run in progress has its own pinned commit)`;
  return `Release: ${d.readiness}${d.stalls?.length ? `; open release stall: ${d.stalls.map((x) => x.id).join(', ')}` : ''}`;
}
// A decision can be asked again, and answered, in a later round. It counts as answered for an older round only when an answers
// file of the same project, submitted after that round was made or last written, selects an option the older round offers, under
// the exact same decision id and the same question text, read from the round the answers file belongs to: ids get reused. "Unsure",
// an empty selection, a question not shown or one whose text cannot be read answer nothing.
const questionOf = (d) => typeof d?.question === 'string' ? d.question.replace(/\s+/gu, ' ').trim() : '';
export function laterAnswers(dir) {
  const out = [];
  for (const name of fs.readdirSync(dir).filter((n) => n.endsWith('.answers.json'))) {
    try {
      const v = readJson(path.join(dir, name)); const at = ms(v.submittedAt); const project = projectKey(v.project);
      if (at === null || !project) continue;
      const asked = new Map((readJson(path.join(dir, name.replace(/\.answers\.json$/u, '.json'))).decisions ?? []).map((d) => [d?.id, questionOf(d)]));
      const notShown = new Set((Array.isArray(v.notShown) ? v.notShown : []).map((x) => x?.decisionId ?? x?.id ?? x));
      for (const a of Array.isArray(v.answers) ? v.answers : []) {
        if (a && !a.unsure && !notShown.has(a.decisionId) && Array.isArray(a.selected) && a.selected.length) out.push({ project, id: a.decisionId, question: asked.get(a.decisionId), selected: a.selected, at });
      }
    } catch { /* an unreadable answers file answers nothing */ }
  }
  return out;
}
export function remainingDecisions(round, file, answers) {
  const list = Array.isArray(round.decisions) ? round.decisions : null;
  if (!list) return null;
  const project = projectKey(round.project);
  const asked = Math.max(ms(round.createdAt) ?? 0, ms(round.updatedAt) ?? 0, mtime(file) ?? Infinity);
  return list.filter((d) => !answers.some((a) => a.project === project && a.id === d?.id && a.question && a.question === questionOf(d) && a.at > asked
    && a.selected.every((s) => (Array.isArray(d.options) ? d.options : []).some((o) => o?.id === s))));
}
function decisions(ctx) {
  const now = ctx.now();
  let names;
  try { names = fs.readdirSync(ctx.roundsDir); } catch (error) { throw new Error(`rounds folder cannot be read (${error.code ?? 'error'})`); }
  const set = new Set(names);
  const answers = laterAnswers(ctx.roundsDir);
  const open = [];
  for (const name of names) {
    if (!name.endsWith('.json') || name.endsWith('.answers.json')) continue;
    const base = name.slice(0, -5);
    if (set.has(`${base}.answers.json`)) continue;
    let title = base; let count = null; let asks = []; let detail = []; let holdsRelease = false; let readable = true; let project = null;
    let blocks = []; let createdAt = null; let purpose = null; let status = 'open';
    try {
      const round = readJson(path.join(ctx.roundsDir, name)); title = safe(round.title ?? base, 100);
      // Lifecycle: a withdrawn or superseded round waits for nobody.
      if (typeof round.status === 'string') status = round.status;
      if (status === 'withdrawn' || status === 'superseded') continue;
      const list = remainingDecisions(round, path.join(ctx.roundsDir, name), answers);
      if (list && !list.length && round.decisions.length) continue;
      count = list ? list.length : null;
      asks = (list ?? []).slice(0, 8).map((d) => safe(d.title ?? d.question ?? d.id, 120));
      // Each question with its choices and the recommended ones, so the page can show what is asked before the round page opens.
      detail = (list ?? []).slice(0, 8).map((d) => {
        const options = Array.isArray(d?.options) ? d.options : [];
        const rec = new Set(Array.isArray(d?.recommendation?.optionIds) ? d.recommendation.optionIds : []);
        return { title: safe(d?.title ?? d?.id, 120), question: safe(d?.question, 240), options: options.slice(0, 6).map((o) => safe(o?.label, 80)), rec: options.filter((o) => rec.has(o?.id)).map((o) => safe(o?.label, 80)) };
      });
      // The project is what the round records ("project": "unravis"); a round without the field says so, it is never guessed from the title.
      if (typeof round.project === 'string' && round.project.trim()) project = safe(round.project.trim(), 40);
      const own = isUnravisProject(project);
      // Only what the round itself says: `holdsRelease: true` on the round or on one of its decisions, and only for an Unravis-family
      // round (another project's release is not this one). Nothing is inferred.
      holdsRelease = own && (round.holdsRelease === true || (list ?? []).some((d) => d && d.holdsRelease === true));
      // Explicit blocking dependencies (framework 1.3): `blocks: [{project, ref, reason}]`.
      blocks = (Array.isArray(round.blocks) ? round.blocks : []).filter((b) => b && typeof b === 'object').slice(0, 6)
        .map((b) => ({ project: safe(b.project, 40), ref: safe(b.ref, 60), reason: safe(b.reason, 160) }));
      if (typeof round.purpose === 'string') purpose = safe(round.purpose, 200);
      createdAt = ms(round.createdAt);
    } catch { title = `${base} (unreadable)`; readable = false; }
    const blocksUnravis = isUnravisProject(project) && blocks.some((b) => isUnravisProject(b.project));
    // Waiting since the round says it was made; the file time only when it does not say (rewriting a file must not reset the wait).
    const t = createdAt ?? mtime(path.join(ctx.roundsDir, name));
    open.push({ round: safe(base, 60), title, questions: count, asks, detail, holdsRelease, blocks, blocksUnravis, project, purpose, readable, page: set.has(`${base}.html`),
      rank: decisionRank({ holdsRelease, blocksUnravis, project }), waitingDays: t ? Math.max(0, Math.round(((now - t) / (24 * HOUR)) * 10) / 10) : null });
  }
  // Rounds that hold the release or block Unravis first, then Unravis, then its factory, then other projects, then rounds whose
  // owner is not recorded; within a rank the longest waiting.
  open.sort((a, b) => a.rank - b.rank || (b.waitingDays ?? 0) - (a.waitingDays ?? 0));
  const own = open.filter((o) => o.rank <= OWN_RANK_MAX); const others = open.length - own.length;
  const held = own.filter((o) => o.holdsRelease).length;
  return { asOf: now, level: own.length ? 'warn' : 'ok',
    summary: `${own.length ? `${own.length} Unravis round(s) waiting for an answer${held ? `, ${held} holding a release` : ''}` : 'no Unravis round waits for an answer'}${others ? `; ${others} from other projects or not classified, not counted` : ''}`,
    data: { open, own: own.length, others, rule: 'Only rounds whose file says "project" is unravis, factory or home-stretch are this page\'s own; another project\'s round, or one with no project or "unclassified", is listed apart and never counted. A round holds the release only when its file says "holdsRelease": true, and blocks Unravis only when its "blocks" names an Unravis project. Nothing is guessed. Order: holding the release or blocking Unravis, Unravis, Factory or Home Stretch, other projects, not classified; then the longest waiting.' } };
}

function resources(ctx) {
  const now = ctx.now();
  const disk = ctx.statfs(ctx.diskPath);
  const mem = ctx.mem();
  const gb = (b) => Math.round((b / 1073741824) * 10) / 10;
  let guard = null;
  try {
    const g = readJson(path.join(ctx.factoryDir, 'resource', 'state.json'));
    const ts = ms(g.ts);
    guard = { level: safe(g.level, 20), recommendedParallel: g.recommendedParallel, cpuPct: g.cpuPct, commitPct: g.commitPct, at: ts, stale: ts === null || now - ts > 15 * MIN };
  } catch { guard = { level: 'unknown', stale: true, at: null }; }
  const lowDisk = gb(disk.free) < 20; const lowMem = mem.free / mem.total < 0.1;
  return {
    asOf: now, level: lowDisk || lowMem || guard.stale ? 'warn' : 'ok',
    summary: `${ctx.diskPath.slice(0, 2)} free ${gb(disk.free)} GB of ${gb(disk.total)}; memory free ${gb(mem.free)} of ${gb(mem.total)} GB${guard.stale ? '; resource guard reading is STALE' : ''}`,
    data: { diskFreeGB: gb(disk.free), diskTotalGB: gb(disk.total), memFreeGB: gb(mem.free), memTotalGB: gb(mem.total), guard },
  };
}

// ---- delivery views (BL-1210 visibility) -----------------------------------------------------------------------------------------
const DAY = 24 * HOUR;
const readOpt = (file) => { try { return readJson(file); } catch { return null; } };
const minutes = (value) => (value === null || !Number.isFinite(value) ? null : Math.round((value / MIN) * 10) / 10);
export function median(values) {
  const s = values.filter(Number.isFinite).sort((a, b) => a - b);
  if (!s.length) return null;
  const m = Math.floor(s.length / 2);
  return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2;
}
const plain = (text, max) => safe(String(text ?? '').replace(/^\[[^\]]*\]\s*/u, '').replace(/[`*]/gu, ''), max);
// An open item whose own text says it waits on something. Read from the text only; nothing is guessed beyond these words.
const BLOCKED_TEXT = /\b(blocked|waiting (for|on)|needs an owner decision|owner's go|parked)\b/iu;

// Must and Should scope from the backlog on origin/develop, parsed by the requirements trace's own parser.
async function backlog(ctx) {
  const now = ctx.now();
  const text = await ctx.git(['show', 'origin/develop:docs/BACKLOG.md']);
  const [sha, at] = (await ctx.git(['log', '-1', '--format=%h|%ct', 'origin/develop'])).trim().split('|');
  // As fresh as the last fetch of develop: the watchdog's refresh step fetches into the factory runtime every 10 min.
  const fetchedAt = await ctx.developFetchedAt();
  if (fetchedAt === null) throw new Error('cannot tell when develop was last fetched (no FETCH_HEAD in the factory runtime)');
  const items = parseBacklogText(text);
  // An open item that a develop commit names is built but not yet ticked (the owner rule ticks only after a live-data check).
  const named = new Set((await ctx.git(['log', 'origin/develop', '-E', '--grep=BL-[0-9]', '--format=%s %b'])).match(/\bBL-\d+[a-z]?\b/gu) ?? []);
  const deferred = (i) => /deferred/iu.test(i.section);
  const tiers = classify(parseBacklog(text), { text, dependsOn: parseDependencies });
  const tier = (i) => tiers.get(i.id)?.tier ?? 3;
  const tally = {}; const open = {};
  for (const p of ['Must', 'Should']) {
    const of = items.filter((i) => i.priority === p);
    const waiting = of.filter((i) => i.mark === ' ');
    tally[p] = { total: of.length, done: of.filter((i) => i.mark === 'x' || i.mark === 'X').length, partial: of.filter((i) => i.mark === '~').length,
      open: waiting.length, built: waiting.filter((i) => named.has(i.id)).length, deferred: waiting.filter(deferred).length, blocked: waiting.filter((i) => !deferred(i) && BLOCKED_TEXT.test(i.text)).length };
    // Remaining work first: not built, not deferred, most urgent tier first (tools/factory/lib/priority.mjs), then file order.
    open[p] = waiting.filter((i) => !deferred(i)).sort((a, b) => Number(named.has(a.id)) - Number(named.has(b.id)) || tier(a) - tier(b) || a.line - b.line).slice(0, p === 'Must' ? 20 : 12).map((i) => ({
      id: safe(i.id, 20), text: plain(i.text, 120), section: safe(i.section, 60), line: i.line, tier: tier(i), built: named.has(i.id), health: BLOCKED_TEXT.test(i.text) ? 'blocked' : 'healthy' }));
  }
  // Every open Must whose text says it waits on something (the tally's own rule), not only the first 20 open items.
  const mustBlocked = items.filter((i) => i.priority === 'Must' && i.mark === ' ' && !deferred(i) && BLOCKED_TEXT.test(i.text)).map((i) => ({ id: safe(i.id, 20), text: plain(i.text, 160) }));
  // Ageing and repeated deferrals (drill-down only): every open Must or Should moved to a later rc at least once, most moves and oldest
  // original rc first. A move is never progress: progress is the ticked (verified) count above.
  const deferrals = items.filter((i) => (i.priority === 'Must' || i.priority === 'Should') && i.mark === ' ' && !deferred(i))
    .map((i) => ({ i, d: deferralOf(i.text) })).filter(({ d }) => d.moved >= 1)
    .sort((a, b) => b.d.moved - a.d.moved || (a.d.originalRc ?? 1e9) - (b.d.originalRc ?? 1e9) || a.i.line - b.i.line)
    .map(({ i, d }) => ({ id: safe(i.id, 20), priority: i.priority, moved: d.moved, since: d.originalRc ? `rc.${d.originalRc}` : '?', now: d.rc ? `rc.${d.rc}` : '?', built: named.has(i.id), text: plain(i.text.replace(/^\[[^\]]*\]\s*/, ''), 100) }));
  const pct = (t) => (t.total ? Math.round((100 * t.done) / t.total) : 0);
  const line = (p) => `${p} ${tally[p].done} of ${tally[p].total} ticked (${pct(tally[p])}%), ${tally[p].open} open of which ${tally[p].built} named by a develop commit`;
  return {
    asOf: fetchedAt, level: 'ok', health: 'healthy',
    summary: `${line('Must')}; ${line('Should')}`,
    data: { tally, open, mustBlocked, deferrals: deferrals.slice(0, 40), deferralCounts: { total: deferrals.length, repeat: deferrals.filter((x) => x.moved >= 2).length, must: deferrals.filter((x) => x.priority === 'Must').length }, developSha: safe(sha, 12), developAt: Number(at) * 1000 || null, rule: 'ticked = [x] (owner rule: only after it works on live data); partial = [~]; named = open, and a develop commit message names its id (built, groomed or only mentioned); deferred = open under a "deferred" heading (not built without the owner\'s go); blocked = open and its text says blocked, waiting or parked' },
  };
}

// Factory jobs (jobs/<id>/job.json, done.json, heartbeat.json) and work packets (packets/<id>/packet.json, progress.json).
function work(ctx) {
  const now = ctx.now();
  const jobsDir = path.join(ctx.factoryDir, 'jobs'); const packetsDir = path.join(ctx.factoryDir, 'packets');
  let names = [];
  try { names = fs.readdirSync(jobsDir); } catch (error) { if (error.code !== 'ENOENT') throw new Error(`jobs folder cannot be read (${error.code ?? 'error'})`); }
  const jobs = []; let abandoned = 0;
  for (const id of names) {
    const job = readOpt(path.join(jobsDir, id, 'job.json'));
    if (!job) continue;
    const done = readOpt(path.join(jobsDir, id, 'done.json'));
    if (done) {
      const end = ms(done.finishedAt); const start = ms(done.startedAt);
      if (end !== null && now - end < DAY) jobs.push({ id: safe(id, 60), state: safe(done.status, 20), startedAt: start, at: end, minutes: minutes(start === null ? null : end - start), health: done.status === 'passed' ? 'healthy' : 'failed' });
      continue;
    }
    const beat = ms(readOpt(path.join(jobsDir, id, 'heartbeat.json'))?.at) ?? mtime(path.join(jobsDir, id, 'job.json'));
    if (beat === null || now - beat > 7 * DAY) { abandoned += 1; continue; }
    const limit = Math.max(3 * (Number(job.heartbeatMs) || 10_000), MIN);
    const alive = now - beat <= limit;
    jobs.push({ id: safe(id, 60), state: alive ? 'running' : 'no heartbeat', at: beat, minutes: null, health: alive ? 'healthy' : 'stale' });
  }
  jobs.sort((a, b) => (b.at ?? 0) - (a.at ?? 0));
  const packets = [];
  for (const id of listPackets(packetsDir)) {
    const dir = path.join(packetsDir, id);
    const packet = readOpt(path.join(dir, 'packet.json'));
    if (!packet) { packets.push({ id: safe(id, 60), step: null, status: 'packet.json unreadable', needs: null, requires: [], reason: null, health: 'unavailable' }); continue; }
    const progress = readOpt(path.join(dir, 'progress.json'));
    const steps = (packet.steps ?? []).map((s) => ({ name: s.name, needs: s.needs, requires: s.requires ?? [], ...(progress?.steps?.[s.name] ?? { status: 'pending' }) }));
    const stopped = fs.existsSync(path.join(dir, 'stop'));
    // Superseded by a declared pre-change refusal (BL-none, rc self-recovery): it is not "open" and not healthy; it shows what was refused until
    // a day has passed (a newer packet carries the work, or the bound escalated it and then it is a failed packet, not this).
    if (progress?.supersededAt) {
      if (now - ms(progress.supersededAt) > DAY) continue;
      const sp = progress.superseded ?? {};
      packets.push({ id: safe(id, 60), title: safe(packet.title ?? id, 80), step: safe(sp.step ?? 'promote', 40), done: steps.filter((s) => s.status === 'done').length, steps: steps.length,
        status: 'superseded', needs: null, requires: [], reason: safe(sp.exitCode === undefined && sp.reason ? sp.reason : `${sp.step ?? 'step'} refused with exit ${sp.exitCode ?? '?'}: ${sp.tail ?? ''}`, 140), health: 'blocked' });
      continue;
    }
    const at = steps.find((s) => s.status === 'escalated') ?? steps.find((s) => s.status !== 'done') ?? null;
    // An rc packet the owner stopped is ended (activeRcPackets, tools/release/rc-cadence.mjs): shown for a day, never open work.
    if (stopped && packet.rcCadence) {
      const stoppedAt = mtime(path.join(dir, 'stop'));
      if (stoppedAt !== null && now - stoppedAt > DAY) continue;
      packets.push({ id: safe(id, 60), title: safe(packet.title ?? id, 80), step: at ? safe(at.name, 40) : null, done: steps.filter((s) => s.status === 'done').length, steps: steps.length,
        status: 'stopped by the owner', needs: null, requires: [], reason: at?.reason ? safe(at.reason, 140) : null, health: 'blocked', ended: true });
      continue;
    }
    if (!at && progress?.completedAt && now - ms(progress.completedAt) > DAY) continue;
    const status = stopped ? 'stopped by the owner' : at ? safe(at.status, 30) : 'complete';
    const waitsOnPerson = at && at.needs !== 'machine' && at.status !== 'done';
    const health = !at ? 'healthy' : at.status === 'escalated' ? 'failed' : stopped || waitsOnPerson || ['blocked-external', 'retry-wait'].includes(at.status) ? 'blocked' : 'healthy';
    packets.push({ id: safe(id, 60), title: safe(packet.title ?? id, 80), step: at ? safe(at.name, 40) : null, done: steps.filter((s) => s.status === 'done').length, steps: steps.length,
      status, needs: at ? safe(at.needs, 10) : null, requires: (at?.requires ?? []).map((r) => safe(r, 30)), reason: at?.reason ? safe(at.reason, 140) : null, health });
  }
  const running = jobs.filter((j) => j.state === 'running').length;
  const bad = [...jobs, ...packets].filter((x) => x.health === 'failed').length;
  const held = [...jobs, ...packets].filter((x) => !x.ended && (x.health === 'blocked' || x.health === 'stale')).length;
  return {
    asOf: now, level: bad ? 'bad' : held ? 'warn' : 'ok',
    summary: `${running} job(s) running, ${jobs.length - running} finished in 24 h, ${packets.filter((p) => !p.ended).length} packet(s) open${held ? `, ${held} blocked or without heartbeat` : ''}${bad ? `, ${bad} failed` : ''}`,
    data: { jobs: jobs.slice(0, 15), packets, abandoned },
  };
}

// Home Stretch (local CI): its agent record, queue and finished items. Job durations come from the progress records still on disk.
function ci(ctx) {
  const now = ctx.now();
  const store = ctx.ciStore;
  let agentNames;
  try { agentNames = fs.readdirSync(path.join(store, 'agents')).filter((n) => n.endsWith('.json')); } catch (error) { throw new Error(`Home Stretch store cannot be read (${error.code ?? 'error'})`); }
  const agents = agentNames.map((n) => readOpt(path.join(store, 'agents', n))).filter(Boolean).map((a) => ({
    name: safe(a.name, 30), state: safe(a.state, 20), slots: a.slots ?? null, running: (a.jobs ?? []).length, lastSeen: ms(a.lastSeen), started: ms(a.started),
    paused: a.pausedBy ? safe(a.pausedBy, 40) : null, hold: safe(a.buildHold, 20) }));
  const asOf = Math.max(0, ...agents.map((a) => a.lastSeen ?? 0));
  if (!asOf) throw new Error('no Home Stretch agent has written a record');
  const listQ = (sub, keep = () => true) => { try { return fs.readdirSync(path.join(store, 'queue', sub)).filter((n) => n.endsWith('.json') && keep(n)).map((n) => readOpt(path.join(store, 'queue', sub, n))).filter(Boolean); } catch { return []; } };
  const label = (q) => (q.kind === 'pr' ? `pr ${q.number ?? '?'} into ${safe(q.base, 20)}` : `${safe(q.kind, 10)} ${safe(q.ref, 30)}`);
  // A queue id starts with its enqueue time (q-YYYYMMDD-HHMMSS): only the last two days are opened.
  const recent = (n) => { const m = /^q-(\d{4})(\d{2})(\d{2})-(\d{2})(\d{2})(\d{2})/u.exec(n); return !m || now - Date.UTC(+m[1], m[2] - 1, +m[3], +m[4], +m[5], +m[6]) < 2 * DAY + 4 * HOUR; };
  const running = listQ('running').map((q) => ({ id: safe(q.id, 40), what: label(q), workflow: safe(q.workflow, 30), sha: safe(String(q.sha ?? '').slice(0, 8), 8), minutes: minutes(now - ms(q.claimedAt ?? q.enqueuedAt)) }));
  const queued = listQ('queued').map((q) => ({ id: safe(q.id, 40), what: label(q), workflow: safe(q.workflow, 30), sha: safe(String(q.sha ?? '').slice(0, 8), 8), minutes: minutes(now - ms(q.enqueuedAt)) }));
  const done = listQ('done', recent).filter((q) => { const t = ms(q.finishedAt); return t !== null && now - t < DAY; });
  const byWorkflow = {};
  for (const q of done) {
    const w = (byWorkflow[q.workflow] ??= { workflow: safe(q.workflow, 30), runs: 0, success: 0, failure: 0, other: 0, waits: [], durations: [] });
    w.runs += 1;
    if (q.conclusion === 'success') w.success += 1; else if (q.conclusion === 'failure') w.failure += 1; else w.other += 1;
    const enq = ms(q.enqueuedAt); const claim = ms(q.claimedAt); const fin = ms(q.finishedAt);
    if (q.conclusion === 'success' || q.conclusion === 'failure') { if (enq !== null && claim !== null) w.waits.push(claim - enq); if (claim !== null) w.durations.push(fin - claim); }
  }
  const workflows = Object.values(byWorkflow).map(({ waits, durations, ...w }) => ({ ...w, medianWaitMin: minutes(median(waits)), medianRunMin: minutes(median(durations)), longestRunMin: minutes(durations.length ? Math.max(...durations) : null) }));
  // Newest finished push to develop, per workflow: is develop green on Home Stretch?
  const develop = {};
  for (const q of done.filter((x) => x.kind === 'push' && x.ref === 'develop' && x.conclusion !== 'superseded').sort((a, b) => ms(b.finishedAt) - ms(a.finishedAt))) {
    develop[q.workflow] ??= { workflow: safe(q.workflow, 30), conclusion: safe(q.conclusion, 20), sha: safe(String(q.sha).slice(0, 8), 8), at: ms(q.finishedAt), reason: q.reason ? safe(q.reason, 160) : null };
  }
  const jobs = []; const stuck = [];
  // A progress record says "running" only while its request is in queue/running. One whose request is not there any more is a
  // record the runner never closed (a stopped agent): it is reported as a stuck record and never counted as running.
  const runningIds = new Set(listQ('running').map((q) => q.id));
  let progressNames = [];
  try { progressNames = fs.readdirSync(path.join(store, 'queue', 'progress')).filter((n) => n.endsWith('.json')); } catch { /* none */ }
  for (const n of progressNames) {
    const p = readOpt(path.join(store, 'queue', 'progress', n));
    if (!p) continue;
    const request = p.request ?? p.id ?? n.slice(0, -5);
    for (const j of p.jobs ?? []) {
      const s = ms(j.start); const e = ms(j.end);
      if (s !== null && e !== null && e > s && j.status !== 'skipped') jobs.push({ job: safe(j.label ?? j.key, 40), status: safe(j.status, 20), minutes: minutes(e - s) });
      else if (s !== null && (j.status === 'running' || !j.status)) {
        if (runningIds.has(request)) jobs.push({ job: safe(j.label ?? j.key, 40), status: 'running', minutes: minutes(now - s) });
        else stuck.push({ request: safe(request, 40), job: safe(j.label ?? j.key, 40), since: s, days: Math.round(((now - s) / DAY) * 10) / 10, health: 'stale' });
      }
    }
  }
  jobs.sort((a, b) => b.minutes - a.minutes);
  stuck.sort((a, b) => a.since - b.since);
  const red = Object.values(develop).filter((d) => d.conclusion === 'failure');
  const stopped = agents.filter((a) => a.paused || (a.hold && a.hold !== 'none'));
  return {
    asOf, level: red.length ? 'bad' : stopped.length || queued.some((q) => q.minutes > 60) ? 'warn' : 'ok',
    summary: `${running.length} running, ${queued.length} queued; 24 h: ${done.length} finished (${workflows.reduce((n, w) => n + w.failure, 0)} failed); develop ${red.length ? `RED on ${red.map((d) => d.workflow).join(', ')}` : Object.keys(develop).length ? 'green on the newest finished runs' : 'not run in 24 h'}${stuck.length ? `; ${stuck.length} stuck "running" record(s) the runner never closed` : ''}`,
    data: { agents, running, queued, workflows, develop: Object.values(develop), slowestJobs: jobs.slice(0, 8), progressRecords: progressNames.length, stuckRecords: stuck.slice(0, 20) },
  };
}

// Release readiness, the latest rc and the next one. "Next expected" is only a time when the rc slot would really act; otherwise
// it says why nothing is scheduled. Never an estimate.
async function rc(ctx) {
  const now = ctx.now();
  let releases;
  try { releases = JSON.parse(await ctx.gh(['release', 'list', '--repo', ctx.repo, '--limit', '5', '--json', 'tagName,publishedAt,isPrerelease,isDraft'])); }
  catch (error) { throw new Error(`gh unavailable: ${safe(error.message, 120)}`); }
  const latest = releases.filter((r) => !r.isDraft && ms(r.publishedAt) !== null).sort((a, b) => ms(b.publishedAt) - ms(a.publishedAt))[0];
  if (!latest) throw new Error('gh lists no published release');
  const tag = safe(latest.tagName, 40);
  let ahead = null; let aheadError = null;
  try { ahead = Number((await ctx.gh(['api', `repos/${ctx.repo}/compare/${latest.tagName}...develop`, '--jq', '.ahead_by'])).trim()); if (!Number.isInteger(ahead)) throw new Error('not a number'); }
  catch (error) { ahead = null; aheadError = safe(error.message, 100); }
  let ciRun = null; let ciError = null;
  try {
    const [r] = JSON.parse(await ctx.gh(['run', 'list', '--repo', ctx.repo, '--branch', 'develop', '--workflow', 'ci.yml', '--event', 'push', '--status', 'completed', '--limit', '1', '--json', 'conclusion,status,headSha,createdAt']));
    if (r) ciRun = { conclusion: safe(r.conclusion || r.status, 20), sha: safe(String(r.headSha).slice(0, 8), 8), at: ms(r.createdAt) };
  } catch (error) { ciError = safe(error.message, 100); }
  // The same switch rule as Get-AutoConfig in tools/release/Invoke-RcSlot.ps1.
  const file = path.join(ctx.rcslotDir, 'rc-auto.json');
  let auto; let why;
  // The installed slot script is a copy; one from before BL-1214 never reads rc-auto.json and acts whenever its task runs.
  let installed = null; try { installed = fs.readFileSync(path.join(ctx.rcslotDir, 'Invoke-RcSlot.ps1'), 'utf8'); } catch { /* not installed */ }
  const noSupersede = installed !== null && installed.includes('rc-auto.json') && !installed.includes('supersededAt');
  const oldSlot = installed !== null && !installed.includes('rc-auto.json');
  if (oldSlot) { auto = null; why = 'the installed slot script predates rc-auto.json, so the switch is not read: reinstall it (Invoke-RcSlot.ps1 -Install) before enabling the task'; }
  else if (!fs.existsSync(file)) { auto = false; why = 'rc-auto.json does not exist'; }
  else {
    const value = readOpt(file);
    const mode = value?.mode || 'packet';
    if (!value || value.enabled !== true) { auto = false; why = 'rc-auto.json does not say "enabled": true'; }
    else if (!['packet', 'inline'].includes(mode)) { auto = false; why = `rc-auto.json has an unknown mode`; }
    else { auto = true; why = `rc-auto.json enables it (mode ${mode})`; }
  }
  let task = null; let taskError = null;
  try { const t = (await ctx.listTasks()).find((x) => x.name === RC_SLOT_TASK); task = t ? { state: safe(t.state, 20), nextRun: ms(t.nextRun), lastRun: ms(t.lastRun) } : null; }
  catch (error) { taskError = safe(error.message, 100); }
  if (oldSlot) auto = task ? task.state !== 'Disabled' : false;
  const open = activeRcPackets(path.join(ctx.factoryDir, 'packets')).map((p) => ({ id: safe(p.id, 60), version: safe(p.version, 30), step: safe(p.step, 30), status: safe(p.status, 20), needsPerson: p.needsPerson }));
  let next; let nextAt = null;
  if (!auto) next = `not scheduled: automatic release is OFF (${why}${task ? `; task "${RC_SLOT_TASK}" is ${task.state}` : ''})`;
  else if (!task) next = `not scheduled: automatic release is on but the task "${RC_SLOT_TASK}" is ${taskError ? `unreadable (${taskError})` : 'not installed'}`;
  else if (task.state === 'Disabled') next = `not scheduled: automatic release is on but the task "${RC_SLOT_TASK}" is Disabled`;
  else if (task.nextRun === null) next = `not scheduled: the task "${RC_SLOT_TASK}" has no next run time`;
  else { nextAt = task.nextRun; next = `next slot check ${new Date(task.nextRun).toISOString()}: an rc is cut then only if develop CI is green and a product change is waiting`; }
  // Holds (freeze windows) in Home Stretch's store: Promote-Develop.ps1 step 0 refuses while one covers unravis or all.
  let holds = null; let holdsError = null;
  try {
    const file = path.join(ctx.ciStore, 'holds.json');
    const list = fs.existsSync(file) ? (readJson(file).holds ?? []) : [];
    holds = list.filter((h) => ['unravis', 'all'].includes(String(h.project).toLowerCase()) && !h.liftedAt && ms(h.start) !== null && ms(h.start) <= now && (ms(h.end) === null || ms(h.end) > now))
      .map((h) => ({ id: safe(h.id, 40), project: safe(h.project, 20), reason: safe(h.reason, 120), end: ms(h.end) }));
  } catch (error) { holdsError = safe(error.message, 100); }
  // BL-none (RECOVERY-AUDIT F10): the slot's own outcome and the watchdog's release-stalled episodes decide health before any "ready" wording.
  const slotRun = readOpt(path.join(ctx.rcslotDir, 'status.json'));
  const slotInfo = slotRun ? { outcome: safe(slotRun.outcome, 20), at: safe(slotRun.at, 30), reason: safe(slotRun.reason, 240), repeats: Number(slotRun.repeats) || 1, since: slotRun.since ? safe(slotRun.since, 30) : null } : null;
  const slotAt = slotInfo ? ms(slotInfo.at) : null;
  const slotFailing = Boolean(slotInfo && slotInfo.outcome === 'failed');
  const esc = readOpt(path.join(ctx.factoryDir, 'escalation.json'));
  const escAt = esc ? ms(esc.generatedAt) : null; const escStale = escAt === null || now - escAt > 30 * 60_000; // the episodes are only as fresh as the watchdog's last pass
  const stalls = (Array.isArray(esc?.open) ? esc.open : []).filter((e) => String(e.id).startsWith('rcstall:')).map((e) => ({ id: safe(e.id, 60), since: ms(e.since), cause: safe((e.evidence ?? [])[0], 60), evidence: safe((e.evidence ?? [])[1], 200), action: safe(e.suggestedAction, 200) }));
  const slotNote = slotInfo ? `rc slot last said ${slotInfo.outcome}${slotInfo.repeats > 1 ? ` ${slotInfo.repeats} times unchanged since ${slotInfo.since}` : ''}: ${slotInfo.reason}` : 'rc slot status.json missing';
  // The mandatory release gates: what really refuses a release (Invoke-RcSlot.ps1, Promote-Develop.ps1, Release.ps1). Everything else
  // the page shows about checks (Home Stretch's own develop runs, pull request checks into develop) is advisory: it holds no release.
  const gates = [
    { id: 'github-ci', scope: 'cut', name: 'GitHub ci.yml passed on develop', source: 'Invoke-RcSlot.ps1 step 4, Release.ps1 Wait-CiGreen', state: ciRun ? (ciRun.conclusion === 'success' ? 'pass' : 'fail') : 'unknown', detail: ciRun ? `${ciRun.conclusion} on ${ciRun.sha}` : (ciError ?? 'no finished run found') },
    { id: 'slot-version', scope: 'cut', name: 'Installed slot script knows superseded rc packets', source: 'Invoke-RcSlot.ps1 copy in rcslot', state: noSupersede ? 'fail' : 'pass', detail: noSupersede ? 'reinstall needed: the installed slot script treats a packet refused by promote as open (the slot stays busy); run Invoke-RcSlot.ps1 -Install from a normal terminal' : 'current' },
    { id: 'auto', scope: 'next', name: 'Automatic release is on', source: 'rc-auto.json, read by Invoke-RcSlot.ps1 (BL-1214)', state: oldSlot ? 'fail' : auto ? 'pass' : 'fail', detail: why },
    { id: 'slot', scope: 'next', name: 'The rc slot task will run', source: `task "${RC_SLOT_TASK}"`, state: taskError ? 'unknown' : task && task.state !== 'Disabled' && task.nextRun !== null ? 'pass' : 'fail', detail: taskError ?? (task ? `${task.state}${task.nextRun ? `, next run ${new Date(task.nextRun).toISOString()}` : ', no next run'}` : 'not installed') },
    { id: 'hold', scope: 'cut', name: 'No hold covers Unravis', source: 'Home Stretch holds.json, checked by Promote-Develop.ps1 step 0', state: holdsError ? 'unknown' : holds.length ? 'fail' : 'pass', detail: holdsError ?? (holds.length ? holds.map((h) => h.reason).join('; ') : 'no active hold') },
    { id: 'packet', scope: 'cut', name: 'No rc packet needs a person', source: 'factory/packets rc-*', state: open.some((p) => p.needsPerson) ? 'fail' : 'pass', detail: open.length ? open.map((p) => `${p.id}: ${p.status}`).join('; ') : 'no open rc packet' },
  ];
  // Not a gate: no release script refuses on a stall episode or on the last slot's outcome, and the next slot still runs. Reported
  // beside the gates so a late release never reads as "not scheduled" or as a refused one.
  const slotCheck = { state: slotFailing || stalls.length ? 'fail' : !slotInfo || escStale ? 'unknown' : 'pass', detail: stalls.length ? stalls.map((x) => `${x.id}: ${x.evidence}`).join(' | ') : escStale && slotInfo && !slotFailing ? `${slotNote}; watchdog escalation.json is missing or older than 30 min, so open episodes are not known` : slotNote };
  const sinceHours = Math.round(((now - ms(latest.publishedAt)) / HOUR) * 10) / 10;
  const green = ciRun?.conclusion === 'success';
  let readiness; let health;
  if (stalls.length) { readiness = `RELEASE STALLED (${stalls.length} watchdog episode(s): ${stalls.map((x) => x.id).join(', ')}); ${slotNote}`; health = 'failed'; }
  else if (slotFailing) { readiness = `not ready: ${slotNote}`; health = 'failed'; }
  else if (open.some((p) => p.needsPerson)) { readiness = 'an rc packet is escalated and needs a person'; health = 'failed'; }
  else if (open.length) { readiness = `rc packet ${open[0].id} in progress (step ${open[0].step}, ${open[0].status})`; health = 'healthy'; }
  else if (ahead === 0) { readiness = `nothing new: develop is not ahead of ${tag}`; health = 'healthy'; }
  else if (ciRun && !green) { readiness = `not ready: newest finished develop push run of GitHub Actions ci.yml is ${ciRun.conclusion} (${ciRun.sha})`; health = 'blocked'; }
  else if (green) { readiness = `ready to cut: develop is ${ahead ?? '?'} commit(s) ahead of ${tag} and its newest finished GitHub Actions ci.yml push run (${ciRun.sha}) is green`; health = sinceHours > 3 && !auto ? 'blocked' : 'healthy'; }
  else { readiness = `unknown: develop CI state unavailable (${ciError ?? 'no run found'})`; health = 'unavailable'; }
  const cadence = sinceHours > 3 && ahead ? `the 2-3 h cadence objective is missed: ${sinceHours} h since ${tag} with ${ahead} commit(s) waiting` : null;
  return {
    asOf: now, level: health === 'failed' ? 'bad' : health === 'healthy' && !cadence ? 'ok' : 'warn', health: (cadence || oldSlot) && health === 'healthy' ? 'blocked' : health,
    summary: `latest ${tag} (${sinceHours} h ago); ${readiness}; next: ${auto ? (nextAt ? 'slot at ' + new Date(nextAt).toISOString().slice(11, 16) + ' UTC' : 'not scheduled') : 'automatic release OFF'}`,
    data: { latest: { tag, publishedAt: ms(latest.publishedAt), prerelease: !!latest.isPrerelease, sinceHours }, slotRun: slotInfo, slotAt, stalls, ahead, aheadError, developCi: ciRun, ciError,
      auto: { enabled: auto, why, oldSlot, file: 'LOCALAPPDATA/Unravis/rcslot/rc-auto.json' }, slotTask: task, taskError, openPackets: open, readiness, next, nextAt, cadence, gates, slotCheck, holds },
  };
}

// AI usage: only what the sweep measured (status.json usage, with its own source and time). Without a current reading it is unavailable.
function usage(ctx) {
  const status = readJson(path.join(ctx.factoryDir, 'status.json'));
  const u = status.usage;
  if (!u || u.freshness === undefined) throw new Error('status.json carries no usage block with a source and time');
  const source = `${safe(u.source, 60)} (${safe(u.scope, 80)})`;
  if (u.freshness !== 'current' || ms(u.observedAt) === null) {
    throw new Error(`no current AI usage reading: ${source} reports ${safe(u.freshness, 20)}${u.lastReading ? `, last reading ${safe(u.lastReading.observedAt ?? u.lastReading.at, 30)}` : ', no reading at all'}; the owner's own Claude account usage has no source`);
  }
  const pct = (v) => (v === null || v === undefined ? '?' : `${v}%`);
  return {
    asOf: ms(u.observedAt), level: u.limitFlag ? 'warn' : 'ok',
    summary: `Runner Hub lanes: 5 h ${pct(u.fiveHourPct)} (${safe(u.fiveHourLane, 30) || 'no lane'}), 7 d ${pct(u.sevenDayPct)} (${safe(u.sevenDayLane, 30) || 'no lane'}); ${u.lanes?.current ?? '?'} of ${u.lanes?.reported ?? '?'} lanes current`,
    data: { source, fiveHourPct: u.fiveHourPct, sevenDayPct: u.sevenDayPct, limitFlag: u.limitFlag ? safe(u.limitFlag, 60) : null, note: "The owner's own Claude account usage has no source and is not shown." },
  };
}

// ---- runner ----------------------------------------------------------------------------------------------------------------------
const SOURCES = [
  { id: 'rc', title: 'Release readiness and next rc', source: 'gh release list, gh api compare <latest tag>...develop, gh run list (develop, ci.yml, push), LOCALAPPDATA/Unravis/rcslot/rc-auto.json, task "Unravis rc slot", factory/packets rc-*', fn: rc, ttl: 60_000, wide: true },
  { id: 'backlog', title: 'Must and Should scope', source: 'git show origin/develop:docs/BACKLOG.md (as last fetched into the main checkout), parsed by tools/requirements/lib/sources.mjs', fn: backlog, ttl: 60_000, wide: true },
  { id: 'work', title: 'Factory jobs and packets (dependencies, blockers)', source: 'factory/jobs/<id> (job.json, done.json, heartbeat.json), factory/packets/<id> (packet.json, progress.json)', fn: work },
  { id: 'prs', title: 'Open pull requests, reviews and checks (all harnesses)', source: 'gh pr list (cached 60 s); harness read from the branch prefix', fn: prs, ttl: 60_000, wide: true },
  { id: 'ci', title: 'Home Stretch CI: queue, stages, durations', source: 'LOCALAPPDATA/Unravis/ci/store: agents/*.json, queue/running, queue/queued, queue/done (24 h), queue/progress', fn: ci, wide: true },
  { id: 'usage', title: 'AI usage', source: 'factory/status.json usage block (the sweep reads the Runner Hub /api/usage)', fn: usage },
  { id: 'pipeline', title: 'Work items by stage', source: 'LOCALAPPDATA/Unravis/factory/status.json (sweep)', fn: pipeline },
  { id: 'stages', title: 'Work items in each stage', source: 'factory runtime checkout .forge/<item>/state.json and factory/closed.json, read by tools/factory/lib (the sweep\'s readers)', fn: stages, ttl: 60_000, wide: true },
  { id: 'homestretch', title: 'Home Stretch app', source: 'Windows process list (homestretch.exe, homestretch-app.exe) and their listening ports', fn: homestretch, ttl: 10_000 },
  { id: 'conductor', title: 'Conductor and liveness', source: 'factory/conductor.json, factory/liveness.json', fn: conductor },
  { id: 'delivery', title: 'Next release, priorities and corrections', source: 'factory/board/reports: the newest hourly report (tools/factory/conduct/hourly-report.mjs)', fn: delivery },
  { id: 'claims', title: 'Independent development: worktrees and claims', source: 'git worktree list, branch tips, origin/develop:docs/factory/reservations.json', fn: claims, ttl: 30_000, wide: true },
  { id: 'processes', title: 'Workers and processes', source: 'Windows process list (node, go, claude, unravis, unravis-ci)', fn: processes, ttl: 10_000, wide: true },
  { id: 'release', title: 'Release run in progress', source: 'release data folder: state.json, run.lock, release.lock, lock-info.json, logs', fn: release },
  { id: 'watchdog', title: 'Watchdog episodes and escalations', source: 'factory/escalation.json, factory/watchdog.json', fn: watchdog },
  { id: 'tasks', title: 'Scheduled tasks', source: `Task Scheduler: ${TASK_NAMES.join(', ')}`, fn: tasks, ttl: 30_000 },
  { id: 'gate', title: 'Fidelity gate run', source: 'fidelity-gate.mjs process and its log', fn: gate },
  { id: 'decisions', title: 'Pending owner decisions', source: '~/.claude/decision-pipeline/rounds (no .answers.json; own = project unravis, factory or home-stretch)', fn: decisions },
  { id: 'resources', title: 'Machine resources', source: 'disk free, memory, factory/resource/state.json', fn: resources },
];

// ---- release truth (BL-1235) -----------------------------------------------------------------------------------------------------
// One reconciled answer to "where is the release", built from the panels above, each part labelled with its reading (live, stale,
// last-known, missing) and its source. Mandatory = a gate a release script refuses on; advisory = a failure no release script reads.
// While a run executes, the rc panel's readiness names that run instead of "ready to cut", and the switch and slot gates are reported
// as blockers of the next scheduled release only. The rc panel's data is replaced by a copy (the cached reading is never changed).
export function reconcileRelease(byId) {
  const rc = byId.rc; const rel = byId.release;
  const part = (panel, value) => ({ ...value, reading: panel?.reading ?? (panel?.status === 'OK' ? 'live' : panel?.status === 'STALE' ? 'stale' : 'missing'), source: panel?.source ?? null, asOf: panel?.asOf ?? null });
  const rcd = rc?.data ?? null; const reld = rel?.data ?? null;
  const exec = reld?.execution ?? null;
  const latestPublished = part(rc, rcd?.latest ? { tag: rcd.latest.tag, publishedAt: rcd.latest.publishedAt, sinceHours: rcd.latest.sinceHours } : { tag: null });
  const currentExecution = part(rel, exec ? { ...exec } : { state: reld ? 'none' : 'unknown', lastFinished: reld?.record ?? null });
  const frozenCandidate = part(rel, exec?.candidate ? { commit: exec.candidate, why: exec.candidateWhy, version: exec.version } : { commit: null, why: exec ? 'the run has not pinned a commit yet' : 'no run in progress' });
  const nextScheduled = part(rc, rcd ? { at: rcd.nextAt ?? null, text: rcd.next ?? null, auto: rcd.auto?.enabled ?? null } : { at: null, text: null });
  const gates = Array.isArray(rcd?.gates) ? rcd.gates : [];
  const mandatory = gates.filter((g) => g.state !== 'pass').map((g) => ({ id: g.id, name: g.name, state: g.state, detail: g.detail, source: g.source, blocks: g.scope === 'next' ? 'next scheduled release' : exec?.state === 'running' ? 'the next cut (the run in progress has its own pinned commit)' : 'any cut' }));
  const advisory = [];
  for (const d of byId.ci?.data?.develop ?? []) if (d.conclusion === 'failure') advisory.push({ id: `ci:${d.workflow}`, name: `This PC (Home Stretch) failed ${d.workflow} on ${d.sha}`, source: 'Home Stretch store (no release script reads it)' });
  for (const r of byId.prs?.data?.rows ?? []) if (r.tally?.fail && !(r.required ?? []).some((c) => c.state === 'fail')) advisory.push({ id: `pr:${r.number}`, name: `PR #${r.number} fails ${(r.failing ?? []).join(', ')}`, source: 'gh pr list (no release script reads pull requests into develop)' });
  if (rc && rcd && exec && exec.state === 'running') {
    const where = `${exec.version} is being released now (${exec.stage || 'stage unknown'}${exec.candidate ? `, candidate ${exec.candidate.slice(0, 9)}` : ''})`;
    rc.data = { ...rcd, executing: { version: exec.version, stage: exec.stage, candidate: exec.candidate }, readiness: where, cadence: null };
    if (rc.health === 'blocked' && !rcd.auto?.oldSlot && !gates.some((g) => g.scope === 'cut' && g.state === 'fail')) { rc.health = 'healthy'; if (rc.level === 'warn') rc.level = 'ok'; }
    rc.summary = `latest ${rcd.latest?.tag}; ${where}; next: ${rcd.nextAt ? 'slot at ' + new Date(rcd.nextAt).toISOString().slice(11, 16) + ' UTC' : rcd.auto?.enabled ? 'not scheduled' : 'automatic release OFF'}`;
  }
  return { latestPublished, currentExecution, frozenCandidate, nextScheduled, mandatory, advisory,
    rule: 'Latest published: gh release list. Current execution: lock-info.json, the release locks, the holder pid and audit.jsonl since the newest lock-acquired (state.json lags: it is written when a stage finishes). Frozen candidate: the audit pinned commit of that run. Next scheduled: rc-auto.json and the rc slot task. Mandatory: gates the rc slot, Promote-Develop.ps1 or Release.ps1 refuse on; advisory: failures no release script reads.' };
}

export function createCollector(ctx) {
  const memo = new Map();   // id -> { at, value } last good result
  const fresh = new Map();  // id -> { at, result|error } for ttl
  const shared = {};

  async function readSource(def) {
    const now = ctx.now();
    const cached = fresh.get(def.id);
    if (def.ttl && cached && now - cached.at < def.ttl && cached.result) return cached.result;
    const result = await def.fn(ctx, shared);
    if (def.ttl) fresh.set(def.id, { at: now, result });
    return result;
  }

  async function one(def) {
    const now = ctx.now();
    const limit = LIMITS[def.id];
    const base = { id: def.id, title: def.title, source: def.source, wide: !!def.wide, limitMs: limit?.ms ?? null, limitWhy: limit?.why ?? '', checkedAt: now };
    try {
      const result = await readSource(def);
      memo.set(def.id, result);
      const limitMs = result.limitMs ?? limit.ms;
      const age = now - result.asOf;
      const stale = age > limitMs;
      const status = stale ? 'STALE' : 'OK'; const level = stale ? 'bad' : result.level;
      return { ...base, limitMs: Number.isFinite(limitMs) ? limitMs : null, status, reading: stale ? 'stale' : 'live', asOf: result.asOf, ageMs: Math.max(0, age), level, health: healthOf({ status, level, health: result.health }),
        summary: result.summary, reason: stale ? `source time is ${Math.round(age / MIN)} min old; limit is ${Math.round(limitMs / MIN)} min` : null, data: result.data };
    } catch (error) {
      if (def.id === 'processes') shared.raw = null;
      const reason = safe(error.message, 260);
      const last = memo.get(def.id);
      if (last) {
        return { ...base, status: 'STALE', reading: 'last-known', asOf: last.asOf, ageMs: Math.max(0, now - last.asOf), level: 'bad', health: 'stale', summary: `${last.summary} (OLD: ${reason})`, reason: `refresh failed: ${reason}; showing the last good read`, data: last.data };
      }
      return { ...base, status: 'UNAVAILABLE', reading: 'missing', asOf: null, ageMs: null, level: 'bad', health: 'unavailable', summary: reason, reason, data: null };
    }
  }

  return async function collect() {
    const started = ctx.now();
    // The gate source needs the raw process list (for --out), which never reaches the panel data.
    const procPanel = await one(SOURCES.find((s) => s.id === 'processes'));
    const rest = await Promise.all(SOURCES.filter((s) => s.id !== 'processes').map((s) => one(s)));
    const byId = Object.fromEntries([procPanel, ...rest].map((p) => [p.id, p]));
    const panels = SOURCES.map((s) => byId[s.id]);
    const releaseTruth0 = reconcileRelease(byId);
    const failures = [];
    // Every listed item carries the five-word label, its panel's source and the time that source was true.
    const add = (panel, severity, label, text, ref = null) => { const p = byId[panel]; failures.push({ panel, severity, label, text, source: p.source, asOf: p.asOf, ref }); };
    for (const p of panels) {
      if (p.status !== 'OK') add(p.id, p.status === 'UNAVAILABLE' ? 'unavailable' : 'stale', p.health, `${p.title}: ${p.status}. ${p.reason ?? ''}`);
      else if (p.level === 'bad') add(p.id, 'bad', p.health, `${p.title}: ${p.summary}`);
    }
    const ok = (id) => byId[id].status === 'OK';
    const rel = byId.release; if (rel.data?.verdict === 'INTERRUPTED' && !failures.some((f) => f.panel === 'release')) add('release', 'bad', 'failed', `Release: ${rel.summary}`);
    for (const e of byId.watchdog.data?.open ?? []) add('watchdog', 'warn', 'blocked', `Watchdog episode ${e.class} on ${e.id}: ${e.evidence}`, e.id);
    // One row per blocked item: the sweep's list, with the blocker text from the item itself when the stages panel has it.
    const staged = new Map((ok('stages') ? byId.stages.data.items : []).map((i) => [i.item, i]));
    const listed = new Set();
    for (const b of byId.pipeline.data?.blocked ?? []) { listed.add(b.item); const i = staged.get(b.item); add('pipeline', 'warn', 'blocked', i?.blockers.length ? `Work item ${b.item} (${i.group}) is blocked: ${i.blockers.map((x) => x.text).join('; ')}` : `Blocked work item ${b.item} (${b.blockers} blocker(s))`, b.item); }
    for (const h of byId.conductor.data?.health ?? []) add('conductor', 'warn', 'blocked', `Conductor: ${h.reason}`, h.kind);
    for (const r of byId.prs.data?.rows ?? []) if (r.tally.fail) add('prs', 'warn', 'failed', `PR #${r.number} (${r.harness}) has failing check(s): ${r.failing.join(', ')}`, `#${r.number}`);
    for (const t of byId.tasks.data?.rows ?? []) if (t.health !== 'healthy') add('tasks', 'warn', t.health, `Task ${t.name}: ${t.meaning}`, t.name);
    for (const x of [...(byId.work.data?.packets ?? []), ...(byId.work.data?.jobs ?? [])]) if (!x.ended && x.health !== 'healthy') add('work', 'warn', x.health, `${x.steps !== undefined ? 'Packet' : 'Job'} ${x.id}: ${x.status ?? x.state}${x.reason ? ` (${x.reason})` : ''}`, x.id);
    if (ok('ci')) for (const d of byId.ci.data?.develop ?? []) if (d.conclusion === 'failure') add('ci', 'warn', 'failed', `Home Stretch: develop ${d.workflow} failed on ${d.sha}: ${d.reason ?? ''}`);
    if (ok('ci') && byId.ci.data?.stuckRecords?.length) add('ci', 'warn', 'stale', `Home Stretch store: ${byId.ci.data.stuckRecords.length} job record(s) still say "running" but their request is not running (oldest ${byId.ci.data.stuckRecords[0].days} days): stuck records, not work`, 'stuck-records');
    // The watchdog's own episode for the app already says it is down: not listed twice.
    if (ok('homestretch') && byId.homestretch.health !== 'healthy' && !(byId.watchdog.data?.open ?? []).some((e) => e.id === 'dep:homestretch-app')) add('homestretch', 'warn', byId.homestretch.health, `Home Stretch app: ${byId.homestretch.summary}`);
    for (const i of staged.values()) if (i.blockers.length && !listed.has(i.item)) add('stages', 'warn', 'blocked', `Work item ${i.item} (${i.group}) is blocked: ${i.blockers.map((b) => b.text).join('; ')}`, i.item);
    if (ok('rc') && byId.rc.health !== 'healthy') add('rc', 'warn', byId.rc.health, rcWarning(byId.rc.data));
    if (ok('backlog')) { const n = byId.backlog.data.tally.Must.blocked; if (n) add('backlog', 'warn', 'blocked', `${n} open Must item(s) say in their text that they are blocked, waiting or parked`); }
    const releaseTruth = releaseTruth0;
    const notOk = panels.filter((p) => p.status !== 'OK').length;
    const counts = Object.fromEntries(HEALTH.map((h) => [h, panels.filter((p) => p.health === h).length]));
    return { generatedAt: ctx.now(), tookMs: ctx.now() - started, host: os.hostname().toLowerCase(), overall: { notOk, panels: panels.length, health: counts, healthy: notOk === 0 && failures.every((f) => f.severity === 'warn') }, releaseTruth, panels, failures };
  };
}

export { SOURCES };
