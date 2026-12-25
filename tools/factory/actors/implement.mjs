import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { dispatchWithRecovery } from '../dispatch/checkpoint.mjs';
import { createStore } from '../dispatch/store.mjs';
import { actorAllowed, effectiveLevel, isPaused } from '../lib/control.mjs';
import { requiredSteps, validate as validateGate } from '../lib/gate-result.mjs';

const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const idPattern = /^[a-f0-9]{64}$/u;
const slug = /^[a-z0-9]+(?:-[a-z0-9]+)*$/u;
const packetName = /^(?!.*\.\.)(?!.*\.lock$)[A-Za-z0-9][A-Za-z0-9._-]{0,127}(?<!\.)$/u;
const steps = ['pushed', 'pr-created', 'worktree-removed', 'result-published'];

// This runner is also used by control.mjs and the dispatcher. No shell is
// involved except for the packet proof and the repository's prepush script.
export function runCommand(command, args, cwd, options = {}) {
  const childEnv = options.env ?? { ...process.env, GH_PROMPT_DISABLED: '1' };
  if (!options.env) {
    delete childEnv.GH_REPO;
    delete childEnv.GH_HOST;
  }
  return spawnSync(command, args, { cwd, env: childEnv, encoding: 'utf8', windowsHide: true,
    timeout: 30 * 60_000, maxBuffer: 32 * 1024 * 1024 });
}

function command(run, cwd, name, args, options) {
  const result = run(name, args, cwd, options);
  if (!result || result.error || result.status !== 0 || typeof result.stdout !== 'string') {
    throw new Error(`${name} failed`);
  }
  return result.stdout;
}

function untrustedCommand(run, cwd, worktreeRoot, env, args) {
  const home = fs.mkdtempSync(path.join(worktreeRoot, '.actor-home-'));
  try {
    const childEnv = { HOME: home, USERPROFILE: home, TEMP: home, TMP: home, CI: '1',
      // This command is stopped after 30 minutes, so the gate must give up on the desktop lock (45 minutes by default) well before that and say why.
      PREPUSH_LOCK_WAIT_SECS: '600' };
    for (const key of ['PATH', 'SystemRoot', 'LANG', 'NODE_ENV', 'NODE_NO_WARNINGS', 'NODE_DISABLE_COLORS']) {
      const actual = Object.keys(env).find((name) => name.toUpperCase() === key.toUpperCase());
      if (actual && typeof env[actual] === 'string') childEnv[key] = env[actual];
    }
    return command(run, cwd, 'bash', args, { env: childEnv });
  } finally {
    fs.rmSync(home, { recursive: true, force: true });
  }
}

export function ownsWorktree(inventory, worktree, branch, rev, platform = process.platform) {
  const normalize = (value) => {
    const paths = platform === 'win32' ? path.win32 : path;
    const resolved = paths.resolve(value.replace(/\\/gu, '/')).replace(/\\/gu, '/');
    return platform === 'win32' ? resolved.toLowerCase() : resolved;
  };
  return inventory.endsWith('\0\0') && inventory.split('\0\0').some((record) => {
    const entry = record.split('\0');
    return entry.some((line) => line.startsWith('worktree ') &&
      normalize(line.slice('worktree '.length)) === normalize(worktree)) &&
      entry.includes(`branch refs/heads/${branch}`) && entry.includes(`HEAD ${rev}`);
  });
}

function atomic(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
  const temp = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temp, `${JSON.stringify(value, null, 2)}\n`, { flag: 'wx', mode: 0o600, flush: true });
    fs.renameSync(temp, file);
  } finally { fs.rmSync(temp, { force: true }); }
}

function read(file) {
  try { return JSON.parse(fs.readFileSync(file, 'utf8')); }
  catch (error) { if (error.code === 'ENOENT') return null; throw error; }
}

function factoryDir(env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('invalid LOCALAPPDATA');
  return path.join(local, 'Unravis', 'factory');
}

function authority(root, env, run) {
  return !isPaused(env) && effectiveLevel({ root, run }) >= 2 && actorAllowed(env, 'implement') && !isPaused(env);
}

function requestFacts(request, env) {
  const c = request?.context;
  if (!idPattern.test(request?.id ?? '') || request.id !== createHash('sha256').update(request.actionKey ?? '').digest('hex') ||
      request.kind !== 'implement' || !slug.test(c?.item ?? '') || !packetName.test(c?.packet ?? '') ||
      !sha(c?.rev) || !Array.isArray(c?.writeScope) || !c.writeScope.length ||
      c.writeScope.some((s) => typeof s !== 'string' || !s || s.startsWith('/') || s.includes('\\') ||
        s.split('/').some((p) => !p || p === '.' || p === '..' || p.includes(':'))) ||
      !(typeof c.proof === 'string' && c.proof.trim() ||
        Array.isArray(c.proof) && c.proof.length && c.proof.every((part) => typeof part === 'string' && part.trim()))) {
    throw new Error('invalid implement request');
  }
  const url = c.threadUrl ?? env.FACTORY_THREAD_URL;
  const login = c.githubLogin ?? env.FACTORY_GITHUB_LOGIN;
  let parsed;
  try { parsed = new URL(url); } catch { throw new Error('thread URL unavailable'); }
  if (parsed.protocol !== 'https:' || parsed.username || parsed.password || !/^https:\/\/[^\s<>()]+$/u.test(url) ||
      typeof login !== 'string' || !/^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$/u.test(login)) {
    throw new Error('attribution unavailable');
  }
  return { context: c, attribution: [`_Requested by **@${login}** · [project thread](${url})_`,
    '🤖 Generated with [Claude Code](https://claude.com/claude-code)'] };
}

// Check the actor's external prerequisites before spending a hub job.
export function implementPreconditions(request, { root, env, run }) {
  requestFacts(request, env);
  const config = read(path.join(factoryDir(env), 'config.json'));
  if (typeof config?.worktreeRoot !== 'string' || !path.isAbsolute(config.worktreeRoot)) {
    throw new Error('factory worktree root unavailable');
  }
  let parent = config.worktreeRoot;
  while (!fs.existsSync(parent)) {
    const next = path.dirname(parent);
    if (next === parent) throw new Error('factory worktree root unavailable');
    parent = next;
  }
  try {
    if (!fs.statSync(parent).isDirectory()) throw new Error();
    fs.accessSync(parent, fs.constants.W_OK);
  } catch { throw new Error('factory worktree root unavailable'); }
  const repository = JSON.parse(command(run, root, 'gh', ['repo', 'view', '--json', 'nameWithOwner']))?.nameWithOwner;
  if (typeof repository !== 'string' || !/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/u.test(repository)) {
    throw new Error('repository unavailable');
  }
  command(run, root, 'git', ['rev-parse', '--verify', `${request.context.rev}^{commit}`]);
}

function allowed(file, scope) {
  return scope.some((entry) => file === entry || file.startsWith(`${entry}/`));
}

function clean(run, cwd) {
  if (command(run, cwd, 'git', ['status', '--porcelain', '--untracked-files=all']) !== '') {
    throw new Error('worktree is not clean');
  }
}

function diff(run, cwd, base, scope) {
  const files = command(run, cwd, 'git', ['diff', '--no-renames', '--name-only', '-z', base, '--'])
    .split('\0').filter(Boolean);
  if (files.some((file) => /^(?:tools\/ci|\.github|\.githooks|tools\/factory|\.claude|docs\/factory\/vision|web\/dist|cmd\/unravis-(?:setup|lite)\/ui)(?:\/|$)/iu.test(file))) {
    throw new Error('diff touches denied path');
  }
  if (!files.length || files.some((file) => !allowed(file, scope))) throw new Error('diff outside scope');
  const checked = run('git', ['diff', '--check', base, '--'], cwd);
  if (checked?.status === 2 && !checked.error && typeof checked.stdout === 'string') {
    throw new Error('diff check failed');
  }
  if (!checked || checked.error || checked.status !== 0 || typeof checked.stdout !== 'string') throw new Error('git failed');
  const whole = command(run, cwd, 'git', ['diff', '--no-ext-diff', '--no-textconv', '--no-renames', '--binary', base, '--']);
  if (!whole.startsWith('diff --git ')) throw new Error('diff unavailable');
  return whole;
}

function gateFile(run, cwd) {
  const name = command(run, cwd, 'git', ['rev-parse', '--git-path', 'factory/gate-result.json']).trim();
  if (!name) throw new Error('gate result unavailable');
  return path.resolve(cwd, name);
}

function gate(run, cwd, rev, file, previous) {
  const value = read(file);
  if (!value || validateGate(value).length || value.verdict !== 'pass' || value.dirty ||
      value.schema !== '1' || value.scope !== 'full' || value.runId === previous?.runId ||
      value.head !== rev || value.testedHead !== rev || !sha(value.base) || !value.steps.length ||
      value.steps.some((step) => !['ok', 'na'].includes(step.status)) ||
      value.required.some((id) => !value.steps.some((step) => step.id === id && step.status === 'ok'))) {
    throw new Error('prepush evidence is not a pass at head');
  }
  const develop = command(run, cwd, 'git', ['rev-parse', '--verify', 'origin/develop']).trim();
  if (develop !== value.base) throw new Error('prepush base changed');
  const files = command(run, cwd, 'git', ['diff', '--no-renames', '--name-only', '-z', value.base, rev, '--'])
    .split('\0').filter(Boolean);
  if (!files.length || requiredSteps(files).some((id) => !value.required.includes(id) ||
      !value.steps.some((step) => step.id === id && step.status === 'ok'))) {
    throw new Error('prepush evidence is incomplete');
  }
}

function publish(file, result) {
  const existing = read(file);
  if (existing && JSON.stringify(existing) !== JSON.stringify(result)) throw new Error('existing result differs');
  if (!existing) atomic(file, result);
}

function prList(run, root, branch, repository) {
  const raw = command(run, root, 'gh', ['pr', 'list', '--repo', repository, '--state', 'all', '--head', branch, '--base', 'develop',
    '--limit', '100', '--json', 'number,url,body,headRefName,baseRefName,headRefOid,headRepository,state']);
  const prs = JSON.parse(raw);
  if (!Array.isArray(prs) || prs.length >= 100) throw new Error('PR listing incomplete');
  const matches = prs.filter((pr) => pr.headRefName === branch && pr.baseRefName === 'develop' &&
    pr.headRepository?.nameWithOwner === repository);
  if (matches.length > 1) throw new Error('ambiguous PR');
  if (matches.some((pr) => !Number.isSafeInteger(pr.number) || pr.number < 1 || !sha(pr.headRefOid) ||
      typeof pr.url !== 'string' || !/^https:\/\/github\.com\//u.test(pr.url))) throw new Error('invalid PR');
  return matches[0] ?? null;
}

function lock(dir) {
  fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  const owner = path.join(dir, 'owner');
  try {
    const entries = fs.readdirSync(owner);
    if (entries.length === 1) {
      const pid = Number(entries[0].match(/^(\d+)-/u)?.[1]);
      if (Number.isSafeInteger(pid) && pid > 0) {
        try { process.kill(pid, 0); }
        catch (error) {
          if (error.code === 'ESRCH') {
            try { fs.unlinkSync(path.join(owner, entries[0])); } catch (err) { if (err.code !== 'ENOENT') throw err; }
          }
        }
      }
    }
    try { fs.rmdirSync(owner); } catch (error) {
      if (!['ENOENT', 'ENOTEMPTY', 'EEXIST'].includes(error.code)) throw error;
    }
  } catch (error) { if (error.code !== 'ENOENT') throw error; }
  const marker = `${process.pid}-${randomUUID()}`;
  let staged = fs.mkdtempSync(path.join(dir, '.owner-'));
  try {
    fs.writeFileSync(path.join(staged, marker), '', { flag: 'wx', mode: 0o600 });
    try { fs.renameSync(staged, owner); staged = null; }
    catch (error) {
      if (['EEXIST', 'ENOTEMPTY', 'EPERM', 'EACCES', 'ENOENT'].includes(error.code)) return null;
      throw error;
    }
  } finally { if (staged) fs.rmSync(staged, { recursive: true, force: true }); }
  return () => {
    fs.unlinkSync(path.join(owner, marker));
    try { fs.rmdirSync(owner); } catch (error) { if (!['ENOENT', 'ENOTEMPTY', 'EEXIST'].includes(error.code)) throw error; }
  };
}

// The dispatcher store has no actor checkpoint writer. Its idempotent request
// records mirror completed steps; the journal retains intents and ordering.
export async function implement(request, { root = process.cwd(), env = process.env, run = runCommand,
  store = createStore({ env }), dispatch = dispatchWithRecovery, dispatchOptions = {}, reviewDiff } = {}) {
  if (!authority(root, env, run)) return { result: 'refused', reason: 'authority unavailable' };
  const { context: c, attribution } = requestFacts(request, env);
  const dir = factoryDir(env);
  const config = read(path.join(dir, 'config.json'));
  if (typeof config?.worktreeRoot !== 'string' || !path.isAbsolute(config.worktreeRoot)) {
    return { result: 'refused', reason: 'factory worktree root unavailable' };
  }
  const branch = `claude/${c.item}-${c.packet}`;
  const worktree = path.join(config.worktreeRoot, `${c.item}-${c.packet}`);
  const actorDir = path.join(dir, 'actors', request.id);
  fs.mkdirSync(actorDir, { recursive: true, mode: 0o700 });
  const unlock = lock(path.join(actorDir, 'lock'));
  if (!unlock) return { result: 'wait', reason: 'actor busy or interrupted' };
  try {
    const saved = await store.getRequest(request.id);
    if (!saved || saved.actionKey !== request.actionKey || saved.kind !== 'implement' ||
        JSON.stringify(saved.context) !== JSON.stringify(request.context)) throw new Error('request binding mismatch');
    const fingerprint = createHash('sha256').update(JSON.stringify({ id: request.id, context: c, attribution, branch, worktree })).digest('hex');
    const journalFile = path.join(actorDir, 'checkpoint.json');
    let state = read(journalFile);
    if (state && (state.fingerprint !== fingerprint || !Array.isArray(state.steps) ||
        state.steps.some((step, i) => step !== steps[i]))) throw new Error('invalid checkpoint');
    if (!state) {
      state = { fingerprint, steps: [], branch, worktree };
      atomic(journalFile, state);
    }
    const save = (changes) => { state = { ...state, ...changes }; atomic(journalFile, state); };
    const mirror = async (step) => {
      const actionKey = `actor-checkpoint/${request.id}/${step}`;
      const context = { requestId: request.id, fingerprint, step };
      let record = await store.createRequest({ actionKey, kind: 'actor-checkpoint', context });
      if (!record || record.actionKey !== actionKey || record.kind !== 'actor-checkpoint' ||
          JSON.stringify(record.context) !== JSON.stringify(context)) throw new Error('checkpoint store binding mismatch');
      if (record.status !== 'Done') {
        record = await store.claim(record.id, 60_000);
        if (!record) throw new Error('checkpoint store unavailable');
        record = await store.setStatus(record.id, 'Done', { token: record.lease.token, result: context });
      }
      if (!record || record.status !== 'Done' || JSON.stringify(record.result) !== JSON.stringify(context)) {
        throw new Error('checkpoint store unavailable');
      }
    };
    for (const step of state.steps) await mirror(step);
    const mark = async (step, changes = {}) => {
      if (state.steps.includes(step)) return;
      if (steps[state.steps.length] !== step) throw new Error('checkpoint order');
      await mirror(step);
      save({ ...changes, steps: [...state.steps, step] });
    };
    const resultFile = path.join(actorDir, 'result.json');
    if (state.steps.includes('worktree-removed')) {
      if (!state.pr || !sha(state.rev)) throw new Error('result checkpoint incomplete');
      const result = { requestId: request.id, pr: state.pr, rev: state.rev };
      if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
      publish(resultFile, result);
      await mark('result-published');
      return { result: 'done', ...result, file: resultFile };
    }
    const repository = JSON.parse(command(run, root, 'gh', ['repo', 'view', '--json', 'nameWithOwner']))?.nameWithOwner;
    if (typeof repository !== 'string' || !/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/u.test(repository)) {
      throw new Error('repository unavailable');
    }
    let pr = prList(run, root, branch, repository);
    if (!state.steps.includes('pushed')) {
      if (!state.preparedRev) {
        if (pr) throw new Error('unowned PR exists');
        if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
        let record = await store.getRequest(request.id);
        if (record.status !== 'Done') {
          const dispatched = await dispatch({ ...dispatchOptions, root, env, run, store });
          if (dispatched.result !== 'done' || dispatched.requestId !== request.id) return { result: 'wait', reason: 'patch unavailable' };
          record = await store.getRequest(request.id);
        }
        const patch = record?.result;
        if (!patch || !store.verify(patch) || patch.requestId !== request.id || patch.rev !== c.rev ||
            patch.status !== 'done' || typeof patch.patch !== 'string' || !patch.patch.startsWith('diff --git ') ||
            typeof patch.hubJobId !== 'string' || !/^[A-Za-z0-9._-]{1,128}$/u.test(patch.hubJobId)) {
          throw new Error('invalid signed patch');
        }
        if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
        if (!state.worktreeCreated) {
          if (state.worktreeIntent && fs.existsSync(worktree)) {
            const inventory = command(run, root, 'git', ['worktree', 'list', '--porcelain', '-z']);
            if (!ownsWorktree(inventory, worktree, branch, c.rev)) throw new Error('worktree ownership unknown');
          } else {
            if (fs.existsSync(worktree)) throw new Error('unowned worktree exists');
            const existing = run('git', ['show-ref', '--verify', '--quiet', `refs/heads/${branch}`], root);
            if (existing?.status === 0) throw new Error('unowned branch exists');
            if (existing?.status !== 1) throw new Error('branch state unknown');
            fs.mkdirSync(config.worktreeRoot, { recursive: true, mode: 0o700 });
            save({ worktreeIntent: true });
            if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
            command(run, root, 'git', ['worktree', 'add', '-b', branch, worktree, c.rev]);
          }
          save({ worktreeCreated: true });
        }
        const current = command(run, worktree, 'git', ['rev-parse', 'HEAD']).trim();
        if (current !== c.rev) {
          if (!state.commitIntent || !sha(current) ||
              command(run, worktree, 'git', ['rev-parse', 'HEAD^']).trim() !== c.rev) {
            throw new Error('worktree head changed');
          }
          clean(run, worktree);
          const reviewed = diff(run, worktree, c.rev, c.writeScope);
          if (createHash('sha256').update(reviewed).digest('hex') !== state.reviewHash) {
            throw new Error('committed diff differs from reviewed diff');
          }
          save({ preparedRev: current });
        } else {
          if (!state.patchApplied) {
            clean(run, worktree);
            // Patch input is passed through a file in the private actor directory.
            const patchFile = path.join(actorDir, 'patch.diff');
            fs.writeFileSync(patchFile, patch.patch, { mode: 0o600 });
            const checked = run('git', ['apply', '--check', '--', patchFile], worktree);
            if (checked?.status === 1 && !checked.error) throw new Error('patch does not apply');
            if (!checked || checked.error || checked.status !== 0 || typeof checked.stdout !== 'string') {
              throw new Error('git failed');
            }
            command(run, worktree, 'git', ['apply', '--', patchFile]);
            command(run, worktree, 'git', ['add', '-A', '--', '.']);
            diff(run, worktree, c.rev, c.writeScope);
            save({ patchApplied: true });
          }
          const beforeProof = diff(run, worktree, c.rev, c.writeScope);
          if (typeof reviewDiff === 'function') {
            const review = await reviewDiff({ request, worktree, diff: beforeProof });
            if (review?.result === 'refused') return review;
            if (review !== true) return { result: 'wait', reason: 'diff review did not pass' };
          }
          for (const proof of Array.isArray(c.proof) ? c.proof : [c.proof]) {
            if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
            untrustedCommand(run, worktree, config.worktreeRoot, env, ['-c', proof]);
          }
          if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
          command(run, worktree, 'git', ['add', '-A', '--', '.']);
          const whole = diff(run, worktree, c.rev, c.writeScope);
          if (typeof reviewDiff !== 'function') return { result: 'wait', reason: 'diff review unavailable' };
          const review = await reviewDiff({ request, worktree, diff: whole });
          if (review?.result === 'refused') return review;
          if (review !== true) {
            return { result: 'wait', reason: 'diff review did not pass' };
          }
          if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
          if (diff(run, worktree, c.rev, c.writeScope) !== whole) throw new Error('diff changed during review');
          save({ commitIntent: true, reviewHash: createHash('sha256').update(whole).digest('hex'),
            ...(typeof reviewDiff.label === 'string' ? { reviewLabel: reviewDiff.label } : {}) });
          if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
          command(run, worktree, 'git', ['commit', '-m', `Implement ${c.item} ${c.packet}\n\nHub-Job: ${patch.hubJobId}`]);
          const rev = command(run, worktree, 'git', ['rev-parse', 'HEAD']).trim();
          if (!sha(rev) || command(run, worktree, 'git', ['rev-parse', 'HEAD^']).trim() !== c.rev) {
            throw new Error('invalid head');
          }
          clean(run, worktree);
          diff(run, worktree, c.rev, c.writeScope);
          save({ preparedRev: rev });
        }
      }
      clean(run, worktree);
      if (command(run, worktree, 'git', ['rev-parse', 'HEAD']).trim() !== state.preparedRev) throw new Error('head changed');
      if (createHash('sha256').update(diff(run, worktree, c.rev, c.writeScope)).digest('hex') !== state.reviewHash) {
        throw new Error('head differs from reviewed diff');
      }
      const gatePath = gateFile(run, worktree);
      const previous = read(gatePath);
      untrustedCommand(run, worktree, config.worktreeRoot, env, ['tools/ci/prepush.sh']);
      clean(run, worktree);
      if (command(run, worktree, 'git', ['rev-parse', 'HEAD']).trim() !== state.preparedRev) throw new Error('prepush changed head');
      gate(run, worktree, state.preparedRev, gatePath, previous);
      const remote = command(run, root, 'git', ['ls-remote', '--heads', 'origin', `refs/heads/${branch}`]).trim();
      if (remote && remote !== `${state.preparedRev}\trefs/heads/${branch}`) throw new Error('remote branch differs');
      if (!remote) {
        if (state.pushIntent) return { result: 'wait', reason: 'push outcome unknown' };
        if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
        save({ pushIntent: true });
        if (!authority(root, env, run)) {
          save({ pushIntent: false });
          return { result: 'wait', reason: 'authority unavailable' };
        }
        try {
          if (command(run, worktree, 'git', ['rev-parse', 'HEAD']).trim() !== state.preparedRev) throw new Error('head changed');
        } catch (error) {
          save({ pushIntent: false });
          throw error;
        }
        try {
          command(run, worktree, 'git', ['push', 'origin', `${state.preparedRev}:refs/heads/${branch}`]);
        } catch (error) {
          let observed;
          try { observed = command(run, root, 'git', ['ls-remote', '--heads', 'origin', `refs/heads/${branch}`]).trim(); }
          catch { return { result: 'wait', reason: 'push outcome unknown' }; }
          if (!observed) { save({ pushIntent: false }); throw error; }
          if (observed !== `${state.preparedRev}\trefs/heads/${branch}`) throw new Error('remote branch differs');
        }
      }
      await mark('pushed', { rev: state.preparedRev });
    }
    if (!state.steps.includes('pr-created')) {
      pr = prList(run, root, branch, repository);
      if (pr && pr.headRefOid !== state.rev) throw new Error('PR head differs');
      if (!pr) {
        if (state.prIntent) return { result: 'wait', reason: 'PR outcome unknown' };
        if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
        save({ prIntent: true });
        if (!authority(root, env, run)) {
          save({ prIntent: false });
          return { result: 'wait', reason: 'authority unavailable' };
        }
        const body = `${attribution.join('\n')}\n\n## Verification\nPacket proof and full prepush passed at ${state.rev}.\n` +
          (state.reviewLabel ? `${state.reviewLabel}\n` : '');
        try {
          command(run, worktree, 'gh', ['pr', 'create', '--repo', repository, '--base', 'develop', '--head', branch,
            '--title', `${c.item}: ${c.packet}`, '--body', body]);
        } catch (error) {
          try { pr = prList(run, root, branch, repository); }
          catch { return { result: 'wait', reason: 'PR outcome unknown' }; }
          if (!pr) { save({ prIntent: false }); throw error; }
          if (pr.headRefOid !== state.rev) throw new Error('PR head differs');
        }
        if (!pr) pr = prList(run, root, branch, repository);
        if (!pr || pr.headRefOid !== state.rev) return { result: 'wait', reason: 'PR outcome unknown' };
      }
      if (pr.state !== 'OPEN' || typeof pr.body !== 'string' ||
          !pr.body.startsWith(`${attribution.join('\n')}\n`)) throw new Error('PR attribution or state differs');
      await mark('pr-created', { pr: pr.url });
    }
    if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
    if (fs.existsSync(worktree)) {
      clean(run, worktree);
      command(run, root, 'git', ['worktree', 'remove', worktree]);
    }
    await mark('worktree-removed');
    const result = { requestId: request.id, pr: state.pr, rev: state.rev };
    if (!authority(root, env, run)) return { result: 'wait', reason: 'authority unavailable' };
    publish(resultFile, result);
    await mark('result-published');
    return { result: 'done', ...result, file: resultFile };
  } finally { unlock(); }
}
