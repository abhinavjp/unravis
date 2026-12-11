import { createHash, randomBytes, timingSafeEqual } from 'node:crypto';
import { execFile, spawnSync } from 'node:child_process';
import { promisify } from 'node:util';
import { createStore } from '../dispatch/store.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { execute } from '../conduct/executor.mjs';
import { buildJudgeRequest } from '../conduct/conduct.mjs';
import { attest } from '../attest/attest.mjs';
import { effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';
import { observe } from '../observe/index.mjs';
import { createRunner } from '../observe/lib.mjs';
import { recordTouch } from '../touch/touch.mjs';
import { readRounds } from '../rounds/read.mjs';
import { startServer } from '../../decisions/lib/serve.mjs';

const limit = 16 * 1024;
const id = (v) => typeof v === 'string' && /^[A-Za-z0-9_-]{1,128}$/u.test(v);
const hash = (v) => createHash('sha256').update(v).digest('hex');
const errorClass = (error) => [TypeError, RangeError, SyntaxError, ReferenceError, URIError, EvalError]
  .find((kind) => error instanceof kind)?.name ?? 'Error';
const revision = (snapshot) => {
  const project = (value, path = []) => {
    if (Array.isArray(value)) return value.map((entry) => project(entry, path));
    if (!value || typeof value !== 'object') return value;
    const plan = path[0] === 'details' && path[1] === 'plan';
    const actionRow = plan && path.length === 2 || path[0] === 'desk' && path[1] === 'items' && path.length === 2;
    const summary = plan && path[2] === 'command' && path[3] === 'content' &&
      ['health', 'decisions'].includes(path[4]) && path.length === 5;
    const health = path[0] === 'details' && path[1] === 'health';
    const evidence = path.includes('requestTemplate') || path[0] === 'details' && path[1] === 'rounds' ||
      path[0] === 'items' || path[0] === 'facts' && path[1] === 'items' ||
      plan && path[2] === 'command' && !(path[3] === 'content' &&
        ['health', 'decisions'].includes(path[4]));
    return Object.fromEntries(Object.entries(value).filter(([key]) =>
      !(['capturedAt', 'observedAt', 'ageMs'].includes(key) && !evidence) &&
      !(key === 'ageSeconds' && path.join('/') === 'sources/conductor/liveness') &&
      !(key === 'itemsObservedAt' && path[0] === 'facts' && path[1] === 'sources' && path.length === 2) &&
      !(key === 'generatedAt' && !evidence) &&
      !(key === 'since' && (actionRow || summary || health)) &&
      !(key === 'recheckAt' && (plan || path[0] === 'desk') && path.at(-1) === 'guard') &&
      !(key === 'at' && value.type === 'recheck' && (plan || path[0] === 'desk'))
    ).map(([key, entry]) => [key, project(entry, [...path, key])]));
  };
  return hash(JSON.stringify(project(snapshot)));
};
const own = (object, keys) => object && typeof object === 'object' && !Array.isArray(object) &&
  Object.keys(object).length === keys.length && keys.every((key) => Object.hasOwn(object, key));
const json = (res, status, value) => {
  res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store',
    'X-Content-Type-Options': 'nosniff' });
  res.end(JSON.stringify(value));
};

async function body(req) {
  if (!/^application\/json(?:\s*;\s*charset=utf-8)?$/iu.test(req.headers['content-type'] ?? '')) {
    return { error: 415 };
  }
  if (Number(req.headers['content-length'] ?? 0) > limit) { req.pause(); return { error: 413 }; }
  const chunks = [];
  let size = 0;
  const oversized = await new Promise((resolve, reject) => {
    const cleanup = () => {
      req.off('data', onData); req.off('end', onEnd); req.off('error', onError); req.off('aborted', onAborted);
    };
    const onData = (chunk) => {
      size += chunk.length;
      if (size > limit) { req.pause(); cleanup(); resolve(true); }
      else chunks.push(chunk);
    };
    const onEnd = () => { cleanup(); resolve(false); };
    const onError = (error) => { cleanup(); reject(error); };
    const onAborted = () => { cleanup(); reject(new Error('Request aborted')); };
    req.on('data', onData); req.once('end', onEnd); req.once('error', onError); req.once('aborted', onAborted);
  });
  if (oversized) return { error: 413 };
  try { return { value: JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(Buffer.concat(chunks))) }; }
  catch { return { error: 400 }; }
}

function requestFor(action) {
  const template = action?.requestTemplate;
  if (action?.kind !== 'claude' || !template || typeof action.key !== 'string') return null;
  if (template.kind !== 'judge' || !['spec', 'plan', 'review', 'round-prep'].includes(template.promptRef)) return null;
  const request = buildJudgeRequest(action);
  if (!['request', 'decision', 'failed-gate', 'pull-request'].includes(request.context.cause?.kind) ||
      typeof request.context.cause.evidence !== 'string' || !request.context.cause.evidence.trim()) return null;
  return request;
}

// This runner is shared by authority checks and the executor. The board has no
// authority to push or invoke GitHub commands except through owner attestation.
function noGithubWrites(run) {
  return (command, args, root) => {
    if (command === 'gh') return { status: 1, stdout: '' };
    if (command === 'git' && args[0] === 'push') return { status: 1, stdout: '' };
    return run(command, args, root);
  };
}

function runRefusal(reason) {
  if (reason === 'paused') return 'The factory is paused.';
  const level = /^effective autonomy below level (\d+)$/u.exec(reason ?? '');
  if (level) return `This action needs autonomy level ${level[1]} or higher.`;
  const messages = {
    'not allow-listed auto action': 'This action is not allowed from the board.',
    'task not in watchdog allow-list': 'This task is not allowed from the board.',
    'worktree inventory unknown': 'The factory could not check which work folders are in use.',
    'branch is checked out by a builder': 'A builder is already using this branch.',
    'branch is unavailable or checked out': 'The branch is unavailable or already in use.',
    'branch head or worktree changed': 'The branch or its work folder changed.',
    'state change rejected by factory': 'The factory rejected the state change.',
  };
  return messages[reason] ?? (typeof reason === 'string' && reason ? `The action was refused: ${reason}.` : 'The action was refused.');
}

async function observeForBoard(root) {
  const exec = promisify(execFile);
  const runner = createRunner({ exec: (command, args, options) => {
    if (command === 'gh') throw new Error('GitHub unavailable to board actions');
    return exec(command, args, { ...options, cwd: root, windowsHide: true });
  } });
  return observe({ runner });
}

export function registerActions({ register, snapshot, refresh, root = process.cwd(), env = process.env,
  run = runCommand, getFacts = observeForBoard, store = createStore({ env }), openRound = startServer,
  runActions = execute, touch = recordTouch, attestFn = attest, now = Date.now }) {
  const token = randomBytes(32).toString('hex');
  const expected = Buffer.from(token, 'hex');
  const previews = new Map();
  let previewTimer;
  const prunePreviews = () => {
    for (const [ticket, saved] of previews) {
      if (now() < saved.at || now() - saved.at >= 10 * 60_000) previews.delete(ticket);
    }
  };
  const schedulePreviews = () => {
    clearTimeout(previewTimer);
    if (!previews.size) return;
    const oldest = previews.values().next().value.at;
    previewTimer = setTimeout(() => { prunePreviews(); schedulePreviews(); }, Math.max(1, oldest + 10 * 60_000 - now()));
    previewTimer.unref();
  };
  const opened = new Set();
  const guardedRun = noGithubWrites(run);
  let serial = Promise.resolve();
  const authority = (minimum) => {
    if (isPaused(env)) return 'The factory is paused.';
    if (effectiveLevel({ root, run: guardedRun }) < minimum) return `This action needs autonomy level ${minimum} or higher.`;
    return isPaused(env) ? 'The factory is paused.' : null;
  };
  async function log(type, result) {
    const record = await store.createRequest({ actionKey: `board-audit:${randomBytes(32).toString('hex')}`,
      kind: 'board-audit', context: { at: new Date(now()).toISOString(), actor: 'board', type, result } });
    const lease = await store.claim(record.id, 60_000);
    if (!lease) throw new Error('Audit unavailable');
    let done = false, failure;
    try {
      if (!await store.setStatus(record.id, 'Done', { token: lease.lease.token })) throw new Error('Audit unavailable');
      done = true;
    } catch (error) {
      failure = error;
      throw error;
    } finally {
      if (!done) await store.setStatus(record.id, 'Failed', { token: lease.lease.token, result: { error: errorClass(failure) } });
    }
  }
  const find = (s, actionId) => {
    const found = (s.details?.plan ?? []).filter((a) => a?.id === actionId && !a.sample);
    return found.length === 1 ? found[0] : null;
  };
  const goodToken = (value) => typeof value === 'string' && /^[a-f0-9]{64}$/u.test(value) &&
    timingSafeEqual(expected, Buffer.from(value, 'hex'));

  register('GET', '/api/approval-build', async (req, res) => {
    const query = new URL(req.url, `http://${req.headers.host}`).searchParams;
    const actionId = query.get('id'), shownRevision = query.get('revision');
    if ([...query.keys()].length !== 2 || !id(actionId) || !/^[a-f0-9]{64}$/u.test(shownRevision ?? '')) {
      return json(res, 400, { error: 'Invalid build request' });
    }
    const shown = await snapshot();
    const action = find(shown, actionId), build = action?.requestTemplate;
    if (shown.sample || revision(shown) !== shownRevision || action?.kind !== 'you' ||
        build?.kind !== 'approve-prototype' || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(build.commit ?? '') ||
        !/^docs\/prototypes\/[A-Za-z0-9_./-]+\.html$/u.test(build.path ?? '') ||
        build.path.split('/').some((part) => !part || part === '.' || part === '..') ||
        !/^[a-f0-9]{64}$/u.test(build.build ?? '')) return json(res, 409, { error: 'Build unavailable' });
    const result = guardedRun('git', ['show', `${build.commit}:${build.path}`], root);
    if (result?.error || result?.status !== 0 || typeof result.stdout !== 'string' || hash(result.stdout) !== build.build) {
      return json(res, 409, { error: 'Build unavailable' });
    }
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store',
      'X-Content-Type-Options': 'nosniff', 'Cross-Origin-Resource-Policy': 'same-origin',
      'Content-Security-Policy': "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:" });
    res.end(result.stdout);
  });

  register('GET', '/api/approval-evidence', async (req, res) => {
    const query = new URL(req.url, `http://${req.headers.host}`).searchParams;
    const actionId = query.get('id'), shownRevision = query.get('revision'), name = query.get('gate'), index = query.get('index');
    if ([...query.keys()].length !== 4 || !id(actionId) || !/^[a-f0-9]{64}$/u.test(shownRevision ?? '') ||
        !['goldfish-review', 'fidelity-gate'].includes(name) || !/^(?:0|[1-9]\d{0,3})$/u.test(index ?? '')) {
      return json(res, 400, { error: 'Invalid evidence request' });
    }
    const shown = await snapshot();
    const action = find(shown, actionId);
    const item = shown.items?.find((entry) => entry.item === action?.item);
    const gate = item?.gates?.find((entry) => entry.name === name);
    const ref = gate?.evidence?.[Number(index)], rev = gate?.rev;
    if (shown.sample || revision(shown) !== shownRevision || action?.kind !== 'you' ||
        action.requestTemplate?.kind !== 'approve-prototype' || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(rev ?? '') ||
        typeof ref !== 'string' || !/^[A-Za-z0-9_./-]+$/u.test(ref) ||
        !/^docs\/(?:prototypes|factory\/vision\/evidence)\//u.test(ref) || ref.split('/').some((part) => !part || part === '.' || part === '..')) {
      return json(res, 409, { error: 'Evidence unavailable' });
    }
    const args = ['show', `${rev}:${ref}`];
    const result = run === runCommand
      ? runCommand('git', args, root, (command, argv, options) => spawnSync(command, argv, { ...options, encoding: null, windowsHide: true }))
      : guardedRun('git', args, root);
    if (result?.error || result?.status !== 0 || !(typeof result.stdout === 'string' || Buffer.isBuffer(result.stdout))) {
      return json(res, 409, { error: 'Evidence unavailable' });
    }
    const type = { png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', webp: 'image/webp' }[ref.split('.').at(-1).toLowerCase()]
      ?? 'text/plain; charset=utf-8';
    res.writeHead(200, { 'Content-Type': type, 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff',
      'Cross-Origin-Resource-Policy': 'same-origin', 'Content-Security-Policy': "sandbox; default-src 'none'" });
    res.end(result.stdout);
  });

  async function handle(type, req, res) {
    if (req.headers.origin !== `http://${req.headers.host}` || !goodToken(req.headers['x-board-token'])) {
      return json(res, 403, { error: 'Forbidden' });
    }
    const parsed = await body(req);
    if (parsed.error) {
      if (parsed.error === 413) { res.once('finish', () => { const timer = setTimeout(() => req.destroy(), 1000); timer.unref?.(); req.once('close', () => clearTimeout(timer)); req.resume(); }); }
      return json(res, parsed.error, { error: 'Invalid body' });
    }
    const value = parsed.value;
    const keys = {
      approve: ['revision', 'key', 'actionId', 'build', 'confirm'],
      run: ['revision', 'key', 'actionId'],
      answer: ['revision', 'key', 'item', 'round'],
      tell: ['revision', 'key', 'reason', 'text'],
      'ask-preview': ['revision', 'key', 'actionId'],
      'ask-confirm': ['revision', 'key', 'actionId', 'preview'],
    }[type];
    if (!own(value, keys) || !id(value.key) || typeof value.revision !== 'string' || !/^[a-f0-9]{64}$/u.test(value.revision) ||
        ('actionId' in value && !id(value.actionId)) ||
        (type === 'answer' && (typeof value.item !== 'string' || typeof value.round !== 'string' ||
          !/^[a-z0-9][a-z0-9-]{0,127}$/u.test(value.item) || !/^R[1-9]\d{0,8}$/u.test(value.round))) ||
        (type === 'tell' && (!['direction', 'feedback', 'nudge'].includes(value.reason) ||
          typeof value.text !== 'string' || !value.text.trim() || value.text.length > 2000)) ||
        (type === 'approve' && (typeof value.build !== 'string' || typeof value.confirm !== 'string' ||
          !/^[a-f0-9]{64}$/u.test(value.build) || !/^[a-f0-9]{8}$/u.test(value.confirm))) ||
        (type === 'ask-confirm' && (typeof value.preview !== 'string' || !/^[a-f0-9]{64}$/u.test(value.preview)))) {
      return json(res, 400, { error: 'Invalid action' });
    }
    const work = async () => {
      await log(type, 'attempt');
      const minimum = type.startsWith('ask') ? 2 : 1;
      const blocked = authority(minimum);
      if (blocked) return { status: 403, data: { error: blocked } };
      const digest = hash(JSON.stringify([type, value]));
      const actionKey = `board-action:${value.key}`;
      const finish = async (outcome) => {
        const responseKey = `board-response:${value.key}`;
        const saved = await store.getRequest(hash(responseKey));
        if (saved) return saved.context.outcome;
        outcome = structuredClone(outcome);
        outcome.data.snapshot = await refresh();
        outcome.data.revision = revision(outcome.data.snapshot);
        if (type === 'ask-preview' && previews.has(outcome.data.preview)) {
          previews.get(outcome.data.preview).revision = outcome.data.revision;
        }
        const record = await store.createRequest({ actionKey: responseKey, kind: 'board-audit',
          context: { actor: 'board', type: 'response', outcome } });
        const responseLease = await store.claim(record.id, 60_000);
        if (responseLease) {
          let done = false, failure;
          try {
            if (!await store.setStatus(record.id, 'Done', { token: responseLease.lease.token })) throw new Error('Response unavailable');
            done = true;
          } catch (error) {
            failure = error;
            throw error;
          } finally {
            if (!done) await store.setStatus(record.id, 'Failed', {
              token: responseLease.lease.token, result: { error: errorClass(failure) },
            });
          }
        }
        return record.context.outcome;
      };
      const previous = await store.getRequest(hash(actionKey));
      if (previous) {
        if (previous.context?.digest !== digest) return { status: 409, data: { error: 'Idempotency key already used' } };
        if (previous.status === 'Done' && previous.result) return finish(previous.result);
        return { status: 409, data: { error: 'Action already in progress or incomplete' } };
      }
      const shown = await snapshot();
      if (revision(shown) !== value.revision) return { status: 409, data: { error: 'Stale revision' } };
      if (shown.sample === true) return { status: 403, data: { error: 'Sample data is not actionable' } };
      // A fresh observation must agree exactly with what the user saw.
      const current = await refresh();
      if (revision(current) !== value.revision) return { status: 409, data: { error: 'Stale revision' } };
      const action = 'actionId' in value ? find(current, value.actionId) : null;
      if ('actionId' in value && !action) return { status: 409, data: { error: 'Action unavailable' } };
      let preview;
      if (type.startsWith('ask')) {
        prunePreviews();
        const request = requestFor(action);
        if (!request) return { status: 400, data: { error: 'Request unavailable' } };
        const prompt = fillPrompt(request.promptRef, request, { env });
        if (type === 'ask-preview') {
          const ticket = randomBytes(32).toString('hex');
          while (previews.size >= 50) previews.delete(previews.keys().next().value);
          previews.set(ticket, { actionId: value.actionId, revision: value.revision, prompt, at: now() });
          schedulePreviews();
          preview = { prompt, preview: ticket };
        } else {
          const saved = previews.get(value.preview);
          if (!saved || saved.actionId !== value.actionId || saved.revision !== value.revision || saved.prompt !== prompt) {
            return { status: 409, data: { error: 'Preview required' } };
          }
          preview = { request, ticket: value.preview };
        }
      }
      if (type === 'approve') {
        const approval = action.requestTemplate;
        const commit = approval?.commit;
        const file = approval?.path;
        if (action.kind !== 'you' || approval?.kind !== 'approve-prototype' ||
            typeof commit !== 'string' || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(commit) ||
            typeof approval.requestId !== 'string' || !/^[a-f0-9]{64}$/u.test(approval.requestId) ||
            typeof file !== 'string' || !/^docs\/prototypes\/[A-Za-z0-9_./-]+\.html$/u.test(file) ||
            file.split('/').some((part) => !part || part === '.' || part === '..')) {
          return { status: 409, data: { error: 'Approval evidence unavailable' } };
        }
        const result = guardedRun('git', ['show', `${commit}:${file}`], root);
        if (result?.error || result?.status !== 0 || typeof result.stdout !== 'string') {
          return { status: 409, data: { error: 'Build unavailable' } };
        }
        const actual = hash(result.stdout);
        if (actual !== value.build || value.confirm !== actual.slice(0, 8) || approval.build !== actual) {
          return { status: 409, data: { error: 'Build hash changed' } };
        }
      }
      const entry = await store.createRequest({ actionKey, kind: 'board-action',
        context: { digest, actor: 'board', type, ...(type === 'tell' ? { reason: value.reason, text: value.text } : {}) } });
      if (entry.context?.digest !== digest || entry.status !== 'Queued') {
        return { status: 409, data: { error: 'Idempotency key already used' } };
      }
      const lease = await store.claim(entry.id, 120_000);
      if (!lease) return { status: 409, data: { error: 'Action already in progress or incomplete' } };
      let completed = false, failure;
      try {
      await log(type, 'intent');
      let outcome;
      const stopped = authority(minimum);
      if (stopped) outcome = { status: 403, data: { error: stopped } };
      else if (type === 'approve') {
        const approval = action.requestTemplate;
        let hashChanged = false;
        const confirmOwner = ({ token: supplied, request, build: suppliedBuild }) => {
          const result = guardedRun('git', ['show', `${approval.commit}:${approval.path}`], root);
          if (!goodToken(supplied) || !goodToken(req.headers['x-board-token']) ||
              request?.id !== approval.requestId || suppliedBuild !== value.build) return false;
          if (result?.error || result?.status !== 0 || typeof result.stdout !== 'string') {
            hashChanged = true;
            return false;
          }
          const actual = hash(result.stdout);
          hashChanged = actual !== value.build || actual !== approval.build;
          return actual === value.build && actual === approval.build && value.confirm === actual.slice(0, 8);
        };
        const result = await attestFn(approval.requestId, { root, env, run, store, by: 'owner-desk',
          build: value.build, confirmToken: token, confirmOwner });
        outcome = ['written', 'unchanged'].includes(result.result)
          ? { status: 200, data: { result: result.result, build: value.build } }
          : hashChanged ? { status: 409, data: { error: 'Build hash changed' } }
          : { status: 403, data: { error: 'Attestation refused' } };
      } else if (type === 'tell') {
        touch(value.reason, { env, now, actor: 'human' });
        outcome = { status: 200, data: { result: 'recorded' } };
      } else if (type === 'answer') {
        const rounds = (current.details?.rounds ?? []).filter((r) => r.item === value.item && r.roundId === value.round &&
          r.status === 'pending' && !r.unknown && !r.sample);
        const actual = readRounds({ root }).filter((r) => r.item === value.item && r.roundId === value.round &&
          r.status === 'pending' && !r.unknown);
        if (rounds.length !== 1 || actual.length !== 1 || actual[0].revision !== rounds[0].revision ||
            JSON.stringify(actual[0].round) !== JSON.stringify(rounds[0].round)) {
          outcome = { status: 409, data: { error: 'Round unavailable' } };
        }
        else {
          const server = await openRound({ root, item: value.item, roundId: value.round });
          opened.add(server);
          server.done.finally(() => opened.delete(server));
          touch('decision', { env, now, actor: 'human' });
          outcome = { status: 200, data: { result: 'opened', url: server.url } };
        }
      } else if (type === 'run') {
        if (action.kind !== 'auto' || action.command?.type === 'record-observed-gate') {
          outcome = { status: 403, data: { error: 'Action is not available to the board' } };
        } else {
          const facts = await getFacts(root);
          const results = runActions([action], { root, env, run: guardedRun, act: true, facts, now });
          const refused = results[0]?.result === 'refused';
          outcome = { status: refused ? 403 : 200, data: { result: results[0],
            ...(refused ? { error: runRefusal(results[0]?.reason) } : {}) } };
        }
      } else if (type === 'ask-preview') outcome = { status: 200, data: preview };
      else {
        const request = await store.createRequest(preview.request);
        if (!['Queued', 'Waiting for usage'].includes(request.status) ||
            request.kind !== preview.request.kind || request.promptRef !== preview.request.promptRef ||
            JSON.stringify(request.context) !== JSON.stringify(preview.request.context)) {
          outcome = { status: 409, data: { error: 'Request key already used' } };
        } else {
          previews.delete(preview.ticket);
          schedulePreviews();
          outcome = { status: 200, data: { result: 'queued', requestId: request.id } };
        }
      }
      if (type.startsWith('ask') && outcome.status === 200) {
        const autonomyLevel = effectiveLevel({ root, run: guardedRun });
        outcome.data.autonomyLevel = autonomyLevel;
        outcome.data.startsWhen = autonomyLevel >= 2 ? 'now' : 'autonomy level 2';
      }
      if (!await store.setStatus(entry.id, 'Done', { token: lease.lease.token, result: outcome })) {
        throw new Error('Action outcome unavailable');
      }
      completed = true;
      await log(type, String(outcome.status));
      return await finish(outcome);
      } catch (error) {
        failure = error;
        throw error;
      } finally {
        if (!completed) {
          await store.setStatus(entry.id, 'Failed', { token: lease.lease.token, result: { error: errorClass(failure) } });
        }
      }
    };
    const result = serial.then(work);
    serial = result.catch(() => {});
    try {
      const outcome = await result;
      return json(res, outcome.status, outcome.data);
    } catch {
      return json(res, 503, { error: 'Action unavailable' });
    }
  }
  for (const type of ['approve', 'run', 'answer', 'tell', 'ask-preview', 'ask-confirm']) {
    register('POST', `/api/actions/${type}`, (req, res) => handle(type, req, res));
  }
  return { token, revision, close: () => { clearTimeout(previewTimer); for (const server of opened) server.close(); } };
}
