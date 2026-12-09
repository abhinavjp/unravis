import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { attest, resultPath } from '../attest/attest.mjs';
import { createStore } from '../dispatch/store.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';

const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const id = (value) => typeof value === 'string' && /^[a-f0-9]{64}$/u.test(value);
const job = (value) => typeof value === 'string' && /^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/u.test(value);
const prUrl = (value) => typeof value === 'string' &&
  /^https:\/\/github\.com\/[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+\/pull\/[1-9][0-9]*$/u.test(value);
const refused = (reason) => ({ result: 'refused', reason });
const keyFor = (source, rev) => JSON.stringify(['verify', source, rev]);
const idFor = (key) => createHash('sha256').update(key).digest('hex');

function authority(root, env, run) {
  return !isPaused(env) && effectiveLevel({ root, run }) >= 2 && !isPaused(env);
}

// The dispatcher persists the signed implementation patch and the actor's PR
// result together. Neither the patch nor the actor result is a review.
function implementation(source, store) {
  const patch = source?.result?.patch;
  const actor = source?.result?.actor;
  if (!id(source?.id) || source.kind !== 'implement' || source.status !== 'Done' ||
      !job(source.jobId) || !patch || !store.verify(patch) ||
      patch.requestId !== source.id || patch.hubJobId !== source.jobId ||
      patch.rev !== source.context?.rev || patch.status !== 'done' ||
      typeof patch.patch !== 'string' || !patch.patch.startsWith('diff --git ') ||
      actor?.result !== 'done' || !prUrl(actor.pr) || !sha(actor.rev)) return null;
  return actor;
}

function cleanFindings(value, file) {
  let found = false;
  for (const artifact of value.artifacts) {
    const parts = artifact.path.split('/');
    if (artifact.path.includes('\\') || parts.some((part) => !part || part === '.' || part === '..' || part.includes(':'))) return false;
    let name = path.dirname(file);
    for (const part of parts) {
      name = path.join(name, part);
      if (fs.lstatSync(name).isSymbolicLink()) return false;
    }
    const fd = fs.openSync(name, 'r');
    let bytes;
    try {
      const limit = 1024 * 1024;
      const stat = fs.fstatSync(fd);
      if (!stat.isFile() || stat.size > limit) return false;
      const buffer = Buffer.allocUnsafe(limit + 1);
      let length = 0;
      while (length < buffer.length) {
        const count = fs.readSync(fd, buffer, length, buffer.length - length, null);
        if (!count) break;
        length += count;
      }
      if (length > limit) return false;
      bytes = buffer.subarray(0, length);
    } finally { fs.closeSync(fd); }
    if (createHash('sha256').update(bytes).digest('hex') !== artifact.sha256) return false;
    let data;
    try { data = JSON.parse(bytes.toString('utf8')); } catch { continue; }
    if (data && Object.hasOwn(data, 'findings')) {
      if (data.rev !== value.rev || !Array.isArray(data.findings) || data.findings.length !== 0) return false;
      found = true;
    }
  }
  return found;
}

// pull and diff are fresh observer facts, not facts supplied by the builder.
// complete must be true only when the observer obtained the entire PR diff.
// Phase 18 supplies those facts and calls this on a completed implement result.
export async function queueVerifier(sourceId, { pull, diff, complete, root = process.cwd(),
  env = process.env, run = runCommand, store = createStore({ env }) } = {}) {
  if (!authority(root, env, run)) return refused('authority unavailable');
  if (!id(sourceId)) return refused('invalid implementation request');
  const source = await store.getRequest(sourceId);
  const actor = implementation(source, store);
  if (!actor) return refused('implementation result unavailable');
  if (complete !== true || pull?.url !== actor.pr || pull?.state !== 'open' || !sha(pull?.head) ||
      !sha(diff?.base) || diff?.head !== pull.head || diff.base === diff.head ||
      typeof diff.patch !== 'string' || !diff.patch.startsWith('diff --git ')) {
    return refused('PR head or complete diff unavailable');
  }
  const actionKey = keyFor(sourceId, pull.head);
  const context = { item: source.context.item, gate: 'merge-sentinel', rev: pull.head,
    diff: { base: diff.base, head: diff.head, patch: diff.patch },
    cause: { kind: 'pull-request', evidence: actor.pr }, implementRequestId: sourceId };
  const request = { actionKey, kind: 'judge', title: 'Review implementation',
    promptRef: 'review', context };
  try {
    // A redacted or truncated diff is not a complete review. The filler also
    // rejects oversized, malformed and missing facts before anything is queued.
    const prompt = fillPrompt('review', request, { env });
    const line = prompt.split('\n').find((part) => part.startsWith('- Diff: FACTORY_UNTRUSTED_DATA '));
    const quoted = line?.slice('- Diff: FACTORY_UNTRUSTED_DATA '.length);
    if (!quoted || JSON.stringify(JSON.parse(quoted)) !== JSON.stringify(context.diff)) {
      return refused('complete diff cannot be supplied');
    }
  } catch {
    return refused('complete diff cannot be supplied');
  }
  if (!authority(root, env, run)) return refused('authority unavailable');
  const queued = await store.createRequest(request);
  if (!queued || queued.id !== idFor(actionKey) || queued.kind !== request.kind ||
      queued.promptRef !== request.promptRef || JSON.stringify(queued.context) !== JSON.stringify(context)) {
    return refused('verifier request binding mismatch');
  }
  return { result: 'queued', request: queued };
}

// Only the dispatcher should call this handoff. attest owns authority, lease,
// artifact, signature and status-writing checks. The wrapped verifier checks
// the actual result read by attest, not a separate, replaceable file read.
export async function attestVerifier(requestId, { root = process.cwd(), env = process.env,
  run = runCommand, store = createStore({ env }), ...options } = {}) {
  if (!id(requestId)) return refused('invalid verifier request');
  const request = await store.getRequest(requestId);
  const sourceId = request?.context?.implementRequestId;
  const source = id(sourceId) ? await store.getRequest(sourceId) : null;
  const actor = implementation(source, store);
  if (!actor || request?.kind !== 'judge' || request.promptRef !== 'review' ||
      request.context?.gate !== 'merge-sentinel' || !sha(request.context?.rev) ||
      request.context?.diff?.head !== request.context.rev || request.context.item !== source.context.item ||
      request.context.cause?.kind !== 'pull-request' || request.context.cause.evidence !== actor.pr ||
      request.actionKey !== keyFor(sourceId, request.context.rev) ||
      request.id !== idFor(request.actionKey) || !job(request.jobId) || request.jobId === source.jobId) {
    return refused('verifier is not a separate review request');
  }
  const guardedStore = { ...store, verify(value) {
    try {
      return value?.requestId === request.id && value.gate === 'merge-sentinel' &&
        value.rev === request.context.rev && value.hubJobId === request.jobId &&
        value.hubJobId !== source.jobId && store.verify(value) &&
        (value.status !== 'done' || cleanFindings(value, options.file ?? resultPath(requestId, env)));
    } catch { return false; }
  } };
  return attest(requestId, { ...options, root, env, run, store: guardedStore });
}
