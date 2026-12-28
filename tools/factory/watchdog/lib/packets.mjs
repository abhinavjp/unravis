// Work packets (BL-1212): a machine-readable list of ordered steps per work item, advanced by the scheduled watchdog pass one step
// at a time. No AI keeps this going: a step that needs judgment asks for it (a request file and an escalation row) and waits.
//
// <state>/packets/<id>/packet.json   the plan (written once by `packet.mjs add`):
//   { schema: 1, id, title, cwd, inputs: [paths], steps: [{ name, needs: machine|ai|owner, command: [exe, ...args],
//     check: { exitCode: 0, files: [paths] }, maxAttempts, timeoutMinutes, requires: [dependency names], prompt }] }
//   optional: lane (product|enablement, product first), step.resume (ai steps: one Claude session per step, resumed after an
//   interruption; see docs/factory/DURABLE-DEVELOPMENT.md)
//   refusal recovery (docs/factory/DURABLE-DEVELOPMENT.md, "Failure taxonomy"): a machine step with mutates:true may declare refusalExitCodes, the
//   exits its command guarantees happen BEFORE any repository change (Promote-Develop.ps1 documents them). Such an exit is a clean
//   refusal, not an unknown outcome: the packet (which must declare supersede: { group, maxConsecutive }) is marked superseded
//   so the scheduler freezes a fresh one, at most maxConsecutive times in a row for the same refusal, then one escalation to a person.
//   Every other end (timeout, killed, crash, any other code) keeps failOrHold: escalated, retry only with the owner's confirmation. One
//   exception: a release's own promote step, whose result is read back from GitHub before anything else happens (promote-recovery.mjs).
// <state>/packets/<id>/progress.json what happened (written only by the pass, under a lock, atomically).
//
// Rules: a step runs only as a durable job (lib/jobs.mjs) with a fresh id per attempt, so it never runs twice at once. A step's
// evidence is bound to the packet's revision and input hash; a result from another revision or other inputs is refused and the step
// runs again (a later step whose earlier evidence went stale is reopened too). Failures retry with the watchdog's 5/15/45 minute
// backoff up to maxAttempts, then escalate with the reason. A usage limit or sign-in failure is an external blocker: it waits for the
// reset (no attempt used, at most MAX_EXTERNAL waits) instead of retrying in a loop.
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { createHash } from 'node:crypto';
import { execFileSync, spawnSync } from 'node:child_process';
import { ATTEMPT_DELAYS, withWatchdogLock } from './episodes.mjs';

// A packet's lock is held for one advance (milliseconds, or a few seconds while a job is launched). A pass or a completion event that
// finds it busy waits for it instead of skipping: a skipped completion event would leave the next step unstarted until the next pulse,
// and a skipped pass reports nothing for that packet. A holder that died leaves a stale lock, which withWatchdogLock clears.
export const PACKET_LOCK_WAIT_MS = 30_000;
async function withPacketLock(file, run, waitMs = PACKET_LOCK_WAIT_MS) {
  const until = Date.now() + waitMs;
  for (;;) {
    const result = await withWatchdogLock(file, async () => ({ value: await run() }));
    if (result !== null) return result.value;
    if (Date.now() >= until) return null;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
}
import {
  binding as bindingOf, finishStale, jobPids, jobStatus, logTail, processStarts, readJson, startJob, writeAtomic,
} from './jobs.mjs';
import { probeDependencies } from './deps.mjs';

// The merge step merge-when-green.mjs registers asks GitHub to merge and writes nothing here but its log, so a full drive does not hold it.
// Only that exact command, for the pull request and commit in the packet's marker. This prevents mistakes, not misuse: whoever can write a
// packet can already run any command of theirs through a poll.
function isGithubMerge(packet, step) {
  const { pr, head } = packet?.mergeWhenGreen ?? {};
  if (!Number.isSafeInteger(pr) || !/^[0-9a-f]{40}$/u.test(head ?? '') || step.needs !== 'machine' || step.poll) return false;
  const only = ['node', 'merge-when-green.mjs', 'merge', '--pr', String(pr), '--head', head];
  return Array.isArray(step.command) && step.command.length === only.length && only.every((part, i) => step.command[i] === part);
}

// Every other step that starts a command or an AI worker also waits for storage capacity, without using an attempt.
const requiredBy = (packet, step) => [...(step.requires ?? []),
  ...(step.needs === 'owner' || (step.poll && !step.command) || isGithubMerge(packet, step) ? [] : ['storage-capacity'])];
import { isReleasePromote, openPromoteRecovery, recoverPromote } from './promote-recovery.mjs';

export const PACKET_ID = /^[a-z0-9][a-z0-9-]{0,60}$/u;
const STEP_NAME = /^[a-z0-9][a-z0-9-]{0,40}$/u;
const NEEDS = new Set(['machine', 'ai', 'owner']);
export const MAX_EXTERNAL = 6;
export const MAX_REOPENS = 3;
// A resumable AI step (needs: ai, resume: true) whose worker was interrupted is continued in the same Claude session, at most this often.
export const MAX_RESUMES = 2;
export const LANES = new Set(['product', 'enablement']);

/** Running headless AI steps in every packet but `except`, read from the progress files. */
function runningAi(packetsDir, except) {
  let used = 0;
  for (const id of listPackets(packetsDir)) {
    if (id === except) continue;
    const packet = readJson(path.join(packetsDir, id, 'packet.json'));
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    for (const step of packet?.steps ?? []) if (step.needs === 'ai' && progress?.steps?.[step.name]?.status === 'running') used++;
  }
  return used;
}
// Current tooling for a frozen packet (docs/factory/RECOVERY-AUDIT-2026-12-22.md F3). A packet's cwd is a frozen work tree, so a node script
// named relative to it is the FROZEN commit's copy: a repair merged after the freeze never reached it. A packet that declares
// tooling: 'runtime' still has the frozen tree as cwd (the content, and what the evidence binding reads), but its node scripts under
// tools/release/ are run from the factory runtime checkout: <state dir>/runtime (the watchdog keeps it current), found from the state dir
// every pass already works in. It is NOT derived from where this file sits: the scheduled tasks run an installed copy of this file whose
// location says nothing about the runtime. Only that one folder and only .mjs files; the script name is checked against the same rules as
// before, the runtime must hold it, and nothing else about the command changes. Callers may pass runtimeRoot (tests, a manual run).
export const runtimeRootFor = (packetsDir) => path.join(path.dirname(path.resolve(packetsDir)), 'runtime');
const RUNTIME_SCRIPT = /^tools\/release\/[A-Za-z0-9._-]+\.mjs$/u;
export function runtimeCommand(packet, command, root) {
  if (packet?.tooling !== 'runtime' || command?.[0] !== 'node') return { command };
  const script = String(command[1] ?? '').replaceAll('\\', '/');
  if (!RUNTIME_SCRIPT.test(script)) return { error: `tooling: runtime allows only tools/release/<name>.mjs scripts, not ${JSON.stringify(command[1])}` };
  const file = path.join(root, ...script.split('/'));
  if (!fs.existsSync(file)) return { error: `the factory runtime has no ${script} (${root}); the runtime checkout must be current` };
  return { command: [command[0], file, ...command.slice(2)] };
}

const UNKNOWN_RESET_MS = 60 * 60_000;
const HOUR = 60 * 60_000;

// What a packet may run (packets run unattended, later, from files): no shell, no inline code. node with a script file inside the
// packet's folder; git with an allow-listed subcommand and no option that runs another program; gh pr/run read and merge
// subcommands. Anything else is refused when the packet is added and again on every pass. (The repository's own git hooks still run
// on commit or merge: they are the repository's code, like the node scripts.)
export const ALLOWED_EXES = new Set(['node', 'git', 'gh']);
const GIT_SUBCOMMANDS = new Set(['add', 'commit', 'merge', 'pull', 'fetch', 'push', 'status', 'diff', 'log', 'rev-parse', 'show', 'switch', 'checkout', 'tag']);
const GIT_REFUSED_ARG = /^(?:-c$|--config|--exec|--upload-pack|--receive-pack|--git-dir|--work-tree|--template|-u$)|ext::|^!/u;
const GH_SUBCOMMANDS = new Set(['pr checks', 'pr merge', 'pr view', 'pr status', 'run view', 'run watch', 'run list']);
export function commandProblem(command, cwd, { exes = ALLOWED_EXES } = {}) {
  if (!Array.isArray(command) || !command.length || command.some((part) => typeof part !== 'string')) return 'must be a non-empty string array';
  const exe = command[0] === process.execPath ? 'node' : command[0];
  if (!exes.has(exe)) return `runs ${JSON.stringify(command[0])}; only ${[...exes].join(', ')} by name are allowed`;
  if (exe === 'node') {
    const script = command[1] ?? '';
    if (!script || script.startsWith('-')) return 'node must run a script file (no -e, -p or other flags first)';
    const root = path.resolve(cwd);
    const file = path.resolve(root, script);
    const rel = path.relative(root, file);
    // Drive-relative (D:x.mjs), rooted (\\x.mjs) and absolute paths are refused, not only ones that climb with ..
    if (/^[a-z]:|^[\\/]/iu.test(script) || path.isAbsolute(script) || !rel || rel.startsWith('..') || path.isAbsolute(rel) || !/\.(?:mjs|cjs|js)$/u.test(file)) {
      return `node script ${JSON.stringify(script)} must be a .mjs, .cjs or .js file given relative to the packet folder`;
    }
  }
  if (exe === 'git') {
    if (!GIT_SUBCOMMANDS.has(command[1])) return `git ${JSON.stringify(command[1] ?? '')} is not allowed; allowed: ${[...GIT_SUBCOMMANDS].join(', ')} (no options before the subcommand)`;
    const bad = command.slice(2).find((arg) => GIT_REFUSED_ARG.test(arg));
    if (bad) return `git option ${JSON.stringify(bad)} is not allowed (it can run another program or change the configuration)`;
  }
  if (exe === 'gh' && !GH_SUBCOMMANDS.has(`${command[1]} ${command[2]}`)) {
    return `gh ${JSON.stringify(`${command[1] ?? ''} ${command[2] ?? ''}`)} is not allowed; allowed: ${[...GH_SUBCOMMANDS].join(', ')}`;
  }
  return null;
}

// The headless AI worker (continuity.json ai.command): claude with a fixed set of options, or a node script in the packet folder (a
// stand-in for tests). The configuration must name -p, one --permission-mode that is not bypassPermissions and --allowedTools from
// the list below; every other option is refused (--dangerously-skip-permissions, --add-dir, --settings, --mcp-config, --resume, ...).
// The runner adds its own deny list after it (deny rules win over any allow rule in the user's or the project's settings), no MCP
// servers, the session, and the prompt as one final argument. Nothing in a packet changes any of this.
// (claude 2.1.292 accepts acceptEdits, auto, bypassPermissions, manual, dontAsk, plan; auto and bypassPermissions are refused.)
export const AI_PERMISSION_MODES = new Set(['acceptEdits', 'dontAsk', 'manual', 'plan']);
const AI_TOOLS = new Set(['Read', 'Edit', 'Write', 'MultiEdit', 'Glob', 'Grep', 'NotebookEdit', 'TodoWrite']);
// Bash rules: read-only git, add and commit; the repository's tests; sleep. No push, merge, tag, release or gh.
const AI_BASH = /^Bash\((?:git (?:status|diff|log|show|add|commit|rev-parse)|npm test|npm run [\w:.-]+|go (?:test|vet|build)|sleep)(?: [^()*:;&|`$<>]*)?(?::\*)?\)$/u;
const AI_BASH_REFUSED = /push|merge|\btag\b|release|publish|rebase|reset|config|\s-c\b/iu;
export const AI_DENIED_TOOLS = ['Bash(git push:*)', 'Bash(git merge:*)', 'Bash(git tag:*)', 'Bash(git rebase:*)', 'Bash(git reset:*)',
  'Bash(git config:*)', 'Bash(git -c:*)', 'Bash(git -C:*)', 'Bash(gh:*)', 'Bash(npm publish:*)', 'Edit(.claude/**)', 'Write(.claude/**)', 'WebFetch', 'WebSearch'];
const AI_FLAG_ALIASES = { '-p': '--print', '--allowed-tools': '--allowedTools' };
const AI_FLAGS = {
  '--print': { kind: 'bool' },
  '--verbose': { kind: 'bool' },
  '--output-format': { kind: 'one', check: (v) => (['text', 'json', 'stream-json'].includes(v) ? null : `output format ${JSON.stringify(v)} is not allowed`) },
  '--model': { kind: 'one', check: (v) => (/^[A-Za-z0-9][\w.[\]-]{0,60}$/u.test(v) ? null : `model ${JSON.stringify(v)} is not a model name`) },
  '--max-turns': { kind: 'one', check: (v) => (/^[1-9]\d{0,2}$/u.test(v) ? null : '--max-turns must be 1 to 999') },
  '--permission-mode': { kind: 'one', check: (v) => (AI_PERMISSION_MODES.has(v) ? null : `permission mode ${JSON.stringify(v)} is not allowed; allowed: ${[...AI_PERMISSION_MODES].join(', ')}`) },
  '--allowedTools': { kind: 'many', check: aiToolsProblem },
};
function aiToolsProblem(values) {
  for (const value of values) {
    const entries = value.match(/[A-Za-z_]+(?:\([^()]*\))?/gu) ?? [];
    if (!entries.length || value.replace(/[A-Za-z_]+(?:\([^()]*\))?/gu, '').replace(/[\s,]/gu, '') !== '') return `allowed tool ${JSON.stringify(value)} cannot be read`;
    for (const entry of entries) {
      if (AI_TOOLS.has(entry)) continue;
      if (AI_BASH.test(entry) && !AI_BASH_REFUSED.test(entry)) continue;
      return `allowed tool ${JSON.stringify(entry)} is not allowed; allowed: ${[...AI_TOOLS].join(', ')} and Bash rules for git status/diff/log/show/add/commit, npm test, go test, sleep`;
    }
  }
  return null;
}
export function aiCommandProblem(command, cwd) {
  if (!Array.isArray(command) || !command.length || command.some((part) => typeof part !== 'string')) return 'must be a non-empty string array';
  if (command[0] !== 'claude') {
    const problem = commandProblem(command, cwd, { exes: new Set(['node']) });
    return problem ?? (command.length > 2 ? 'a node AI command is the script only, with no arguments' : null);
  }
  const seen = new Map();
  for (let i = 1; i < command.length; i++) {
    let token = command[i];
    let inline = null;
    const eq = token.indexOf('=');
    if (token.startsWith('--') && eq > 2) { inline = token.slice(eq + 1); token = token.slice(0, eq); }
    const flag = AI_FLAG_ALIASES[token] ?? token;
    const spec = Object.hasOwn(AI_FLAGS, flag) ? AI_FLAGS[flag] : null;
    if (!spec) return `claude option ${JSON.stringify(command[i])} is not allowed; allowed: -p, ${Object.keys(AI_FLAGS).filter((f) => f !== '--print').join(', ')}`;
    if (seen.has(flag)) return `claude option ${flag} is given twice`;
    const values = [];
    if (spec.kind === 'bool') {
      if (inline !== null) return `claude option ${flag} takes no value`;
    } else if (spec.kind === 'one') {
      const value = inline ?? command[++i];
      if (value === undefined || value.startsWith('-')) return `claude option ${flag} needs a value`;
      values.push(value);
    } else {
      if (inline !== null) values.push(inline);
      while (i + 1 < command.length && !command[i + 1].startsWith('-')) values.push(command[++i]);
      if (!values.length) return `claude option ${flag} needs a value`;
    }
    const problem = spec.check?.(spec.kind === 'one' ? values[0] : values);
    if (problem) return problem;
    seen.set(flag, values);
  }
  if (!seen.has('--print')) return 'the claude command must run headless (-p)';
  if (!seen.has('--permission-mode')) return 'the claude command must name --permission-mode (default, acceptEdits or plan)';
  if (!seen.has('--allowedTools')) return 'the claude command must name --allowedTools';
  return null;
}

// A worker edits files and runs commands in its folder: only the top folder of a git repository or worktree that lies inside one of
// the owner's allowed roots (continuity.json ai.allowedRoots, absolute; none = no AI worker). Links are resolved before comparing.
export function gitTopLevel(dir) {
  try {
    return execFileSync('git', ['-C', dir, 'rev-parse', '--show-toplevel'], { encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'], timeout: 10_000 }).trim();
  } catch { return null; }
}
export function workerCwdProblem(cwd, roots, { gitTop = gitTopLevel } = {}) {
  if (!Array.isArray(roots) || !roots.length || roots.some((root) => typeof root !== 'string' || !path.isAbsolute(root))) {
    return 'not configured: continuity.json ai.allowedRoots (absolute folders) must name where workers may run';
  }
  const real = (p) => { try { return fs.realpathSync.native(p); } catch { return null; } };
  const same = (p) => (process.platform === 'win32' ? p.toLowerCase() : p);
  const dir = typeof cwd === 'string' ? real(cwd) : null;
  if (!dir) return `worker folder ${JSON.stringify(cwd)} does not exist`;
  const inside = roots.some((root) => {
    const r = real(root);
    if (!r) return false;
    const rel = path.relative(same(r), same(dir));
    return rel !== '' && !rel.startsWith('..') && !path.isAbsolute(rel);
  });
  if (!inside) return `worker folder ${dir} is not inside an allowed root (${roots.join(', ')})`;
  const top = gitTop(dir);
  const topReal = top ? real(top) : null;
  if (!topReal || same(topReal) !== same(dir)) return `worker folder ${dir} is not the top folder of a git repository or worktree`;
  return null;
}

// Variables an AI worker keeps; everything else (GH_TOKEN, GITHUB_TOKEN, cloud keys, ...) is left out.
export const AI_ENV_KEEP = ['PATH', 'PATHEXT', 'SYSTEMROOT', 'WINDIR', 'COMSPEC', 'TEMP', 'TMP', 'HOME', 'USERPROFILE', 'APPDATA',
  'LOCALAPPDATA', 'HOMEDRIVE', 'HOMEPATH', 'USERNAME', 'LANG', 'CLAUDE_CONFIG_DIR'];

export function validatePacket(packet) {
  const errors = [];
  if (packet?.schema !== 1) errors.push('schema must be 1');
  if (!PACKET_ID.test(packet?.id ?? '')) errors.push('id must be lowercase letters, digits and hyphens');
  if (typeof packet?.cwd !== 'string' || !path.isAbsolute(packet.cwd)) errors.push('cwd must be an absolute path');
  if (packet?.inputs !== undefined && (!Array.isArray(packet.inputs) || packet.inputs.some((i) => typeof i !== 'string' || path.isAbsolute(i) || i.split(/[\\/]/u).includes('..')))) {
    errors.push('inputs must be relative paths inside cwd');
  }
  if (!Array.isArray(packet?.steps) || !packet.steps.length) errors.push('steps must be a non-empty list');
  if (packet?.lane !== undefined && !LANES.has(packet.lane)) errors.push('lane must be product or enablement');
  if (packet?.tooling !== undefined && packet.tooling !== 'runtime') errors.push("tooling must be 'runtime' when given");
  if (packet?.supersede !== undefined) {
    const sp = packet.supersede;
    if (!sp || typeof sp !== 'object' || !/^[a-z0-9-]{1,40}$/u.test(sp.group ?? '') || !(Number.isSafeInteger(sp.maxConsecutive) && sp.maxConsecutive >= 1 && sp.maxConsecutive <= 10)) {
      errors.push('supersede must be { group: lowercase letters, digits, hyphens; maxConsecutive: 1 to 10 }');
    }
  }
  const names = new Set();
  for (const [index, step] of (packet?.steps ?? []).entries()) {
    const at = `steps[${index}]`;
    if (!STEP_NAME.test(step?.name ?? '')) errors.push(`${at}.name invalid`);
    if (names.has(step?.name)) errors.push(`${at}.name repeated`);
    names.add(step?.name);
    if (!NEEDS.has(step?.needs)) errors.push(`${at}.needs must be machine, ai or owner`);
    const isCommand = (value) => Array.isArray(value) && value.length && value.every((p) => typeof p === 'string');
    if (step?.needs === 'machine' && !isCommand(step.command) && !isCommand(step.poll?.command)) {
      errors.push(`${at}.command (or poll.command) must be a non-empty string array`);
    }
    for (const [field, command] of [['command', step?.command], ['poll.command', step?.poll?.command]]) {
      if (command === undefined || typeof packet?.cwd !== 'string') continue;
      const problem = commandProblem(command, packet.cwd);
      if (problem) errors.push(`${at}.${field} ${problem}`);
    }
    if (step?.mutates !== undefined && typeof step.mutates !== 'boolean') errors.push(`${at}.mutates must be true or false`);
    if (step?.refusalExitCodes !== undefined && (!Array.isArray(step.refusalExitCodes) || !step.refusalExitCodes.length || step.refusalExitCodes.length > 8
        || !step.refusalExitCodes.every((c) => Number.isSafeInteger(c) && c >= 1 && c <= 255) || step.needs !== 'machine'
        || (step.check?.exitCode ?? 0) !== 0)) {
      errors.push(`${at}.refusalExitCodes must be 1 to 8 exit codes (1-255), on a machine step`);
    }
    if (step?.refusalExitCodes !== undefined && !packet?.supersede) errors.push(`${at}.refusalExitCodes needs the packet's supersede: { group, maxConsecutive }`);
    if (step?.resume !== undefined && (step.resume !== true || step.needs !== 'ai' || step.mutates)) errors.push(`${at}.resume may only be true, on an ai step that is not mutates`);
    if (packet?.tooling === 'runtime' && step?.needs === 'machine' && step.command !== undefined && step.command[0] === 'node' && !RUNTIME_SCRIPT.test(String(step.command[1] ?? '').replaceAll('\\', '/'))) {
      errors.push(`${at}.command: with tooling 'runtime' a node step runs tools/release/<name>.mjs`);
    }
    if (step?.poll !== undefined && (step.needs !== 'machine' || !isCommand(step.poll?.command) ||
        (step.poll.pendingExitCodes !== undefined && (!Array.isArray(step.poll.pendingExitCodes) || !step.poll.pendingExitCodes.every(Number.isSafeInteger))))) {
      errors.push(`${at}.poll needs a command and integer pendingExitCodes, on a machine step`);
    }
    if (step?.needs !== 'machine' && typeof step?.prompt !== 'string') errors.push(`${at}.prompt is required for ${step?.needs} steps`);
    if (step?.maxAttempts !== undefined && !(Number.isSafeInteger(step.maxAttempts) && step.maxAttempts >= 1 && step.maxAttempts <= 5)) {
      errors.push(`${at}.maxAttempts must be 1 to 5`);
    }
    if (step?.requires !== undefined && (!Array.isArray(step.requires) || step.requires.some((r) => typeof r !== 'string'))) errors.push(`${at}.requires must be strings`);
  }
  return errors;
}

// Usage-limit and sign-in failures of an AI command, from the tail of its log.
export function classifyLimit(text, now) {
  if (!text) return null;
  if (/usage.?limit|rate.?limit|quota (?:exceeded|reached)|\b429\b|limit reached|out of (?:extra )?usage/iu.test(text)) {
    let resetAt = null;
    const epoch = /limit reached\|(\d{10})\b/iu.exec(text) ?? /resets?(?:At|_at)?["']?\s*[:=]\s*(\d{10})\b/iu.exec(text);
    const isoMatch = /reset[^\n]{0,40}?(\d{4}-\d\d-\d\dT\d\d:\d\d(?::\d\d(?:\.\d+)?)?(?:Z|[+-]\d\d:\d\d))/iu.exec(text);
    const rel = /(?:try again|resets?) in (\d+)\s*(minute|min|hour|hr)s?/iu.exec(text);
    if (epoch) resetAt = Number(epoch[1]) * 1000;
    else if (isoMatch) resetAt = Date.parse(isoMatch[1]);
    else if (rel) resetAt = now + Number(rel[1]) * (/^h/iu.test(rel[2]) ? HOUR : 60_000);
    return { kind: 'usage-limit', resetAt: Number.isFinite(resetAt) ? resetAt : null };
  }
  if (/\b401\b|unauthori[sz]ed|invalid (?:api )?key|not (?:logged|signed) in|please (?:log|sign) in|authentication (?:failed|required|error)/iu.test(text)) {
    return { kind: 'auth' };
  }
  return null;
}

// Claude's stream-json output reports the rate-limit window on every run ("rate_limit_event", "rateLimitType", "resetsAt") even
// when nothing is limited: only plain text lines and the final result line are read for limits and sign-in failures.
export function aiOutcomeText(text) {
  return String(text ?? '').split(/\r?\n/u).filter((line) => !line.trimStart().startsWith('{') || /"type"\s*:\s*"result"/u.test(line)).join('\n');
}

const REFUSAL_TAIL = 600;
/** Last REFUSAL_TAIL characters of a job log as one line of plain text: escapes and control characters removed, spaces collapsed. */
export function refusalTail(text) {
  const plain = String(text ?? '').replace(/\u001b\[[0-9;?]*[ -/]*[@-~]/gu, '').replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]+/gu, ' ').replace(/\s+/gu, ' ').trim();
  return plain.slice(-REFUSAL_TAIL);
}
/** Same refusal for the same reason: step, exit code and the tail with digits and long hex ids (commit ids, run ids, times) removed. */
export function refusalFingerprint(step, exitCode, tail) {
  const stable = String(tail).toLowerCase().replace(/[0-9a-f]{7,40}/gu, '#').replace(/\d+/gu, '#').replace(/\s+/gu, ' ').slice(-300);
  return createHash('sha256').update(`${step}\n${exitCode}\n${stable}`).digest('hex').slice(0, 16);
}
/** Superseded packets of one group, newest first, counted back from now until a packet that completed or was superseded for another reason. */
export function refusalStreak(packetsDir, group, fingerprint, exceptId) {
  const events = [];
  for (const id of listPackets(packetsDir)) {
    if (id === exceptId) continue;
    const packet = readJson(path.join(packetsDir, id, 'packet.json'));
    if (packet?.supersede?.group !== group) continue;
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    if (progress?.superseded?.closedAt) continue; // Closed afterwards by the follow-up (closePacket): it says nothing about refusals.
    if (progress?.supersededAt) events.push({ at: Date.parse(progress.supersededAt) || 0, superseded: true, fingerprint: progress.superseded?.fingerprint });
    else if (progress?.completedAt) events.push({ at: Date.parse(progress.completedAt) || 0, superseded: false });
  }
  events.sort((a, b) => b.at - a.at);
  let any = 0; let same = 0; let sameOpen = true;
  for (const e of events) {
    if (!e.superseded) break;
    any++;
    if (sameOpen && e.fingerprint === fingerprint) same++; else sameOpen = false;
  }
  return { same, any };
}

/**
 * The newer registration that replaced a merge packet, or null. Registering needs the pull request's current head, so an older packet
 * of the same pull request waits for a commit that is no longer there. A packet whose merge was ever started is left alone: what that
 * did is for a person to read.
 */
function newerMerge(packetsDir, packet, progress) {
  const { pr, head } = packet.mergeWhenGreen ?? {};
  if (!pr || progress.completedAt || progress.steps.merge?.runs || progress.steps.merge?.jobId) return null;
  // An unreadable record may hide a merge that was started.
  const own = path.join(packetsDir, packet.id, 'progress.json');
  if (fs.existsSync(own) && !readJson(own)) return null;
  const addedAt = (id) => { try { return fs.statSync(path.join(packetsDir, id, 'packet.json')).mtimeMs; } catch { return 0; } };
  const mine = addedAt(packet.id);
  return listPackets(packetsDir).find((id) => {
    const other = id === packet.id ? null : readJson(path.join(packetsDir, id, 'packet.json'));
    return other?.mergeWhenGreen?.pr === pr && other.mergeWhenGreen.head !== head && addedAt(id) > mine && !validatePacket(other).length
      && !fs.existsSync(path.join(packetsDir, id, 'stop')) && !readJson(path.join(packetsDir, id, 'progress.json'))?.supersededAt;
  }) ?? null;
}

const freshStep = () => ({ status: 'pending', attempts: 0, runs: 0, externalWaits: 0, jobId: null, nextAttemptAt: 0, reason: null, evidence: null });

function readProgress(dir, packet) {
  const progress = readJson(path.join(dir, 'progress.json'));
  const valid = progress?.schema === 1 && progress.id === packet.id && progress.steps && typeof progress.steps === 'object';
  const steps = {};
  for (const step of packet.steps) steps[step.name] = valid && progress.steps[step.name] ? progress.steps[step.name] : freshStep();
  return { schema: 1, id: packet.id, steps, history: valid && Array.isArray(progress.history) ? progress.history : [],
    ...(valid && typeof progress.completedAt === 'string' ? { completedAt: progress.completedAt } : {}),
    ...(valid && typeof progress.supersededAt === 'string' && progress.superseded ? { supersededAt: progress.supersededAt, superseded: progress.superseded } : {}) };
}

function writeProgress(dir, progress) {
  progress.history = progress.history.slice(-100);
  writeAtomic(path.join(dir, 'progress.json'), progress);
}

export function listPackets(packetsDir) {
  try { return fs.readdirSync(packetsDir).filter((name) => PACKET_ID.test(name)); } catch { return []; }
}

/** Job records of running packet steps, so the caller can look their pids up in its one process lookup. */
export function packetJobPids(packetsDir, jobsDir) {
  const records = [];
  for (const id of listPackets(packetsDir)) {
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    for (const step of Object.values(progress?.steps ?? {})) {
      if (step?.status === 'running' && step.jobId) records.push(readJson(path.join(jobsDir, step.jobId, 'job.json')));
    }
  }
  return jobPids(records);
}

export const resumePrompt = (packet, step, dir) => [
  `Factory packet "${packet.id}" (${packet.title ?? packet.id}) is waiting at step "${step.name}" (needs ${step.needs}).`,
  step.prompt,
  `Work in ${packet.cwd}. When the step is done, record it with:`,
  `  node tools/factory/watchdog/packet.mjs complete ${packet.id} ${step.name} --note "<what you did>"`,
  `The scheduled watchdog pass then runs the remaining steps by itself. Packet folder: ${dir}`,
].join('\n');

// Headless worker prompts. The worker's exit (code and check files) is the completion: it does not run packet.mjs itself.
export const workerPrompt = (packet, step) => [
  `Factory packet "${packet.id}" (${packet.title ?? packet.id}), step "${step.name}". Work only in ${packet.cwd}.`,
  step.prompt,
  'The factory runner records the result when you finish; do not run packet.mjs. Exit when the step is done.',
].join('\n');
export const continuePrompt = (packet, step, interruption) => [
  `You were interrupted (${interruption?.reason ?? 'the worker stopped'}) while working on factory packet "${packet.id}", step "${step.name}".`,
  'Before redoing anything, look at the current state of the files and the transcript above: keep what is already done, and finish',
  'only what is left. Do not repeat a change that is already there. Exit when the step is done.',
].join('\n');

// One Claude session per resumable step: a stable id derived from packet and step, so every runner (pulse, watchdog, a person) that
// resumes it names the same conversation and none starts a second one. It is recorded in progress.json before the first launch.
export function stepSessionId(packetId, stepName) {
  const h = createHash('sha256').update(`factory-packet:${packetId}:${stepName}`).digest('hex');
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-4${h.slice(13, 16)}-${((parseInt(h[16], 16) & 3) | 8).toString(16)}${h.slice(17, 20)}-${h.slice(20, 32)}`;
}
// Where Claude Code keeps the transcript of a session started in cwd (checked on 2.1.292: every character other than a letter or
// digit becomes "-"). The transcript is the worker's checkpoint: if it exists the step is resumed, otherwise started.
export function transcriptPath(cwd, sessionId, env = process.env) {
  const home = env.CLAUDE_CONFIG_DIR || path.join(os.homedir(), '.claude');
  return path.join(home, 'projects', path.resolve(cwd).replace(/[^A-Za-z0-9]/gu, '-'), `${sessionId}.jsonl`);
}

/**
 * One pass over every packet. Options:
 *   act (false = report only, writes nothing), now, starts (pid -> start ms map or null when the process lookup failed),
 *   deps ({ name: { ok, reason } }), ai ({ command: [exe, ...args] } or null: the headless AI command; off by default),
 *   delays (retry backoff, default the watchdog's 5/15/45 minutes), staleMs, startGraceMs, launch (job launcher, tests).
 * Returns { rows, actions }: rows are escalation rows for the watchdog's episodes; actions say what ran.
 */
export async function advancePackets({ packetsDir, jobsDir, now, act = false, starts = null, deps = {}, ai = null,
  delays = ATTEMPT_DELAYS, staleMs, startGraceMs, launch, kill, only = null, alive, poll, transcriptExists,
  bootAt = Date.now() - os.uptime() * 1000, runtimeRoot = null, promote = {}, lockWaitMs } = {}) {
  const rows = [];
  const actions = [];
  let skipped = false;
  runtimeRoot ??= runtimeRootFor(packetsDir);
  // A release goes first, then product packets: they claim the AI worker slots before engineering-enablement ones. Then by id.
  const rankOf = (id) => { const p = readJson(path.join(packetsDir, id, 'packet.json')); return p?.rcCadence ? 0 : (p?.lane ?? 'product') === 'product' ? 1 : 2; };
  const ids = listPackets(packetsDir).map((id) => ({ id, rank: rankOf(id) }))
    .sort((a, b) => a.rank - b.rank || a.id.localeCompare(b.id)).map((entry) => entry.id);
  // AI worker slots: a headless AI step starts only while fewer than ai.maxConcurrent (default 1) run, across all packets.
  const slots = { max: Number.isSafeInteger(ai?.maxConcurrent) && ai.maxConcurrent > 0 ? ai.maxConcurrent : 1, used: 0 };
  for (const id of ids) {
    const packet = readJson(path.join(packetsDir, id, 'packet.json'));
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    for (const step of packet?.steps ?? []) if (step.needs === 'ai' && progress?.steps?.[step.name]?.status === 'running') slots.used++;
  }
  for (const id of ids) {
    if (only && id !== only) continue;
    const dir = path.join(packetsDir, id);
    // The owner's stop: nothing is started, retried or restarted for this packet until the file is removed. A step running at the
    // stop is marked with its job: if that worker is gone when the stop is lifted, it was stopped on purpose and is not resumed.
    if (fs.existsSync(path.join(dir, 'stop'))) {
      if (act) await markOwnerStop(packetsDir, id);
      actions.push({ packet: id, result: 'stopped by the owner (stop file); nothing started' });
      continue;
    }
    const packet = readJson(path.join(dir, 'packet.json'));
    const errors = validatePacket(packet);
    if (errors.length || packet.id !== id) {
      rows.push(row(id, 'packet-escalated', `packet.json is invalid: ${errors[0] ?? 'id does not match its folder'}`, 'fix or remove the packet folder', dir));
      continue;
    }
    const run = async () => {
      const progress = readProgress(dir, packet);
      const newer = newerMerge(packetsDir, packet, progress);
      if (newer) {
        const reason = `replaced by ${newer}: the pull request has a newer commit, reviewed and registered on its own`;
        progress.supersededAt = new Date(now).toISOString();
        progress.completedAt = progress.supersededAt; // see refuse(): also finished for a reader that does not know supersededAt
        progress.superseded = { by: 'factory', step: 'green', reason };
        progress.history.push({ at: progress.supersededAt, step: 'green', text: reason });
      }
      const out = await advanceOne({ packet, dir, progress, jobsDir, now, act, starts, deps, ai, delays, staleMs, startGraceMs, launch, kill, alive, poll, slots, transcriptExists, bootAt, runtimeRoot, promote });
      if (act) writeProgress(dir, progress);
      rows.push(...out.rows);
      actions.push(...out.actions);
    };
    // The lock makes a second pass (a manual run during the scheduled one) skip this packet rather than start the step twice.
    if (act) { if ((await withPacketLock(path.join(dir, 'progress.json'), async () => { await run(); return true; }, lockWaitMs)) === null) { skipped = true; actions.push({ packet: id, result: 'skipped: another pass held the lock for 30 s' }); } }
    else await run();
  }
  return { rows, actions, skipped };
}

/**
 * Closes a packet whose question was answered elsewhere: its pull request is merged, or a newer release is out. Only a packet that stands
 * still is closed (an escalated step or a stop file), never one with a running step, and closing starts nothing. `supersededAt` is when the
 * packet last did something, not now: refusalStreak counts superseded packets newest first, and tidying up an old one is not a new refusal.
 * Returns 'closed', or why it was left alone.
 */
export async function closePacket(packetsDir, id, reason, { now = Date.now(), lockWaitMs = PACKET_LOCK_WAIT_MS } = {}) {
  const dir = path.join(packetsDir, id);
  const packet = readJson(path.join(dir, 'packet.json'));
  if (!PACKET_ID.test(id) || packet?.id !== id || validatePacket(packet).length) return 'its record cannot be read';
  const result = await withPacketLock(path.join(dir, 'progress.json'), async () => {
    const raw = readJson(path.join(dir, 'progress.json'));
    if (raw?.schema !== 1 || raw.id !== id || !raw.steps) return 'its record cannot be read'; // it may hide a step that runs
    const progress = readProgress(dir, packet);
    if (progress.completedAt || progress.supersededAt) return 'it is finished';
    const states = Object.values(progress.steps).map((s) => s.status);
    if (states.includes('running')) return 'a step is running';
    if (!states.includes('escalated') && !fs.existsSync(path.join(dir, 'stop'))) return 'it is still going on';
    const last = Math.max(0, ...progress.history.map((h) => Date.parse(h.at) || 0));
    const step = packet.steps.find((s) => progress.steps[s.name].status !== 'done')?.name ?? null;
    progress.supersededAt = new Date(Math.min(last || now, now)).toISOString();
    progress.completedAt = progress.supersededAt; // see refuse(): also finished for a reader that does not know supersededAt
    progress.superseded = { by: 'factory', step, reason, closedAt: new Date(now).toISOString() };
    progress.history.push({ at: new Date(now).toISOString(), step, text: `closed: ${reason}` });
    writeProgress(dir, progress);
    return 'closed';
  }, lockWaitMs);
  return result ?? 'another pass is working on it';
}

/** Marks the running steps of a stopped packet with their job (packet.mjs stop, and every pass while the stop file is there). */
export async function markOwnerStop(packetsDir, id) {
  return withPacketLock(path.join(packetsDir, id, 'progress.json'), async () => markOwnerStopLocked(path.join(packetsDir, id)));
}
function markOwnerStopLocked(dir) {
  const packet = readJson(path.join(dir, 'packet.json'));
  if (validatePacket(packet).length) return;
  const progress = readProgress(dir, packet);
  let changed = false;
  for (const s of Object.values(progress.steps)) {
    if (s.status === 'running' && s.jobId && s.ownerStopJob !== s.jobId) { s.ownerStopJob = s.jobId; changed = true; }
  }
  if (changed) writeProgress(dir, progress);
}

function row(packetId, classification, reason, suggestedAction, dir, extra = {}) {
  return {
    id: `packet:${packetId}${extra.step ? ':' + extra.step : ''}`, kind: 'packet', subject: { id: packetId, step: extra.step ?? null, dir },
    class: classification, reason, evidence: [reason, ...(extra.evidence ?? [])], suggestedAction, openAfter: 1,
  };
}

async function advanceOne({ packet, dir, progress, jobsDir, now, act, starts, deps, ai, delays, staleMs, startGraceMs, launch, kill, alive, poll = runPoll,
  slots = { max: Infinity, used: 0 }, transcriptExists = (file) => fs.existsSync(file), bootAt = 0, runtimeRoot, promote = {} }) {
  const rows = [];
  const actions = [];
  // A completed packet is final: a later commit in its folder must never run its merge or release step again.
  // A superseded packet is final too: its refusal changed nothing, and a newer packet carries the work. Nothing runs here again.
  if (progress.supersededAt) return { rows, actions: [{ packet: packet.id, result: `superseded (${progress.superseded?.exitCode === undefined ? progress.superseded?.reason : `${progress.superseded.step ?? 'step'} refused`})` }] };
  if (progress.completedAt) return { rows, actions: [{ packet: packet.id, result: 'complete' }] };
  const current = bindingOf({ cwd: packet.cwd, inputs: packet.inputs ?? [] });
  const note = (step, text) => progress.history.push({ at: new Date(now).toISOString(), step, text });
  const sameBinding = (evidence) => evidence && evidence.revision === current.revision && evidence.inputHash === current.inputHash;
  const reopenFrom = (index, why) => {
    for (const later of packet.steps.slice(index)) {
      const s = progress.steps[later.name];
      // runs survives: job ids are never reused, so an old record can never be mistaken for the new run.
      if (s.status === 'done' || s.status === 'escalated') { Object.assign(s, freshStep(), { runs: s.runs ?? 0, reopens: s.reopens ?? 0 }); s.reason = why; }
    }
    delete progress.completedAt;
  };

  // An interruption (the worker died, a restart) is not the step's fault: the first retry is immediate, later ones back off.
  const fail = (step, s, reason, interrupted = false) => {
    const max = step.maxAttempts ?? (step.needs === 'ai' ? 1 : 2);
    const wait = interrupted ? [0, ...delays] : delays;
    if (s.attempts >= max) {
      s.status = 'escalated';
      s.reason = `step ${step.name} failed ${s.attempts} time(s); last: ${reason}`;
    } else {
      s.status = 'retry-wait';
      s.nextAttemptAt = now + wait[Math.min(s.attempts - 1, wait.length - 1)];
      s.reason = `attempt ${s.attempts} failed: ${reason}; next try after ${new Date(s.nextAttemptAt).toISOString()}`;
    }
    note(step.name, s.reason);
  };

  // A step that changes the repository (commit, merge, pull, release) is not repeated by the factory: if it did not finish cleanly,
  // what it already did is unknown, so a person looks first.
  const failOrHold = (step, s, reason, interrupted = false) => {
    if (!step.mutates) { fail(step, s, reason, interrupted); return; }
    s.status = 'escalated';
    s.reason = `${step.name} changes the repository and did not finish cleanly (${reason}); it is not run again by itself. Check what it did, then packet.mjs retry ${packet.id} ${step.name}`;
    note(step.name, s.reason);
  };

  // A clean refusal: the step ended with an exit code its command guarantees is raised before any repository change (see
  // refusalExitCodes). Nothing was changed, so the packet is not left for a person: it is superseded and the scheduler freezes a new one.
  // At most supersede.maxConsecutive in a row for the same refusal (and twice that for any refusals), then one escalation. The
  // tail is untrusted output: control characters removed, fixed length, stored as data and never run or followed.
  // `why` ({ kind, reason }): the promote recovery read on GitHub that this release cannot go on (its build is red, or it is too old).
  const refuse = (step, s, done, why = null) => {
    const tail = refusalTail(logTail(jobsDir, s.jobId));
    const fingerprint = why ? refusalFingerprint(step.name, why.kind, '') : refusalFingerprint(step.name, done.exitCode, tail);
    const what = why ? `cannot go on (${why.reason})` : `refused (exit ${done.exitCode}) before changing anything`;
    const group = packet.supersede.group;
    const limit = packet.supersede.maxConsecutive;
    const streak = refusalStreak(path.dirname(dir), group, fingerprint, packet.id);
    const sha = packet.rcCadence?.sha ?? null;
    s.refusal = { exitCode: done.exitCode, tail, fingerprint, jobId: s.jobId };
    if (streak.same + 1 >= limit || streak.any + 1 >= limit * 2) {
      s.status = 'escalated';
      s.reason = why ? `${step.name} ${what}; ${streak.same + 1} release(s) in a row ended for this reason and the factory supersedes at most ${limit - 1}. A person looks. Output tail (untrusted text): ${tail}`
        : `${step.name} was refused ${streak.same + 1} time(s) in a row for the same reason (exit ${done.exitCode}); the factory supersedes at most ${limit - 1}. Nothing was changed in the repository by the refusals. A person looks. Output tail (untrusted text): ${tail}`;
      note(step.name, s.reason);
      return;
    }
    s.status = 'refused';
    s.reason = `${step.name} ${what}; superseded. Output tail (untrusted text): ${tail}`;
    progress.supersededAt = new Date(now).toISOString();
    // Also finished for a reader that does not know supersededAt (an old installed Invoke-RcSlot.ps1 skips completed packets, so it cannot answer
    // 'busy' for this one forever); everything that does know it checks supersededAt first and shows 'superseded', never 'complete'.
    progress.completedAt = progress.supersededAt;
    progress.superseded = { by: 'factory', step: step.name, exitCode: done.exitCode, reason: why ? `${step.name} ${what}` : `${step.name} exit ${done.exitCode} is a declared pre-change refusal`, tail, fingerprint, sha, group, consecutive: streak.same + 1 };
    note(step.name, `superseded by factory: ${why ? `${step.name} ${what}` : `${step.name} exit ${done.exitCode} (declared refusal, no repository change)`}; old sha ${sha ?? 'unknown'}; tail: ${tail}`);
    actions.push({ packet: packet.id, step: step.name, result: `superseded: ${step.name} ${why ? what : `refused (exit ${done.exitCode})`}; a newer packet can be frozen` });
  };

  // A step whose product is a new revision: a repository-changing step, or a resumable AI step (it edits the work folder).
  const produces = (step) => step.mutates === true || step.resume === true;
  // Once a step that changes the repository has started, the steps before it are sealed: their evidence was valid for the revision
  // they ran on, and the new revision is that step's own product, not a reason to run them again.
  let sealedThrough = -1;
  // A finished repository-changing step is itself sealed too: it is never reopened and run again.
  packet.steps.forEach((step, index) => {
    const state = progress.steps[step.name];
    if (produces(step) && state.status === 'done') sealedThrough = index;
    else if (produces(step) && (state.runs ?? 0) > 0) sealedThrough = index - 1;
  });

  // An interrupted resumable AI step is continued in its own session (the transcript records what already ran, so this is not a
  // blind repeat of an unknown change), without using an attempt; at most MAX_RESUMES times, then a person looks.
  // A worker that is gone is resumed only when the cause is known not to be a person: the watchdog stopped a hung worker, the
  // supervisor never started, or the PC restarted after the worker started. A kill by hand (Task Manager, taskkill) looks the same
  // as a crash, so such a stop is resumed only when the owner opted in (continuity.json ai.resumeOnInterruption: true). A step whose
  // packet the owner stopped while it ran is never continued by itself.
  const interrupted = (step, s, reason, jobId, how = {}) => {
    if (s.ownerStopJob && s.ownerStopJob === jobId) {
      s.status = 'escalated';
      s.reason = `${step.name} was stopped by the owner (packet stop while ${jobId} ran); not continued by itself. To continue: packet.mjs retry ${packet.id} ${step.name}`;
      note(step.name, s.reason);
      return;
    }
    const explained = how.cause === 'heartbeat' || how.cause === 'never-started' || how.rebooted === true;
    // Every AI step (resumable or retried): a person's kill is not undone by the runner. Machine steps keep their bounded retry.
    if (step.needs === 'ai' && !explained && ai?.resumeOnInterruption !== true) {
      s.status = 'escalated';
      s.reason = `worker of ${jobId} stopped without a detectable cause (${reason}); a crash and a deliberate stop look the same, so it is not resumed by itself. Look at it, then packet.mjs retry ${packet.id} ${step.name} (or set ai.resumeOnInterruption in continuity.json)`;
      s.lastInterruption = { jobId, at: new Date(now).toISOString(), reason, cause: how.cause ?? 'unknown', resumed: false };
      note(step.name, s.reason);
      return;
    }
    if (!step.resume) { failOrHold(step, s, reason, true); return; }
    s.resumes = (s.resumes ?? 0) + 1;
    s.attempts = Math.max(0, s.attempts - 1);
    s.lastInterruption = { jobId, at: new Date(now).toISOString(), reason };
    s.recoveries = [...(s.recoveries ?? []), { jobId, interruptedAt: s.lastInterruption.at, reason, resumedBy: null }].slice(-10);
    if (s.resumes > MAX_RESUMES) {
      s.status = 'escalated';
      s.reason = `worker interrupted ${s.resumes} times (last: ${reason}); not resumed again by itself. Look at ${jobId}, then packet.mjs retry ${packet.id} ${step.name}`;
    } else {
      s.status = 'pending';
      s.nextAttemptAt = now;
      s.reason = `interrupted (${reason}); resuming session ${s.sessionId} (resume ${s.resumes} of ${MAX_RESUMES})`;
    }
    note(step.name, s.reason);
  };

  const external = (step, s, reason, resumeAt) => {
    s.attempts = Math.max(0, s.attempts - 1); // an external blocker is not the step's failure
    s.externalWaits++;
    if (s.externalWaits > MAX_EXTERNAL) {
      s.status = 'escalated';
      s.reason = `external blocker persisted through ${MAX_EXTERNAL} waits: ${reason}`;
    } else {
      s.status = 'blocked-external';
      s.nextAttemptAt = resumeAt;
      s.reason = `${reason}; resumes after ${new Date(resumeAt).toISOString()}`;
    }
    note(step.name, s.reason);
  };

  for (const [index, step] of packet.steps.entries()) {
    const s = progress.steps[step.name];
    if (s.status === 'done') {
      if (index <= sealedThrough || sameBinding(s.evidence)) continue;
      const why = `evidence of ${step.name} is stale: recorded for ${s.evidence?.revision ?? 'unknown'} / ${s.evidence?.inputHash?.slice(0, 12) ?? '-'}, now ${current.revision} / ${current.inputHash.slice(0, 12)}`;
      note(step.name, why);
      reopenFrom(index, why);
      // Inputs that keep changing (a later step writing an earlier step's inputs) must not loop: three reopens, then a person.
      s.reopens = (s.reopens ?? 0) + 1;
      if (s.reopens > MAX_REOPENS) {
        s.status = 'escalated';
        s.reason = `inputs keep changing: ${step.name} was reopened ${s.reopens - 1} times; last: ${why}`;
        note(step.name, s.reason);
      }
    }

    // A finished or stopped AI worker frees its slot for this pass (the slot count was read when the pass began).
    const heldSlot = step.needs === 'ai' && s.status === 'running';
    const releaseSlot = () => { if (heldSlot && s.status !== 'running') slots.used = Math.max(0, slots.used - 1); };
    if (s.status === 'running') {
      const status = jobStatus(jobsDir, s.jobId, now, { staleMs, startGraceMs, ...(alive ? { alive } : {}) });
      if (status.state === 'starting' || status.state === 'running') {
        delete s.suspect;
        actions.push({ packet: packet.id, step: step.name, result: `running ${s.jobId}` });
        return { rows, actions };
      }
      if (status.state === 'missing') {
        // The pass stopped between recording the attempt and launching it: that attempt never ran.
        s.status = 'pending';
        s.reason = `job ${s.jobId} was never created; starting again`;
        note(step.name, s.reason);
      } else if (status.state === 'stale') {
        // A supervisor that is still there but whose heartbeat is late (the PC slept, the clock jumped) is confirmed on a later pass:
        // only a heartbeat that has not moved for two of its intervals since this pass first saw it counts.
        if (status.cause === 'heartbeat') {
          const confirmMs = 2 * (status.record?.heartbeatMs ?? 10_000);
          if (!(s.suspect && s.suspect.beatAt === status.heartbeatAt && now - s.suspect.seenAt >= confirmMs)) {
            if (!(s.suspect && s.suspect.beatAt === status.heartbeatAt)) s.suspect = { beatAt: status.heartbeatAt, seenAt: now };
            actions.push({ packet: packet.id, step: step.name, result: `heartbeat of ${s.jobId} is late; confirming before acting` });
            return { rows, actions };
          }
        }
        if (starts === null) {
          rows.push(row(packet.id, 'packet-blocked', `cannot tell whether ${s.jobId} still runs (process lookup failed)`, 'nothing to do; the next pass looks again', dir, { step: step.name }));
          return { rows, actions };
        }
        const startedAt = Date.parse(status.record?.supervisorStartedAt ?? status.record?.createdAt ?? '');
        const how = { cause: status.cause ?? 'never-started', rebooted: Number.isFinite(startedAt) && Number.isFinite(bootAt) && bootAt > startedAt };
        const killed = act ? finishStale(jobsDir, s.jobId, status, starts, { ...(kill ? { kill } : {}), now, extra: how }) : [];
        actions.push({ packet: packet.id, step: step.name, result: `${act ? 'stopped' : 'would stop'} ${s.jobId}: ${status.reason}` });
        delete s.suspect;
        // One writer per session: a worker process that is still there and could not be stopped blocks the resume.
        const child = status.record?.childPid;
        const childStart = starts.get(child);
        if (act && step.resume && Number.isFinite(childStart) && Math.abs(childStart - Date.parse(status.record?.childStartedAt ?? '')) <= 15_000 && !killed.includes(child)) {
          s.status = 'escalated';
          s.reason = `worker ${child} of ${s.jobId} is still running and could not be stopped; not resumed (it would be a second writer to session ${s.sessionId})`;
          note(step.name, s.reason);
        } else interrupted(step, s, status.reason, s.jobId, how);
      } else {
        const done = status.done;
        // The owner stopped the packet while this ran: whatever ended it (often only the worker was killed and the supervisor
        // recorded a failure), it is not retried or resumed by itself.
        if (s.ownerStopJob === s.jobId && done.status !== 'passed') interrupted(step, s, done.error ?? `ended ${done.status}`, s.jobId, { cause: done.cause, rebooted: done.rebooted });
        // A step that changes the repository is bound to the revision it produced, not the one it started on.
        else if (!produces(step) && (done.revision !== current.revision || done.inputHash !== current.inputHash)) {
          // Counted as an attempt: a step that changes its own inputs is retried a bounded number of times, then escalated.
          fail(step, s, `refused the result of ${s.jobId}: inputs changed while it ran (it ran on ${done.revision ?? 'unknown'} / ${String(done.inputHash).slice(0, 12)}, the packet is now at ${current.revision} / ${current.inputHash.slice(0, 12)})`, true);
        } else {
          const want = step.check?.exitCode ?? 0;
          const missing = (step.check?.files ?? []).filter((file) => !fs.existsSync(path.resolve(packet.cwd, file)));
          if (done.status !== 'killed' && done.status !== 'timeout' && done.exitCode === want && !missing.length) {
            s.status = 'done';
            s.reason = null;
            s.evidence = produces(step)
              ? { jobId: s.jobId, startedOn: done.revision, revision: current.revision, inputHash: current.inputHash, exitCode: done.exitCode, finishedAt: done.finishedAt, produced: true }
              : { jobId: s.jobId, revision: done.revision, inputHash: done.inputHash, exitCode: done.exitCode, finishedAt: done.finishedAt };
            note(step.name, `passed (${s.jobId}, exit ${done.exitCode})`);
            actions.push({ packet: packet.id, step: step.name, result: `completed ${s.jobId}` });
            releaseSlot();
            continue;
          }
          // Only an AI command's output is read for usage limits and sign-in failures: a failing test that prints 401 is a failure.
          const limit = step.needs === 'ai' ? classifyLimit(aiOutcomeText(logTail(jobsDir, s.jobId)), now) : null;
          const reason = done.status === 'timeout' ? `timed out after ${step.timeoutMinutes} minute(s)`
            : done.status === 'killed' ? done.error ?? 'killed'
              : missing.length ? `completion check failed: ${missing.join(', ')} missing` : `exit code ${done.exitCode} (wanted ${want})`;
          // A step that changes nothing (a gates step) is retried first: a declared refusal supersedes the packet only on its LAST attempt, so a transient
          // "the check could not run" (exit 7 also means that) gets the same bounded 5/15/45 minute retries as any other failure.
          if (done.status === 'failed' && step.needs === 'machine' && Array.isArray(step.refusalExitCodes) && step.refusalExitCodes.includes(done.exitCode) && !missing.length
              && (step.mutates || s.attempts >= (step.maxAttempts ?? 2))) {
            // A promote that ran before may already have merged: what GitHub says decides, not this run's refusal alone.
            if ((s.runs ?? 0) > 1 && isReleasePromote(packet, step)) {
              s.reason = `${step.name} refused (exit ${done.exitCode}) on run ${s.runs}`;
              openPromoteRecovery(step, s, { now, delays, note, refused: true });
            } else refuse(step, s, done);
          } else if (done.status === 'killed' && (step.resume || step.needs === 'ai')) interrupted(step, s, reason, s.jobId, { cause: done.cause, rebooted: done.rebooted });
          else if (limit?.kind === 'usage-limit' && step.mutates) failOrHold(step, s, 'AI usage limit reached');
          else if (limit?.kind === 'usage-limit') external(step, s, 'AI usage limit reached', limit.resetAt ?? now + UNKNOWN_RESET_MS);
          else if (limit?.kind === 'auth') {
            s.status = 'escalated';
            s.reason = `sign-in needed: the ${step.needs === 'ai' ? 'AI' : ''} command reported an authentication failure (${s.jobId}); sign in, then run packet.mjs retry ${packet.id} ${step.name}`;
            note(step.name, s.reason);
          } else failOrHold(step, s, reason);
        }
      }
    }

    releaseSlot();
    // A refused step ends the packet's advance: the packet is superseded (or escalated at the bound) and nothing runs again here.
    if (s.status === 'refused') return { rows, actions };
    if (s.status === 'waiting-event') {
      // Asynchronous hand-over: nothing occupies a worker while CI or Home Stretch runs. Each pass checks the real state once
      // (reconciling a missed event), and only then moves on.
      if (now < (s.nextAttemptAt ?? 0)) {
        actions.push({ packet: packet.id, step: step.name, result: `waiting for ${step.name} (next check ${new Date(s.nextAttemptAt).toISOString()})` });
        return { rows, actions };
      }
      // A dry run executes nothing, not even a read-only check.
      if (!act) { actions.push({ packet: packet.id, step: step.name, result: `would check ${step.name}` }); return { rows, actions }; }
      const result = poll(step.poll.command, packet.cwd);
      const pending = step.poll.pendingExitCodes ?? [8];
      if (result.code === 0) {
        s.status = 'done';
        s.reason = null;
        s.evidence = { poll: step.poll.command.join(' '), outputHash: createHash('sha256').update(result.output).digest('hex'),
          revision: s.waitRevision, inputHash: s.waitInputHash, finishedAt: new Date(now).toISOString() };
        if (!sameBinding(s.evidence)) {
          fail(step, s, `refused: ${step.name} passed for ${s.waitRevision}, the packet is now at ${current.revision}`, true);
        } else {
          note(step.name, `passed (check of ${step.name})`);
          actions.push({ packet: packet.id, step: step.name, result: `completed ${step.name} (event)` });
          continue;
        }
      } else if (pending.includes(result.code)) {
        const limit = (step.poll.maxWaitMinutes ?? 240) * 60_000;
        if (now - s.waitSince > limit) {
          s.status = 'escalated';
          s.reason = `${step.name} still pending after ${step.poll.maxWaitMinutes ?? 240} minutes`;
          note(step.name, s.reason);
        } else {
          s.nextAttemptAt = now + (step.poll.everyMinutes ?? 2) * 60_000;
          actions.push({ packet: packet.id, step: step.name, result: `waiting for ${step.name} (pending)` });
          return { rows, actions };
        }
      } else {
        // The reason names the step, not the command line: it reaches escalation rows and reports.
        fail(step, s, `the check for ${step.name} exited ${result.code}: ${result.output.trim().split('\n').at(-1) ?? ''}`);
      }
    }

    if (s.status === 'waiting-ai' || s.status === 'waiting-owner') {
      const who = s.status === 'waiting-ai' ? 'intelligence' : 'the owner';
      rows.push(row(packet.id, s.status === 'waiting-ai' ? 'packet-waiting-ai' : 'packet-waiting-owner',
        `step ${step.name} is waiting for ${who}`, `resume prompt in ${path.join(dir, `request-${step.name}.md`)}`, dir, { step: step.name }));
      return { rows, actions };
    }
    const recovery = await recoverPromote({ packet, dir, step, s, jobsDir, now, act, delays, note, refuse, actions, options: promote,
      resolve: (command) => runtimeCommand(packet, command, runtimeRoot) });
    if (recovery === 'stop') return { rows, actions };
    if (s.status === 'escalated') {
      rows.push(row(packet.id, 'packet-escalated', s.reason, `look at ${dir}, then: node tools/factory/watchdog/packet.mjs retry ${packet.id} ${step.name}`, dir, { step: step.name }));
      return { rows, actions };
    }
    if (s.status === 'running') return { rows, actions };

    // pending, retry-wait or blocked-external
    if (now < (s.nextAttemptAt ?? 0)) {
      if (s.status === 'blocked-external') rows.push(row(packet.id, 'packet-blocked', s.reason, 'nothing to do; it resumes by itself', dir, { step: step.name }));
      else actions.push({ packet: packet.id, step: step.name, result: `waiting until ${new Date(s.nextAttemptAt).toISOString()}` });
      return { rows, actions };
    }
    const startsNothing = step.needs === 'ai' && !ai?.command?.length;
    const down = (startsNothing ? step.requires ?? [] : requiredBy(packet, step)).filter((name) => deps[name] && deps[name].ok === false);
    const unknownDeps = (step.requires ?? []).filter((name) => !deps[name]);
    if (down.length || unknownDeps.length) {
      const reason = down.length ? `waiting for ${down.map((name) => `${name} (${deps[name].reason})`).join(', ')}` : `dependency not probed: ${unknownDeps.join(', ')}`;
      if (s.status !== 'blocked-external' || s.reason !== reason) { s.status = 'blocked-external'; s.reason = reason; note(step.name, reason); }
      rows.push(row(packet.id, 'packet-blocked', reason, 'the watchdog restarts what it can; the step starts once the dependency is back', dir, { step: step.name }));
      return { rows, actions };
    }

    // The headless AI command runs only when the owner configured one and it passes the same command rules (claude by name, or
    // node with a script in the packet folder).
    const aiProblem = step.needs !== 'ai' ? null : !ai?.command?.length ? 'not configured'
      : aiCommandProblem(ai.command, packet.cwd) ?? workerCwdProblem(packet.cwd, ai.allowedRoots);
    if (step.needs === 'owner' || aiProblem) {
      if (aiProblem && aiProblem !== 'not configured') note(step.name, `headless AI command refused: ${aiProblem}`);
      if (act) fs.writeFileSync(path.join(dir, `request-${step.name}.md`), resumePrompt(packet, step, dir) + '\n');
      s.status = step.needs === 'owner' ? 'waiting-owner' : 'waiting-ai';
      s.reason = `waiting for ${step.needs === 'owner' ? 'the owner' : 'intelligence'}; request-${step.name}.md holds the resume prompt`;
      note(step.name, s.reason);
      rows.push(row(packet.id, s.status === 'waiting-ai' ? 'packet-waiting-ai' : 'packet-waiting-owner', s.reason,
        `resume prompt in ${path.join(dir, `request-${step.name}.md`)}`, dir, { step: step.name }));
      return { rows, actions };
    }

    if (step.poll && !step.command) {
      s.attempts++;
      Object.assign(s, { status: 'waiting-event', waitSince: now, nextAttemptAt: now, waitRevision: current.revision, waitInputHash: current.inputHash, reason: null });
      note(step.name, `waiting for the check of ${step.name}`);
      if (act) writeProgress(dir, progress);
      return advanceOne({ packet, dir, progress, jobsDir, now, act, starts, deps, ai, delays, staleMs, startGraceMs, launch, kill, alive, poll, slots, transcriptExists, bootAt, runtimeRoot, promote });
    }
    let session = [];
    let command = null;
    let launchError = null;
    // The slot is claimed under one lock shared by every pass (pulse, watchdog, completion events) and recounted from the files,
    // so two passes advancing different packets at the same moment cannot both take the last slot.
    if (step.needs === 'ai' && act) {
      const claimed = await withPacketLock(path.join(path.dirname(dir), '.ai-slots'), async () => {
        slots.used = Math.max(slots.used, runningAi(path.dirname(dir), packet.id));
        if (slots.used >= slots.max) return false;
        return prepareLaunch();
      });
      if (!claimed) {
        actions.push({ packet: packet.id, step: step.name, result: `waiting for an AI worker slot (${slots.used} of ${slots.max} in use)` });
        return { rows, actions };
      }
    } else if (step.needs === 'ai' && slots.used >= slots.max) {
      actions.push({ packet: packet.id, step: step.name, result: `waiting for an AI worker slot (${slots.used} of ${slots.max} in use)` });
      return { rows, actions };
    } else prepareLaunch();
    // The runtime tooling the packet names is missing: an ordinary failed attempt with that reason (bounded retries), never a run of another copy.
    if (launchError) { if (act) writeProgress(dir, progress); return { rows, actions }; }
    if (!act) { actions.push({ packet: packet.id, step: step.name, result: `would start ${s.jobId}` }); return { rows, actions }; }
    try {
      await startJob({ jobsDir, id: s.jobId, command, cwd: packet.cwd, ...current, kind: `packet:${packet.id}:${step.name}`,
        // No credential helper (an empty credential.helper clears the list): git cannot push over HTTPS even if a deny rule is missed.
        ...(step.needs === 'ai' ? { inheritEnv: false, envKeep: AI_ENV_KEEP, env: { GIT_TERMINAL_PROMPT: '0', GCM_INTERACTIVE: 'never',
          GIT_CONFIG_COUNT: '1', GIT_CONFIG_KEY_0: 'credential.helper', GIT_CONFIG_VALUE_0: '' } } : {}),
        timeoutMs: step.timeoutMinutes ? step.timeoutMinutes * 60_000 : null, heartbeatMs: step.heartbeatMs, artifacts: step.check?.files ?? [],
        ...(launch ? { launch } : {}) });
      actions.push({ packet: packet.id, step: step.name, result: `started ${s.jobId}` });
    } catch (error) {
      failOrHold(step, s, `could not start: ${error.message}`);
    }
    return { rows, actions };

    function prepareLaunch() {
      // A resumable step names its session: the first run creates it (--session-id), every later run continues it (--resume), decided
      // by whether its transcript exists, not by the attempt count (a worker killed before it wrote anything simply starts).
      session = [];
      let prompt = step.needs === 'ai' && !step.resume ? resumePrompt(packet, step, dir) : workerPrompt(packet, step);
      if (step.resume) {
        // Derived, never read back: a progress file edited to carry a flag cannot reach the command line.
        s.sessionId = stepSessionId(packet.id, step.name);
        const resuming = transcriptExists(transcriptPath(packet.cwd, s.sessionId));
        session = [resuming ? '--resume' : '--session-id', s.sessionId];
        if (resuming) prompt = continuePrompt(packet, step, s.lastInterruption);
    }
    // 'node' is this Node (a scheduled task's PATH may not have one); the command was checked against the rules above.
    // claude: the configured options (checked above), then the runner's deny list and no MCP servers, then the session, then the
    // prompt as one argument. --strict-mcp-config (no value) ends the variadic --disallowedTools, so neither list can take the prompt
    // as a value, and the prompts above start with a word, never with a dash.
    // --setting-sources user: the repository's project and local settings are not loaded (this repository's project settings allow
    // every Bash command); the deny list above still wins over any allow rule in the user's settings.
    const fixed = ai?.command?.[0] === 'claude' ? ['--disallowedTools', ...AI_DENIED_TOOLS, '--setting-sources', 'user', '--strict-mcp-config'] : [];
    const named = step.needs === 'ai' ? [...ai.command, ...fixed, ...session, prompt.replace(/^[\s-]+/u, '')] : step.command;
    const mapped = step.needs === 'ai' ? { command: named } : runtimeCommand(packet, named, runtimeRoot);
    if (mapped.error) { launchError = mapped.error; s.attempts++; failOrHold(step, s, mapped.error); return true; }
    command = mapped.command[0] === 'node' ? [process.execPath, ...mapped.command.slice(1)] : mapped.command;
    s.attempts++;
    s.runs = Math.max(s.runs ?? 0, s.attempts - 1 + (s.externalWaits ?? 0)) + 1;
    s.jobId = `${packet.id}.${step.name}.${s.runs}`;
    s.status = 'running';
    s.reason = null;
    s.startedAt = new Date(now).toISOString();
    if (session[0] === '--resume') {
      s.resumedAt = s.startedAt;
      const open = (s.recoveries ?? []).findLast((entry) => !entry.resumedBy);
      if (open) open.resumedBy = s.jobId;
    }
    if (step.needs === 'ai') slots.used++;
    note(step.name, `starting ${s.jobId}${session.length ? ` (${session[0] === '--resume' ? 'resumes' : 'opens'} session ${s.sessionId})` : ''}`);
    // Recorded before the launch: a pass that dies in between finds the job missing and starts it again, never twice.
    if (act) writeProgress(dir, progress);
    return true;
    }
  }
  if (!progress.completedAt) { progress.completedAt = new Date(now).toISOString(); note('*', 'all steps done'); }
  actions.push({ packet: packet.id, result: 'complete' });
  return { rows, actions };
}

/** Marks a waiting (ai/owner) step done, bound to the packet's current revision and inputs; or re-arms an escalated step. */
export class InvalidTransition extends Error {}

// ownerConfirmed: the owner's own confirmation (packet.mjs asks for it on an interactive console and refuses without one). It is
// required to complete a needs:owner step and to re-arm a step that changes the repository.
export async function settleStep(packetsDir, id, stepName, verb, note = '', now = Date.now(), revision = null, { ownerConfirmed = false } = {}) {
  const dir = path.join(packetsDir, id);
  const packet = readJson(path.join(dir, 'packet.json'));
  if (validatePacket(packet).length) throw new Error(`packet ${id} is missing or invalid`);
  const step = packet.steps.find((entry) => entry.name === stepName);
  if (!step) throw new Error(`packet ${id} has no step ${stepName}`);
  const result = await withPacketLock(path.join(dir, 'progress.json'), async () => {
    const progress = readProgress(dir, packet);
    const s = progress.steps[stepName];
    if (verb === 'complete') {
      // Invalid transitions are refused, not reported afterwards.
      if (s.status === 'done') throw new InvalidTransition(`step ${stepName} is already done (duplicate completion refused)`);
      const current = bindingOf({ cwd: packet.cwd, inputs: packet.inputs ?? [] });
      const index = packet.steps.indexOf(step);
      let sealed = -1;
      packet.steps.forEach((entry, i) => { if (i < index && (entry.mutates || entry.resume) && progress.steps[entry.name].status === 'done') sealed = i; });
      const open = packet.steps.slice(0, index).filter((earlier, i) => {
        const e = progress.steps[earlier.name];
        return e.status !== 'done' || (i > sealed && (e.evidence?.revision !== current.revision || e.evidence?.inputHash !== current.inputHash));
      });
      if (open.length) throw new InvalidTransition(`step ${stepName} cannot be completed before ${open.map((e) => e.name).join(', ')} (skipped steps refused)`);
      if (s.status !== 'waiting-ai' && s.status !== 'waiting-owner') throw new InvalidTransition(`step ${stepName} is ${s.status}; only a step waiting for a person or AI is completed by hand`);
      if (step.needs === 'owner' && !ownerConfirmed) throw new InvalidTransition(`step ${stepName} is the owner's approval: it needs the owner's confirmation on an interactive console (packet.mjs complete, run by the owner)`);
      if (!note.trim()) throw new InvalidTransition('a completion needs --note with what was done (missing evidence refused)');
      if (revision && revision !== current.revision) throw new InvalidTransition(`evidence for revision ${revision} refused: the packet is at ${current.revision}`);
      Object.assign(s, { status: 'done', reason: null, evidence: { by: 'person-or-ai', note, ...current, finishedAt: new Date(now).toISOString() } });
    } else {
      if (!['escalated', 'blocked-external'].includes(s.status)) throw new Error(`step ${stepName} is ${s.status}, not escalated or blocked`);
      if (step.mutates && !ownerConfirmed) throw new InvalidTransition(`step ${stepName} changes the repository: running it again needs the owner's confirmation on an interactive console`);
      Object.assign(s, { status: 'pending', attempts: 0, externalWaits: 0, resumes: 0, nextAttemptAt: 0, reason: `re-armed by hand: ${note}` });
    }
    progress.history.push({ at: new Date(now).toISOString(), step: stepName, text: `${verb}: ${note}` });
    writeProgress(dir, progress);
    return s;
  });
  if (result === null) throw new Error('another pass holds the packet lock; try again in a minute');
  return result;
}

export function addPacket(packetsDir, packet) {
  const errors = validatePacket(packet);
  if (errors.length) throw new Error(`invalid packet: ${errors.join('; ')}`);
  const dir = path.join(packetsDir, packet.id);
  fs.mkdirSync(packetsDir, { recursive: true });
  try { fs.mkdirSync(dir); } catch (error) {
    if (error.code === 'EEXIST') throw new Error(`packet ${packet.id} exists; packets are written once`);
    throw error;
  }
  fs.writeFileSync(path.join(dir, 'packet.json'), JSON.stringify(packet, null, 2) + '\n', { flag: 'wx' });
  return dir;
}

export function runPoll(command, cwd) {
  const result = spawnSync(command[0] === 'node' ? process.execPath : command[0], command.slice(1), {
    cwd, encoding: 'utf8', windowsHide: true, timeout: 30_000, maxBuffer: 1024 * 1024,
  });
  return { code: result.status ?? (result.error ? 127 : 1), output: `${result.stdout ?? ''}${result.stderr ?? ''}` };
}

/**
 * The light pass (packet.mjs advance, the one-minute Unravis-FactoryPulse task, and every supervisor when its job ends): packets
 * only, dependencies probed only when a waiting step needs them, process start times looked up only when a step is running.
 */
export async function advanceNow({ stateDir, only = null, act = true, now = Date.now(), env = process.env } = {}) {
  const packetsDir = path.join(stateDir, 'packets');
  const jobsDir = path.join(stateDir, 'jobs');
  const ids = listPackets(packetsDir).filter((id) => !only || id === only);
  if (!ids.length) {
    // No packets is a state too: the dashboard tells "idle" from "never written" by the time stamp.
    if (act && !only) { try { writeWorkers(stateDir, workerState(stateDir, Date.now(), null)); } catch { /* view only */ } }
    return { rows: [], actions: [] };
  }
  const required = new Set();
  for (const id of ids) {
    const packet = readJson(path.join(packetsDir, id, 'packet.json'));
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    for (const step of packet?.steps ?? []) if (progress?.steps?.[step.name]?.status !== 'done') for (const name of requiredBy(packet, step)) required.add(name);
  }
  const deps = required.size ? (await probeDependencies([...required], { env, now, stateDir: path.dirname(packetsDir) })).results : {};
  const pids = packetJobPids(packetsDir, jobsDir);
  const starts = pids.length ? await processStarts(pids) : new Map();
  let ai = null;
  try { ai = JSON.parse(fs.readFileSync(path.join(stateDir, 'continuity.json'), 'utf8')).ai ?? null; } catch { /* off by default */ }
  // continuity.json may tune the retry waits (minutes, at most three, 0 to 60 each; default 5/15/45): a step started by a job's supervisor or by a
  // freeze must wait exactly as the watchdog's own pass does, so every caller reads the same file.
  let delays;
  try {
    const m = JSON.parse(fs.readFileSync(path.join(stateDir, 'continuity.json'), 'utf8')).retryDelayMinutes;
    if (Array.isArray(m) && m.length >= 1 && m.length <= 3 && m.every((x) => Number.isFinite(x) && x >= 0 && x <= 60)) delays = m.map((x) => x * 60_000);
  } catch { /* defaults */ }
  const result = await advancePackets({ packetsDir, jobsDir, now, act, starts, deps, ai, only, ...(delays ? { delays } : {}) });
  if (act) {
    try { writeWorkers(stateDir, workerState(stateDir, Date.now(), ai)); } catch { /* a view only; the next pass writes it again */ }
  }
  return result;
}

/**
 * Worker and recovery state for the dashboard (<state>/workers.json, also `packet.mjs workers --json`). One row per packet at its
 * current step: who does it (ai-worker = a headless Claude session, runner = an unattended machine command, owner, or a person or
 * desktop thread for an ai step without a headless command), its lane, claim (job id), session, attempts, and every interruption and
 * the job that resumed it. Data only; read from the packet and job files.
 */
export function workerState(stateDir, now = Date.now(), ai = null) {
  const packetsDir = path.join(stateDir, 'packets');
  const jobsDir = path.join(stateDir, 'jobs');
  const workers = [];
  for (const id of listPackets(packetsDir)) {
    const packet = readJson(path.join(packetsDir, id, 'packet.json'));
    if (!packet) continue;
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    const steps = packet.steps ?? [];
    const at = steps.find((step) => progress?.steps?.[step.name]?.status !== 'done') ?? null;
    const s = at ? progress?.steps?.[at.name] ?? freshStep() : null;
    const job = s?.jobId ? jobStatus(jobsDir, s.jobId, now) : null;
    const recoveries = steps.flatMap((step) => (progress?.steps?.[step.name]?.recoveries ?? []).map((entry) => ({ step: step.name, ...entry })));
    workers.push({
      packet: id, title: packet.title ?? id, lane: packet.lane ?? 'product', complete: Boolean(progress?.completedAt) && !progress?.supersededAt, completedAt: progress?.supersededAt ? null : progress?.completedAt ?? null,
      stepsDone: steps.filter((step) => progress?.steps?.[step.name]?.status === 'done').length, steps: steps.length,
      step: at?.name ?? null, needs: at?.needs ?? null,
      actor: !at ? null : at.needs === 'machine' ? 'runner' : at.needs === 'owner' ? 'owner' : ai?.command?.length ? 'ai-worker' : 'person-or-thread',
      superseded: Boolean(progress?.supersededAt), supersededAt: progress?.supersededAt ?? null,
      status: progress?.supersededAt ? 'superseded' : at ? s.status : 'complete', reason: progress?.supersededAt ? (progress.superseded?.reason ?? s?.reason ?? null) : s?.reason ?? null, jobId: s?.jobId ?? null, jobState: job?.state ?? null,
      heartbeatAgeMs: job?.heartbeatAgeMs ?? null, sessionId: s?.sessionId ?? null, attempts: s?.attempts ?? 0, resumes: steps.reduce((n, step) => n + (progress?.steps?.[step.name]?.resumes ?? 0), 0),
      startedAt: s?.startedAt ?? null, resumedAt: s?.resumedAt ?? null, lastInterruption: s?.lastInterruption ?? null, recoveries,
    });
  }
  const running = workers.filter((w) => w.status === 'running');
  return {
    schema: 1, generatedAt: new Date(now).toISOString(),
    aiSlots: { max: Number.isSafeInteger(ai?.maxConcurrent) && ai.maxConcurrent > 0 ? ai.maxConcurrent : 1, used: running.filter((w) => w.needs === 'ai').length, headless: Boolean(ai?.command?.length) },
    counts: { running: running.length, aiWorkers: running.filter((w) => w.actor === 'ai-worker').length, runner: running.filter((w) => w.actor === 'runner').length,
      waiting: workers.filter((w) => /^waiting|retry-wait|blocked|pending/u.test(w.status)).length, escalated: workers.filter((w) => w.status === 'escalated').length, superseded: workers.filter((w) => w.superseded).length,
      complete: workers.filter((w) => w.complete).length, recovered: workers.reduce((n, w) => n + w.recoveries.filter((r) => r.resumedBy).length, 0) },
    workers,
  };
}

function writeWorkers(stateDir, state) {
  writeAtomic(path.join(stateDir, 'workers.json'), state);
}

/** Lifts the owner's stop. Only with the owner's confirmation (see settleStep). */
export function resumePacket(packetsDir, id, { ownerConfirmed = false } = {}) {
  if (!ownerConfirmed) throw new InvalidTransition(`packet ${id} was stopped by the owner: resuming it needs the owner's confirmation on an interactive console`);
  fs.rmSync(path.join(packetsDir, id, 'stop'), { force: true });
}
