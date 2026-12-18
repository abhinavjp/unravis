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

const MIN = 60_000;
const HOUR = 60 * MIN;
const here = path.dirname(fileURLToPath(import.meta.url));

// Freshness limit per source (ms), and why. The page prints these next to each panel.
export const LIMITS = {
  pipeline: { ms: 30 * MIN, why: 'the sweep rewrites status.json every 10 min' },
  conductor: { ms: 30 * MIN, why: 'the conductor pass runs every 10 min' },
  claims: { ms: 5 * MIN, why: 'read from git on each refresh (cached 30 s)' },
  processes: { ms: 2 * MIN, why: 'read from Windows on each refresh (cached 10 s)' },
  release: { ms: HEARTBEAT_STALE, why: 'a running release writes a sign of life at least every 10 min (the watchdog uses the same rule)' },
  watchdog: { ms: 25 * MIN, why: 'the watchdog task runs every 10 min' },
  tasks: { ms: 2 * MIN, why: 'read from Task Scheduler on each refresh (cached 30 s)' },
  prs: { ms: 3 * MIN, why: 'gh is called at most once a minute' },
  gate: { ms: 10 * MIN, why: 'a live fidelity gate logs progress at least every 10 min' },
  decisions: { ms: 5 * MIN, why: 'the rounds folder is read on each refresh' },
  resources: { ms: 2 * MIN, why: 'disk and memory are read on each refresh' },
};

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
  ctx.listProcesses = async () => {
    if (process.platform !== 'win32') throw new Error('the process list needs Windows');
    const script = `$ErrorActionPreference='Stop'; Get-CimInstance Win32_Process -Filter "Name='node.exe' OR Name='go.exe' OR Name='claude.exe' OR Name='unravis-ci.exe' OR Name='unravis.exe' OR Name='unravis-blackbox.exe' OR Name='git.exe' OR Name='pwsh.exe'" | ForEach-Object { [pscustomobject]@{ pid=$_.ProcessId; name=$_.Name; started=$(if($_.CreationDate){$_.CreationDate.ToUniversalTime().ToString('o')}else{$null}); cmd=$_.CommandLine; rss=[int64]$_.WorkingSetSize; cpuSeconds=[math]::Round(([int64]$_.KernelModeTime+[int64]$_.UserModeTime)/1e7,1) } } | ConvertTo-Json -Compress`;
    const out = (await ps(script)).trim();
    return asList(out);
  };
  ctx.listTasks = async () => {
    if (process.platform !== 'win32') throw new Error('Task Scheduler needs Windows');
    const script = `$ErrorActionPreference='Stop'; @(Get-ScheduledTask -TaskName 'Unravis-*' -ErrorAction SilentlyContinue | ForEach-Object { $i = $_ | Get-ScheduledTaskInfo; [pscustomobject]@{ name=$_.TaskName; state=[string]$_.State; lastRun=$(if($i.LastRunTime -and $i.LastRunTime.Year -gt 2000){$i.LastRunTime.ToUniversalTime().ToString('o')}else{$null}); lastResult=[int64]$i.LastTaskResult; nextRun=$(if($i.NextRunTime -and $i.NextRunTime.Year -gt 2000){$i.NextRunTime.ToUniversalTime().ToString('o')}else{$null}) } }) | ConvertTo-Json -Compress`;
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
    data: { worktrees: work.slice(0, 40), moreWorktrees: Math.max(0, work.length - 40), totalWorktrees: work.length, reservations, reservationsError },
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
  const rows = list.map((t) => ({ name: safe(t.name, 40), state: safe(t.state, 20), lastRun: ms(t.lastRun), lastResult: t.lastResult, nextRun: ms(t.nextRun) }));
  const dog = rows.find((t) => t.name === 'Unravis-FactoryWatchdog');
  const overdue = dog && dog.lastRun !== null && now - dog.lastRun > 35 * MIN;
  const failed = rows.filter((t) => t.lastRun !== null && t.lastResult !== 0 && t.lastResult !== 267009 && t.lastResult !== 267011);
  return {
    asOf: now, level: overdue || failed.length ? 'warn' : 'ok',
    summary: `${rows.length} Unravis-* tasks${overdue ? ', FactoryWatchdog OVERDUE (last run over 35 min ago)' : ''}${failed.length ? `, ${failed.length} with a non-zero last result` : ''}`,
    data: { rows },
  };
}); }

function release(ctx) {
  const dir = ctx.releaseData;
  const now = ctx.now();
  const file = path.join(dir, 'state.json');
  if (!fs.existsSync(file)) {
    return { asOf: now, level: 'idle', limitMs: Infinity, summary: 'no release in progress (no state.json in the release data folder)', data: { verdict: 'idle', dataDir: path.basename(path.dirname(dir)) + '/' + path.basename(dir) } };
  }
  const state = readJson(file);
  if (typeof state !== 'object' || state === null || Array.isArray(state)) throw new Error('release state.json is not an object');
  const status = safe(state.status, 30);
  const last = lastSignOfLife(dir, state);
  const staleMs = ctx.heartbeatStaleMs ?? HEARTBEAT_STALE;
  const held = ctx.lockHeld(path.join(dir, 'run.lock')) || ctx.lockHeld(path.join(dir, 'release.lock'));
  let holder = null;
  try {
    const info = readJson(path.join(dir, 'lock-info.json'));
    if (Number.isSafeInteger(info.pid)) holder = { pid: info.pid, started: ms(info.started), alive: ctx.pidAlive(info.pid) };
  } catch { /* no lock-info.json: a clean exit removes it */ }
  const running = status === 'running' || status === 'withdraw-pending';
  const age = now - last;
  let verdict; let level;
  if (running && age >= staleMs && !held && !(holder && holder.alive)) { verdict = 'INTERRUPTED'; level = 'bad'; }
  else if (running && age >= staleMs) { verdict = 'LOCKED, NO SIGN OF LIFE'; level = 'bad'; }
  else if (running) { verdict = 'running'; level = 'ok'; }
  else if (status === 'done') { verdict = 'done'; level = 'idle'; }
  else if (status === 'withdrawn') { verdict = 'withdrawn'; level = 'idle'; }
  else { verdict = `stopped (${status || 'no status'})`; level = 'bad'; }
  const never = !running;       // a finished or stopped release is a record, not a heartbeat: it does not age into STALE
  return {
    asOf: running ? last : (ms(state.updated) ?? last), level, limitMs: never ? Infinity : staleMs,
    summary: `${safe(state.version, 40) || 'no version'}: ${verdict}, last finished stage ${safe(state.stage, 20) || 'none'}${running ? `, last sign of life ${Math.round(age / MIN)} min ago` : ''}`,
    data: {
      version: safe(state.version, 40), stage: safe(state.stage, 20), status, verdict, reason: state.reason ? safe(state.reason, 160) : null,
      lockHeld: held, lockHolder: holder, lastSignOfLife: last, noAutoResume: fs.existsSync(path.join(dir, 'no-auto-resume')),
    },
  };
}

function watchdog(ctx) {
  const esc = readJson(path.join(ctx.factoryDir, 'escalation.json'));
  const asOf = ms(esc.generatedAt);
  if (asOf === null) throw new Error('escalation.json has no generatedAt');
  const open = (Array.isArray(esc.open) ? esc.open : []).map((e) => ({
    id: safe(e.id, 60), class: safe(e.class, 40), since: ms(e.since), escalations: e.escalations ?? 0, attempts: e.attempts ?? 0,
    action: safe(e.suggestedAction, 140), evidence: safe((e.evidence ?? [])[0], 160),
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

async function prs(ctx) {
  const now = ctx.now();
  const fields = 'number,title,headRefName,baseRefName,isDraft,updatedAt,statusCheckRollup';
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
    return { number: pr.number, title: safe(pr.title, 90), branch: safe(pr.headRefName, 60), base: safe(pr.baseRefName, 20), draft: !!pr.isDraft, updatedAt: ms(pr.updatedAt), tally, failing: checks.filter((c) => bucket(c) === 'fail').map((c) => safe(c.name, 40)).slice(0, 4), required };
  });
  const failing = rows.filter((r) => r.tally.fail).length;
  return {
    asOf: now, level: failing ? 'warn' : 'ok',
    summary: `${rows.length} open pull request(s), ${failing} with a failing check`,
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

function decisions(ctx) {
  const now = ctx.now();
  let names;
  try { names = fs.readdirSync(ctx.roundsDir); } catch (error) { throw new Error(`rounds folder cannot be read (${error.code ?? 'error'})`); }
  const set = new Set(names);
  const open = [];
  for (const name of names) {
    if (!name.endsWith('.json') || name.endsWith('.answers.json')) continue;
    const base = name.slice(0, -5);
    if (set.has(`${base}.answers.json`)) continue;
    let title = base; let count = null;
    try { const round = readJson(path.join(ctx.roundsDir, name)); title = safe(round.title ?? base, 100); count = Array.isArray(round.decisions) ? round.decisions.length : null; } catch { title = `${base} (unreadable)`; }
    const t = mtime(path.join(ctx.roundsDir, name));
    open.push({ round: safe(base, 60), title, questions: count, waitingDays: t ? Math.round(((now - t) / (24 * HOUR)) * 10) / 10 : null });
  }
  open.sort((a, b) => (b.waitingDays ?? 0) - (a.waitingDays ?? 0));
  return { asOf: now, level: open.length ? 'warn' : 'ok', summary: open.length ? `${open.length} round(s) waiting for an answer` : 'no round waits for an answer', data: { open } };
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

// ---- runner ----------------------------------------------------------------------------------------------------------------------
const SOURCES = [
  { id: 'pipeline', title: 'Work items by stage', source: 'LOCALAPPDATA/Unravis/factory/status.json (sweep)', fn: pipeline },
  { id: 'conductor', title: 'Conductor and liveness', source: 'factory/conductor.json, factory/liveness.json', fn: conductor },
  { id: 'claims', title: 'Active packets and claims', source: 'git worktree list, branch tips, origin/develop:docs/factory/reservations.json', fn: claims, ttl: 30_000 },
  { id: 'processes', title: 'Workers and processes', source: 'Windows process list (node, go, claude, unravis, unravis-ci)', fn: processes, ttl: 10_000 },
  { id: 'release', title: 'Release', source: 'release data folder: state.json, run.lock, release.lock, lock-info.json, logs', fn: release },
  { id: 'watchdog', title: 'Watchdog episodes and escalations', source: 'factory/escalation.json, factory/watchdog.json', fn: watchdog },
  { id: 'tasks', title: 'Scheduled tasks', source: 'Task Scheduler, Unravis-*', fn: tasks, ttl: 30_000 },
  { id: 'prs', title: 'Open pull requests and checks', source: 'gh pr list (cached 60 s)', fn: prs, ttl: 60_000 },
  { id: 'gate', title: 'Fidelity gate run', source: 'fidelity-gate.mjs process and its log', fn: gate },
  { id: 'decisions', title: 'Pending owner decisions', source: '~/.claude/decision-pipeline/rounds (no .answers.json)', fn: decisions },
  { id: 'resources', title: 'Resource use', source: 'disk free, memory, factory/resource/state.json', fn: resources },
];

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
    const base = { id: def.id, title: def.title, source: def.source, limitMs: limit?.ms ?? null, limitWhy: limit?.why ?? '', checkedAt: now };
    try {
      const result = await readSource(def);
      memo.set(def.id, result);
      const limitMs = result.limitMs ?? limit.ms;
      const age = now - result.asOf;
      const stale = age > limitMs;
      return { ...base, limitMs: Number.isFinite(limitMs) ? limitMs : null, status: stale ? 'STALE' : 'OK', asOf: result.asOf, ageMs: Math.max(0, age), level: stale ? 'bad' : result.level,
        summary: result.summary, reason: stale ? `source time is ${Math.round(age / MIN)} min old; limit is ${Math.round(limitMs / MIN)} min` : null, data: result.data };
    } catch (error) {
      if (def.id === 'processes') shared.raw = null;
      const reason = safe(error.message, 200);
      const last = memo.get(def.id);
      if (last) {
        return { ...base, status: 'STALE', asOf: last.asOf, ageMs: Math.max(0, now - last.asOf), level: 'bad', summary: `${last.summary} (OLD: ${reason})`, reason: `refresh failed: ${reason}; showing the last good read`, data: last.data };
      }
      return { ...base, status: 'UNAVAILABLE', asOf: null, ageMs: null, level: 'bad', summary: reason, reason, data: null };
    }
  }

  return async function collect() {
    const started = ctx.now();
    // The gate source needs the raw process list (for --out), which never reaches the panel data.
    const procPanel = await one(SOURCES.find((s) => s.id === 'processes'));
    const rest = await Promise.all(SOURCES.filter((s) => s.id !== 'processes').map((s) => one(s)));
    const byId = Object.fromEntries([procPanel, ...rest].map((p) => [p.id, p]));
    const panels = SOURCES.map((s) => byId[s.id]);
    const failures = [];
    for (const p of panels) {
      if (p.status !== 'OK') failures.push({ panel: p.id, severity: p.status === 'UNAVAILABLE' ? 'unavailable' : 'stale', text: `${p.title}: ${p.status}. ${p.reason ?? ''}` });
      else if (p.level === 'bad') failures.push({ panel: p.id, severity: 'bad', text: `${p.title}: ${p.summary}` });
    }
    const rel = byId.release; if (rel.data?.verdict === 'INTERRUPTED' && !failures.some((f) => f.panel === 'release')) failures.push({ panel: 'release', severity: 'bad', text: `Release: ${rel.summary}` });
    for (const e of byId.watchdog.data?.open ?? []) failures.push({ panel: 'watchdog', severity: 'warn', text: `Watchdog episode ${e.class} on ${e.id}: ${e.evidence}` });
    for (const b of byId.pipeline.data?.blocked ?? []) failures.push({ panel: 'pipeline', severity: 'warn', text: `Blocked work item ${b.item} (${b.blockers} blocker(s))` });
    for (const h of byId.conductor.data?.health ?? []) failures.push({ panel: 'conductor', severity: 'warn', text: `Conductor: ${h.reason}` });
    for (const r of byId.prs.data?.rows ?? []) if (r.tally.fail) failures.push({ panel: 'prs', severity: 'warn', text: `PR #${r.number} has failing check(s): ${r.failing.join(', ')}` });
    for (const t of (byId.tasks.data?.rows ?? [])) if (t.lastRun !== null && t.lastResult !== 0 && t.lastResult !== 267009 && t.lastResult !== 267011) failures.push({ panel: 'tasks', severity: 'warn', text: `Task ${t.name} last result ${t.lastResult}` });
    const notOk = panels.filter((p) => p.status !== 'OK').length;
    return { generatedAt: ctx.now(), tookMs: ctx.now() - started, host: os.hostname().toLowerCase(), overall: { notOk, panels: panels.length, healthy: notOk === 0 && failures.every((f) => f.severity === 'warn') }, panels, failures };
  };
}

export { SOURCES };
