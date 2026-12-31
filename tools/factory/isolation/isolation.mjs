// Worker isolation, owner side (BL-1238). Threat model and owner steps: docs/factory/WORKER-ISOLATION.md.
//
//   node tools/factory/isolation/isolation.mjs status [--json]   every check below, read-only
//   node tools/factory/isolation/isolation.mjs probe              queue the probe as the worker and wait for its result
//
// Unattended product work (replenish.mjs) starts only when isolationStatus().problem is null; any unknown is a problem (fail closed):
// 1. continuity.json names the isolation root, and <root>\runtime\worker.json (written by the elevated installer) is readable;
// 2. static checks the owner runs itself: the account exists, is enabled, is not an administrator; the task's principal is that
//    account with password logon and limited run level, running this runtime's launcher; every protected path has a deny entry for its SID;
// 3. the runtime copy of launcher.mjs and probe.mjs is byte for byte the reviewed code at HEAD;
// 4. a probe that ran as the worker within maxProbeAgeHours passed every check (worker-written: needed, not sufficient);
// 5. the CI agent running on this PC says it refuses factory branches (ci-agent.mjs): it would otherwise test the worker's code as the owner;
// 6. docs/factory/isolation-review.json, committed at HEAD, records an independent pass for exactly this tools/factory/isolation tree.
// Work crosses the boundary only as files: a bundle of origin/develop into the inbox, a bundle of the worker's commits out of the
// outbox. The owner's runner never runs git inside a worker-writable folder and never starts a worker command itself.
import crypto from 'node:crypto';
import fs from 'node:fs';
import { ciAgentProblem } from './ci-agent.mjs';
import { DASHBOARD_CHECK } from './probe.mjs';
import { readJsonBelow, readTail } from './safe-read.mjs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const TASK = { path: '\\Unravis\\', name: 'Unravis-Worker' };
export const RUNTIME_FILES = ['launcher.mjs', 'probe.mjs'];
export const REVIEW_FILE = 'docs/factory/isolation-review.json';
// The review covers the boundary and its enforcement points: the isolation code, replenishment, the conductor's wiring,
// the secret pattern (dispatch), the switches, jobs and packet store, the checks run as the worker, the merge tools that refuse factory
// branches, and the CI agent's rule that does the same, with the three places that ask it.
export const REVIEW_PATHS = ['tools/factory/isolation', 'tools/factory/conduct/replenish.mjs', 'tools/factory/conduct/cli-usage.mjs', 'tools/factory/conduct/conduct.mjs',
  'tools/factory/dispatch/dispatch.mjs', 'tools/factory/watchdog/lib/packets.mjs', 'tools/factory/watchdog/lib/jobs.mjs', 'tools/factory/lib/control.mjs',
  'tools/factory/watchdog/merge-when-green.mjs', 'tools/factory/merge/guard.mjs', 'tools/factory/merge/merge.mjs', 'tools/ci/prepush.sh',
  'internal/localci/factory_branch.go', 'internal/localci/prrun.go', 'internal/localci/runref.go', 'internal/localci/agent.go',
  'tools/factory/dashboard/server.mjs', 'tools/factory/dashboard/peer.mjs', 'tools/factory/dashboard/actions.mjs', 'tools/factory/dashboard/homestretch.mjs',
  'tools/factory/dashboard/Start-Dashboard.ps1', 'tools/factory/watchdog/lib/deps.mjs', 'tools/factory/sweep/hub-jobs.mjs', 'tools/factory/sweep/sweep.mjs',
  'tools/factory/observe/index.mjs', 'tools/factory/board/server.mjs', 'tools/factory/board/actions.mjs', 'tools/decisions/lib/serve.mjs',
  'internal/localci/docker.go', 'internal/localci/docker_pipe_windows.go', 'tools/ci/docker-owner.mjs', 'tools/ci/test-docker-owner.mjs', 'tools/ci/linux-tool-tests.mjs',
  'tools/factory/watchdog/Install-Watchdog.ps1', 'tools/factory/dashboard/test-peer.mjs'];
const HOUR = 3_600_000;

export function stateDirOf(env = process.env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  return path.resolve(env.WATCHDOG_STATE_DIR ?? path.join(local, 'Unravis', 'factory'));
}

/** continuity.json "isolation": { "root": "C:\\UnravisWorker", "maxProbeAgeHours": 24 }. Absent: null. */
export function readIsolation(stateDir) {
  let file;
  try { file = JSON.parse(fs.readFileSync(path.join(stateDir, 'continuity.json'), 'utf8')); } catch { return null; }
  const iso = file?.isolation;
  if (!iso || typeof iso.root !== 'string' || !path.isAbsolute(iso.root)) return null;
  const age = Number.isFinite(iso.maxProbeAgeHours) ? Math.min(72, Math.max(1, iso.maxProbeAgeHours)) : 24;
  return { root: path.resolve(iso.root), maxProbeAgeHours: age };
}

const readJson = (file) => { try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; } };
// Files the worker wrote are read only through safe-read.mjs (no links, bounded, regular files).
const outboxJson = (iso, file) => readJsonBelow(path.join(iso.root, 'outbox'), file);
const out = (r) => (r && r.status === 0 && !r.error && typeof r.stdout === 'string' ? r.stdout : null);

/** Windows' own tools by full path: a bare name is looked up in the current folder first, which could hold a planted copy. */
export const systemTool = (...parts) => path.win32.join(process.env.SystemRoot || 'C:\\Windows', 'System32', ...parts);

export function runCommand(command, args, cwd, input) {
  return spawnSync(command, args, { cwd, input, encoding: 'utf8', windowsHide: true, timeout: 60_000, maxBuffer: 8 * 1024 * 1024,
    env: { ...process.env, GH_PROMPT_DISABLED: '1', GIT_TERMINAL_PROMPT: '0' } });
}

// One PowerShell call, read-only. Paths and names arrive through the environment, never spliced into the script.
export const STATIC_PS = String.raw`$ErrorActionPreference='Stop'
$w = $env:UNRAVIS_WORKER | ConvertFrom-Json
$u = Get-LocalUser -Name $w.account
$sid = $u.SID.Value
$admin = @(Get-LocalGroupMember -SID 'S-1-5-32-544' | Where-Object { $_.SID.Value -eq $sid }).Count -gt 0
$t = Get-ScheduledTask -TaskPath $w.taskPath -TaskName $w.taskName
. $w.folders
$open = @(Get-OpenFolders "$env:SystemDrive\" @($w.root))
$tasks = @(Get-WorkerTasks $w.account $sid | Where-Object { $_.TaskPath -ne $w.taskPath -or $_.TaskName -ne $w.taskName } | ForEach-Object { $_.TaskPath + $_.TaskName })
$deny = foreach ($p in $w.denied) {
  if (-not (Test-Path -LiteralPath $p)) { [pscustomobject]@{ path = $p; present = $false; deny = $false; allow = $false }; continue }
  $rules = (Get-Acl -LiteralPath $p).Access | ForEach-Object {
    $id = try { $_.IdentityReference.Translate([Security.Principal.SecurityIdentifier]).Value } catch { '' }
    if ($id -eq $sid) { $_ } }
  [pscustomobject]@{ path = $p; present = $true
    deny = @($rules | Where-Object { $_.AccessControlType -eq 'Deny' -and ($_.FileSystemRights -band 0x1F01FF) -eq 0x1F01FF }).Count -gt 0
    allow = @($rules | Where-Object { $_.AccessControlType -eq 'Allow' }).Count -gt 0 } }
[pscustomobject]@{ sid = $sid; enabled = $u.Enabled; admin = $admin; principal = $t.Principal.UserId; logon = [string]$t.Principal.LogonType
  instances = [string]$t.Settings.MultipleInstances; runLevel = [string]$t.Principal.RunLevel; execute = @($t.Actions | ForEach-Object { $_.Execute }); arguments = @($t.Actions | ForEach-Object { $_.Arguments })
  open = $open; made = @(Get-WorkerMade "$env:SystemDrive\" $sid); createDeny = ((Test-CreateDeny "$env:SystemDrive\" $sid) -and (Test-CreateDeny $env:ProgramData $sid)); tasks = $tasks; paths = @($deny) } | ConvertTo-Json -Depth 4 -Compress`;

export function staticFacts(worker, script = STATIC_PS) {
  const env = JSON.stringify({ account: worker.account, taskPath: TASK.path, taskName: TASK.name, denied: worker.denied, root: worker.root,
    folders: fileURLToPath(new URL('./Prepare-WorkerFolders.ps1', import.meta.url)) });
  const r = spawnSync(systemTool('WindowsPowerShell', 'v1.0', 'powershell.exe'), ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-Command', script],
    { encoding: 'utf8', windowsHide: true, timeout: 60_000, env: { ...process.env, UNRAVIS_WORKER: env } });
  try { return JSON.parse(out(r)); } catch { return null; }
}

/** Pure: problems in the static facts (null facts = unknown = a problem). */
export function staticProblems(facts, worker, runtimeDir) {
  if (!facts) return ['account, task or deny entries could not be read'];
  const problems = [];
  if (!facts.sid || facts.sid !== worker.sid) problems.push('the worker account is missing or its SID differs from worker.json');
  if (facts.enabled !== true) problems.push('the worker account is disabled');
  if (facts.admin !== false) problems.push('the worker account is an administrator');
  const principal = String(facts.principal ?? '').split('\\').pop().toLowerCase();
  if (principal !== String(worker.account).toLowerCase()) problems.push('the worker task does not run as the worker account');
  if (facts.logon !== 'Password') problems.push('the worker task does not use password logon');
  if (facts.runLevel !== 'Limited') problems.push('the worker task runs elevated');
  if (facts.createDeny !== true) problems.push('the worker account may create folders at the top of the system drive or in ProgramData');
  for (const p of [].concat(facts.made ?? 'unknown')) problems.push(`the worker made ${p}, where other programs could pick it up`);
  for (const t of [].concat(facts.tasks ?? 'unknown')) problems.push(`another scheduled task runs as the worker: ${t}`);
  // The launcher ends every other program of the account before a job, so a second launcher beside it would end a job in progress.
  if (facts.instances !== 'Queue') problems.push('the worker task may run more than one launcher at a time');
  const exe = [].concat(facts.execute ?? []), args = [].concat(facts.arguments ?? []);
  // Exactly the launcher and nothing else: a further argument, or another file whose path merely contains this one, is refused.
  if (exe.length !== 1 || args.length !== 1 || path.resolve(exe[0] ?? '') !== path.resolve(worker.node)
    || args[0] !== `"${path.join(runtimeDir, 'launcher.mjs')}"`) problems.push('the worker task does not run the runtime launcher');
  const paths = [].concat(facts.paths ?? []);
  for (const target of worker.denied ?? []) {
    const p = paths.find((x) => x.path === target);
    if (!p) problems.push(`deny entry for ${target} unknown`);
    else if (p.present && (!p.deny || p.allow)) problems.push(`${target} has no full deny entry for the worker (or also an allow entry)`);
  }
  if (!(worker.denied ?? []).length) problems.push('worker.json lists no protected paths');
  // A folder made on the system drive after the install is open to the worker until the installer runs again.
  const covered = new Set((worker.denied ?? []).map((p) => path.win32.resolve(p).toLowerCase()));
  if (!Array.isArray(facts.open)) problems.push('open folders on the system drive could not be listed');
  else for (const p of facts.open) if (!covered.has(path.win32.resolve(p).toLowerCase())) problems.push(`${p} is open to the worker; run the installer again`);
  return problems;
}

/** The runtime files are the reviewed files at HEAD, byte for byte. */
export function runtimeProblems(runtimeDir, repo, run = runCommand) {
  const problems = [];
  for (const name of RUNTIME_FILES) {
    const want = out(run('git', ['rev-parse', `HEAD:tools/factory/isolation/${name}`], repo))?.trim();
    const have = out(run('git', ['hash-object', '--no-filters', path.join(runtimeDir, name)], repo))?.trim();
    if (!want || !have || want !== have) problems.push(`runtime ${name} differs from HEAD (reinstall the runtime)`);
  }
  return problems;
}

/**
 * Independent security review: committed at HEAD, its "hashes" map binding every REVIEW_PATHS entry to its object at HEAD
 * (git rev-parse HEAD:<path>). Never written by the factory.
 */
const sha256 = (file) => {
  const hash = crypto.createHash('sha256');
  const fd = fs.openSync(file, 'r');
  try { const buf = Buffer.alloc(1 << 20); for (let n; (n = fs.readSync(fd, buf)) > 0;) hash.update(buf.subarray(0, n)); } finally { fs.closeSync(fd); }
  return hash.digest('hex');
};

/** worker.json must name this root's own folders, and its Claude program must be the one the installer copied. */
export function programProblems(worker, root, hash = sha256) {
  const problems = [];
  const claude = path.join(root, 'runtime', 'bin', 'claude.exe');
  if (path.resolve(worker.home ?? '') !== path.join(root, 'home')) problems.push('worker.json names another home folder');
  if (path.resolve(worker.claude ?? '') !== claude) return [...problems, 'worker.json names another Claude program'];
  let have = null;
  try { have = hash(claude); } catch { /* unknown is a problem */ }
  if (!have || have !== String(worker.claudeSha256 ?? '').toLowerCase()) problems.push('the Claude program is not the one the installer copied (run the installer)');
  return problems;
}

export function reviewProblem(repo, run = runCommand) {
  let review;
  try { review = JSON.parse(out(run('git', ['show', `HEAD:${REVIEW_FILE}`], repo)) ?? ''); } catch { return `no committed ${REVIEW_FILE} (independent review needed)`; }
  if (review?.verdict !== 'pass' || review?.independent !== true || typeof review?.reviewer !== 'string' || !review.reviewer.trim()) {
    return `${REVIEW_FILE} does not record an independent pass`;
  }
  for (const p of REVIEW_PATHS) {
    const now = out(run('git', ['rev-parse', `HEAD:${p}`], repo))?.trim();
    if (!now || review.hashes?.[p] !== now) return `${REVIEW_FILE} reviewed another version of ${p}`;
  }
  // The files on disk are what runs. An edit hidden with assume-unchanged or skip-worktree is found by the listing's lower-case or S tag.
  const changed = out(run('git', ['status', '--porcelain', '--untracked-files=all', '--', ...REVIEW_PATHS], repo));
  const tags = out(run('git', ['ls-files', '-v', '--', ...REVIEW_PATHS], repo));
  if (changed === null || tags === null) return 'the reviewed files could not be compared with the committed ones';
  if (changed.trim() || /^(?:[a-z]|S) /mu.test(tags)) return 'the reviewed files on disk differ from the committed ones';
  return null;
}

export function probeProblem(probe, worker, now, maxAgeHours) {
  if (!probe) return 'no probe result (run: node tools/factory/isolation/isolation.mjs probe)';
  const at = Date.parse(probe.at ?? '');
  if (!Number.isFinite(at) || at > now + 5 * 60_000 || now - at > maxAgeHours * HOUR) return 'the probe result is missing a time or too old';
  if (probe.sid !== worker.sid) return 'the probe ran for another account';
  const checks = Array.isArray(probe.checks) ? probe.checks : [];
  const failed = checks.filter((c) => c?.ok !== true);
  if (probe.ok !== true || !checks.length || failed.length) return `the probe failed: ${failed.map((c) => c?.name).join('; ') || 'no checks'}`;
  for (const target of worker.denied ?? []) {
    if (!checks.some((c) => c.name === `cannot read ${target}`) || !checks.some((c) => c.name === `cannot write ${target}`)) return `the probe did not test ${target}`;
  }
  for (const file of worker.secretFiles ?? []) if (!checks.some((c) => c.name === `cannot read ${file}`)) return `the probe did not test ${file}`;
  for (const dir of worker.ownerExecDirs ?? []) if (!checks.some((c) => c.name === `cannot plant in ${dir}`)) return `the probe did not test ${dir}`;
  if (!checks.some((c) => c.name === DASHBOARD_CHECK)) return 'the probe did not test the owner\'s status page';
  if (!(worker.ownerExecDirs ?? []).length) return 'worker.json lists none of the owner\'s program folders';
  return null;
}

/**
 * Pure: `fsutil behavior query SymlinkEvaluation` prints four lines in a fixed order (local-to-local, local-to-remote, remote-to-local,
 * remote-to-remote), each ending ENABLED or DISABLED, e.g. "Local-to-remote symbolic link evaluation is: ENABLED". Returns
 * { l2l, l2r, r2l, r2r } as booleans (true = enabled), or null for anything else (garbled, localised, wrong count): unknown is a problem.
 */
export function parseSymlinkEvaluation(text) {
  const lines = String(text ?? '').split(/\r?\n/u).map((l) => l.trim()).filter(Boolean);
  const states = lines.map((l) => /:\s*(ENABLED|DISABLED)\s*$/u.exec(l)?.[1]);
  if (lines.length !== 4 || states.some((v) => !v)) return null;
  const names = ['l2l', 'l2r', 'r2l', 'r2r'], words = [/local-to-local/iu, /local-to-remote/iu, /remote-to-local/iu, /remote-to-remote/iu];
  if (lines.some((l, i) => !words[i].test(l))) return null;
  return Object.fromEntries(names.map((n, i) => [n, states[i] === 'ENABLED']));
}

/**
 * Required check: while Windows evaluates local links that point at remote paths, a link the worker plants in a folder the owner reads
 * (outbox) makes the owner's process connect to that host with the owner's credential. Disabled (L2R:0) closes that for every owner-side
 * read of worker files that remains (job records, effort times, the bundle copy: best-effort path checks cannot be made race-free).
 * Fix: the installer's -HardenLinks (admin). Unreadable is a problem too.
 */
export function linkProblem(run = runCommand) {
  let parsed = null;
  try { parsed = parseSymlinkEvaluation(out(run(systemTool('fsutil.exe'), ['behavior', 'query', 'SymlinkEvaluation'], process.cwd()))); } catch { /* unknown */ }
  if (!parsed) return 'local-to-remote symbolic link evaluation cannot be read (fsutil behavior query SymlinkEvaluation)';
  return parsed.l2r ? 'local-to-remote symbolic link evaluation is enabled (run the installer with -HardenLinks, elevated)' : null;
}

/** Informational only (never a problem, never changes a setting): the WebClient service, the other half of that network path. */
export function hardeningInfo(run = runCommand) {
  let web = 'unknown';
  try {
    const q = (out(run(systemTool('sc.exe'), ['query', 'WebClient'], process.cwd())) ?? '').replace(/\s+/gu, ' ');
    if (/RUNNING/u.test(q)) web = 'running'; else if (/STOPPED/u.test(q)) web = 'stopped'; else if (/1060/u.test(q)) web = 'not installed';
  } catch { /* informational */ }
  return [`WebClient service: ${web} (left alone: it may serve other things)`];
}

/**
 * Every check; problem is the first one or null. Seams: run (git), facts (static facts reader).
 * Returns { problem, problems, iso, worker }.
 */
export function isolationStatus({ stateDir, repo, now = Date.now(), run = runCommand, facts = staticFacts, ciAgent = ciAgentProblem, programs = programProblems } = {}) {
  const iso = readIsolation(stateDir);
  if (!iso) return { problem: 'worker isolation is not configured (continuity.json "isolation")', problems: [], iso: null, worker: null };
  const runtimeDir = path.join(iso.root, 'runtime');
  const worker = readJson(path.join(runtimeDir, 'worker.json'));
  if (!worker || path.resolve(worker.root ?? '') !== iso.root || !worker.sid || !worker.account) {
    return { problem: 'runtime\\worker.json is missing or names another root (run the installer)', problems: [], iso, worker: null };
  }
  const problems = [
    ...staticProblems(facts(worker, run), worker, runtimeDir),
    ...runtimeProblems(runtimeDir, repo, run),
    ...programs(worker, iso.root),
  ];
  // The links first: while they are open a planted one would be followed as the owner, so nothing in the outbox is read.
  const links = linkProblem(run);
  if (links) problems.push(links);
  const probe = links ? null : probeProblem(outboxJson(iso, path.join(iso.root, 'outbox', 'probe.json')), worker, now, iso.maxProbeAgeHours);
  if (probe) problems.push(probe);
  const agent = ciAgent({ now });
  if (agent) problems.push(agent);
  const review = reviewProblem(repo, run);
  if (review) problems.push(review);
  return { problem: problems[0] ?? null, problems, iso, worker, info: hardeningInfo(run) };
}

/** Queue a request for the worker and wake its task. Requests are owner-written; the worker can read, not change, them. */
export function submit(iso, request, { run = runCommand } = {}) {
  const inbox = path.join(iso.root, 'inbox');
  const file = path.join(inbox, `${request.jobId}.json`);
  const temp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temp, `${JSON.stringify(request, null, 2)}\n`, { flag: 'wx' });
  fs.renameSync(temp, file);
  // The task also repeats every five minutes, so a missed wake only delays the job.
  const woke = run(systemTool('schtasks.exe'), ['/Run', '/TN', `${TASK.path}${TASK.name}`], iso.root);
  return { jobId: request.jobId, woke: woke?.status === 0 };
}

/** A worker job as the owner sees it: missing | running | stale | done. Worker-written: data, never a pid to act on. */
export function jobState(iso, jobId, now = Date.now(), { staleMs = 120_000, startGraceMs = 15 * 60_000 } = {}) {
  const dir = path.join(iso.root, 'outbox', 'jobs', jobId);
  const done = outboxJson(iso, path.join(dir, 'done.json'));
  if (done) return { state: 'done', done };
  const job = outboxJson(iso, path.join(dir, 'job.json'));
  if (!job) {
    let queued = null;
    try { queued = fs.statSync(path.join(iso.root, 'inbox', `${jobId}.json`)).mtimeMs; } catch { /* none */ }
    return { state: queued !== null && now - queued > startGraceMs ? 'stale' : queued === null ? 'missing' : 'queued' };
  }
  const beat = Date.parse(outboxJson(iso, path.join(dir, 'heartbeat.json'))?.at ?? job.startedAt ?? '');
  return { state: Number.isFinite(beat) && now - beat <= staleMs ? 'running' : 'stale' };
}

export const outboxFile = (iso, jobId, name) => path.join(iso.root, 'outbox', 'jobs', jobId, name);
export const inboxFile = (iso, name) => path.join(iso.root, 'inbox', name);

/** Queue a probe. Its answer is read from the worker's outbox as the owner, so not while a link planted there could be followed. */
export function startProbe(iso, { links = linkProblem, send = submit, now = Date.now() } = {}) {
  const problem = links();
  if (problem) return { problem };
  const jobId = `probe.${now}`;
  return { jobId, woke: send(iso, { jobId, kind: 'probe' }).woke };
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const [command = 'status', ...rest] = process.argv.slice(2);
  const repo = process.cwd();
  const stateDir = stateDirOf();
  if (command === 'probe') {
    const iso = readIsolation(stateDir);
    if (!iso) { console.error('worker isolation is not configured'); process.exit(2); }
    const { problem, jobId, woke } = startProbe(iso);
    if (problem) { console.error(`probe not started: ${problem}`); process.exit(2); }
    console.log(woke ? `queued ${jobId}` : `queued ${jobId}; the task did not wake (it repeats every 5 minutes)`);
    for (let i = 0; i < 120; i++) {
      const s = jobState(iso, jobId);
      if (s.state === 'done') { console.log(readTail(path.join(iso.root, 'outbox'), outboxFile(iso, jobId, 'log.txt')) ?? ''); process.exit(s.done.status === 'passed' ? 0 : 1); }
      await new Promise((r) => setTimeout(r, 5000));
    }
    console.error('the probe did not finish in 10 minutes'); process.exit(1);
  } else if (command === 'status') {
    const s = isolationStatus({ stateDir, repo });
    if (rest.includes('--json')) console.log(JSON.stringify({ problem: s.problem, problems: s.problems, info: s.info }, null, 2));
    else console.log(s.problem ? `NOT ISOLATED: unattended product work stays off\n- ${[s.problem, ...s.problems.slice(1)].join('\n- ')}` : 'isolated: every check passed');
    for (const line of s.info ?? []) console.log(`info: ${line}`);
    process.exitCode = s.problem ? 1 : 0;
  } else { console.error('Usage: isolation.mjs status [--json] | probe'); process.exitCode = 2; }
}
